package api

import (
	"fmt"
	"strconv"
	"strings"
)

// RawItem is a work item with its fields left as ADO returned them, for callers
// that need fields outside WorkItemFields (dates, parent, completed work).
type RawItem struct {
	ID        int            `json:"id"`
	Fields    map[string]any `json:"fields"`
	Relations []Relation     `json:"relations,omitempty"` // only from GetWorkItemsWithRelations
}

// Str returns a string field, or the display name of an identity field.
func (r RawItem) Str(name string) string {
	switch v := r.Fields[name].(type) {
	case string:
		return v
	case map[string]any:
		s, _ := v["displayName"].(string)
		return s
	}
	return ""
}

// Num returns a numeric field, or 0 when it is unset.
func (r RawItem) Num(name string) float64 {
	f, _ := r.Fields[name].(float64)
	return f
}

// BuildMyItemsWIQL selects everything assigned to the caller that is still
// open, plus what was closed within the last closedDays days.
func BuildMyItemsWIQL(closedDays int) string {
	if closedDays < 0 {
		closedDays = 0
	}
	return "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project" +
		" AND [System.AssignedTo] = @me AND [System.State] <> 'Removed'" +
		" AND ([System.State] <> 'Closed' OR [Microsoft.VSTS.Common.ClosedDate] >= @today - " +
		strconv.Itoa(closedDays) + ")"
}

// MyWorkItemIDs returns the IDs BuildMyItemsWIQL selects.
func (c *Client) MyWorkItemIDs(closedDays int) ([]int, error) {
	res, err := c.RunWIQL(BuildMyItemsWIQL(closedDays), 19999)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(res.WorkItems))
	for i, w := range res.WorkItems {
		ids[i] = w.ID
	}
	return ids, nil
}

// BuildDescendantsWIQL selects every descendant of the roots that is not Removed.
func BuildDescendantsWIQL(rootIDs []int) string {
	ids := make([]string, len(rootIDs))
	for i, id := range rootIDs {
		ids[i] = strconv.Itoa(id)
	}
	return "SELECT [System.Id] FROM WorkItemLinks WHERE [Source].[System.Id] IN (" + strings.Join(ids, ", ") + ")" +
		" AND [System.Links.LinkType] = 'System.LinkTypes.Hierarchy-Forward'" +
		" AND [Target].[System.State] <> 'Removed' MODE (Recursive)"
}

// DescendantIDs returns the IDs of every descendant of the roots (roots excluded).
func (c *Client) DescendantIDs(rootIDs []int) ([]int, error) {
	if len(rootIDs) == 0 {
		return nil, nil
	}
	url := fmt.Sprintf("%s/%s/_apis/wit/wiql?api-version=7.1", c.BaseURL(), c.Project())
	var res struct {
		Relations []struct {
			Source *WorkItemRef `json:"source"`
			Target *WorkItemRef `json:"target"`
		} `json:"workItemRelations"`
	}
	if err := c.post(url, map[string]string{"query": BuildDescendantsWIQL(rootIDs)}, &res); err != nil {
		return nil, fmt.Errorf("list descendants: %w", err)
	}
	var out []int
	for _, r := range res.Relations {
		if r.Source != nil && r.Target != nil {
			out = append(out, r.Target.ID)
		}
	}
	return out, nil
}

// GetWorkItemsBatch reads the given fields of many work items, 200 per call.
// Items the caller cannot read are left out.
func (c *Client) GetWorkItemsBatch(ids []int, fields []string) ([]RawItem, error) {
	url := fmt.Sprintf("%s/%s/_apis/wit/workitemsbatch?api-version=7.1", c.BaseURL(), c.Project())
	return c.workItemsBatch(url, ids, map[string]any{"fields": fields})
}

// GetWorkItemsWithRelations reads many work items with all fields and their
// links (ADO does not allow picking fields then). It is not scoped to the
// project, because links may cross projects. Unreadable items are left out.
func (c *Client) GetWorkItemsWithRelations(ids []int) ([]RawItem, error) {
	return c.workItemsBatch(c.BaseURL()+"/_apis/wit/workitemsbatch?api-version=7.1", ids, map[string]any{"$expand": "relations"})
}

func (c *Client) workItemsBatch(url string, ids []int, what map[string]any) ([]RawItem, error) {
	var out []RawItem
	for i := 0; i < len(ids); i += 200 {
		end := min(i+200, len(ids))
		var res struct {
			Value []RawItem `json:"value"`
		}
		body := map[string]any{"ids": ids[i:end], "errorPolicy": "Omit"}
		for k, v := range what {
			body[k] = v
		}
		if err := c.post(url, body, &res); err != nil {
			return nil, fmt.Errorf("read work items: %w", err)
		}
		for _, it := range res.Value {
			if it.ID != 0 { // errorPolicy Omit leaves null entries
				out = append(out, it)
			}
		}
	}
	return out, nil
}

// IterationNode is an iteration with its dates (YYYY-MM-DD, empty when unset).
// Path is in the form work items carry in System.IterationPath.
type IterationNode struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Start  string `json:"start"`
	Finish string `json:"finish"`
}

type classificationNode struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Attributes struct {
		StartDate  string `json:"startDate"`
		FinishDate string `json:"finishDate"`
	} `json:"attributes"`
	Children []classificationNode `json:"children"`
}

// ListIterationNodes returns every iteration of the project, depth first.
func (c *Client) ListIterationNodes() ([]IterationNode, error) {
	url := fmt.Sprintf("%s/%s/_apis/wit/classificationnodes/Iterations?$depth=10&api-version=7.1", c.BaseURL(), c.Project())
	var root classificationNode
	if err := c.get(url, &root); err != nil {
		return nil, fmt.Errorf("list iterations: %w", err)
	}
	return flattenIterations(root), nil
}

func flattenIterations(n classificationNode) []IterationNode {
	out := []IterationNode{{
		Path:   itemIterationPath(n.Path),
		Name:   n.Name,
		Start:  datePart(n.Attributes.StartDate),
		Finish: datePart(n.Attributes.FinishDate),
	}}
	for _, ch := range n.Children {
		out = append(out, flattenIterations(ch)...)
	}
	return out
}

// itemIterationPath turns a classification node path
// (`\Project\Iteration\2026\Sprint 1`) into the System.IterationPath form
// (`Project\2026\Sprint 1`).
func itemIterationPath(nodePath string) string {
	parts := strings.Split(strings.TrimPrefix(nodePath, `\`), `\`)
	if len(parts) >= 2 {
		parts = append(parts[:1], parts[2:]...)
	}
	return strings.Join(parts, `\`)
}

func datePart(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return ""
}

// TypeState is one state a work item type can be in. Category is ADO's state
// category: Proposed, InProgress, Resolved, Completed or Removed.
type TypeState struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

// ListTypeStates returns the states of a work item type, in workflow order.
func (c *Client) ListTypeStates(workItemType string) ([]TypeState, error) {
	url := fmt.Sprintf("%s/%s/_apis/wit/workitemtypes/%s/states?api-version=7.1",
		c.BaseURL(), c.Project(), strings.ReplaceAll(workItemType, " ", "%20"))
	var res struct {
		Value []TypeState `json:"value"`
	}
	if err := c.get(url, &res); err != nil {
		return nil, fmt.Errorf("list states of %s: %w", workItemType, err)
	}
	return res.Value, nil
}

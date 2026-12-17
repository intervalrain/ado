package api

import (
	"fmt"
	"strconv"
	"strings"
)

type QueryResult struct {
	WorkItems []WorkItemRef `json:"workItems"`
}

type WorkItemRef struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

type WorkItem struct {
	ID        int            `json:"id"`
	Fields    WorkItemFields `json:"fields"`
	Relations []Relation     `json:"relations,omitempty"`
}

// Relation is a link on a work item. Rel "System.LinkTypes.Hierarchy-Reverse"
// points at the item's parent.
type Relation struct {
	Rel        string         `json:"rel"`
	URL        string         `json:"url"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

// AttachedFileRel is the relation type of a file attached to a work item.
const AttachedFileRel = "AttachedFile"

// Attachment is a file attached to a work item.
type Attachment struct {
	Name string
	URL  string
}

// Attachments returns the files attached to the item, in relation order.
func (wi *WorkItem) Attachments() []Attachment {
	var out []Attachment
	for _, rel := range wi.Relations {
		if rel.Rel != AttachedFileRel {
			continue
		}
		name, _ := rel.Attributes["name"].(string)
		out = append(out, Attachment{Name: name, URL: rel.URL})
	}
	return out
}

// ParentRel is the relation type that links a work item to its parent.
const ParentRel = "System.LinkTypes.Hierarchy-Reverse"

// PredecessorRel links an item to one that must finish before it.
const PredecessorRel = "System.LinkTypes.Dependency-Reverse"

// SuccessorRel links an item to one that must wait for it.
const SuccessorRel = "System.LinkTypes.Dependency-Forward"

// ParentID returns the ID of the item's parent, or 0 when it has none.
func (wi *WorkItem) ParentID() int {
	for _, rel := range wi.Relations {
		if rel.Rel != ParentRel {
			continue
		}
		i := strings.LastIndex(rel.URL, "/")
		id, _ := strconv.Atoi(rel.URL[i+1:])
		return id
	}
	return 0
}

// ChildRel is the relation type that links a work item to one of its children.
const ChildRel = "System.LinkTypes.Hierarchy-Forward"

// ChildIDs returns the IDs of the item's children, in relation order.
func (wi *WorkItem) ChildIDs() []int {
	var out []int
	for _, rel := range wi.Relations {
		if rel.Rel != ChildRel {
			continue
		}
		i := strings.LastIndex(rel.URL, "/")
		if id, err := strconv.Atoi(rel.URL[i+1:]); err == nil {
			out = append(out, id)
		}
	}
	return out
}

type WorkItemFields struct {
	Title            string   `json:"System.Title"`
	State            string   `json:"System.State"`
	AssignedTo       Identity `json:"System.AssignedTo"`
	WorkItemType     string   `json:"System.WorkItemType"`
	Tags             string   `json:"System.Tags"`
	IterationPath    string   `json:"System.IterationPath"`
	OriginalEstimate float64  `json:"Microsoft.VSTS.Scheduling.OriginalEstimate"`
	RemainingWork    float64  `json:"Microsoft.VSTS.Scheduling.RemainingWork"`
	// Rich-text fields (stored as HTML by ADO).
	Description        string `json:"System.Description"`
	ReproSteps         string `json:"Microsoft.VSTS.TCM.ReproSteps"`
	AcceptanceCriteria string `json:"Microsoft.VSTS.Common.AcceptanceCriteria"`
}

type Identity struct {
	DisplayName string `json:"displayName"`
}

func (c *Client) RunQuery(queryID string) (*QueryResult, error) {
	url := fmt.Sprintf("%s/%s/_apis/wit/wiql/%s?api-version=7.1", c.BaseURL(), c.Project(), queryID)
	var result QueryResult
	if err := c.get(url, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

type PatchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

func (c *Client) UpdateWorkItemField(id int, fieldPath string, value any) error {
	return c.UpdateWorkItemFields(id, []PatchOp{
		{Op: "replace", Path: "/fields/" + fieldPath, Value: value},
	})
}

// UpdateWorkItemFields applies multiple field changes to a work item in a single PATCH.
func (c *Client) UpdateWorkItemFields(id int, ops []PatchOp) error {
	url := fmt.Sprintf(
		"%s/%s/_apis/wit/workitems/%d?api-version=7.1",
		c.BaseURL(), c.Project(), id,
	)
	return c.patch(url, ops, nil)
}

// DeleteWorkItem sends a work item to the project recycle bin.
func (c *Client) DeleteWorkItem(id int) error {
	url := fmt.Sprintf(
		"%s/%s/_apis/wit/workitems/%d?api-version=7.1",
		c.BaseURL(), c.Project(), id,
	)
	return c.delete(url, nil)
}

func (c *Client) CreateWorkItem(workItemType string, fields []PatchOp) (*WorkItem, error) {
	url := fmt.Sprintf(
		"%s/%s/_apis/wit/workitems/$%s?api-version=7.1",
		c.BaseURL(), c.Project(), workItemType,
	)
	var wi WorkItem
	if err := c.patch(url, fields, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

type Iteration struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type iterationsResult struct {
	Value []Iteration `json:"value"`
}

type teamResult struct {
	Value []struct {
		Name string `json:"name"`
	} `json:"value"`
}

// resolveTeam returns the first team of the project.
func (c *Client) resolveTeam() (string, error) {
	teamURL := fmt.Sprintf(
		"%s/_apis/projects/%s/teams?$top=1&api-version=7.1",
		c.BaseURL(), c.Project(),
	)
	var tr teamResult
	if err := c.get(teamURL, &tr); err != nil {
		return "", fmt.Errorf("failed to list teams: %w", err)
	}
	if len(tr.Value) == 0 {
		return "", fmt.Errorf("no teams found in project")
	}
	return tr.Value[0].Name, nil
}

// GetCurrentIteration returns the current sprint iteration path, using the
// first team of the project.
func (c *Client) GetCurrentIteration() (string, error) {
	team, err := c.resolveTeam()
	if err != nil {
		return "", err
	}
	url := fmt.Sprintf(
		"%s/%s/%s/_apis/work/teamsettings/iterations?$timeframe=current&api-version=7.1",
		c.BaseURL(), c.Project(), team,
	)
	var result iterationsResult
	if err := c.get(url, &result); err != nil {
		return "", err
	}
	if len(result.Value) == 0 {
		return "", fmt.Errorf("no current iteration found")
	}
	return result.Value[0].Path, nil
}

// ListIterations returns all iterations visible to the team, ordered as ADO returns them.
func (c *Client) ListIterations() ([]Iteration, error) {
	team, err := c.resolveTeam()
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf(
		"%s/%s/%s/_apis/work/teamsettings/iterations?api-version=7.1",
		c.BaseURL(), c.Project(), team,
	)
	var result iterationsResult
	if err := c.get(url, &result); err != nil {
		return nil, err
	}
	return result.Value, nil
}

func (c *Client) GetWorkItem(id int) (*WorkItem, error) {
	url := fmt.Sprintf(
		"%s/%s/_apis/wit/workitems/%d?$expand=all&api-version=7.1",
		c.BaseURL(), c.Project(), id,
	)
	var wi WorkItem
	if err := c.get(url, &wi); err != nil {
		return nil, err
	}
	return &wi, nil
}

package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const RequestName = "UpdateWorkItem"

// UpdateWorkItemRequest carries the fields to change. Nil pointers are left
// untouched, mirroring the editable columns in the query TUI
// (Tags, State, Title, Estimate, Remaining).
type UpdateWorkItemRequest struct {
	ID           int
	Title        *string
	State        *string
	Type         *string // Azure DevOps type name (e.g. "Issue"); changes the type in place
	Tags         *string
	Description  *string
	ReproSteps   *string
	Estimate     *float64
	Remaining    *float64
	AssignedTo   *string // "" unassigns
	Area         *string
	Iteration    *string
	Comment      *string           // appended to the discussion (System.History)
	Fields       map[string]string // any other field by reference name (e.g. Custom.FixedDate)
	Parent       *int              // 0 removes the current parent
	Predecessors []int             // items that must finish first (Dependency-Reverse links)
	LinkPRs      []int             // pull requests to bind to the item (resolved by the handler)
	PRArtifacts  []string          // artifact URLs of LinkPRs; filled by the handler
	LinkURLs     []string          // web links (e.g. the SA / SD wiki page) to add as Hyperlink relations
	JSON         bool
}

func (r *UpdateWorkItemRequest) RequestName() string { return RequestName }

type UpdateWorkItemHandler struct {
	client *api.Client
}

func NewUpdateWorkItemHandler(client *api.Client) *UpdateWorkItemHandler {
	return &UpdateWorkItemHandler{client: client}
}

func (h *UpdateWorkItemHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*UpdateWorkItemRequest)

	for _, prID := range r.LinkPRs {
		p, err := h.client.GetPullRequest(prID)
		if err != nil {
			return fmt.Errorf("get PR #%d: %w", prID, err)
		}
		if p.Repository.Project.ID == "" || p.Repository.ID == "" {
			return fmt.Errorf("PR #%d: response has no repository/project id", prID)
		}
		r.PRArtifacts = append(r.PRArtifacts, api.PRArtifactURL(p.Repository.Project.ID, p.Repository.ID, p.ID))
	}

	// The current item is only needed to re-parent, link PRs or change the type,
	// so the extra read happens only then.
	var current *api.WorkItem
	if r.Parent != nil || len(r.PRArtifacts) > 0 || len(r.Predecessors) > 0 || len(r.LinkURLs) > 0 || r.Type != nil {
		wi, err := h.client.GetWorkItem(r.ID)
		if err != nil {
			return fmt.Errorf("read work item #%d relations: %w", r.ID, err)
		}
		current = wi
	}

	itemURLBase := fmt.Sprintf("%s/%s/_apis/wit/workItems/", h.client.BaseURL(), h.client.Project())
	ops, changed, err := buildPatch(r, current, itemURLBase)
	if err != nil {
		return err
	}
	if len(ops) == 0 {
		fmt.Fprintf(w, "#%d already has the requested links; nothing changed\n", r.ID)
		return nil
	}

	if err := h.client.UpdateWorkItemFields(r.ID, ops); err != nil {
		return fmt.Errorf("update work item #%d: %w", r.ID, err)
	}

	wi, err := h.client.GetWorkItem(r.ID)
	if r.JSON {
		out := map[string]any{"id": r.ID, "changed": changed}
		if err == nil {
			out["type"] = wi.Fields.WorkItemType
			out["state"] = wi.Fields.State
			out["title"] = wi.Fields.Title
			out["remaining"] = wi.Fields.RemainingWork
			out["estimate"] = wi.Fields.OriginalEstimate
		} else {
			out["readBackError"] = err.Error()
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	if err != nil {
		// Update succeeded; only the read-back failed.
		fmt.Fprintf(w, "Updated #%d (%v)\n", r.ID, changed)
		return nil
	}
	fmt.Fprintf(w, "Updated %s #%d: %s [%s]\n", wi.Fields.WorkItemType, wi.ID, wi.Fields.Title, wi.Fields.State)
	fmt.Fprintf(w, "Changed: %v\n", changed)
	return nil
}

// buildPatch turns the request into JSON-patch ops. current carries the item's
// relations and is required only when r.Parent is set. itemURLBase ends with
// ".../_apis/wit/workItems/" and is used to build the parent link URL.
func buildPatch(r *UpdateWorkItemRequest, current *api.WorkItem, itemURLBase string) ([]api.PatchOp, []string, error) {
	var ops []api.PatchOp
	var changed []string
	set := func(op, path string, value any, label string) {
		ops = append(ops, api.PatchOp{Op: op, Path: path, Value: value})
		changed = append(changed, label)
	}
	field := func(name string, value any, label string) { set("replace", "/fields/"+name, value, label) }

	if r.Title != nil {
		field("System.Title", *r.Title, "Title")
	}
	if r.State != nil {
		field("System.State", *r.State, "State")
	}
	if r.Type != nil {
		if current == nil {
			return nil, nil, fmt.Errorf("changing the type of #%d needs the current item", r.ID)
		}
		field("System.WorkItemType", *r.Type, "Type")
		// A Bug keeps its content in Repro Steps, which other types' forms do not
		// show: carry it into an empty Description unless --desc sets one.
		if r.Description == nil && current.Fields.Description == "" && current.Fields.ReproSteps != "" &&
			!strings.EqualFold(*r.Type, "Bug") {
			field("System.Description", current.Fields.ReproSteps, "Description")
		}
	}
	if r.Tags != nil {
		field("System.Tags", *r.Tags, "Tags")
	}
	if r.Description != nil {
		field("System.Description", *r.Description, "Description")
	}
	if r.ReproSteps != nil {
		field("Microsoft.VSTS.TCM.ReproSteps", *r.ReproSteps, "ReproSteps")
	}
	if r.Estimate != nil {
		field("Microsoft.VSTS.Scheduling.OriginalEstimate", *r.Estimate, "Estimate")
	}
	if r.Remaining != nil {
		field("Microsoft.VSTS.Scheduling.RemainingWork", *r.Remaining, "Remaining")
	}
	if r.AssignedTo != nil {
		field("System.AssignedTo", *r.AssignedTo, "AssignedTo")
	}
	if r.Area != nil {
		field("System.AreaPath", *r.Area, "Area")
	}
	if r.Iteration != nil {
		field("System.IterationPath", *r.Iteration, "Iteration")
	}
	if r.Comment != nil {
		set("add", "/fields/System.History", *r.Comment, "Comment")
	}
	names := make([]string, 0, len(r.Fields))
	for name := range r.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		field(name, r.Fields[name], name)
	}

	if r.Parent != nil {
		if current == nil {
			return nil, nil, fmt.Errorf("re-parenting #%d needs its current relations", r.ID)
		}
		idx, curParent := -1, 0
		for i, rel := range current.Relations {
			if rel.Rel == api.ParentRel {
				idx, curParent = i, idFromURL(rel.URL)
				break
			}
		}
		want := *r.Parent
		switch {
		case want == curParent && want != 0:
			// already linked to this parent
		case want == 0 && idx < 0:
			// nothing to unlink
		default:
			if idx >= 0 {
				ops = append(ops, api.PatchOp{Op: "remove", Path: "/relations/" + strconv.Itoa(idx)})
			}
			if want > 0 {
				ops = append(ops, api.PatchOp{Op: "add", Path: "/relations/-", Value: map[string]string{
					"rel": api.ParentRel,
					"url": itemURLBase + strconv.Itoa(want),
				}})
			}
			changed = append(changed, "Parent")
		}
	}

	if len(r.PRArtifacts) > 0 {
		if current == nil {
			return nil, nil, fmt.Errorf("linking a PR to #%d needs its current relations", r.ID)
		}
		linked := false
		for _, art := range r.PRArtifacts {
			if hasArtifact(current, art) {
				continue
			}
			ops = append(ops, api.PatchOp{Op: "add", Path: "/relations/-", Value: map[string]any{
				"rel":        "ArtifactLink",
				"url":        art,
				"attributes": map[string]string{"name": "Pull Request"},
			}})
			linked = true
		}
		if linked {
			changed = append(changed, "PR")
		}
	}

	if len(r.LinkURLs) > 0 {
		if current == nil {
			return nil, nil, fmt.Errorf("linking a URL to #%d needs its current relations", r.ID)
		}
		linked := false
		for _, u := range r.LinkURLs {
			if hasHyperlink(current, u) {
				continue
			}
			ops = append(ops, api.PatchOp{Op: "add", Path: "/relations/-", Value: map[string]any{
				"rel": "Hyperlink",
				"url": u,
			}})
			linked = true
		}
		if linked {
			changed = append(changed, "Link")
		}
	}

	if len(r.Predecessors) > 0 {
		if current == nil {
			return nil, nil, fmt.Errorf("linking a predecessor to #%d needs its current relations", r.ID)
		}
		linked := false
		for _, id := range r.Predecessors {
			if hasLink(current, api.PredecessorRel, id) {
				continue
			}
			ops = append(ops, api.PatchOp{Op: "add", Path: "/relations/-", Value: map[string]string{
				"rel": api.PredecessorRel,
				"url": itemURLBase + strconv.Itoa(id),
			}})
			linked = true
		}
		if linked {
			changed = append(changed, "Predecessor")
		}
	}

	if len(ops) == 0 && r.Parent == nil && len(r.PRArtifacts) == 0 && len(r.Predecessors) == 0 && len(r.LinkURLs) == 0 {
		return nil, nil, fmt.Errorf("nothing to update: provide at least one of --title, --state, --type, --tags, --desc, --est, --remaining, --assign, --area, --iteration, --comment, --field, --parent, --link-pr, --link-url, --predecessor")
	}
	return ops, changed, nil
}

// idFromURL extracts the work item ID from ".../_apis/wit/workItems/<id>".
func idFromURL(u string) int {
	i := strings.LastIndex(u, "/")
	id, _ := strconv.Atoi(u[i+1:])
	return id
}

// hasLink reports whether the item already carries a link of this type to item id.
func hasLink(wi *api.WorkItem, rel string, id int) bool {
	for _, r := range wi.Relations {
		if r.Rel == rel && idFromURL(r.URL) == id {
			return true
		}
	}
	return false
}

// hasArtifact reports whether the item already carries this artifact link.
// Azure DevOps may return the URL with different casing.
func hasArtifact(wi *api.WorkItem, url string) bool {
	for _, rel := range wi.Relations {
		if rel.Rel == "ArtifactLink" && strings.EqualFold(rel.URL, url) {
			return true
		}
	}
	return false
}

func hasHyperlink(wi *api.WorkItem, url string) bool {
	for _, rel := range wi.Relations {
		if rel.Rel == "Hyperlink" && strings.EqualFold(rel.URL, url) {
			return true
		}
	}
	return false
}

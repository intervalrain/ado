package update

import (
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

const base = "https://dev.azure.com/org/proj/_apis/wit/workItems/"

func ptr[T any](v T) *T { return &v }

func parentRel(id string) api.Relation {
	return api.Relation{Rel: "System.LinkTypes.Hierarchy-Reverse", URL: "https://dev.azure.com/org/guid/_apis/wit/workItems/" + id}
}

func TestBuildPatch_AssignAreaIterationComment(t *testing.T) {
	r := &UpdateWorkItemRequest{
		ID:         1,
		AssignedTo: ptr("dev-1@example.com"),
		Area:       ptr(`Proj\Team A`),
		Iteration:  ptr(`Proj\Sprint 12`),
		Comment:    ptr("blocked on review"),
	}
	ops, changed, err := buildPatch(r, nil, base)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"/fields/System.AssignedTo":    "dev-1@example.com",
		"/fields/System.AreaPath":      `Proj\Team A`,
		"/fields/System.IterationPath": `Proj\Sprint 12`,
		"/fields/System.History":       "blocked on review",
	}
	if len(ops) != len(want) {
		t.Fatalf("got %d ops, want %d: %+v", len(ops), len(want), ops)
	}
	for _, op := range ops {
		if want[op.Path] != op.Value {
			t.Errorf("op %s = %v, want %v", op.Path, op.Value, want[op.Path])
		}
	}
	if strings.Join(changed, ",") != "AssignedTo,Area,Iteration,Comment" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_ParentAddedWhenNoneExists(t *testing.T) {
	r := &UpdateWorkItemRequest{ID: 1, Parent: ptr(42)}
	ops, _, err := buildPatch(r, &api.WorkItem{}, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Op != "add" || ops[0].Path != "/relations/-" {
		t.Fatalf("want one add /relations/- op, got %+v", ops)
	}
	v := ops[0].Value.(map[string]string)
	if v["rel"] != "System.LinkTypes.Hierarchy-Reverse" || v["url"] != base+"42" {
		t.Errorf("relation = %v", v)
	}
}

func TestBuildPatch_ParentReplacedRemovesOldLinkFirst(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{
		{Rel: "System.LinkTypes.Related", URL: base + "7"},
		parentRel("10"),
	}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Parent: ptr(42)}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 2 || ops[0].Op != "remove" || ops[0].Path != "/relations/1" || ops[1].Op != "add" {
		t.Fatalf("want remove /relations/1 then add, got %+v", ops)
	}
}

func TestBuildPatch_SameParentIsNoOp(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{parentRel("42")}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Parent: ptr(42)}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("want no ops, got %+v", ops)
	}
}

func TestBuildPatch_ParentZeroUnlinks(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{parentRel("42")}}
	ops, changed, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Parent: ptr(0)}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Op != "remove" || ops[0].Path != "/relations/0" || changed[0] != "Parent" {
		t.Fatalf("want remove /relations/0, got %+v %v", ops, changed)
	}
}

func TestBuildPatch_NothingToUpdateListsNewFlags(t *testing.T) {
	_, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1}, nil, base)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, f := range []string{"--parent", "--assign", "--area", "--iteration", "--comment"} {
		if !strings.Contains(err.Error(), f) {
			t.Errorf("error should mention %s: %v", f, err)
		}
	}
}

// A PR could not be bound to a work item with `ado` (tool-gaps #17): the PR's
// work-item binding is an ArtifactLink relation on the work item.
const prArt = "vstfs:///Git/PullRequestId/p-1%2Fr-1%2F9777"

func TestBuildPatch_LinkPRAddsArtifactLink(t *testing.T) {
	r := &UpdateWorkItemRequest{ID: 1, PRArtifacts: []string{prArt}}
	ops, changed, err := buildPatch(r, &api.WorkItem{}, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Op != "add" || ops[0].Path != "/relations/-" {
		t.Fatalf("want one add /relations/- op, got %+v", ops)
	}
	v := ops[0].Value.(map[string]any)
	if v["rel"] != "ArtifactLink" || v["url"] != prArt {
		t.Errorf("relation = %v", v)
	}
	if a, _ := v["attributes"].(map[string]string); a["name"] != "Pull Request" {
		t.Errorf("attributes = %v", v["attributes"])
	}
	if strings.Join(changed, ",") != "PR" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_LinkPRAlreadyLinkedIsNoOp(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{{Rel: "ArtifactLink", URL: strings.ToUpper(prArt)}}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, PRArtifacts: []string{prArt}}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("want no ops, got %+v", ops)
	}
}

func TestBuildPatch_ReproSteps(t *testing.T) {
	ops, changed, err := buildPatch(&UpdateWorkItemRequest{ID: 1, ReproSteps: ptr("<p>steps</p>")}, nil, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Path != "/fields/Microsoft.VSTS.TCM.ReproSteps" || ops[0].Value != "<p>steps</p>" {
		t.Fatalf("want one ReproSteps op, got %+v", ops)
	}
	if strings.Join(changed, ",") != "ReproSteps" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_TypeChangeCarriesReproIntoEmptyDescription(t *testing.T) {
	cur := &api.WorkItem{Fields: api.WorkItemFields{WorkItemType: "Bug", ReproSteps: "<div>steps</div>"}}
	r := &UpdateWorkItemRequest{ID: 1, Type: ptr("Issue"), State: ptr("Active")}
	ops, changed, err := buildPatch(r, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, op := range ops {
		got[op.Path] = op.Value
	}
	if got["/fields/System.WorkItemType"] != "Issue" {
		t.Errorf("type op missing: %+v", ops)
	}
	if got["/fields/System.Description"] != "<div>steps</div>" {
		t.Errorf("repro steps not carried into description: %+v", ops)
	}
	if strings.Join(changed, ",") != "State,Type,Description" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_TypeChangeKeepsExistingDescription(t *testing.T) {
	cur := &api.WorkItem{Fields: api.WorkItemFields{WorkItemType: "Bug", ReproSteps: "<p>r</p>", Description: "<p>d</p>"}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Type: ptr("Issue")}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Path == "/fields/System.Description" {
			t.Errorf("description must not be overwritten: %+v", ops)
		}
	}
}

func TestBuildPatch_TypeChangeExplicitDescWins(t *testing.T) {
	cur := &api.WorkItem{Fields: api.WorkItemFields{WorkItemType: "Bug", ReproSteps: "<p>r</p>"}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Type: ptr("Issue"), Description: ptr("mine")}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, op := range ops {
		if op.Path == "/fields/System.Description" {
			n++
			if op.Value != "mine" {
				t.Errorf("description = %v", op.Value)
			}
		}
	}
	if n != 1 {
		t.Errorf("want exactly one description op, got %d", n)
	}
}

func TestBuildPatch_TypeChangeNeedsCurrent(t *testing.T) {
	if _, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Type: ptr("Issue")}, nil, base); err == nil {
		t.Fatal("want error without current item")
	}
}

func TestBuildPatch_CustomFieldsAreReplacedByReferenceName(t *testing.T) {
	r := &UpdateWorkItemRequest{
		ID:     1,
		State:  ptr("Resolved"),
		Fields: map[string]string{"Custom.FixedDate": "2026-01-01"},
	}
	ops, changed, err := buildPatch(r, nil, base)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, op := range ops {
		if op.Path == "/fields/Custom.FixedDate" {
			found = op.Op == "replace" && op.Value == "2026-01-01"
		}
	}
	if !found {
		t.Fatalf("no replace op for Custom.FixedDate: %+v", ops)
	}
	if strings.Join(changed, ",") != "State,Custom.FixedDate" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_OnlyCustomFieldIsEnough(t *testing.T) {
	r := &UpdateWorkItemRequest{ID: 1, Fields: map[string]string{"Custom.FixedDate": "2026-01-01"}}
	if _, _, err := buildPatch(r, nil, base); err != nil {
		t.Fatalf("a lone --field must be a valid update: %v", err)
	}
}

func TestBuildPatch_PredecessorAddsDependencyReverseLink(t *testing.T) {
	r := &UpdateWorkItemRequest{ID: 1, Predecessors: []int{42}}
	ops, changed, err := buildPatch(r, &api.WorkItem{}, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Op != "add" || ops[0].Path != "/relations/-" {
		t.Fatalf("want one add /relations/- op, got %+v", ops)
	}
	v := ops[0].Value.(map[string]string)
	if v["rel"] != "System.LinkTypes.Dependency-Reverse" || v["url"] != base+"42" {
		t.Errorf("relation = %v", v)
	}
	if strings.Join(changed, ",") != "Predecessor" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_ExistingPredecessorIsNoOp(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{
		{Rel: "System.LinkTypes.Dependency-Reverse", URL: "https://dev.azure.com/org/guid/_apis/wit/workItems/42"},
	}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Predecessors: []int{42}}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("want no op for an existing predecessor, got %+v", ops)
	}
}

func TestBuildPatch_PredecessorNeedsCurrentRelations(t *testing.T) {
	if _, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, Predecessors: []int{42}}, nil, base); err == nil {
		t.Fatal("expected an error without the current relations")
	}
}

// A work item could not link a spec page (SA / SD in the wiki) with `ado`
// (tool-gaps #36): a web link is a Hyperlink relation on the work item.
const specURL = "https://dev.azure.com/org/proj/_wiki/wikis/proj.wiki/1/SD-Sensor-Info"

func TestBuildPatch_LinkURLAddsHyperlink(t *testing.T) {
	r := &UpdateWorkItemRequest{ID: 1, LinkURLs: []string{specURL}}
	ops, changed, err := buildPatch(r, &api.WorkItem{}, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Op != "add" || ops[0].Path != "/relations/-" {
		t.Fatalf("want one add /relations/- op, got %+v", ops)
	}
	v := ops[0].Value.(map[string]any)
	if v["rel"] != "Hyperlink" || v["url"] != specURL {
		t.Errorf("relation = %v", v)
	}
	if strings.Join(changed, ",") != "Link" {
		t.Errorf("changed = %v", changed)
	}
}

func TestBuildPatch_LinkURLAlreadyLinkedIsNoOp(t *testing.T) {
	cur := &api.WorkItem{Relations: []api.Relation{{Rel: "Hyperlink", URL: specURL}}}
	ops, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, LinkURLs: []string{specURL}}, cur, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 0 {
		t.Fatalf("want no ops, got %+v", ops)
	}
}

func TestBuildPatch_LinkURLWithoutCurrentRelationsIsAnError(t *testing.T) {
	if _, _, err := buildPatch(&UpdateWorkItemRequest{ID: 1, LinkURLs: []string{specURL}}, nil, base); err == nil {
		t.Fatal("expected an error: a link needs the current relations to stay idempotent")
	}
}

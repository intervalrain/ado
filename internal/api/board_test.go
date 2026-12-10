package api

import (
	"strings"
	"testing"
)

func TestBuildMyItemsWIQL_KeepsOpenAndRecentlyClosed(t *testing.T) {
	q := BuildMyItemsWIQL(60)
	for _, want := range []string{"[System.AssignedTo] = @me", "<> 'Removed'", "[System.State] <> 'Closed' OR", "@today - 60"} {
		if !strings.Contains(q, want) {
			t.Errorf("WIQL misses %q:\n%s", want, q)
		}
	}
}

func TestBuildDescendantsWIQL_IsRecursiveOverTheRoots(t *testing.T) {
	q := BuildDescendantsWIQL([]int{7, 9})
	for _, want := range []string{"FROM WorkItemLinks", "IN (7, 9)", "Hierarchy-Forward", "MODE (Recursive)"} {
		if !strings.Contains(q, want) {
			t.Errorf("WIQL misses %q:\n%s", want, q)
		}
	}
}

func TestFlattenIterations_UsesTheWorkItemPathForm(t *testing.T) {
	root := classificationNode{Name: "Proj", Path: `\Proj\Iteration`}
	year := classificationNode{Name: "2026", Path: `\Proj\Iteration\2026`}
	sprint := classificationNode{Name: "S1", Path: `\Proj\Iteration\2026\S1`}
	sprint.Attributes.StartDate, sprint.Attributes.FinishDate = "2026-12-02T00:00:00Z", "2026-12-15T00:00:00Z"
	year.Children = []classificationNode{sprint}
	root.Children = []classificationNode{year}

	got := flattenIterations(root)
	if len(got) != 3 || got[0].Path != "Proj" || got[1].Path != `Proj\2026` {
		t.Fatalf("got %+v", got)
	}
	if s := got[2]; s.Path != `Proj\2026\S1` || s.Start != "2026-12-02" || s.Finish != "2026-12-15" {
		t.Errorf("sprint = %+v", s)
	}
}

func TestBuildSprintItemsWIQL_MatchesItemsThatWereEverMineInTheSprint(t *testing.T) {
	got := BuildSprintItemsWIQL(`P\2026\It's Sprint`)
	for _, want := range []string{`[System.IterationPath] EVER 'P\2026\It''s Sprint'`, "[System.AssignedTo] EVER @me"} {
		if !strings.Contains(got, want) {
			t.Errorf("wiql %q lacks %q", got, want)
		}
	}
}

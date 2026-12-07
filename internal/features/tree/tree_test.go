package tree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

// fake hierarchy: 1 Epic(New) -> 2 Feature(Closed) -> 4 Task(Closed)
//
//	-> 3 Feature(Active) -> 5 Story(Closed) -> 6 Task(Active)
//	                     -> 7 Task(Removed)
func fakeGet() func(int) (*api.WorkItem, error) {
	type n struct {
		typ, state string
		kids       []int
	}
	items := map[int]n{
		1: {"Epic", "New", []int{2, 3}},
		2: {"Feature", "Closed", []int{4}},
		3: {"Feature", "Active", []int{5, 7}},
		4: {"Task", "Closed", nil},
		5: {"User Story", "Closed", []int{6}},
		6: {"Task", "Active", nil},
		7: {"Task", "Removed", nil},
	}
	return func(id int) (*api.WorkItem, error) {
		it, ok := items[id]
		if !ok {
			return nil, fmt.Errorf("no item %d", id)
		}
		wi := &api.WorkItem{ID: id}
		wi.Fields.WorkItemType = it.typ
		wi.Fields.State = it.state
		wi.Fields.Title = fmt.Sprintf("item %d", id)
		for _, k := range it.kids {
			wi.Relations = append(wi.Relations, api.Relation{Rel: api.ChildRel, URL: fmt.Sprintf("https://x/_apis/wit/workItems/%d", k)})
		}
		return wi, nil
	}
}

func TestBuild_WalksEveryDescendant(t *testing.T) {
	root, err := Build(1, fakeGet())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	Print(&buf, root, false)
	for id := 1; id <= 7; id++ {
		if !strings.Contains(buf.String(), fmt.Sprintf("#%d ", id)) {
			t.Errorf("tree misses #%d\n%s", id, buf.String())
		}
	}
}

func TestPrint_OpenKeepsOpenItemsAndTheirAncestorsOnly(t *testing.T) {
	root, _ := Build(1, fakeGet())
	var buf bytes.Buffer
	Print(&buf, root, true)
	out := buf.String()
	for _, want := range []string{"#1 ", "#3 ", "#5 ", "#6 "} {
		if !strings.Contains(out, want) {
			t.Errorf("--open output misses %s\n%s", want, out)
		}
	}
	for _, gone := range []string{"#2 ", "#4 ", "#7 "} {
		if strings.Contains(out, gone) {
			t.Errorf("--open output keeps finished %s\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "Open: 3 of 7") {
		t.Errorf("summary line missing\n%s", out)
	}
}

func TestOpenItems_ListsUnfinishedWithTheirPath(t *testing.T) {
	root, _ := Build(1, fakeGet())
	var buf bytes.Buffer
	if err := WriteJSON(&buf, root, true); err != nil {
		t.Fatal(err)
	}
	var got []struct {
		ID   int   `json:"id"`
		Path []int `json:"path"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].ID != 6 || fmt.Sprint(got[2].Path) != "[1 3 5]" {
		t.Errorf("open items = %+v, want 1, 3, 6 (path 1>3>5)", got)
	}
}

func TestBuild_SurvivesALinkCycle(t *testing.T) {
	get := func(id int) (*api.WorkItem, error) {
		wi := &api.WorkItem{ID: id}
		wi.Relations = []api.Relation{{Rel: api.ChildRel, URL: fmt.Sprintf("https://x/_apis/wit/workItems/%d", 3-id)}}
		return wi, nil
	}
	if _, err := Build(1, get); err != nil {
		t.Fatal(err)
	}
}

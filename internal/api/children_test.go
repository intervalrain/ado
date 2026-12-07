package api

import (
	"reflect"
	"testing"
)

func TestChildIDs_ListsHierarchyForwardLinksInOrder(t *testing.T) {
	wi := &WorkItem{Relations: []Relation{
		{Rel: ChildRel, URL: "https://x/_apis/wit/workItems/11"},
		{Rel: ParentRel, URL: "https://x/_apis/wit/workItems/1"},
		{Rel: AttachedFileRel, URL: "https://x/_apis/wit/attachments/a"},
		{Rel: ChildRel, URL: "https://x/_apis/wit/workItems/12"},
	}}
	if got, want := wi.ChildIDs(), []int{11, 12}; !reflect.DeepEqual(got, want) {
		t.Errorf("ChildIDs() = %v, want %v", got, want)
	}
	if got := (&WorkItem{}).ChildIDs(); len(got) != 0 {
		t.Errorf("ChildIDs() without links = %v, want empty", got)
	}
}

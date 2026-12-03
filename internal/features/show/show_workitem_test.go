package show

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

func TestPrintWorkItem_ListsAttachments(t *testing.T) {
	wi := &api.WorkItem{ID: 1, Relations: []api.Relation{
		{Rel: "AttachedFile", URL: "https://x/_apis/wit/attachments/a1", Attributes: map[string]any{"name": "report.md"}},
	}}
	wi.Fields.Title = "t"
	var buf bytes.Buffer
	printWorkItem(&buf, wi)
	out := buf.String()
	for _, want := range []string{"Attachments:", "report.md", "https://x/_apis/wit/attachments/a1"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
}

func TestSafeAttachmentName_KeepsTheBaseNameOnly(t *testing.T) {
	for in, want := range map[string]string{
		"report.md":        "report.md",
		"../../etc/passwd": "passwd",
		"a/b\\c.txt":       "c.txt",
		"":                 "attachment",
		"..":               "attachment",
	} {
		if got := safeAttachmentName(in); got != want {
			t.Errorf("safeAttachmentName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintWorkItem_ShowsTheParent(t *testing.T) {
	wi := &api.WorkItem{ID: 2, Relations: []api.Relation{
		{Rel: api.ParentRel, URL: "https://x/_apis/wit/workItems/7"},
	}}
	wi.Fields.Title = "t"
	var buf bytes.Buffer
	printWorkItem(&buf, wi)
	if !strings.Contains(buf.String(), "Parent:     #7") {
		t.Errorf("output has no parent line\n---\n%s", buf.String())
	}
}

func TestToJSONItem_CarriesTheParent(t *testing.T) {
	wi := &api.WorkItem{ID: 2, Relations: []api.Relation{
		{Rel: api.ParentRel, URL: "https://x/_apis/wit/workItems/7"},
	}}
	if got := toJSONItem(wi).Parent; got == nil || *got != 7 {
		t.Errorf("Parent = %v, want 7", got)
	}
	if got := toJSONItem(&api.WorkItem{ID: 3}).Parent; got != nil {
		t.Errorf("Parent without a parent link = %v, want nil", *got)
	}
}

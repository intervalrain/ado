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

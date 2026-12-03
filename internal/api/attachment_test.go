package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A bug's evidence often lives in an attached report; without listing and
// fetching attachments `ado` sees only the summary in Repro Steps.
func TestWorkItemAttachments_ListsOnlyAttachedFilesWithTheirNames(t *testing.T) {
	wi := &WorkItem{Relations: []Relation{
		{Rel: ParentRel, URL: "https://x/_apis/wit/workItems/1"},
		{Rel: "AttachedFile", URL: "https://x/_apis/wit/attachments/a1", Attributes: map[string]any{"name": "report.md"}},
		{Rel: "ArtifactLink", URL: "vstfs:///Git/PullRequestId/p%2Fr%2F1"},
	}}
	got := wi.Attachments()
	if len(got) != 1 || got[0].Name != "report.md" || got[0].URL != "https://x/_apis/wit/attachments/a1" {
		t.Fatalf("attachments = %+v", got)
	}
}

func TestDownloadAttachment_WritesTheRawBody(t *testing.T) {
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _, gotAuth = r.BasicAuth()
		_, _ = w.Write([]byte("# Report\nline 2\n"))
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	var buf bytes.Buffer
	if err := c.DownloadAttachment(srv.URL+"/_apis/wit/attachments/a1", &buf); err != nil {
		t.Fatalf("DownloadAttachment: %v", err)
	}
	if buf.String() != "# Report\nline 2\n" {
		t.Errorf("body = %q", buf.String())
	}
	if !gotAuth {
		t.Error("request carried no basic auth")
	}
}

func TestDownloadAttachment_ReportsNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()
	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	err := c.DownloadAttachment(srv.URL+"/a", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v, want a 404 error", err)
	}
}

// A PR links Tasks; reporting it under its User Story, Feature and Epic
// needs each item's parent.
func TestWorkItemParentID_ReadsTheHierarchyReverseLink(t *testing.T) {
	wi := &WorkItem{Relations: []Relation{
		{Rel: "AttachedFile", URL: "https://x/_apis/wit/attachments/a1"},
		{Rel: ParentRel, URL: "https://x/_apis/wit/workItems/4242"},
	}}
	if got := wi.ParentID(); got != 4242 {
		t.Errorf("ParentID() = %d, want 4242", got)
	}
	if got := (&WorkItem{}).ParentID(); got != 0 {
		t.Errorf("ParentID() without a parent = %d, want 0", got)
	}
}

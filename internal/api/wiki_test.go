package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A project wiki is named after its project, spaces as dashes, plus ".wiki".
func TestDefaultWikiID_FollowsTheProjectWikiName(t *testing.T) {
	c := NewClient(&config.Config{Org: "o", Project: "IoT Platform", PAT: "x"})
	if got := c.DefaultWikiID(); got != "IoT-Platform.wiki" {
		t.Errorf("DefaultWikiID = %q, want IoT-Platform.wiki", got)
	}
	c = NewClient(&config.Config{Org: "o", Project: "IoT%20Platform", PAT: "x"})
	if got := c.DefaultWikiID(); got != "IoT-Platform.wiki" {
		t.Errorf("DefaultWikiID (escaped) = %q, want IoT-Platform.wiki", got)
	}
}

// Review feedback on a wiki page lives in its comments; without reading them
// `ado` cannot follow a thread or reply under it (tool-gaps: wiki comments).
func TestListWikiPageComments_FlattensRepliesAndDropsDeleted(t *testing.T) {
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		_, _ = w.Write([]byte(`{"count":2,"comments":[
		  {"id":10,"text":"First","createdBy":{"displayName":"Rain Hu"},"createdDate":"2026-12-07T01:00:00Z",
		   "replies":{"comments":[{"id":11,"parentId":10,"text":"Reply","createdBy":{"displayName":"Kevin"}},
		                          {"id":12,"parentId":10,"text":"","isDeleted":true}]}},
		  {"id":20,"text":"Gone","isDeleted":true}
		]}`))
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	got, err := c.ListWikiPageComments("IoT-Platform.wiki", 24927)
	if err != nil {
		t.Fatalf("ListWikiPageComments: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/p/_apis/wiki/wikis/IoT-Platform.wiki/pages/24927/comments") {
		t.Errorf("path = %s", gotPath)
	}
	if !strings.Contains(gotQuery, "api-version=7.1-preview") {
		t.Errorf("query = %s", gotQuery)
	}
	if len(got) != 2 || got[0].ID != 10 || got[1].ID != 11 || got[1].ParentID != 10 {
		t.Fatalf("comments = %+v, want 10 then its reply 11", got)
	}
	if got[0].CreatedBy.DisplayName != "Rain Hu" || got[0].Text != "First" {
		t.Errorf("first comment = %+v", got[0])
	}
}

func TestAddWikiPageComment_PostsTextAndParent(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 31})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	id, err := c.AddWikiPageComment("w.wiki", 7, "## US-101\nAC-1 ...", 10)
	if err != nil {
		t.Fatalf("AddWikiPageComment: %v", err)
	}
	if id != 31 || gotMethod != http.MethodPost || !strings.HasSuffix(gotPath, "/pages/7/comments") {
		t.Errorf("id=%d method=%s path=%s", id, gotMethod, gotPath)
	}
	if gotBody["text"] != "## US-101\nAC-1 ..." || gotBody["parentId"] != float64(10) {
		t.Errorf("body = %v", gotBody)
	}
}

func TestAddWikiPageComment_TopLevelSendsNoParent(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	if _, err := c.AddWikiPageComment("w.wiki", 7, "top", 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := gotBody["parentId"]; ok {
		t.Errorf("top-level comment sent parentId: %v", gotBody)
	}
}

func TestAddWikiPageComment_RejectsEmptyText(t *testing.T) {
	c := NewClient(&config.Config{Org: "http://unused", Project: "p", PAT: "x"})
	if _, err := c.AddWikiPageComment("w.wiki", 7, " \n", 0); err == nil {
		t.Fatal("expected an error for an empty comment")
	}
}

// A comment posted by mistake must be removable without the web UI.
func TestDeleteWikiPageComment_DeletesByID(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	if err := c.DeleteWikiPageComment("w.wiki", 7, 31); err != nil {
		t.Fatalf("DeleteWikiPageComment: %v", err)
	}
	if gotMethod != http.MethodDelete || !strings.HasSuffix(gotPath, "/pages/7/comments/31") || !strings.Contains(gotQuery, "api-version=7.1-preview") {
		t.Errorf("method=%s path=%s query=%s", gotMethod, gotPath, gotQuery)
	}
}

func TestDeleteWikiPageComment_RejectsInvalidID(t *testing.T) {
	c := NewClient(&config.Config{Org: "http://unused", Project: "p", PAT: "x"})
	if err := c.DeleteWikiPageComment("w.wiki", 7, 0); err == nil {
		t.Fatal("expected an error for comment id 0")
	}
}

// A page is known by its wiki path far more often than by its ID; without a
// lookup the comments of a page found in the git checkout cannot be read
// (tool-gaps: wiki page by path).
func TestWikiPageIDByPath_GetsThePageByItsPath(t *testing.T) {
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.Query().Get("path")
		_, _ = w.Write([]byte(`{"id":30123,"path":"/A B/C: d"}`))
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	id, err := c.WikiPageIDByPath("w.wiki", "/A B/C: d")
	if err != nil {
		t.Fatalf("WikiPageIDByPath: %v", err)
	}
	if id != 30123 || !strings.HasSuffix(gotPath, "/p/_apis/wiki/wikis/w.wiki/pages") || gotQuery != "/A B/C: d" {
		t.Errorf("id=%d path=%s query path=%q", id, gotPath, gotQuery)
	}
}

// A git file name in the wiki checkout maps to its page path: "-" is a space,
// %2D a dash, %3A a colon; ".md" is dropped.
func TestWikiPagePathFromFile(t *testing.T) {
	got := WikiPagePathFromFile("Weekly-Meeting/Rain-Hu/2026%2D12%2D09-Weekly-Meeting/WEDA-Device%2DReported%3A-Guide.md")
	want := "/Weekly Meeting/Rain Hu/2026-12-09 Weekly Meeting/WEDA Device-Reported: Guide"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

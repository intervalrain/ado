package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A review comment is a new, active PR thread with one text comment. Without it
// `ado` cannot give review feedback on a PR (tool-gaps #11).
func TestCreatePRThread_PostsOneActiveTextComment(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "IoT%20Platform", PAT: "x"})
	id, err := c.CreatePRThread("w1", 9975, "## A1\nCR-01 is not decided.")
	if err != nil {
		t.Fatalf("CreatePRThread: %v", err)
	}
	if id != 42 {
		t.Errorf("thread id = %d, want 42", id)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if !strings.HasSuffix(gotPath, "/_apis/git/repositories/w1/pullRequests/9975/threads") {
		t.Errorf("path = %s", gotPath)
	}
	if !strings.Contains(gotQuery, "api-version=7.1") {
		t.Errorf("query = %s", gotQuery)
	}
	if gotBody["status"] != "active" {
		t.Errorf("status = %v, want active", gotBody["status"])
	}
	comments, _ := gotBody["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("comments = %v, want exactly one", gotBody["comments"])
	}
	cm := comments[0].(map[string]any)
	if cm["content"] != "## A1\nCR-01 is not decided." || cm["commentType"] != "text" {
		t.Errorf("comment = %v", cm)
	}
}

func TestCreatePRThread_RejectsEmptyContent(t *testing.T) {
	c := NewClient(&config.Config{Org: "http://unused", Project: "p", PAT: "x"})
	if _, err := c.CreatePRThread("w1", 1, "  \n"); err == nil {
		t.Fatal("expected an error for an empty comment")
	}
}

// Review feedback lives in PR threads; without reading them `ado` cannot tell
// what a reviewer asked for. System threads (votes, pushes) are not feedback.
func TestListPRThreads_ReturnsReviewThreadsWithoutSystemNoise(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"value":[
		  {"id":1,"status":"active","threadContext":{"filePath":"/src/A.cs","rightFileStart":{"line":12}},
		   "comments":[{"id":1,"author":{"displayName":"Rev One"},"content":"Why 403 here?","commentType":"text"},
		               {"id":2,"author":{"displayName":"Rain Hu"},"content":"","commentType":"text","isDeleted":true}]},
		  {"id":2,"status":"unknown","comments":[{"id":1,"author":{"displayName":"Rev One"},"content":"Rev One voted 10","commentType":"system"}]},
		  {"id":3,"status":"fixed","comments":[{"id":1,"author":{"displayName":"Rev One"},"content":"LGTM","commentType":"text"}]}
		]}`))
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	threads, err := c.ListPRThreads("w1", 10103)
	if err != nil {
		t.Fatalf("ListPRThreads: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/_apis/git/repositories/w1/pullRequests/10103/threads") {
		t.Errorf("path = %s", gotPath)
	}
	if len(threads) != 2 {
		t.Fatalf("got %d threads, want 2 (system thread dropped): %+v", len(threads), threads)
	}
	first := threads[0]
	if first.Status != "active" || first.FilePath() != "/src/A.cs" || first.Line() != 12 {
		t.Errorf("thread 1 = %+v", first)
	}
	if len(first.Comments) != 1 || first.Comments[0].Content != "Why 403 here?" || first.Comments[0].Author.DisplayName != "Rev One" {
		t.Errorf("thread 1 comments = %+v (deleted comment must be dropped)", first.Comments)
	}
	if threads[1].Status != "fixed" || threads[1].FilePath() != "" {
		t.Errorf("thread 3 = %+v", threads[1])
	}
}

// A reply belongs under the reviewer's thread, not in a new one: a new thread
// loses the context and leaves the original unanswered.
func TestReplyPRThread_PostsTextCommentUnderTheThreadsFirstComment(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 3})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	id, err := c.ReplyPRThread("w1", 10129, 40033, "Keeping this PR as is.")
	if err != nil {
		t.Fatalf("ReplyPRThread: %v", err)
	}
	if id != 3 {
		t.Errorf("comment id = %d, want 3", id)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if !strings.HasSuffix(gotPath, "/_apis/git/repositories/w1/pullRequests/10129/threads/40033/comments") {
		t.Errorf("path = %s", gotPath)
	}
	if gotBody["content"] != "Keeping this PR as is." || gotBody["commentType"] != "text" || gotBody["parentCommentId"] != float64(1) {
		t.Errorf("body = %v", gotBody)
	}
}

func TestReplyPRThread_RejectsEmptyContentAndBadThread(t *testing.T) {
	c := NewClient(&config.Config{Org: "http://unused", Project: "p", PAT: "x"})
	if _, err := c.ReplyPRThread("w1", 1, 2, " "); err == nil {
		t.Error("expected an error for an empty reply")
	}
	if _, err := c.ReplyPRThread("w1", 1, 0, "x"); err == nil {
		t.Error("expected an error for thread id 0")
	}
}

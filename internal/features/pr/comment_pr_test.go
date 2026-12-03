package pr

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/config"
)

// `ado pr --comment <id> --thread <t>` could reply but never resolve the thread
// (tool-gaps): answering a review left it active. With Resolve, the reply is posted
// first and then only the thread status is PATCHed to "fixed".
func TestCommentPR_ReplyThenResolveThread(t *testing.T) {
	var calls []string
	var statusBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/_apis/git/pullrequests/9013"):
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 9013, "repository": map[string]any{"id": "r1", "name": "svc"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pullRequests/9013/threads/43030/comments"):
			calls = append(calls, "reply")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 2})
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/pullRequests/9013/threads/43030"):
			calls = append(calls, "status")
			_ = json.NewDecoder(r.Body).Decode(&statusBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 43030, "status": "fixed"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	h := NewCommentPRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
	var out bytes.Buffer
	err := h.Handle(context.Background(), &CommentPRRequest{PRID: 9013, ThreadID: 43030, Content: "Fixed.", Resolve: true}, &out)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if strings.Join(calls, ",") != "reply,status" {
		t.Errorf("calls = %v, want reply then status", calls)
	}
	if len(statusBody) != 1 || statusBody["status"] != "fixed" {
		t.Errorf("PATCH body = %v, want only status=fixed", statusBody)
	}
	if !strings.Contains(out.String(), "Thread 43030 of PR #9013 resolved") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestCommentPR_ResolveNeedsThread(t *testing.T) {
	h := NewCommentPRHandler(nil)
	if err := h.Handle(context.Background(), &CommentPRRequest{PRID: 1, Content: "x", Resolve: true}, &bytes.Buffer{}); err == nil {
		t.Error("want an error: --resolve needs --thread")
	}
}

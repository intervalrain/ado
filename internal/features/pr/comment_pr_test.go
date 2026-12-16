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

// mentionServer answers the PR lookup, the identity picker and the thread post, and
// records the posted text. known maps a display name to its identity id.
func mentionServer(t *testing.T, known map[string]string, posted *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/_apis/git/pullrequests/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 7574, "repository": map[string]any{"id": "r1", "name": "svc"}})
		case strings.HasSuffix(r.URL.Path, "/_apis/identitypicker/identities"):
			var q struct {
				Query string `json:"query"`
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			var found []any
			for name, id := range known { // the picker matches a prefix, as the real one does
				if strings.HasPrefix(name, q.Query) {
					found = append(found, map[string]any{"localId": id, "displayName": name})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"identities": found}}})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/threads"):
			var b struct {
				Content  string `json:"content"`
				Comments []struct {
					Content string `json:"content"`
				} `json:"comments"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			if len(b.Comments) > 0 {
				b.Content = b.Comments[0].Content
			}
			*posted = append(*posted, b.Content)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

// A comment could not tag anyone: "@User.One" is plain text to Azure DevOps, which only
// notifies for @<identity id> (tool-gaps).
func TestCommentPR_MentionBecomesTheIdentityID(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	for _, thread := range []int{0, 5} {
		var posted []string
		srv := mentionServer(t, map[string]string{"User.One": id}, &posted)
		h := NewCommentPRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
		err := h.Handle(context.Background(), &CommentPRRequest{PRID: 7574, ThreadID: thread, Content: "@<User.One> or @<" + id + ">: `List<T>` conflicts."}, &bytes.Buffer{})
		srv.Close()
		want := "@<" + id + "> or @<" + id + ">: `List<T>` conflicts."
		if err != nil || len(posted) != 1 || posted[0] != want {
			t.Errorf("thread %d: err %v, posted %q, want %q", thread, err, posted, want)
		}
	}
}

// The picker matches prefixes: the first hit for "User" may be someone else. Tagging the
// wrong person cannot be undone, so nothing is posted without an exact match.
func TestCommentPR_MentionWithoutAnExactMatchPostsNothing(t *testing.T) {
	var posted []string
	srv := mentionServer(t, map[string]string{"User.One": "id-1"}, &posted)
	defer srv.Close()
	h := NewCommentPRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
	for _, name := range []string{"User", "Nobody"} {
		err := h.Handle(context.Background(), &CommentPRRequest{PRID: 7574, Content: "@<" + name + "> please look"}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v, want one naming it", name, err)
		}
	}
	if len(posted) != 0 {
		t.Errorf("posted %q, want nothing", posted)
	}
}

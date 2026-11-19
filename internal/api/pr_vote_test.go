package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// Voting on a PR (approve, wait, reject) had no command, so a review could not be
// closed with `ado` (tool-gaps #14). The vote is a PUT of the reviewer record; the
// reviewer's isRequired is sent back unchanged so voting never demotes a required
// reviewer to optional.
func TestSetPRVote_PutsVoteAndKeepsRequired(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "me-1", "vote": 10, "isRequired": true})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	if err := c.SetPRVote("w1", 9975, "me-1", 10, true); err != nil {
		t.Fatalf("SetPRVote: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %s, want PUT", gotMethod)
	}
	if !strings.HasSuffix(gotPath, "/_apis/git/repositories/w1/pullrequests/9975/reviewers/me-1") {
		t.Errorf("path = %s", gotPath)
	}
	if !strings.Contains(gotQuery, "api-version=7.1") {
		t.Errorf("query = %s", gotQuery)
	}
	if gotBody["vote"] != float64(10) {
		t.Errorf("vote = %v, want 10", gotBody["vote"])
	}
	if gotBody["isRequired"] != true {
		t.Errorf("isRequired = %v, want true (kept)", gotBody["isRequired"])
	}
}

func TestSetPRVote_RejectsUnknownVote(t *testing.T) {
	c := NewClient(&config.Config{Org: "http://unused", Project: "p", PAT: "x"})
	if err := c.SetPRVote("w1", 1, "me-1", 7, false); err == nil {
		t.Fatal("expected an error for vote 7")
	}
}

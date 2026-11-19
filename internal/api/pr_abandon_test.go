package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A PR could not be abandoned with `ado` (tool-gaps #15). Abandoning is a PATCH of
// the PR with status "abandoned"; nothing else is sent, so title and description stay.
func TestAbandonPullRequest_PatchesStatusOnly(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 10064, "status": "abandoned"})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	pr, err := c.AbandonPullRequest("w1", 10064)
	if err != nil {
		t.Fatalf("AbandonPullRequest: %v", err)
	}
	if gotMethod != http.MethodPatch {
		t.Errorf("method = %s, want PATCH", gotMethod)
	}
	if !strings.HasSuffix(gotPath, "/_apis/git/repositories/w1/pullrequests/10064") {
		t.Errorf("path = %s", gotPath)
	}
	if len(gotBody) != 1 || gotBody["status"] != "abandoned" {
		t.Errorf("body = %v, want only status=abandoned", gotBody)
	}
	if pr.Status != "abandoned" {
		t.Errorf("status = %s", pr.Status)
	}
}

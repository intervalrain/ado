package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A pipeline run could not be queued for a branch (tool-gaps #42), e.g. to deploy
// release/v1.3.0 to SIT again. Queuing is a POST to the pipeline's runs with only the
// branch, so the pipeline's own parameter defaults apply.
func TestRunPipeline_PostsTheBranchOnly(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 40200, "name": "release/v1.3.0-20261218.1", "state": "inProgress"})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	run, err := c.RunPipeline(571, "release/v1.3.0")
	if err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}
	if gotMethod != http.MethodPost || !strings.HasSuffix(gotPath, "/p/_apis/pipelines/571/runs") {
		t.Errorf("%s %s", gotMethod, gotPath)
	}
	ref := gotBody["resources"].(map[string]any)["repositories"].(map[string]any)["self"].(map[string]any)["refName"]
	if ref != "refs/heads/release/v1.3.0" || len(gotBody) != 1 {
		t.Errorf("body = %v", gotBody)
	}
	if run.ID != 40200 || run.State != "inProgress" {
		t.Errorf("run = %+v", run)
	}
}

func TestRunPipeline_KeepsAFullRefAndRefusesAnEmptyBranch(t *testing.T) {
	var gotRef any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		gotRef = b["resources"].(map[string]any)["repositories"].(map[string]any)["self"].(map[string]any)["refName"]
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	if _, err := c.RunPipeline(571, "refs/tags/v1.3.0"); err != nil || gotRef != "refs/tags/v1.3.0" {
		t.Errorf("ref = %v, err = %v", gotRef, err)
	}
	if _, err := c.RunPipeline(571, " "); err == nil {
		t.Error("an empty branch must be refused")
	}
}

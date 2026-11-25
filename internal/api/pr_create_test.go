package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// A PR could not be opened as a draft with `ado` (tool-gaps #24). Draft is the
// isDraft field of the create request; a normal PR leaves it out.
func TestCreatePullRequest_SendsIsDraftOnlyForADraft(t *testing.T) {
	for _, draft := range []bool{true, false} {
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 1, "isDraft": draft})
		}))

		c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
		_, err := c.CreatePullRequest(CreatePullRequestInput{
			RepoID: "r1", Title: "t", SourceBranch: "s", TargetBranch: "develop", IsDraft: draft,
		})
		srv.Close()
		if err != nil {
			t.Fatalf("CreatePullRequest: %v", err)
		}
		got, sent := gotBody["isDraft"]
		if draft && got != true {
			t.Errorf("draft: isDraft = %v, want true", got)
		}
		if !draft && sent {
			t.Errorf("non-draft: isDraft sent as %v, want absent", got)
		}
	}
}

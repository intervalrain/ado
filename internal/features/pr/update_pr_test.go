package pr

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/config"
)

// `ado pr --update <id> -r <reviewer>` silently ignored -r (tool-gaps): a reviewer
// could only be set when the PR was created. Updating with reviewers alone must add
// them and must not PATCH the PR, so title and description stay as they are.
func TestUpdatePR_AddsReviewersWithoutPatchingThePR(t *testing.T) {
	var reviewerPuts []map[string]any
	var putPaths []string
	patched := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/_apis/git/repositories"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{{"id": "w1", "name": "IoT-Platform.wiki"}}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/_apis/identitypicker/identities"):
			var q map[string]any
			_ = json.NewDecoder(r.Body).Decode(&q)
			id := map[string]any{"localId": "id-" + q["query"].(string), "displayName": "User " + q["query"].(string)}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"identities": []map[string]any{id}}}})
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/pullrequests/10104/reviewers/"):
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			reviewerPuts = append(reviewerPuts, b)
			putPaths = append(putPaths, r.URL.Path)
			_ = json.NewEncoder(w).Encode(map[string]any{})
		case r.Method == http.MethodPatch:
			patched = true
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 10104})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	h := NewUpdatePRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
	var out bytes.Buffer
	err := h.update(&out, "IoT-Platform.wiki", &UpdatePRRequest{PRID: 10104, Reviewer: "req", OptReviewer: "opt"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if patched {
		t.Error("PR was PATCHed although only reviewers were passed")
	}
	if len(reviewerPuts) != 2 {
		t.Fatalf("reviewer PUTs = %d, want 2", len(reviewerPuts))
	}
	if !strings.HasSuffix(putPaths[0], "/reviewers/id-req") || reviewerPuts[0]["isRequired"] != true {
		t.Errorf("required reviewer: path %s body %v", putPaths[0], reviewerPuts[0])
	}
	if !strings.HasSuffix(putPaths[1], "/reviewers/id-opt") || reviewerPuts[1]["isRequired"] != false {
		t.Errorf("optional reviewer: path %s body %v", putPaths[1], reviewerPuts[1])
	}
	for _, want := range []string{"Added required reviewer: User req", "Added optional reviewer: User opt", "Updated PR #10104"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}
}

func TestUpdatePR_NothingToUpdate(t *testing.T) {
	h := NewUpdatePRHandler(nil)
	if err := h.update(&bytes.Buffer{}, "r", &UpdatePRRequest{PRID: 1}); err == nil {
		t.Error("want an error when no field is passed")
	}
}

// `ado pr --update <id> -n develop` ignored -n (tool-gaps): a stacked PR could not be
// retargeted once its base merged. Updating with a target branch alone must PATCH only
// targetRefName, so the title and description stay as they are.
func TestUpdatePR_RetargetsWithoutTouchingTitleOrDescription(t *testing.T) {
	var patchBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/_apis/git/repositories"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{{"id": "r1", "name": "svc"}}})
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/pullrequests/10105"):
			_ = json.NewDecoder(r.Body).Decode(&patchBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 10105, "title": "feat: x", "targetRefName": "refs/heads/develop"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	h := NewUpdatePRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
	var out bytes.Buffer
	if err := h.update(&out, "svc", &UpdatePRRequest{PRID: 10105, TargetBranch: "develop"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(patchBody) != 1 || patchBody["targetRefName"] != "refs/heads/develop" {
		t.Errorf("PATCH body = %v, want only targetRefName=refs/heads/develop", patchBody)
	}
	if !strings.Contains(out.String(), "Updated PR #10105 (target branch → develop)") {
		t.Errorf("output:\n%s", out.String())
	}
}

// A draft PR could not be published from ado: `--update` had no way to clear isDraft
// (tool-gaps). `--update <id> --publish` must PATCH isDraft=false and nothing else, so
// title, description and target branch stay as they are.
func TestUpdatePR_PublishesADraftWithoutTouchingOtherFields(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/_apis/git/repositories"):
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{{"id": "r1", "name": "edge_subnode"}}})
		case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/pullrequests/11028"):
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"pullRequestId": 11028, "title": "feat(cap): t", "isDraft": false})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	h := NewUpdatePRHandler(api.NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"}))
	var out bytes.Buffer
	if err := h.update(&out, "edge_subnode", &UpdatePRRequest{PRID: 11028, Publish: true}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if len(body) != 1 || body["isDraft"] != false {
		t.Errorf("PATCH body = %v, want only isDraft=false", body)
	}
	if !strings.Contains(out.String(), "published") {
		t.Errorf("output %q does not say the PR was published", out.String())
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// `ado pr` printed "Added required reviewer: " with no name: the identity picker
// returns displayName as null unless the request asks for it in properties.
// The fake server answers the way the real one does.
func TestSearchIdentity_AsksForTheDisplayName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Properties []string `json:"properties"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)

		identity := map[string]any{"localId": "id-1", "displayName": nil}
		for _, p := range body.Properties {
			if p == "DisplayName" {
				identity["displayName"] = "User One"
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []any{map[string]any{"identities": []any{identity}}},
		})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "p", PAT: "x"})
	got, err := c.SearchIdentity("User One")
	if err != nil {
		t.Fatalf("SearchIdentity: %v", err)
	}
	if got.ID != "id-1" {
		t.Errorf("ID = %q, want id-1", got.ID)
	}
	if got.DisplayName != "User One" {
		t.Errorf("DisplayName = %q, want %q", got.DisplayName, "User One")
	}
}

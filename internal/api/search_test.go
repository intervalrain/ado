package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/config"
)

// Without an ad-hoc search, "is there a work item for X?" needs raw REST WIQL,
// because saved queries only cover my own items (tool-gaps #13).
func TestBuildSearchWIQL_TermsMatchTitleOrTagsAndAreORed(t *testing.T) {
	q, err := BuildSearchWIQL(SearchCriteria{Terms: []string{"sensorId", "FP-113"}})
	if err != nil {
		t.Fatalf("BuildSearchWIQL: %v", err)
	}
	for _, want := range []string{
		"SELECT [System.Id] FROM WorkItems",
		"[System.TeamProject] = @project",
		"([System.Title] CONTAINS 'sensorId' OR [System.Tags] CONTAINS 'sensorId' OR [System.Title] CONTAINS 'FP-113' OR [System.Tags] CONTAINS 'FP-113')",
		"ORDER BY [System.ChangedDate] DESC",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("WIQL missing %q\n got: %s", want, q)
		}
	}
}

func TestBuildSearchWIQL_FiltersAreANDed(t *testing.T) {
	q, err := BuildSearchWIQL(SearchCriteria{
		Terms:  []string{"sensor"},
		Types:  []string{"User Story", "Feature"},
		States: []string{"New", "Active"},
		Tags:   []string{"V1.3"},
		Mine:   true,
		Since:  "2026-09-01",
	})
	if err != nil {
		t.Fatalf("BuildSearchWIQL: %v", err)
	}
	for _, want := range []string{
		"AND [System.WorkItemType] IN ('User Story', 'Feature')",
		"AND [System.State] IN ('New', 'Active')",
		"AND [System.Tags] CONTAINS 'V1.3'",
		"AND [System.AssignedTo] = @me",
		"AND [System.CreatedDate] >= '2026-09-01'",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("WIQL missing %q\n got: %s", want, q)
		}
	}
}

func TestBuildSearchWIQL_EscapesSingleQuotes(t *testing.T) {
	q, err := BuildSearchWIQL(SearchCriteria{Terms: []string{"device's id"}})
	if err != nil {
		t.Fatalf("BuildSearchWIQL: %v", err)
	}
	if !strings.Contains(q, "CONTAINS 'device''s id'") {
		t.Errorf("quote not escaped: %s", q)
	}
}

func TestBuildSearchWIQL_RejectsEmptyCriteria(t *testing.T) {
	if _, err := BuildSearchWIQL(SearchCriteria{Terms: []string{"  "}}); err == nil {
		t.Fatal("expected an error when there is nothing to search for")
	}
}

func TestBuildSearchWIQL_RejectsBadSinceDate(t *testing.T) {
	if _, err := BuildSearchWIQL(SearchCriteria{Terms: []string{"x"}, Since: "last week"}); err == nil {
		t.Fatal("expected an error for a non YYYY-MM-DD date")
	}
}

func TestRunWIQL_PostsQueryWithTop(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"workItems": []map[string]any{{"id": 7}, {"id": 3}},
		})
	}))
	defer srv.Close()

	c := NewClient(&config.Config{Org: srv.URL, Project: "IoT%20Platform", PAT: "x"})
	res, err := c.RunWIQL("SELECT [System.Id] FROM WorkItems", 25)
	if err != nil {
		t.Fatalf("RunWIQL: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if !strings.HasSuffix(gotPath, "/_apis/wit/wiql") {
		t.Errorf("path = %s", gotPath)
	}
	if !strings.Contains(gotQuery, "$top=25") || !strings.Contains(gotQuery, "api-version=7.1") {
		t.Errorf("query = %s", gotQuery)
	}
	if gotBody["query"] != "SELECT [System.Id] FROM WorkItems" {
		t.Errorf("body = %v", gotBody)
	}
	if len(res.WorkItems) != 2 || res.WorkItems[0].ID != 7 {
		t.Errorf("work items = %+v", res.WorkItems)
	}
}

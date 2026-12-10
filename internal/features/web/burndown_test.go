package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rainhu/ado/internal/api"
)

const sprint = "P\\2026\\Sprint 1"

// rev is one revision: when (local time), and the fields as of then.
func rev(at string, typ, state, who, iter string, remaining float64) api.RawItem {
	t, _ := time.ParseInLocation("2006-01-02 15:04", at, time.Local)
	f := map[string]any{
		"System.ChangedDate": t.UTC().Format(time.RFC3339), "System.WorkItemType": typ,
		"System.State": state, "System.Title": "item", "System.IterationPath": iter,
		"System.AssignedTo": map[string]any{"id": who, "displayName": who},
	}
	if remaining > 0 {
		f[fRemaining] = remaining
	}
	return api.RawItem{Fields: f}
}

// Sprint 1 runs 12-01 .. 12-04; "today" is 12-03.
//
//	1 Task 8h, planned before the sprint, burns to 3h on 12-02, closed 12-03
//	2 Task 5h, added on 12-02
//	3 Task 4h, mine on 12-01, reassigned to someone else on 12-02
//	4 User Story, never has hours, counts as an item
//	5 Task, someone else's the whole time (never counts)
//	6 Feature, mine in the sprint (a container, never counts)
func burnFake() *fakeSrc {
	f := newFake()
	f.nodes = []api.IterationNode{{Path: "P\\2026", Name: "2026"}, {Path: sprint, Name: "Sprint 1", Start: "2026-12-01", Finish: "2026-12-04"}}
	f.revs = map[int][]api.RawItem{
		1: {rev("2026-11-28 09:00", "Task", "New", "me-id", sprint, 8), rev("2026-12-02 17:00", "Task", "Active", "me-id", sprint, 3),
			rev("2026-12-03 10:00", "Task", "Closed", "me-id", sprint, 0)},
		2: {rev("2026-11-20 09:00", "Task", "New", "me-id", "P\\2026\\Sprint 2", 5), rev("2026-12-02 09:00", "Task", "New", "me-id", sprint, 5)},
		3: {rev("2026-11-30 09:00", "Task", "New", "me-id", sprint, 4), rev("2026-12-02 11:00", "Task", "New", "other-id", sprint, 4)},
		4: {rev("2026-11-30 09:00", "User Story", "Active", "me-id", sprint, 0)},
		5: {rev("2026-11-30 09:00", "Task", "New", "other-id", sprint, 6)},
		6: {rev("2026-11-30 09:00", "Feature", "Active", "me-id", sprint, 0)},
	}
	return f
}

var burnNow = time.Date(2026, 12, 3, 15, 0, 0, 0, time.Local)

func TestBuildBurndown_ReplaysEachDayUpToToday(t *testing.T) {
	bd, err := BuildBurndown(burnFake(), sprint, burnNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []BurnDay{
		{Date: "2026-12-01", Remaining: 12, Open: 3, Total: 3}, // 1 (8h) + 3 (4h) + story
		{Date: "2026-12-02", Remaining: 8, Open: 3, Total: 3},  // 1 at 3h, 2 joins at 5h, 3 handed over
		{Date: "2026-12-03", Remaining: 5, Open: 2, Total: 3},  // 1 closed
	}
	if len(bd.Days) != len(want) {
		t.Fatalf("days = %+v, want %d (12-04 is after today)", bd.Days, len(want))
	}
	for i, w := range want {
		if bd.Days[i] != w {
			t.Errorf("day %d = %+v, want %+v", i, bd.Days[i], w)
		}
	}
}

func TestBuildBurndown_ReportsScopeChangesPerItem(t *testing.T) {
	bd, _ := BuildBurndown(burnFake(), sprint, burnNow)
	got := map[int]BurnItem{}
	for _, it := range bd.Items {
		got[it.ID] = it
	}
	if _, ok := got[5]; ok {
		t.Errorf("someone else's item counted")
	}
	if _, ok := got[6]; ok {
		t.Errorf("a feature counted as sprint scope")
	}
	if got[2].Added != "2026-12-02" || got[1].Added != "2026-12-01" {
		t.Errorf("added: #1 %q #2 %q", got[1].Added, got[2].Added)
	}
	if got[3].Left != "2026-12-02" {
		t.Errorf("#3 left = %q, want the day it was reassigned", got[3].Left)
	}
	if got[1].Closed != "2026-12-03" || got[1].State != "Closed" {
		t.Errorf("#1 closed = %q state %q", got[1].Closed, got[1].State)
	}
}

func TestBuildBurndown_RejectsAnUnknownOrUndatedIteration(t *testing.T) {
	if _, err := BuildBurndown(burnFake(), "P\\nope", burnNow); err != errNoSprint {
		t.Errorf("unknown: %v", err)
	}
	if _, err := BuildBurndown(burnFake(), "P\\2026", burnNow); err != errNoSprintDates {
		t.Errorf("undated: %v", err)
	}
}

func TestServer_ServesTheBurndown(t *testing.T) {
	s, _ := NewServer(burnFake(), "", 60)
	s.now = func() time.Time { return burnNow }
	if w := serve(t, s, "GET", "/api/burndown?iteration="+url.QueryEscape(sprint), "127.0.0.1:7420", "", ""); w.Code != http.StatusForbidden {
		t.Errorf("no token: %d", w.Code)
	}
	w := serve(t, s, "GET", "/api/burndown?iteration="+url.QueryEscape(sprint), "127.0.0.1:7420", s.token, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"remaining":5,"open":2`) {
		t.Errorf("burndown: %d %s", w.Code, w.Body.String())
	}
	if w := serve(t, s, "GET", "/api/burndown", "127.0.0.1:7420", s.token, ""); w.Code != http.StatusBadRequest {
		t.Errorf("no iteration: %d", w.Code)
	}
}

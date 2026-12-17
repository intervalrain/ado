package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainhu/ado/internal/api"
)

// fake hierarchy (me = "Me"):
//
//	1 Epic(Active, Me) -> 2 Feature(Active, Other) -> 3 Task(Active, Me)
//	                                               -> 4 Task(New, Other)
//	                                               -> 5 Task(Closed, Other)
//	10 Epic(New, Other) -> 11 Story(Active, Me)
//	20 Epic(Closed, Me) -> 21 Task(Closed, Me)
//	30 Epic(New, Other) -> 31 Task(New, Other)        (not mine at all)
type fakeSrc struct {
	items   map[int]api.RawItem
	revs    map[int][]api.RawItem
	nodes   []api.IterationNode
	patches [][]api.PatchOp
	failOn  func(ops []api.PatchOp) error

	created, reviewing []api.PullRequest
	prErr              error

	prs      map[int]api.PullRequest
	prItems  map[int][]string
	getPRErr error
	prMu     sync.Mutex // pull requests are read in parallel
	prReads  map[int]int
}

func raw(id int, typ, state, who string, parent int) api.RawItem {
	f := map[string]any{
		"System.WorkItemType": typ, "System.State": state, "System.Title": "item",
		"System.AssignedTo": map[string]any{"displayName": who},
	}
	if parent > 0 {
		f["System.Parent"] = float64(parent)
	}
	return api.RawItem{ID: id, Fields: f}
}

func newFake() *fakeSrc {
	f := &fakeSrc{items: map[int]api.RawItem{}}
	for _, r := range []api.RawItem{
		raw(1, "Epic", "Active", "Me", 0), raw(2, "Feature", "Active", "Other", 1),
		raw(3, "Task", "Active", "Me", 2), raw(4, "Task", "New", "Other", 2), raw(5, "Task", "Closed", "Other", 2),
		raw(10, "Epic", "New", "Other", 0), raw(11, "User Story", "Active", "Me", 10),
		raw(20, "Epic", "Closed", "Me", 0), raw(21, "Task", "Closed", "Me", 20),
		raw(30, "Epic", "New", "Other", 0), raw(31, "Task", "New", "Other", 30),
	} {
		f.items[r.ID] = r
	}
	return f
}

func (f *fakeSrc) MyWorkItemIDs(int) ([]int, error) { return []int{1, 3, 11, 20, 21}, nil }
func (f *fakeSrc) DescendantIDs(roots []int) ([]int, error) {
	var out []int
	var walk func(int)
	walk = func(p int) {
		for id, it := range f.items {
			if int(it.Num("System.Parent")) == p {
				out = append(out, id)
				walk(id)
			}
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out, nil
}
func (f *fakeSrc) GetWorkItemsBatch(ids []int, _ []string) ([]api.RawItem, error) {
	var out []api.RawItem
	for _, id := range ids {
		if it, ok := f.items[id]; ok {
			out = append(out, it)
		}
	}
	return out, nil
}
func (f *fakeSrc) ListIterationNodes() ([]api.IterationNode, error) { return f.nodes, nil }
func (f *fakeSrc) MyIdentityID() (string, error)                    { return "me-id", nil }
func (f *fakeSrc) SprintItemIDs(string) ([]int, error) {
	var ids []int
	for id := range f.revs {
		ids = append(ids, id)
	}
	return ids, nil
}
func (f *fakeSrc) ItemRevisions(id int) ([]api.RawItem, error) { return f.revs[id], nil }
func (f *fakeSrc) ListTypeStates(string) ([]api.TypeState, error) {
	return []api.TypeState{{Name: "New", Category: "Proposed"}}, nil
}
func (f *fakeSrc) ListMyCreatedPullRequests() ([]api.PullRequest, error) { return f.created, f.prErr }
func (f *fakeSrc) ListMyReviewPullRequests() ([]api.PullRequest, error)  { return f.reviewing, nil }
func (f *fakeSrc) GetWorkItemsWithRelations(ids []int) ([]api.RawItem, error) {
	return f.GetWorkItemsBatch(ids, nil)
}
func (f *fakeSrc) GetPullRequest(id int) (*api.PullRequest, error) {
	f.prMu.Lock()
	defer f.prMu.Unlock()
	if f.prReads == nil {
		f.prReads = map[int]int{}
	}
	f.prReads[id]++
	if f.getPRErr != nil {
		return nil, f.getPRErr
	}
	if p, ok := f.prs[id]; ok {
		return &p, nil
	}
	return nil, errors.New(`API 404: {"message":"TF401180: not found"}`)
}
func (f *fakeSrc) ListPRWorkItemIDs(_ string, id int) ([]string, error) { return f.prItems[id], nil }
func (f *fakeSrc) PRWebURL(repo string, id int) string {
	return fmt.Sprintf("https://x/_git/%s/pullrequest/%d", repo, id)
}
func (f *fakeSrc) UpdateWorkItemFields(id int, ops []api.PatchOp) error {
	f.patches = append(f.patches, ops)
	if f.failOn != nil {
		if err := f.failOn(ops); err != nil {
			return err
		}
	}
	for _, op := range ops {
		f.items[id].Fields[strings.TrimPrefix(op.Path, "/fields/")] = op.Value
	}
	return nil
}

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)

func TestBuildBoard_ShowsOpenEpicsThatAreMineOrHoldMyOpenWork(t *testing.T) {
	b, err := BuildBoard(newFake(), "https://x/", 60, t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Epics) != 2 || b.Epics[0] != 1 || b.Epics[1] != 10 {
		t.Errorf("epics = %v, want [1 10] (20 is closed, 30 has none of my work)", b.Epics)
	}
	if b.Me != "Me" {
		t.Errorf("me = %q", b.Me)
	}
}

func TestBuildBoard_IncludesAncestorsAndEveryEpicDescendant(t *testing.T) {
	b, _ := BuildBoard(newFake(), "", 60, t0)
	got := map[int]Item{}
	for _, it := range b.Items {
		got[it.ID] = it
	}
	for _, id := range []int{1, 2, 3, 4, 5, 10, 11, 20, 21} {
		if _, ok := got[id]; !ok {
			t.Errorf("board misses #%d", id)
		}
	}
	for _, id := range []int{30, 31} {
		if _, ok := got[id]; ok {
			t.Errorf("board carries unrelated #%d", id)
		}
	}
	if !got[3].Mine || got[4].Mine || got[2].Mine {
		t.Errorf("mine flags wrong: 3=%v 4=%v 2=%v", got[3].Mine, got[4].Mine, got[2].Mine)
	}
	if got[3].Parent != 2 {
		t.Errorf("#3 parent = %d", got[3].Parent)
	}
}

func TestApply_ClosingDropsRemainingWork(t *testing.T) {
	f := newFake()
	state, rem := "Closed", 0.0
	it, err := Apply(f, 3, Change{State: &state, Remaining: &rem}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if it.State != "Closed" {
		t.Errorf("state = %q", it.State)
	}
	if len(f.patches) != 1 || len(f.patches[0]) != 1 || f.patches[0][0].Path != "/fields/System.State" {
		t.Errorf("patch = %+v, want the state only", f.patches)
	}
}

func TestApply_RetriesWithFixedDateWhenTheProcessDemandsIt(t *testing.T) {
	f := newFake()
	f.failOn = func(ops []api.PatchOp) error {
		for _, op := range ops {
			if op.Path == "/fields/Custom.FixedDate" {
				return nil
			}
		}
		return errors.New(`API 400: {"message":"TF401320: Rule Error for field FixedDate. Error code: Required, InvalidEmpty."}`)
	}
	state := "Resolved"
	it, err := Apply(f, 3, Change{State: &state}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if it.State != "Resolved" || len(f.patches) != 2 {
		t.Errorf("state %q after %d patches", it.State, len(f.patches))
	}
	last := f.patches[1][len(f.patches[1])-1]
	if last.Value != "2026-12-07" {
		t.Errorf("FixedDate = %v", last.Value)
	}
}

func TestApply_RejectsAnEmptyChange(t *testing.T) {
	if _, err := Apply(newFake(), 3, Change{}, t0); !errors.Is(err, errNothing) {
		t.Errorf("err = %v", err)
	}
}

func serve(t *testing.T, s *Server, method, path, host, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	if token != "" {
		r.Header.Set("X-Ado-Token", token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestServer_GuardsTheAPI(t *testing.T) {
	f := newFake()
	s, _ := NewServer(f, "", 60)

	if w := serve(t, s, "GET", "/api/board", "127.0.0.1:7420", "", ""); w.Code != http.StatusForbidden {
		t.Errorf("no token: %d", w.Code)
	}
	if w := serve(t, s, "POST", "/api/items/3", "evil.example:7420", s.token, `{"state":"Closed"}`); w.Code != http.StatusForbidden {
		t.Errorf("foreign host: %d", w.Code)
	}
	if len(f.patches) != 0 {
		t.Fatalf("a rejected request reached ADO: %+v", f.patches)
	}
	if w := serve(t, s, "GET", "/", "localhost:7420", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), s.token) {
		t.Errorf("index: %d, token embedded = %v", w.Code, strings.Contains(w.Body.String(), s.token))
	}
	if w := serve(t, s, "GET", "/api/board", "127.0.0.1:7420", s.token, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"epics":[1,10]`) {
		t.Errorf("board: %d %s", w.Code, w.Body.String())
	}
	w := serve(t, s, "POST", "/api/items/3", "127.0.0.1:7420", s.token, `{"type":"Task","state":"Closed"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"Closed"`) {
		t.Errorf("update: %d %s", w.Code, w.Body.String())
	}
}

func TestAdoMessage_ExtractsTheHumanText(t *testing.T) {
	got := adoMessage(errors.New(`update: API 400: {"$id":"1","message":"TF401320: Rule \"X\" failed","typeKey":"R"}`))
	if got != `TF401320: Rule "X" failed` {
		t.Errorf("got %q", got)
	}
}

package web

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rainhu/ado/internal/api"
)

func pull(id int, by string, reviewers ...api.PRReviewer) api.PullRequest {
	return api.PullRequest{
		ID: id, Title: "pr", CreatedBy: api.Identity{DisplayName: by}, Reviewers: reviewers,
		SourceRefName: "refs/heads/feature/1_x", TargetRefName: "refs/heads/develop",
		Repository: api.Repository{Name: "repo"}, MergeStatus: "succeeded",
		CreationDate: time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local),
	}
}

func reviewer(id string, vote int, required bool) api.PRReviewer {
	return api.PRReviewer{ID: id, DisplayName: id, Vote: vote, IsRequired: required}
}

func groupIDs(prs []Pull, group string) []int {
	var ids []int
	for _, p := range prs {
		if p.Group == group {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func equalIDs(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBuildPulls_GroupsByWhoHasToAct(t *testing.T) {
	f := newFake()
	mine := pull(1, "Me", reviewer("me-id", 0, true))
	draft := pull(5, "Other", reviewer("me-id", 0, true))
	draft.IsDraft = true
	older := pull(7, "Other", reviewer("me-id", 0, true))
	older.CreationDate = older.CreationDate.AddDate(0, 0, -3)
	f.created = []api.PullRequest{mine}
	f.reviewing = []api.PullRequest{
		mine, // also a reviewer of my own PR: listed once, as mine
		pull(2, "Other", reviewer("me-id", 0, false)),
		pull(3, "Other", reviewer("me-id", 0, true)),
		pull(4, "Other", reviewer("me-id", 10, true)),
		draft,
		pull(6, "Other", reviewer("me-id", -5, true)),
		older,
	}
	got, err := BuildPulls(f)
	if err != nil {
		t.Fatal(err)
	}
	if ids := groupIDs(got, PullMine); !equalIDs(ids, []int{1}) {
		t.Errorf("mine = %v, want [1]", ids)
	}
	if ids := groupIDs(got, PullTodo); !equalIDs(ids, []int{7, 3, 2}) {
		t.Errorf("todo = %v, want [7 3 2] (required first, then oldest)", ids)
	}
	if ids := groupIDs(got, PullOther); !equalIDs(ids, []int{4, 5, 6}) {
		t.Errorf("other = %v, want [4 5 6] (voted or draft)", ids)
	}
	for _, p := range got {
		if p.ID == 4 && (p.MyVote != 10 || !p.Required) {
			t.Errorf("#4 my vote = %d required = %v", p.MyVote, p.Required)
		}
		if p.ID == 2 && (p.Source != "feature/1_x" || p.Target != "develop" || p.Created != "2026-12-01" ||
			p.URL != "https://x/_git/repo/pullrequest/2") {
			t.Errorf("#2 = %+v", p)
		}
	}
}

func TestPullStatus(t *testing.T) {
	with := func(change func(*api.PullRequest), rs ...api.PRReviewer) api.PullRequest {
		p := pull(1, "Me", rs...)
		if change != nil {
			change(&p)
		}
		return p
	}
	for name, c := range map[string]struct {
		pr   api.PullRequest
		want string
	}{
		"nobody voted":              {with(nil, reviewer("a", 0, true)), "pending"},
		"no reviewers":              {with(nil), "pending"},
		"required approved":         {with(nil, reviewer("a", 10, true), reviewer("b", 0, false)), "approved"},
		"approved with suggestions": {with(nil, reviewer("a", 5, true)), "approved"},
		"one required missing":      {with(nil, reviewer("a", 10, true), reviewer("b", 0, true)), "pending"},
		"waiting for author":        {with(nil, reviewer("a", 10, true), reviewer("b", -5, false)), "waiting"},
		"rejected beats waiting":    {with(nil, reviewer("a", -5, true), reviewer("b", -10, true)), "rejected"},
		"conflicts beat approval":   {with(func(p *api.PullRequest) { p.MergeStatus = "conflicts" }, reviewer("a", 10, true)), "conflicts"},
		"draft beats all":           {with(func(p *api.PullRequest) { p.IsDraft = true; p.MergeStatus = "conflicts" }), "draft"},
	} {
		if got := pullStatus(c.pr); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestServer_Pulls(t *testing.T) {
	f := newFake()
	s, _ := NewServer(f, "", 60)
	if w := serve(t, s, "GET", "/api/pulls", "127.0.0.1:7420", s.token, ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("no PRs: %d %s, want an empty list", w.Code, w.Body.String())
	}
	if w := serve(t, s, "GET", "/api/pulls", "127.0.0.1:7420", "", ""); w.Code != http.StatusForbidden {
		t.Errorf("no token: %d", w.Code)
	}
	f.prErr = errors.New(`API 401: {"message":"no Code scope"}`)
	if w := serve(t, s, "GET", "/api/pulls", "127.0.0.1:7420", s.token, ""); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "no Code scope") {
		t.Errorf("ADO error: %d %s", w.Code, w.Body.String())
	}
}

// Seen live: a required review opened today sorted below optional ones, because
// PRs of other groups in between were compared by date only.
func TestBuildPulls_RequiredReviewsComeFirstWhateverElseIsListed(t *testing.T) {
	f := newFake()
	at := func(day int, p api.PullRequest) api.PullRequest {
		p.CreationDate = time.Date(2026, 11, day, 9, 0, 0, 0, time.Local)
		return p
	}
	for d := 1; d <= 15; d++ {
		f.created = append(f.created, at(d, pull(100+d, "Me")))
	}
	for d := 2; d <= 14; d += 4 {
		f.reviewing = append(f.reviewing, at(d, pull(200+d, "Other", reviewer("me-id", 0, false))))
	}
	f.reviewing = append(f.reviewing, at(16, pull(300, "Other", reviewer("me-id", 0, true))))
	got, err := BuildPulls(f)
	if err != nil {
		t.Fatal(err)
	}
	if ids := groupIDs(got, PullTodo); !equalIDs(ids, []int{300, 202, 206, 210, 214}) {
		t.Errorf("todo = %v, want the required #300 first, then the oldest", ids)
	}
}

package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

func rel(kind string, id int) api.Relation {
	return api.Relation{Rel: kind, URL: fmt.Sprintf("https://x/_apis/wit/workItems/%d", id)}
}

func prRel(id int) api.Relation {
	return api.Relation{Rel: "ArtifactLink", URL: api.PRArtifactURL("p", "r", id)}
}

// link makes before a predecessor of after, on both ends as ADO does.
func (f *fakeSrc) link(before, after int) {
	f.addRel(after, rel(api.PredecessorRel, before))
	f.addRel(before, rel(api.SuccessorRel, after))
}

func (f *fakeSrc) addRel(id int, r api.Relation) {
	it := f.items[id]
	it.Relations = append(it.Relations, r)
	f.items[id] = it
}

func newDepFake() *fakeSrc {
	f := newFake()
	for id, it := range f.items { // hierarchy links, as GetWorkItemsWithRelations returns them
		if p := int(it.Num("System.Parent")); p > 0 {
			f.addRel(id, rel(api.ParentRel, p))
			f.addRel(p, rel(api.ChildRel, id))
		}
	}
	return f
}

func buildDeps(t *testing.T, f *fakeSrc, root string) *DepGraph {
	t.Helper()
	g, err := newDepReader(f, "https://x/P/_workitems/edit/").Build(root)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *DepGraph) node(key string) *DepNode {
	for i := range g.Nodes {
		if g.Nodes[i].Key == key {
			return &g.Nodes[i]
		}
	}
	return nil
}

func (g *DepGraph) has(from, to, kind string) bool {
	for _, e := range g.Edges {
		if e == (DepEdge{From: from, To: to, Kind: kind}) {
			return true
		}
	}
	return false
}

func TestDeps_WalksBlockersAndBlockedItemsTransitively(t *testing.T) {
	f := newDepFake()
	f.link(31, 4) // 31 -> 4 -> 3 -> 11
	f.link(4, 3)
	f.link(3, 11)
	g := buildDeps(t, f, "#3")
	for _, e := range []DepEdge{
		{"#4", "#3", "predecessor"}, {"#31", "#4", "predecessor"}, // upstream, two levels
		{"#3", "#11", "predecessor"}, {"#11", "#10", "child"}, // downstream across types
		{"#3", "#2", "child"}, {"#2", "#1", "child"},
	} {
		if !g.has(e.From, e.To, e.Kind) {
			t.Errorf("edge %+v missing in %+v", e, g.Edges)
		}
	}
	if g.node("#5") != nil || g.node("#30") != nil {
		t.Error("a sibling, or the parent of a blocker, is not a dependency of #3")
	}
	if n := g.node("#4"); n == nil || n.Type != "Task" || n.State != "New" || n.Cat != "new" || n.Assignee != "Other" ||
		n.URL != "https://x/P/_workitems/edit/4" {
		t.Errorf("#4 = %+v", n)
	}
}

func TestDeps_NodeCarriesWhoCreatedTheItem(t *testing.T) {
	f := newDepFake()
	it := f.items[3]
	it.Fields["System.CreatedBy"] = map[string]any{"displayName": "Tester"}
	f.items[3] = it
	g := buildDeps(t, f, "#2")
	if n := g.node("#3"); n == nil || n.CreatedBy != "Tester" {
		t.Errorf("#3 = %+v, want CreatedBy Tester", n)
	}
}

func TestDeps_OpenChildrenPRsAndWikiPagesBlockAnItem(t *testing.T) {
	f := newDepFake()
	wiki := "https://x/P/_wiki/wikis/P.wiki/77/SD-Thing"
	f.addRel(3, prRel(8))
	f.addRel(3, prRel(9))
	f.addRel(3, api.Relation{Rel: "Hyperlink", URL: wiki + "#part"})
	f.addRel(3, api.Relation{Rel: "Hyperlink", URL: "https://example.com/other"})
	merged := pull(8, "Me")
	merged.Status = "completed"
	doc := pull(9, "Other", reviewer("a", 10, true))
	doc.Status, doc.Repository.Name = "active", "P.wiki"
	f.prs = map[int]api.PullRequest{8: merged, 9: doc}

	g := buildDeps(t, f, "#2")
	if !g.has("#3", "#2", "child") || !g.has("!8", "#3", "pr") || !g.has("!9", "#3", "pr") || !g.has("wiki:"+wiki, "#3", "wiki") {
		t.Errorf("edges = %+v", g.Edges)
	}
	if n := g.node("!8"); n.Type != "Pull Request" || n.Cat != "done" || n.State != "completed" {
		t.Errorf("!8 = %+v", n)
	}
	if n := g.node("!9"); n.Type != "Wiki PR" || n.Cat != "resolved" || n.State != "approved" {
		t.Errorf("!9 = %+v", n)
	}
	if n := g.node("wiki:" + wiki); n.Type != "Wiki" || n.Title != "SD Thing" || n.ID != 77 || n.Cat != "doc" {
		t.Errorf("wiki = %+v", n)
	}
	if len(g.Nodes) != 8 { // 2, its children 3 4 5, its parent 1, !8, !9, the page
		t.Errorf("%d nodes: %+v", len(g.Nodes), g.Nodes)
	}
}

func TestDeps_PullRequestAsRootBlocksItsWorkItems(t *testing.T) {
	f := newDepFake()
	p := pull(9, "Me")
	p.Status = "active"
	f.prs, f.prItems = map[int]api.PullRequest{9: p}, map[int][]string{9: {"3"}}
	g := buildDeps(t, f, "!9")
	if g.Root != "!9" || !g.has("!9", "#3", "pr") || !g.has("#3", "#2", "child") || !g.has("#2", "#1", "child") {
		t.Errorf("graph = %+v", g)
	}
}

func TestDeps_CyclesEnd(t *testing.T) {
	f := newDepFake()
	f.link(4, 3)
	f.link(31, 4)
	f.link(3, 31)
	f.link(1, 2) // seen live: the parent is also the predecessor of its child
	g := buildDeps(t, f, "#3")
	for _, e := range [][2]string{{"#4", "#3"}, {"#31", "#4"}, {"#3", "#31"}} {
		if !g.has(e[0], e[1], "predecessor") {
			t.Errorf("edge %v missing", e)
		}
	}
	seen := map[DepEdge]bool{}
	for _, e := range g.Edges {
		if seen[e] {
			t.Errorf("edge %+v listed twice", e)
		}
		seen[e] = true
	}
}

func TestDeps_UnreadableItemsStayAsPlaceholders(t *testing.T) {
	f := newDepFake()
	f.addRel(3, rel(api.PredecessorRel, 999))
	f.addRel(3, prRel(998))
	g := buildDeps(t, f, "#3")
	for _, k := range []string{"#999", "!998"} {
		if n := g.node(k); n == nil || n.Cat != "missing" {
			t.Errorf("%s = %+v, want a placeholder", k, n)
		}
	}
	if n := buildDeps(t, f, "#12345").node("#12345"); n == nil || n.Cat != "missing" {
		t.Errorf("deleted root = %+v", n)
	}
	// An outage is not a deletion: the page must keep its last good tree.
	f.getPRErr = errors.New("API 503: busy")
	if _, err := newDepReader(f, "").Build("#3"); err == nil {
		t.Error("an outage was reported as a missing pull request")
	}
}

func TestDeps_RereadsEverythingButMergedPullRequests(t *testing.T) {
	f := newDepFake()
	f.addRel(3, prRel(8))
	f.addRel(3, prRel(9))
	a, b := pull(8, "Me"), pull(9, "Me")
	a.Status, b.Status = "completed", "active"
	f.prs = map[int]api.PullRequest{8: a, 9: b}
	d := newDepReader(f, "")
	if _, err := d.Build("#3"); err != nil {
		t.Fatal(err)
	}
	f.items[3].Fields["System.State"] = "Closed"
	b.Status = "abandoned"
	f.prs[9] = b
	g, err := d.Build("#3")
	if err != nil {
		t.Fatal(err)
	}
	if g.node("#3").Cat != "done" || g.node("!9").Cat != "gone" {
		t.Errorf("stale: %+v", g.Nodes)
	}
	if f.prReads[8] != 1 || f.prReads[9] != 2 {
		t.Errorf("reads = %v, want the merged PR once", f.prReads)
	}
}

func TestDeps_StopsAtTheNodeLimit(t *testing.T) {
	f := newDepFake()
	for i := 0; i < maxDepNodes+50; i++ {
		f.addRel(3, rel(api.PredecessorRel, 10000+i))
	}
	g := buildDeps(t, f, "#3")
	if !g.Truncated || len(g.Nodes) != maxDepNodes {
		t.Errorf("truncated = %v with %d nodes", g.Truncated, len(g.Nodes))
	}
	for _, e := range g.Edges {
		if g.node(e.From) == nil || g.node(e.To) == nil {
			t.Fatalf("edge %+v points at a dropped node", e)
		}
	}
}

func TestWikiNode(t *testing.T) {
	for in, want := range map[string]DepNode{
		"https://x/P/_wiki/wikis/P.wiki?pagePath=%2FA%2FSD-Bridge&anchor=z": {ID: 0, Title: "SD-Bridge"},
		"https://x/P/_wiki/wikis/P.wiki/12/SA-Doc":                          {ID: 12, Title: "SA Doc"},
		"https://x/P/_wiki/wikis/P.wiki/12":                                 {ID: 12, Title: "Wiki"},
	} {
		n, ok := wikiNode(in)
		if !ok || n.ID != want.ID || n.Title != want.Title {
			t.Errorf("%s = %+v %v", in, n, ok)
		}
	}
	for _, in := range []string{"https://x/other", "javascript:alert(1)//_wiki/wikis/P/1", "%zz"} {
		if _, ok := wikiNode(in); ok {
			t.Errorf("%s taken as a wiki page", in)
		}
	}
}

func TestServer_Deps(t *testing.T) {
	f := newDepFake()
	s, _ := NewServer(f, "", 60)
	get := func(q, token string) (int, string) {
		w := serve(t, s, "GET", "/api/deps"+q, "127.0.0.1:7420", token, "")
		return w.Code, w.Body.String()
	}
	for _, q := range []string{"?root=%233", "?root=3"} {
		if code, body := get(q, s.token); code != 200 || !strings.Contains(body, `"root":"#3"`) {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
	for _, q := range []string{"", "?root=abc", "?root=-1", "?root=!0", "?root=wiki:x"} {
		if code, _ := get(q, s.token); code != http.StatusBadRequest {
			t.Errorf("%q: %d, want 400", q, code)
		}
	}
	if code, _ := get("?root=3", ""); code != http.StatusForbidden {
		t.Errorf("no token: %d", code)
	}
}

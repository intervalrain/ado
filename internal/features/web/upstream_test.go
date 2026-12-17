package web

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rainhu/ado/internal/api"
)

func upstream(t *testing.T, f *fakeSrc, root string) *DepGraph {
	t.Helper()
	g, err := Upstream(f, "https://x/P/_workitems/edit/", root)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestUpstream_HoldsOnlyWhatBlocksTheRoot(t *testing.T) {
	f := newDepFake()
	f.link(31, 4) // 31 -> 4 -> 3 -> 11
	f.link(4, 3)
	f.link(3, 11)
	f.addRel(4, prRel(8))
	f.prs = map[int]api.PullRequest{8: pull(8, "Other")}

	g := upstream(t, f, "3")
	if g.Root != "#3" {
		t.Errorf("root = %q", g.Root)
	}
	for _, e := range []DepEdge{{"#4", "#3", "predecessor"}, {"#31", "#4", "predecessor"}, {"!8", "#4", "pr"}} {
		if !g.has(e.From, e.To, e.Kind) {
			t.Errorf("edge %+v missing in %+v", e, g.Edges)
		}
	}
	for _, k := range []string{"#11", "#2", "#1", "#10"} {
		if g.node(k) != nil {
			t.Errorf("%s waits for #3, it does not block it", k)
		}
	}
}

func TestUpstream_OfAPullRequestFollowsThePredecessorsOfItsWorkItems(t *testing.T) {
	f := newDepFake()
	f.link(31, 4) // a predecessor of a predecessor blocks the PR too
	f.link(4, 3)
	f.addRel(3, prRel(9))
	f.addRel(4, prRel(8)) // the predecessor's own PR is a blocker as well
	f.addRel(4, prRel(9)) // the root PR landing the predecessor too does not block itself
	f.prs = map[int]api.PullRequest{8: pull(8, "Other"), 9: pull(9, "Me")}
	f.prItems = map[int][]string{9: {"3"}}

	g := upstream(t, f, "!9")
	if !g.has("#3", "!9", "item") || !g.has("#4", "#3", "predecessor") || !g.has("#31", "#4", "predecessor") ||
		!g.has("!8", "#4", "pr") {
		t.Errorf("edges = %+v", g.Edges)
	}
	for _, e := range g.Edges {
		if e.From == "!9" {
			t.Errorf("the root PR cannot block anything upstream of itself: %+v", e)
		}
	}
	if g.node("#2") != nil || g.node("#5") != nil {
		t.Error("the parent and siblings of the PR's work item do not block the PR")
	}
	if n := g.node("!9"); n == nil || n.Title != "pr" {
		t.Errorf("root node = %+v", n)
	}
}

func TestUpstream_TreeShowsDepthAndOpenDropsFinishedBranches(t *testing.T) {
	f := newDepFake()
	f.link(31, 4)
	f.link(4, 3)
	f.link(5, 3) // #5 is Closed
	f.link(21, 5)
	g := upstream(t, f, "3")

	var buf bytes.Buffer
	g.WriteTree(&buf, false)
	out := buf.String()
	if !strings.Contains(out, "#3 ") || !strings.Contains(out, "\n  #4 ") || !strings.Contains(out, "\n    #31 ") {
		t.Errorf("tree:\n%s", out)
	}

	buf.Reset()
	g.WriteTree(&buf, true)
	if out := buf.String(); strings.Contains(out, "#5 ") || strings.Contains(out, "#21 ") || !strings.Contains(out, "#31 ") {
		t.Errorf("--open tree:\n%s", out)
	}

	buf.Reset()
	if err := g.WriteJSON(&buf, true); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Root  string `json:"root"`
		Nodes []struct {
			Key    string   `json:"key"`
			Depth  int      `json:"depth"`
			Blocks []string `json:"blocks"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	depth := map[string]int{}
	for _, n := range got.Nodes {
		depth[n.Key] = n.Depth
		if n.Key == "#31" && (len(n.Blocks) != 1 || n.Blocks[0] != "#4") {
			t.Errorf("#31 blocks %v", n.Blocks)
		}
	}
	if depth["#4"] != 1 || depth["#31"] != 2 {
		t.Errorf("depths = %v", depth)
	}
	if _, ok := depth["#5"]; ok {
		t.Error("--open JSON holds a closed item")
	}
}

func TestUpstream_RejectsABadRoot(t *testing.T) {
	if _, err := Upstream(newDepFake(), "https://x/P/_workitems/edit/", "abc"); err == nil {
		t.Error("want an error")
	}
}

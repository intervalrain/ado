package web

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/api"
)

// depItem marks a pull request's own work item: the PR lands that item's work,
// so what blocks the item blocks the PR.
const depItem = "item"

// Upstream reads only what blocks root, directly or not: for a work item its
// predecessors, open children, pull requests and spec pages, walked to the end;
// for a pull request ("!123") the predecessors of its work items, walked the same
// way. What root blocks is left out.
func Upstream(src Source, webBase, root string) (*DepGraph, error) {
	return newDepReader(src, webBase).buildUpstream(root)
}

func (d *depReader) buildUpstream(root string) (*DepGraph, error) {
	root = strings.TrimSpace(root)
	if !strings.HasPrefix(root, "#") && !strings.HasPrefix(root, "!") {
		root = "#" + root
	}
	id, err := strconv.Atoi(root[1:])
	if err != nil || id <= 0 {
		return nil, errBadRoot
	}
	root = root[:1] + strconv.Itoa(id)

	b := &depBuild{
		items: map[int]*api.RawItem{}, pages: map[string]DepNode{}, prs: map[int]*api.PullRequest{},
		known: map[string]bool{}, edges: map[DepEdge]bool{},
		graph: &DepGraph{Root: root, Nodes: []DepNode{}, Edges: []DepEdge{}},
	}
	b.add(root)
	if root[0] == '!' {
		if err := d.loadPRs(b, []int{id}); err != nil {
			return nil, err
		}
		if pr := b.prs[id]; pr != nil {
			ids, err := d.src.ListPRWorkItemIDs(pr.Repository.ID, id)
			if err != nil {
				return nil, fmt.Errorf("list work items of !%d: %w", id, err)
			}
			var mine []string
			for _, s := range ids {
				if n, err := strconv.Atoi(s); err == nil && b.link(itemKey(n), root, depItem, itemKey(n)) {
					mine = append(mine, itemKey(n))
				}
			}
			// The PR's own items: only their predecessors block the PR. Their
			// children and other PRs are parallel work, not something the PR waits for.
			// Each predecessor is a full item: everything that blocks it blocks the PR.
			var preds []string
			if err := d.walk(b, mine, func(it api.RawItem) []string {
				preds = append(preds, b.predecessors(it)...)
				return nil
			}); err != nil {
				return nil, err
			}
			if err := d.walk(b, preds, b.blockers); err != nil {
				return nil, err
			}
		}
	} else if err := d.walk(b, []string{root}, b.blockers); err != nil {
		return nil, err
	}

	// Upstream of root, nothing can be blocked by root itself: such an edge only
	// closes a cycle (a PR that also lands one of its predecessors).
	kept := b.graph.Edges[:0]
	for _, e := range b.graph.Edges {
		if e.From != root {
			kept = append(kept, e)
		}
	}
	b.graph.Edges = kept

	var prIDs []int
	for _, k := range b.order {
		if n := keyID(k, '!'); n > 0 {
			prIDs = append(prIDs, n)
		}
	}
	if err := d.loadPRs(b, prIDs); err != nil {
		return nil, err
	}
	for _, k := range b.order {
		n, err := d.node(b, k)
		if err != nil {
			return nil, err
		}
		b.graph.Nodes = append(b.graph.Nodes, n)
	}
	return b.graph, nil
}

// predecessors links only the item's predecessors and returns their keys.
func (b *depBuild) predecessors(it api.RawItem) []string {
	var out []string
	self := itemKey(it.ID)
	for _, r := range it.Relations {
		if r.Rel != api.PredecessorRel {
			continue
		}
		key := itemKey(relatedID(r))
		if key != "#0" && b.link(key, self, depPredecessor, key) {
			out = append(out, key)
		}
	}
	return out
}

// finished reports whether a node no longer blocks anything, or never could (a
// spec page has no state).
func finished(n DepNode) bool {
	return n.Cat == "done" || n.Cat == "gone" || n.Cat == "doc"
}

// UpstreamNode is a node of an upstream graph with how far it is from the root
// and the nodes it blocks.
type UpstreamNode struct {
	DepNode
	Depth  int      `json:"depth"`
	Blocks []string `json:"blocks,omitempty"`
}

// layout orders the graph from the root outwards, breadth first, and gives each
// node its depth and the nodes it blocks. With open, finished nodes are dropped
// and nothing is followed through them.
func (g *DepGraph) layout(open bool) []UpstreamNode {
	byKey := map[string]DepNode{}
	for _, n := range g.Nodes {
		byKey[n.Key] = n
	}
	into := map[string][]DepEdge{} // edges by the node they block
	for _, e := range g.Edges {
		into[e.To] = append(into[e.To], e)
	}
	depth := map[string]int{g.Root: 0}
	blocks := map[string][]string{}
	order := []string{g.Root}
	for i := 0; i < len(order); i++ {
		k := order[i]
		for _, e := range into[k] {
			n, ok := byKey[e.From]
			if !ok || (open && finished(n)) {
				continue
			}
			blocks[e.From] = append(blocks[e.From], k)
			if _, seen := depth[e.From]; !seen {
				depth[e.From] = depth[k] + 1
				order = append(order, e.From)
			}
		}
	}
	out := make([]UpstreamNode, 0, len(order))
	for _, k := range order {
		out = append(out, UpstreamNode{DepNode: byKey[k], Depth: depth[k], Blocks: blocks[k]})
	}
	return out
}

// WriteJSON writes the graph laid out from the root as JSON.
func (g *DepGraph) WriteJSON(w io.Writer, open bool) error {
	nodes := g.layout(open)
	keep := map[string]bool{}
	for _, n := range nodes {
		keep[n.Key] = true
	}
	edges := []DepEdge{}
	for _, e := range g.Edges {
		if keep[e.From] && keep[e.To] {
			edges = append(edges, e)
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Root      string         `json:"root"`
		Nodes     []UpstreamNode `json:"nodes"`
		Edges     []DepEdge      `json:"edges"`
		Truncated bool           `json:"truncated,omitempty"`
	}{g.Root, nodes, edges, g.Truncated})
}

// WriteTree prints the root, then what blocks it indented under it, depth first.
// A node met again is printed once more with "(see above)" and not expanded.
func (g *DepGraph) WriteTree(w io.Writer, open bool) {
	nodes := g.layout(open)
	byKey := map[string]UpstreamNode{}
	for _, n := range nodes {
		byKey[n.Key] = n
	}
	under := map[string][]string{} // blockers by the node they block, in layout order
	kind := map[[2]string]string{}
	for _, e := range g.Edges {
		kind[[2]string{e.From, e.To}] = e.Kind
	}
	for _, n := range nodes {
		for _, b := range n.Blocks {
			under[b] = append(under[b], n.Key)
		}
	}
	printed := map[string]bool{}
	var walk func(key, parent string, level int)
	walk = func(key, parent string, level int) {
		indent := strings.Repeat("  ", level)
		rel := ""
		if parent != "" {
			rel = "  <" + kind[[2]string{key, parent}] + ">"
		}
		if printed[key] {
			fmt.Fprintln(w, indent+key+rel+"  (see above)")
			return
		}
		line := indent + label(byKey[key]) + rel
		printed[key] = true
		fmt.Fprintln(w, line)
		for _, k := range under[key] {
			walk(k, key, level+1)
		}
	}
	walk(g.Root, "", 0)

	open_ := 0
	for _, n := range nodes[1:] {
		if !finished(n.DepNode) {
			open_++
		}
	}
	fmt.Fprintf(w, "\n%d unfinished blocker(s)", open_)
	if g.Truncated {
		fmt.Fprintf(w, " (graph truncated at %d nodes)", maxDepNodes)
	}
	fmt.Fprintln(w)
}

func label(n UpstreamNode) string {
	s := n.Key
	if n.Type != "" {
		s += " " + n.Type
	}
	if n.State != "" {
		s += " [" + n.State + "]"
	} else if n.Cat == "missing" {
		s += " [unreadable]"
	}
	if n.Title != "" {
		s += " " + n.Title
	}
	if n.Assignee != "" {
		s += " (" + n.Assignee + ")"
	}
	return s
}

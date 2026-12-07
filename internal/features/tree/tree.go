// Package tree walks a work item's descendants through its child links.
package tree

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const RequestName = "TreeWorkItem"

type TreeRequest struct {
	ID   int
	Open bool // only unfinished items (and the ancestors leading to them)
	JSON bool
}

func (r *TreeRequest) RequestName() string { return RequestName }

type TreeHandler struct{ client *api.Client }

func NewTreeHandler(client *api.Client) *TreeHandler { return &TreeHandler{client: client} }

func (h *TreeHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*TreeRequest)
	root, err := Build(r.ID, h.client.GetWorkItem)
	if err != nil {
		return err
	}
	if r.JSON {
		return WriteJSON(w, root, r.Open)
	}
	Print(w, root, r.Open)
	return nil
}

// Node is one work item in the hierarchy.
type Node struct {
	ID         int
	Type       string
	State      string
	Title      string
	AssignedTo string
	Iteration  string
	Remaining  float64
	Err        error
	Children   []*Node
}

// Finished reports whether the item needs no more work.
func (n *Node) Finished() bool {
	switch n.State {
	case "Closed", "Removed", "Done", "Resolved", "Rejected":
		return true
	}
	return false
}

func (n *Node) hasOpen() bool {
	if n.Err != nil || !n.Finished() {
		return true
	}
	for _, c := range n.Children {
		if c.hasOpen() {
			return true
		}
	}
	return false
}

// Build fetches id and every descendant. An item that cannot be fetched is kept
// as a node carrying its error; a link cycle is cut at the repeated item.
func Build(id int, get func(int) (*api.WorkItem, error)) (*Node, error) {
	seen := map[int]bool{}
	var walk func(int) *Node
	walk = func(id int) *Node {
		n := &Node{ID: id}
		if seen[id] {
			n.Err = fmt.Errorf("link cycle")
			return n
		}
		seen[id] = true
		wi, err := get(id)
		if err != nil {
			n.Err = err
			return n
		}
		f := wi.Fields
		n.Type, n.State, n.Title = f.WorkItemType, f.State, f.Title
		n.AssignedTo, n.Iteration, n.Remaining = f.AssignedTo.DisplayName, f.IterationPath, f.RemainingWork
		for _, c := range wi.ChildIDs() {
			n.Children = append(n.Children, walk(c))
		}
		return n
	}
	root := walk(id)
	if root.Err != nil {
		return nil, fmt.Errorf("get #%d: %w", id, root.Err)
	}
	return root, nil
}

func count(n *Node) (total, open int) {
	total = 1
	if n.Err != nil || !n.Finished() {
		open = 1
	}
	for _, c := range n.Children {
		t, o := count(c)
		total += t
		open += o
	}
	return
}

func line(n *Node) string {
	if n.Err != nil {
		return fmt.Sprintf("#%d error: %v", n.ID, n.Err)
	}
	s := fmt.Sprintf("#%d [%s] %s: %s", n.ID, n.State, n.Type, n.Title)
	var meta []string
	if n.AssignedTo != "" {
		meta = append(meta, n.AssignedTo)
	}
	if n.Remaining > 0 {
		meta = append(meta, fmt.Sprintf("%.1fh left", n.Remaining))
	}
	if len(meta) > 0 {
		s += "  (" + strings.Join(meta, ", ") + ")"
	}
	return s
}

// Print renders the hierarchy as an indented tree, then a summary line.
// With open, finished branches are left out.
func Print(w io.Writer, root *Node, open bool) {
	var walk func(*Node, int)
	walk = func(n *Node, depth int) {
		if open && !n.hasOpen() {
			return
		}
		fmt.Fprintf(w, "%s%s\n", strings.Repeat("  ", depth), line(n))
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	walk(root, 0)
	total, o := count(root)
	fmt.Fprintf(w, "\nOpen: %d of %d\n", o, total)
}

type jsonItem struct {
	ID         int     `json:"id"`
	Type       string  `json:"type"`
	State      string  `json:"state"`
	Title      string  `json:"title"`
	AssignedTo string  `json:"assignedTo"`
	Iteration  string  `json:"iterationPath"`
	Remaining  float64 `json:"remaining,omitempty"`
	Depth      int     `json:"depth"`
	Path       []int   `json:"path"` // ancestor IDs from the root down
	Error      string  `json:"error,omitempty"`
}

// WriteJSON writes every item (only the unfinished ones with open) as a flat
// list in tree order, each with its ancestor path.
func WriteJSON(w io.Writer, root *Node, open bool) error {
	items := []jsonItem{}
	var walk func(*Node, []int)
	walk = func(n *Node, path []int) {
		if !open || n.Err != nil || !n.Finished() {
			it := jsonItem{ID: n.ID, Type: n.Type, State: n.State, Title: n.Title, AssignedTo: n.AssignedTo,
				Iteration: n.Iteration, Remaining: n.Remaining, Depth: len(path), Path: append([]int{}, path...)}
			if n.Err != nil {
				it.Error = n.Err.Error()
			}
			items = append(items, it)
		}
		for _, c := range n.Children {
			walk(c, append(path, n.ID))
		}
	}
	walk(root, []int{})
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(items)
}

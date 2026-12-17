package web

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/rainhu/ado/internal/api"
)

// DepSource is what the dependency tree needs on top of Source.
type DepSource interface {
	GetWorkItemsWithRelations(ids []int) ([]api.RawItem, error)
	GetPullRequest(prID int) (*api.PullRequest, error)
	ListPRWorkItemIDs(repoID string, prID int) ([]string, error)
}

const (
	maxDepNodes = 600 // keeps the page usable and a refresh affordable
	prReaders   = 8   // pull requests can only be read one by one
)

var errBadRoot = errors.New("root must be a work item (#123) or a pull request (!123)")

// Why one thing has to finish before another.
const (
	depPredecessor = "predecessor" // an explicit Predecessor / Successor link
	depChild       = "child"       // a parent is done when its children are
	depPR          = "pr"          // an item is done when its pull requests are merged
	depWiki        = "wiki"        // the spec page an item is built from
)

// DepNode is one thing in the dependency graph. Key is "#id" for a work item,
// "!id" for a pull request and "wiki:<url>" for a wiki page.
type DepNode struct {
	Key       string `json:"key"`
	ID        int    `json:"id,omitempty"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	State     string `json:"state,omitempty"`
	Cat       string `json:"cat"` // new, active, resolved, done, gone, doc (has no state) or missing
	Assignee  string `json:"assignee,omitempty"`
	CreatedBy string `json:"createdBy,omitempty"` // a work item's creator; decides who verifies a Bug
	URL       string `json:"url,omitempty"`
}

// DepEdge says that From has to finish before To.
type DepEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// DepGraph is everything that blocks Root and everything Root blocks, directly
// or not. It may hold cycles.
type DepGraph struct {
	Root      string    `json:"root"`
	Nodes     []DepNode `json:"nodes"`
	Edges     []DepEdge `json:"edges"`
	Truncated bool      `json:"truncated,omitempty"` // maxDepNodes was reached
}

// depReader builds dependency graphs. The page asks again every few seconds, so
// what can no longer change is kept: merged pull requests and type states.
type depReader struct {
	src     Source
	webBase string

	mu     sync.Mutex
	merged map[int]api.PullRequest
	states map[string][]api.TypeState
}

func newDepReader(src Source, webBase string) *depReader {
	return &depReader{src: src, webBase: webBase, merged: map[int]api.PullRequest{}, states: map[string][]api.TypeState{}}
}

func itemKey(id int) string { return "#" + strconv.Itoa(id) }
func prKey(id int) string   { return "!" + strconv.Itoa(id) }

// keyID returns the number in a "#id" or "!id" key, or 0 for another kind of key.
func keyID(key string, kind byte) int {
	if key == "" || key[0] != kind {
		return 0
	}
	id, _ := strconv.Atoi(key[1:])
	return id
}

// depBuild is the state of one Build.
type depBuild struct {
	items map[int]*api.RawItem // nil: asked for, not readable
	pages map[string]DepNode
	prs   map[int]*api.PullRequest // nil: not readable
	order []string                 // node keys as discovered
	known map[string]bool
	edges map[DepEdge]bool
	graph *DepGraph
}

// Build reads the graph around root: "#123" or "123" is a work item, "!123" a
// pull request. Blockers of root's parents and siblings are not root's, so each
// direction is walked on its own.
func (d *depReader) Build(root string) (*DepGraph, error) {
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
	downFrom := []string{root}
	if root[0] == '!' {
		if err := d.loadPRs(b, []int{id}); err != nil {
			return nil, err
		}
		if pr := b.prs[id]; pr != nil {
			ids, err := d.src.ListPRWorkItemIDs(pr.Repository.ID, id)
			if err != nil {
				return nil, fmt.Errorf("list work items of !%d: %w", id, err)
			}
			for _, s := range ids {
				if n, err := strconv.Atoi(s); err == nil && b.link(root, itemKey(n), depPR, itemKey(n)) {
					downFrom = append(downFrom, itemKey(n))
				}
			}
		}
	} else if err := d.walk(b, []string{root}, b.blockers); err != nil {
		return nil, err
	}
	if err := d.walk(b, downFrom, b.blocked); err != nil {
		return nil, err
	}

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

// add registers a node and reports whether the graph holds it.
func (b *depBuild) add(key string) bool {
	if b.known[key] {
		return true
	}
	if len(b.order) >= maxDepNodes {
		b.graph.Truncated = true
		return false
	}
	b.known[key] = true
	b.order = append(b.order, key)
	return true
}

// link records that from blocks to, where other is the end that may be new. It
// reports whether the graph holds the edge.
func (b *depBuild) link(from, to, kind, other string) bool {
	if from == to || !b.add(other) {
		return false
	}
	if e := (DepEdge{From: from, To: to, Kind: kind}); !b.edges[e] {
		b.edges[e] = true
		b.graph.Edges = append(b.graph.Edges, e)
	}
	return true
}

// walk follows next from the start keys, one level per round so that a level is
// read in one batch. Each item is visited once, which also ends cycles.
func (d *depReader) walk(b *depBuild, level []string, next func(api.RawItem) []string) error {
	visited := map[string]bool{}
	for len(level) > 0 {
		var ids, missing []int
		for _, k := range level {
			id := keyID(k, '#')
			if id == 0 || visited[k] {
				continue
			}
			visited[k] = true
			ids = append(ids, id)
			if _, ok := b.items[id]; !ok {
				missing = append(missing, id)
				b.items[id] = nil
			}
		}
		if len(missing) > 0 {
			raw, err := d.src.GetWorkItemsWithRelations(missing)
			if err != nil {
				return err
			}
			for i := range raw {
				b.items[raw[i].ID] = &raw[i]
			}
		}
		level = nil
		for _, id := range ids {
			if it := b.items[id]; it != nil {
				level = append(level, next(*it)...)
			}
		}
	}
	return nil
}

// blockers links what has to finish before the item and returns their keys.
func (b *depBuild) blockers(it api.RawItem) []string {
	var out []string
	self := itemKey(it.ID)
	for _, r := range it.Relations {
		key, kind := "", ""
		switch r.Rel {
		case api.PredecessorRel:
			key, kind = itemKey(relatedID(r)), depPredecessor
		case api.ChildRel:
			key, kind = itemKey(relatedID(r)), depChild
		case "ArtifactLink":
			if id := artifactPR(r.URL); id > 0 {
				key, kind = prKey(id), depPR
			}
		case "Hyperlink":
			if n, ok := wikiNode(r.URL); ok {
				b.pages[n.Key] = n
				key, kind = n.Key, depWiki
			}
		}
		if key != "" && key != "#0" && b.link(key, self, kind, key) {
			out = append(out, key)
		}
	}
	return out
}

// blocked links what waits for the item and returns their keys.
func (b *depBuild) blocked(it api.RawItem) []string {
	var out []string
	self := itemKey(it.ID)
	for _, r := range it.Relations {
		kind := ""
		switch r.Rel {
		case api.SuccessorRel:
			kind = depPredecessor
		case api.ParentRel:
			kind = depChild
		}
		id := relatedID(r)
		if kind != "" && id > 0 && b.link(self, itemKey(id), kind, itemKey(id)) {
			out = append(out, itemKey(id))
		}
	}
	return out
}

// relatedID returns the work item a relation points at, or 0.
func relatedID(r api.Relation) int {
	id, _ := strconv.Atoi(r.URL[strings.LastIndex(r.URL, "/")+1:])
	return id
}

// artifactPR returns the pull request of an artifact URL (api.PRArtifactURL), or 0.
func artifactPR(u string) int {
	rest, ok := strings.CutPrefix(u, "vstfs:///Git/PullRequestId/")
	if !ok {
		return 0
	}
	if s, err := url.PathUnescape(rest); err == nil {
		rest = s
	}
	id, _ := strconv.Atoi(rest[strings.LastIndex(rest, "/")+1:])
	return id
}

// wikiNode reads a web link to an Azure DevOps wiki page: either
// …/_wiki/wikis/<wiki>/<page id>/<slug> or …/_wiki/wikis/<wiki>?pagePath=<path>.
func wikiNode(link string) (DepNode, bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return DepNode{}, false
	}
	_, page, ok := strings.Cut(u.Path, "/_wiki/wikis/")
	if !ok {
		return DepNode{}, false
	}
	u.Fragment = "" // a link to a section is a link to the page
	n := DepNode{Type: "Wiki", Title: "Wiki", Cat: "doc"}
	q := u.Query()
	if segs := strings.Split(strings.Trim(page, "/"), "/"); len(segs) > 1 {
		n.ID, _ = strconv.Atoi(segs[1])
		if len(segs) > 2 {
			n.Title = strings.ReplaceAll(segs[len(segs)-1], "-", " ")
		}
	} else if p := strings.Trim(q.Get("pagePath"), "/"); p != "" {
		n.Title = p[strings.LastIndex(p, "/")+1:]
	}
	if q.Has("anchor") {
		q.Del("anchor")
		u.RawQuery = q.Encode()
	}
	n.URL = u.String()
	n.Key = "wiki:" + n.URL
	return n, true
}

// loadPRs reads the pull requests the build does not have yet. One that is gone
// or off limits stays nil; any other failure is an error, so that an outage does
// not look like a deletion.
func (d *depReader) loadPRs(b *depBuild, ids []int) error {
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		slots = make(chan struct{}, prReaders)
	)
	for _, id := range ids {
		mu.Lock()
		_, have := b.prs[id]
		mu.Unlock()
		if have {
			continue
		}
		d.mu.Lock()
		pr, ok := d.merged[id]
		d.mu.Unlock()
		if ok {
			mu.Lock()
			b.prs[id] = &pr
			mu.Unlock()
			continue
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			pr, err := d.src.GetPullRequest(id)
			if err != nil && !unreadable(err) {
				mu.Lock()
				if first == nil {
					first = fmt.Errorf("read !%d: %w", id, err)
				}
				mu.Unlock()
				return
			}
			if err != nil {
				pr = nil
			} else if pr.Status == "completed" {
				d.mu.Lock()
				d.merged[id] = *pr
				d.mu.Unlock()
			}
			mu.Lock()
			b.prs[id] = pr
			mu.Unlock()
		}()
	}
	wg.Wait()
	return first
}

func unreadable(err error) bool {
	return strings.Contains(err.Error(), "API 404:") || strings.Contains(err.Error(), "API 403:")
}

func (d *depReader) node(b *depBuild, key string) (DepNode, error) {
	if n, ok := b.pages[key]; ok {
		return n, nil
	}
	if id := keyID(key, '!'); id > 0 {
		pr := b.prs[id]
		if pr == nil {
			return DepNode{Key: key, ID: id, Type: "Pull Request", Cat: "missing"}, nil
		}
		n := DepNode{Key: key, ID: id, Type: "Pull Request", Title: pr.Title, Assignee: pr.CreatedBy.DisplayName,
			URL: d.src.PRWebURL(pr.Repository.Name, id)}
		if strings.HasSuffix(pr.Repository.Name, ".wiki") {
			n.Type = "Wiki PR"
		}
		n.State, n.Cat = prState(*pr)
		return n, nil
	}
	id := keyID(key, '#')
	n := DepNode{Key: key, ID: id, URL: d.webBase + strconv.Itoa(id), Cat: "missing"}
	it := b.items[id]
	if it == nil {
		return n, nil
	}
	n.Type, n.Title, n.State, n.Assignee = it.Str("System.WorkItemType"), it.Str("System.Title"), it.Str(fState), it.Str("System.AssignedTo")
	n.CreatedBy = it.Str("System.CreatedBy")
	var err error
	n.Cat, err = d.itemCat(n.Type, n.State)
	return n, err
}

// prState names a pull request's state as the pull request tab does, and its category.
func prState(pr api.PullRequest) (state, cat string) {
	switch pr.Status {
	case "completed":
		return pr.Status, "done"
	case "abandoned":
		return pr.Status, "gone"
	}
	switch state = pullStatus(pr); state {
	case "draft":
		return state, "new"
	case "approved":
		return state, "resolved"
	}
	return state, "active"
}

// itemCat maps a state to the page's colors, the same way its cat() does, except
// that Removed is told apart from Closed.
func (d *depReader) itemCat(typ, state string) (string, error) {
	switch strings.ToLower(state) {
	case "closed":
		return "done", nil
	case "removed":
		return "gone", nil
	case "resolved":
		return "resolved", nil
	}
	d.mu.Lock()
	states, ok := d.states[typ]
	d.mu.Unlock()
	if !ok {
		var err error
		if states, err = d.src.ListTypeStates(typ); err != nil && !unreadable(err) { // a type of another project
			return "", err
		}
		d.mu.Lock()
		d.states[typ] = states
		d.mu.Unlock()
	}
	for _, s := range states {
		if strings.EqualFold(s.Name, state) {
			switch s.Category {
			case "Proposed":
				return "new", nil
			case "Resolved":
				return "resolved", nil
			case "Completed":
				return "done", nil
			case "Removed":
				return "gone", nil
			}
		}
	}
	return "active", nil
}

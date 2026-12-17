// Package web serves a local, single-user dashboard of the caller's work items:
// progress, a gantt chart, the open descendants of each epic, a burndown, my pull
// requests, the dependency tree of an item, and inline edits.
package web

import (
	"sort"
	"strings"
	"time"

	"github.com/rainhu/ado/internal/api"
)

// Source is the slice of the ADO client the dashboard needs.
type Source interface {
	MyWorkItemIDs(closedDays int) ([]int, error)
	DescendantIDs(rootIDs []int) ([]int, error)
	GetWorkItemsBatch(ids []int, fields []string) ([]api.RawItem, error)
	ListIterationNodes() ([]api.IterationNode, error)
	ListTypeStates(workItemType string) ([]api.TypeState, error)
	UpdateWorkItemFields(id int, ops []api.PatchOp) error
	HistorySource
	PullSource
	DepSource
}

const (
	fState      = "System.State"
	fRemaining  = "Microsoft.VSTS.Scheduling.RemainingWork"
	fHistory    = "System.History"
	fFixedDate  = "Custom.FixedDate"
	maxAncestry = 8
)

var boardFields = []string{
	"System.Id", "System.Title", fState, "System.WorkItemType", "System.Parent",
	"System.AssignedTo", "System.IterationPath", "System.Tags",
	"System.CreatedDate", "System.ChangedDate",
	"Microsoft.VSTS.Scheduling.StartDate", "Microsoft.VSTS.Scheduling.TargetDate",
	"Microsoft.VSTS.Common.ActivatedDate", "Microsoft.VSTS.Common.ResolvedDate",
	"Microsoft.VSTS.Common.ClosedDate",
	"Microsoft.VSTS.Scheduling.OriginalEstimate", fRemaining,
	"Microsoft.VSTS.Scheduling.CompletedWork", "Microsoft.VSTS.Scheduling.StoryPoints",
	"Microsoft.VSTS.Common.Priority",
}

// Item is one work item as the page sees it. Dates are YYYY-MM-DD or empty.
type Item struct {
	ID        int     `json:"id"`
	Type      string  `json:"type"`
	State     string  `json:"state"`
	Title     string  `json:"title"`
	Parent    int     `json:"parent,omitempty"`
	Assignee  string  `json:"assignee"`
	Mine      bool    `json:"mine"`
	Iteration string  `json:"iteration"`
	Tags      string  `json:"tags,omitempty"`
	Created   string  `json:"created,omitempty"`
	Changed   string  `json:"changed,omitempty"`
	Start     string  `json:"start,omitempty"`
	Target    string  `json:"target,omitempty"`
	Activated string  `json:"activated,omitempty"`
	Resolved  string  `json:"resolved,omitempty"`
	Closed    string  `json:"closed,omitempty"`
	Estimate  float64 `json:"estimate,omitempty"`
	Remaining float64 `json:"remaining,omitempty"`
	Completed float64 `json:"completed,omitempty"`
	Points    float64 `json:"points,omitempty"`
	Priority  float64 `json:"priority,omitempty"`
}

// Board is everything the page renders.
type Board struct {
	Me          string                     `json:"me"`
	WebBase     string                     `json:"webBase"` // + <id> opens the item in ADO
	GeneratedAt string                     `json:"generatedAt"`
	Today       string                     `json:"today"`
	ClosedDays  int                        `json:"closedDays"`
	Items       []Item                     `json:"items"`
	Epics       []int                      `json:"epics"` // open epics that are mine or hold my open work
	Iterations  []api.IterationNode        `json:"iterations"`
	States      map[string][]api.TypeState `json:"states"`
}

// IsClosed reports whether a state means "closed" (the page's notion of done).
func IsClosed(state string) bool {
	return strings.EqualFold(state, "Closed") || strings.EqualFold(state, "Removed")
}

func toItem(r api.RawItem) Item {
	d := func(name string) string {
		s := r.Str(name)
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.Local().Format("2006-01-02")
		}
		if len(s) >= 10 {
			return s[:10]
		}
		return ""
	}
	return Item{
		ID:        r.ID,
		Type:      r.Str("System.WorkItemType"),
		State:     r.Str(fState),
		Title:     r.Str("System.Title"),
		Parent:    int(r.Num("System.Parent")),
		Assignee:  r.Str("System.AssignedTo"),
		Iteration: r.Str("System.IterationPath"),
		Tags:      r.Str("System.Tags"),
		Created:   d("System.CreatedDate"),
		Changed:   d("System.ChangedDate"),
		Start:     d("Microsoft.VSTS.Scheduling.StartDate"),
		Target:    d("Microsoft.VSTS.Scheduling.TargetDate"),
		Activated: d("Microsoft.VSTS.Common.ActivatedDate"),
		Resolved:  d("Microsoft.VSTS.Common.ResolvedDate"),
		Closed:    d("Microsoft.VSTS.Common.ClosedDate"),
		Estimate:  r.Num("Microsoft.VSTS.Scheduling.OriginalEstimate"),
		Remaining: r.Num(fRemaining),
		Completed: r.Num("Microsoft.VSTS.Scheduling.CompletedWork"),
		Points:    r.Num("Microsoft.VSTS.Scheduling.StoryPoints"),
		Priority:  r.Num("Microsoft.VSTS.Common.Priority"),
	}
}

// BuildBoard collects my items (open, plus closed within closedDays), their
// ancestors, and every descendant of the open epics that are mine or that my
// open work rolls up to.
func BuildBoard(src Source, webBase string, closedDays int, now time.Time) (*Board, error) {
	mineIDs, err := src.MyWorkItemIDs(closedDays)
	if err != nil {
		return nil, err
	}
	items := map[int]*Item{}
	load := func(ids []int) error {
		var missing []int
		for _, id := range ids {
			if _, ok := items[id]; !ok && id > 0 {
				missing = append(missing, id)
				items[id] = nil // requested; stays nil if unreadable
			}
		}
		if len(missing) == 0 {
			return nil
		}
		raw, err := src.GetWorkItemsBatch(missing, boardFields)
		if err != nil {
			return err
		}
		for _, r := range raw {
			it := toItem(r)
			items[it.ID] = &it
		}
		return nil
	}
	if err := load(mineIDs); err != nil {
		return nil, err
	}

	me := ""
	for _, id := range mineIDs {
		if it := items[id]; it != nil {
			it.Mine = true
			me = it.Assignee
		}
	}

	// Ancestors, one level per round.
	for round := 0; round < maxAncestry; round++ {
		var parents []int
		for _, it := range items {
			if it != nil && it.Parent > 0 {
				if _, ok := items[it.Parent]; !ok {
					parents = append(parents, it.Parent)
				}
			}
		}
		if len(parents) == 0 {
			break
		}
		if err := load(parents); err != nil {
			return nil, err
		}
	}

	// Epics worth showing: open, and either mine or above my open work.
	epicSet := map[int]bool{}
	for _, it := range items {
		if it == nil || IsClosed(it.State) {
			continue
		}
		if it.Type == "Epic" && it.Mine {
			epicSet[it.ID] = true
		}
		if !it.Mine {
			continue
		}
		for p, hops := it.Parent, 0; p > 0 && hops < maxAncestry; hops++ {
			a := items[p]
			if a == nil {
				break
			}
			if a.Type == "Epic" && !IsClosed(a.State) {
				epicSet[a.ID] = true
			}
			p = a.Parent
		}
	}
	epics := make([]int, 0, len(epicSet))
	for id := range epicSet {
		epics = append(epics, id)
	}
	sort.Ints(epics)

	desc, err := src.DescendantIDs(epics)
	if err != nil {
		return nil, err
	}
	if err := load(desc); err != nil {
		return nil, err
	}

	b := &Board{
		Me:          me,
		WebBase:     webBase,
		GeneratedAt: now.Format(time.RFC3339),
		Today:       now.Format("2006-01-02"),
		ClosedDays:  closedDays,
		Epics:       epics,
		States:      map[string][]api.TypeState{},
	}
	for _, it := range items {
		if it == nil {
			continue
		}
		if me != "" && it.Assignee == me {
			it.Mine = true
		}
		b.Items = append(b.Items, *it)
		b.States[it.Type] = nil
	}
	sort.Slice(b.Items, func(i, j int) bool { return b.Items[i].ID < b.Items[j].ID })

	for typ := range b.States {
		st, err := src.ListTypeStates(typ)
		if err != nil {
			return nil, err
		}
		b.States[typ] = st
	}
	if b.Iterations, err = src.ListIterationNodes(); err != nil {
		return nil, err
	}
	return b, nil
}

// Change is an edit made on the page. Nil fields are left untouched.
type Change struct {
	State     *string  `json:"state"`
	Remaining *float64 `json:"remaining"`
	Comment   *string  `json:"comment"`
}

// Apply writes the change and returns the item as ADO now has it.
func Apply(src Source, id int, c Change, now time.Time) (*Item, error) {
	var ops []api.PatchOp
	if c.State != nil && *c.State != "" {
		ops = append(ops, api.PatchOp{Op: "add", Path: "/fields/" + fState, Value: *c.State})
	}
	// The process clears Remaining Work on Closed and rejects a value there.
	if c.Remaining != nil && !(c.State != nil && IsClosed(*c.State)) {
		ops = append(ops, api.PatchOp{Op: "add", Path: "/fields/" + fRemaining, Value: *c.Remaining})
	}
	if c.Comment != nil && strings.TrimSpace(*c.Comment) != "" {
		ops = append(ops, api.PatchOp{Op: "add", Path: "/fields/" + fHistory, Value: *c.Comment})
	}
	if len(ops) == 0 {
		return nil, errNothing
	}
	err := src.UpdateWorkItemFields(id, ops)
	// A Bug needs Custom.FixedDate to reach Resolved; fill in today and retry once.
	if err != nil && c.State != nil && strings.Contains(err.Error(), "FixedDate") {
		retry := append(ops[:len(ops):len(ops)], api.PatchOp{Op: "add", Path: "/fields/" + fFixedDate, Value: now.Format("2006-01-02")})
		err = src.UpdateWorkItemFields(id, retry)
	}
	if err != nil {
		return nil, err
	}
	raw, err := src.GetWorkItemsBatch([]int{id}, boardFields)
	if err != nil || len(raw) == 0 {
		return nil, errReadBack
	}
	it := toItem(raw[0])
	return &it, nil
}

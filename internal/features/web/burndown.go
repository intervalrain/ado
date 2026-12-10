package web

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rainhu/ado/internal/api"
)

// HistorySource is what the burndown needs on top of Source: who I am, which
// items ever sat in a sprint with me, and their revision history.
type HistorySource interface {
	MyIdentityID() (string, error)
	SprintItemIDs(iterationPath string) ([]int, error)
	ItemRevisions(id int) ([]api.RawItem, error)
	ListIterationNodes() ([]api.IterationNode, error)
}

var (
	errNoSprint      = errors.New("no such iteration")
	errNoSprintDates = errors.New("the iteration has no start / finish date")
)

const revisionFetchers = 10

// BurnDay is the sprint as it stood at the end of one day. Hours count only
// Task / Bug / Issue (a story's Remaining Work would count its tasks twice);
// item counts take stories too. Epics and Features are never sprint scope.
type BurnDay struct {
	Date      string  `json:"date"`
	Remaining float64 `json:"remaining"` // open hours
	Open      int     `json:"open"`      // items not Closed
	Total     int     `json:"total"`     // items in the sprint
	Unset     int     `json:"unset"`     // open Task / Bug / Issue with no Remaining Work
}

// BurnItem is one item that was mine in the sprint on at least one day.
type BurnItem struct {
	ID        int     `json:"id"`
	Type      string  `json:"type"`
	Title     string  `json:"title"`
	State     string  `json:"state"`
	Remaining float64 `json:"remaining,omitempty"`
	Added     string  `json:"added"`            // first day it counted
	Left      string  `json:"left,omitempty"`   // first day it no longer counted (moved, reassigned, removed)
	Closed    string  `json:"closed,omitempty"` // first day it counted as Closed
}

// Burndown is one sprint's daily history of my work in it.
type Burndown struct {
	Iteration string     `json:"iteration"`
	Name      string     `json:"name"`
	Start     string     `json:"start"`
	Finish    string     `json:"finish"`
	Today     string     `json:"today"`
	Days      []BurnDay  `json:"days"` // start .. min(finish, today)
	Items     []BurnItem `json:"items"`
}

func isLeafType(t string) bool { return t == "Task" || t == "Bug" || t == "Issue" }

func isContainerType(t string) bool { return t == "Epic" || t == "Feature" }

type revision struct {
	at  time.Time
	raw api.RawItem
}

// BuildBurndown replays every revision of the items that were ever mine in the
// iteration and takes a snapshot at the end of each sprint day (local time).
func BuildBurndown(src HistorySource, iterationPath string, now time.Time) (*Burndown, error) {
	nodes, err := src.ListIterationNodes()
	if err != nil {
		return nil, err
	}
	var node *api.IterationNode
	for i := range nodes {
		if strings.EqualFold(nodes[i].Path, iterationPath) {
			node = &nodes[i]
			break
		}
	}
	if node == nil {
		return nil, errNoSprint
	}
	loc := now.Location()
	start, err1 := time.ParseInLocation("2006-01-02", node.Start, loc)
	finish, err2 := time.ParseInLocation("2006-01-02", node.Finish, loc)
	if err1 != nil || err2 != nil {
		return nil, errNoSprintDates
	}

	me, err := src.MyIdentityID()
	if err != nil {
		return nil, err
	}
	ids, err := src.SprintItemIDs(node.Path)
	if err != nil {
		return nil, err
	}
	history, err := fetchRevisions(src, ids)
	if err != nil {
		return nil, err
	}

	bd := &Burndown{Iteration: node.Path, Name: node.Name, Start: node.Start, Finish: node.Finish, Today: now.Format("2006-01-02")}
	inScope := func(r api.RawItem) bool {
		return strings.EqualFold(r.Str("System.IterationPath"), node.Path) &&
			strings.EqualFold(r.IdentityID("System.AssignedTo"), me) &&
			!strings.EqualFold(r.Str(fState), "Removed") &&
			!isContainerType(r.Str("System.WorkItemType"))
	}

	items := map[int]*BurnItem{}
	cursor := make([]int, len(ids)) // per item: revisions already applied
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for day := start; !day.After(finish) && !day.After(today); day = day.AddDate(0, 0, 1) {
		cutoff := day.AddDate(0, 0, 1)
		date := day.Format("2006-01-02")
		point := BurnDay{Date: date}
		for k, id := range ids {
			revs := history[id]
			for cursor[k] < len(revs) && revs[cursor[k]].at.Before(cutoff) {
				cursor[k]++
			}
			counted := cursor[k] > 0 && inScope(revs[cursor[k]-1].raw)
			it := items[id]
			if !counted {
				if it != nil && it.Left == "" {
					it.Left = date
				}
				continue
			}
			r := revs[cursor[k]-1].raw
			if it == nil {
				it = &BurnItem{ID: id, Added: date}
				items[id] = it
			}
			it.Left = "" // back in scope
			typ := r.Str("System.WorkItemType")
			point.Total++
			if IsClosed(r.Str(fState)) {
				if it.Closed == "" {
					it.Closed = date
				}
				continue
			}
			it.Closed = "" // reopened
			point.Open++
			if isLeafType(typ) {
				rem := r.Num(fRemaining)
				point.Remaining += rem
				if rem == 0 {
					point.Unset++
				}
			}
		}
		bd.Days = append(bd.Days, point)
	}

	for id, it := range items {
		revs := history[id]
		last := revs[len(revs)-1].raw
		it.Type = last.Str("System.WorkItemType")
		it.Title = last.Str("System.Title")
		it.State = last.Str(fState)
		it.Remaining = last.Num(fRemaining)
		bd.Items = append(bd.Items, *it)
	}
	sort.Slice(bd.Items, func(i, j int) bool {
		a, b := bd.Items[i], bd.Items[j]
		if (a.Left == "") != (b.Left == "") {
			return a.Left == "" // still in the sprint first
		}
		if a.Added != b.Added {
			return a.Added < b.Added
		}
		return a.ID < b.ID
	})
	return bd, nil
}

// fetchRevisions reads every item's history a few at a time, each sorted by time.
func fetchRevisions(src HistorySource, ids []int) (map[int][]revision, error) {
	out := make(map[int][]revision, len(ids))
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
	)
	sem := make(chan struct{}, revisionFetchers)
	for _, id := range ids {
		wg.Add(1)
		sem <- struct{}{}
		go func(id int) {
			defer wg.Done()
			defer func() { <-sem }()
			raw, err := src.ItemRevisions(id)
			revs := make([]revision, 0, len(raw))
			for _, r := range raw {
				at, perr := time.Parse(time.RFC3339, r.Str("System.ChangedDate"))
				if perr == nil {
					revs = append(revs, revision{at: at, raw: r})
				}
			}
			sort.SliceStable(revs, func(i, j int) bool { return revs[i].at.Before(revs[j].at) })
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			out[id] = revs
		}(id)
	}
	wg.Wait()
	return out, firstErr
}

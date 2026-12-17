package web

import (
	"sort"
	"strings"

	"github.com/rainhu/ado/internal/api"
)

// PullSource is what the pull request tab needs on top of Source.
type PullSource interface {
	MyIdentityID() (string, error)
	ListMyCreatedPullRequests() ([]api.PullRequest, error)
	ListMyReviewPullRequests() ([]api.PullRequest, error)
	PRWebURL(repoName string, prID int) string
}

// Groups of the pull request tab, by who has to act.
const (
	PullTodo  = "todo"  // published, I am a reviewer and have not voted
	PullMine  = "mine"  // I created it
	PullOther = "other" // I am a reviewer, but it is a draft or I already voted
)

// PullReviewer is one reviewer of a pull request and their vote.
type PullReviewer struct {
	Name     string `json:"name"`
	Vote     int    `json:"vote"`
	Required bool   `json:"required"`
}

// Pull is one active pull request as the page sees it.
type Pull struct {
	ID        int            `json:"id"`
	Title     string         `json:"title"`
	URL       string         `json:"url"`
	Repo      string         `json:"repo"`
	Source    string         `json:"source"`
	Target    string         `json:"target"`
	Author    string         `json:"author"`
	Created   string         `json:"created"` // YYYY-MM-DD
	Group     string         `json:"group"`
	Status    string         `json:"status"` // see pullStatus
	MyVote    int            `json:"myVote"`
	Required  bool           `json:"required"` // I am a required reviewer
	Reviewers []PullReviewer `json:"reviewers"`
}

// BuildPulls lists the active pull requests I created or review, oldest first
// within a group; those still waiting for my vote put required reviews first.
func BuildPulls(src PullSource) ([]Pull, error) {
	me, err := src.MyIdentityID()
	if err != nil {
		return nil, err
	}
	created, err := src.ListMyCreatedPullRequests()
	if err != nil {
		return nil, err
	}
	reviewing, err := src.ListMyReviewPullRequests()
	if err != nil {
		return nil, err
	}

	out := make([]Pull, 0, len(created)+len(reviewing))
	seen := map[int]bool{}
	for _, pr := range created {
		seen[pr.ID] = true
		p := toPull(src, pr, me)
		p.Group = PullMine
		out = append(out, p)
	}
	for _, pr := range reviewing {
		if seen[pr.ID] {
			continue
		}
		p := toPull(src, pr, me)
		p.Group = PullTodo
		if pr.IsDraft || p.MyVote != 0 {
			p.Group = PullOther
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Group != b.Group {
			return a.Group < b.Group // the page orders the groups itself
		}
		if a.Group == PullTodo && a.Required != b.Required {
			return a.Required
		}
		if a.Created != b.Created {
			return a.Created < b.Created
		}
		return a.ID < b.ID
	})
	return out, nil
}

func toPull(src PullSource, pr api.PullRequest, me string) Pull {
	p := Pull{
		ID:        pr.ID,
		Title:     pr.Title,
		URL:       src.PRWebURL(pr.Repository.Name, pr.ID),
		Repo:      pr.Repository.Name,
		Source:    strings.TrimPrefix(pr.SourceRefName, "refs/heads/"),
		Target:    strings.TrimPrefix(pr.TargetRefName, "refs/heads/"),
		Author:    pr.CreatedBy.DisplayName,
		Created:   pr.CreationDate.Local().Format("2006-01-02"),
		Status:    pullStatus(pr),
		Reviewers: make([]PullReviewer, 0, len(pr.Reviewers)),
	}
	for _, r := range pr.Reviewers {
		p.Reviewers = append(p.Reviewers, PullReviewer{Name: r.DisplayName, Vote: r.Vote, Required: r.IsRequired})
		if strings.EqualFold(r.ID, me) {
			p.MyVote, p.Required = r.Vote, r.IsRequired
		}
	}
	sort.SliceStable(p.Reviewers, func(i, j int) bool { return p.Reviewers[i].Required && !p.Reviewers[j].Required })
	return p
}

// pullStatus sums a pull request up as what blocks it most: draft, conflicts,
// rejected, waiting (for the author), pending (a vote is missing) or approved
// (someone approved and no required reviewer is missing). Branch policies such
// as builds are not read, so approved does not promise that it can be merged.
func pullStatus(pr api.PullRequest) string {
	var rejected, waiting, approved, missing bool
	for _, r := range pr.Reviewers {
		switch {
		case r.Vote == -10:
			rejected = true
		case r.Vote == -5:
			waiting = true
		case r.Vote >= 5:
			approved = true
		case r.IsRequired:
			missing = true
		}
	}
	switch {
	case pr.IsDraft:
		return "draft"
	case pr.MergeStatus == "conflicts":
		return "conflicts"
	case rejected:
		return "rejected"
	case waiting:
		return "waiting"
	case approved && !missing:
		return "approved"
	}
	return "pending"
}

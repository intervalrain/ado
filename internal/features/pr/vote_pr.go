package pr

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const VoteRequestName = "VotePR"

// ParseVote maps a vote name to the Azure DevOps vote value.
func ParseVote(s string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "approve":
		return 10, nil
	case "suggest", "approve-with-suggestions":
		return 5, nil
	case "reset", "none":
		return 0, nil
	case "wait", "wait-for-author":
		return -5, nil
	case "reject":
		return -10, nil
	}
	return 0, fmt.Errorf("unknown vote %q (approve, suggest, wait, reject, reset)", s)
}

// VotePRRequest casts the current user's vote on a PR, optionally posting a
// comment thread first. The PR is looked up by ID across the project.
type VotePRRequest struct {
	PRID    int
	Vote    int
	Comment string
}

func (r *VotePRRequest) RequestName() string { return VoteRequestName }

type VotePRHandler struct {
	client *api.Client
}

func NewVotePRHandler(client *api.Client) *VotePRHandler {
	return &VotePRHandler{client: client}
}

func (h *VotePRHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*VotePRRequest)
	if r.PRID <= 0 {
		return fmt.Errorf("invalid PR id %d", r.PRID)
	}
	p, err := h.client.GetPullRequest(r.PRID)
	if err != nil {
		return fmt.Errorf("get PR #%d: %w", r.PRID, err)
	}
	if p.Status != "active" {
		return fmt.Errorf("PR #%d is %s, not active", p.ID, p.Status)
	}
	me, err := h.client.ResolveMyIdentity()
	if err != nil {
		return fmt.Errorf("resolve my identity: %w", err)
	}
	required, name := false, me.DisplayName
	for _, rv := range p.Reviewers {
		if rv.ID == me.ID {
			required = rv.IsRequired
			if name == "" {
				name = rv.DisplayName
			}
		}
	}
	if name == "" {
		name = me.SignInAddress
	}
	if strings.TrimSpace(r.Comment) != "" {
		if _, err := h.client.CreatePRThread(p.Repository.ID, p.ID, r.Comment); err != nil {
			return fmt.Errorf("comment on PR #%d: %w", p.ID, err)
		}
	}
	if err := h.client.SetPRVote(p.Repository.ID, p.ID, me.ID, r.Vote, required); err != nil {
		return fmt.Errorf("vote on PR #%d: %w", p.ID, err)
	}
	label := api.PRReviewer{Vote: r.Vote}.VoteLabel()
	fmt.Fprintf(w, "Voted %q on PR #%d (%s) as %s\n%s\n",
		label, p.ID, p.Repository.Name, name, h.client.PRWebURL(p.Repository.Name, p.ID))
	if r.Vote == 10 && p.AutoCompleteSetBy != nil {
		fmt.Fprintln(w, "Note: auto-complete is set; the PR completes once every policy passes.")
	}
	return nil
}

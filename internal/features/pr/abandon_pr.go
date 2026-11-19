package pr

import (
	"context"
	"fmt"
	"io"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const AbandonRequestName = "AbandonPR"

// AbandonPRRequest abandons an active PR, looked up by ID across the project.
type AbandonPRRequest struct {
	PRID int
}

func (r *AbandonPRRequest) RequestName() string { return AbandonRequestName }

type AbandonPRHandler struct {
	client *api.Client
}

func NewAbandonPRHandler(client *api.Client) *AbandonPRHandler {
	return &AbandonPRHandler{client: client}
}

func (h *AbandonPRHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*AbandonPRRequest)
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
	if _, err := h.client.AbandonPullRequest(p.Repository.ID, p.ID); err != nil {
		return fmt.Errorf("abandon PR #%d: %w", p.ID, err)
	}
	fmt.Fprintf(w, "Abandoned PR #%d (%s): %s\n%s\n",
		p.ID, p.Repository.Name, p.Title, h.client.PRWebURL(p.Repository.Name, p.ID))
	return nil
}

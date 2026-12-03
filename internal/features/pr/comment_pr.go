package pr

import (
	"context"
	"fmt"
	"io"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const CommentRequestName = "CommentPR"

// CommentPRRequest posts one new comment thread on a pull request, or, with
// ThreadID, a reply in that existing thread. The PR is looked up by ID across
// the project, so it works from any directory. Resolve (with ThreadID) sets the
// thread to "fixed" after the reply, if any, is posted.
type CommentPRRequest struct {
	PRID     int
	ThreadID int
	Content  string
	Resolve  bool
}

func (r *CommentPRRequest) RequestName() string { return CommentRequestName }

type CommentPRHandler struct {
	client *api.Client
}

func NewCommentPRHandler(client *api.Client) *CommentPRHandler {
	return &CommentPRHandler{client: client}
}

func (h *CommentPRHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*CommentPRRequest)
	if r.PRID <= 0 {
		return fmt.Errorf("invalid PR id %d", r.PRID)
	}
	if r.Resolve && r.ThreadID <= 0 {
		return fmt.Errorf("--resolve needs --thread <id>")
	}
	p, err := h.client.GetPullRequest(r.PRID)
	if err != nil {
		return fmt.Errorf("get PR #%d: %w", r.PRID, err)
	}
	if r.ThreadID > 0 {
		if r.Content != "" {
			if _, err := h.client.ReplyPRThread(p.Repository.ID, p.ID, r.ThreadID, r.Content); err != nil {
				return fmt.Errorf("reply in thread %d of PR #%d: %w", r.ThreadID, r.PRID, err)
			}
			fmt.Fprintf(w, "Reply added to thread %d of PR #%d (%s)\n", r.ThreadID, p.ID, p.Repository.Name)
		}
		if r.Resolve {
			if err := h.client.SetPRThreadStatus(p.Repository.ID, p.ID, r.ThreadID, "fixed"); err != nil {
				return fmt.Errorf("resolve thread %d of PR #%d: %w", r.ThreadID, r.PRID, err)
			}
			fmt.Fprintf(w, "Thread %d of PR #%d resolved\n", r.ThreadID, p.ID)
		}
		fmt.Fprintf(w, "%s\n", h.client.PRWebURL(p.Repository.Name, p.ID))
		return nil
	}
	id, err := h.client.CreatePRThread(p.Repository.ID, p.ID, r.Content)
	if err != nil {
		return fmt.Errorf("comment on PR #%d: %w", r.PRID, err)
	}
	fmt.Fprintf(w, "Comment thread %d added to PR #%d (%s)\n%s\n",
		id, p.ID, p.Repository.Name, h.client.PRWebURL(p.Repository.Name, p.ID))
	return nil
}

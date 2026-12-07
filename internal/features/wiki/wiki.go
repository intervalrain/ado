// Package wiki reads and writes comments on Azure DevOps wiki pages.
package wiki

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
)

const (
	ListCommentsRequestName  = "ListWikiComments"
	AddCommentRequestName    = "AddWikiComment"
	DeleteCommentRequestName = "DeleteWikiComment"
)

type ListCommentsRequest struct {
	Wiki   string // empty: the project wiki
	PageID int
}

func (r *ListCommentsRequest) RequestName() string { return ListCommentsRequestName }

type AddCommentRequest struct {
	Wiki     string
	PageID   int
	Text     string
	ParentID int // > 0: reply under this comment
}

func (r *AddCommentRequest) RequestName() string { return AddCommentRequestName }

type ListCommentsHandler struct{ client *api.Client }

func NewListCommentsHandler(c *api.Client) *ListCommentsHandler {
	return &ListCommentsHandler{client: c}
}

func (h *ListCommentsHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*ListCommentsRequest)
	cs, err := h.client.ListWikiPageComments(wikiOr(h.client, r.Wiki), r.PageID)
	if err != nil {
		return fmt.Errorf("list comments of wiki page %d: %w", r.PageID, err)
	}
	Print(w, cs)
	return nil
}

type AddCommentHandler struct{ client *api.Client }

func NewAddCommentHandler(c *api.Client) *AddCommentHandler { return &AddCommentHandler{client: c} }

func (h *AddCommentHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*AddCommentRequest)
	id, err := h.client.AddWikiPageComment(wikiOr(h.client, r.Wiki), r.PageID, r.Text, r.ParentID)
	if err != nil {
		return fmt.Errorf("comment on wiki page %d: %w", r.PageID, err)
	}
	fmt.Fprintf(w, "Comment %d added to wiki page %d\n", id, r.PageID)
	return nil
}

func wikiOr(c *api.Client, wiki string) string {
	if wiki != "" {
		return wiki
	}
	return c.DefaultWikiID()
}

// Print writes comments in thread order; replies are indented under their parent.
func Print(w io.Writer, cs []api.WikiComment) {
	if len(cs) == 0 {
		fmt.Fprintln(w, "No comments.")
		return
	}
	for _, c := range cs {
		indent := ""
		if c.ParentID > 0 {
			indent = "    "
		}
		fmt.Fprintf(w, "%s#%d %s %s", indent, c.ID, c.CreatedBy.DisplayName, c.CreatedDate)
		if c.ParentID > 0 {
			fmt.Fprintf(w, " (reply to #%d)", c.ParentID)
		}
		fmt.Fprintln(w)
		for _, line := range strings.Split(strings.TrimRight(c.Text, "\n"), "\n") {
			fmt.Fprintf(w, "%s  %s\n", indent, line)
		}
		fmt.Fprintln(w)
	}
}

type DeleteCommentRequest struct {
	Wiki      string
	PageID    int
	CommentID int
}

func (r *DeleteCommentRequest) RequestName() string { return DeleteCommentRequestName }

type DeleteCommentHandler struct{ client *api.Client }

func NewDeleteCommentHandler(c *api.Client) *DeleteCommentHandler {
	return &DeleteCommentHandler{client: c}
}

func (h *DeleteCommentHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*DeleteCommentRequest)
	if err := h.client.DeleteWikiPageComment(wikiOr(h.client, r.Wiki), r.PageID, r.CommentID); err != nil {
		return fmt.Errorf("delete comment %d on wiki page %d: %w", r.CommentID, r.PageID, err)
	}
	fmt.Fprintf(w, "Comment %d deleted from wiki page %d\n", r.CommentID, r.PageID)
	return nil
}

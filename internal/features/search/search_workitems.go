package search

import (
	"context"
	"fmt"
	"io"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
	"github.com/rainhu/ado/internal/features/query"
)

const RequestName = "SearchWorkItems"

type SearchWorkItemsRequest struct {
	Criteria api.SearchCriteria
	Top      int
	JSON     bool
}

func (r *SearchWorkItemsRequest) RequestName() string { return RequestName }

type SearchWorkItemsHandler struct {
	client *api.Client
}

func NewSearchWorkItemsHandler(client *api.Client) *SearchWorkItemsHandler {
	return &SearchWorkItemsHandler{client: client}
}

func (h *SearchWorkItemsHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*SearchWorkItemsRequest)

	wiql, err := api.BuildSearchWIQL(r.Criteria)
	if err != nil {
		return err
	}
	result, err := h.client.RunWIQL(wiql, r.Top)
	if err != nil {
		return fmt.Errorf("search work items: %w", err)
	}
	return query.Render(h.client, result, r.JSON, w)
}

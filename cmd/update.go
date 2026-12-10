package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/features/update"
	"github.com/spf13/cobra"
)

var (
	updateTitle     string
	updateState     string
	updateType      string
	updateTags      string
	updateDesc      string
	updateRepro     string
	updateEstimate  float64
	updateRemaining float64
	updateAssign    string
	updateArea      string
	updateIteration string
	updateComment   string
	updateParent    int
	updateLinkPRs   []int
	updateLinkURLs  []string
	updatePreds     []int
	updateFields    []string
	updateJSON      bool
)

var updateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Update a work item: fields, assignee, area/iteration, parent link, comment",
	Long: `Update one or more fields of an existing work item.

Only the flags you pass are changed; everything else is left untouched.
Mirrors the inline-editable columns in the query TUI.

Examples:
  ado update 1234 --state Active
  ado update 1234 --title "New title" --est 4
  ado update 1234 --tags "frontend; urgent" --remaining 2
  ado update 1234 --parent 1200            # link under 1200 (replaces an existing parent)
  ado update 1234 --parent 0               # remove the parent link
  ado update 1234 --link-pr 9777           # bind PR 9777 to the work item
  ado update 1234 --link-url https://…/_wiki/wikis/…/SD-X   # link a spec page (Hyperlink)
  ado update 1235 --predecessor 1234       # 1234 must finish before 1235
  ado update 1234 --assign "dev@example.com" --iteration "Proj\Sprint 12"
  ado update 1234 --comment "Blocked on review"
  ado update 1234 --type issue --state Active  # change the type in place; a Bug's Repro Steps fill an empty Description
  ado update 1234 --state Resolved --field Custom.FixedDate=2026-01-01  # any field by reference name`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("invalid work item id %q", args[0])
		}

		req := &update.UpdateWorkItemRequest{ID: id, JSON: updateJSON}
		if cmd.Flags().Changed("title") {
			req.Title = &updateTitle
		}
		if cmd.Flags().Changed("state") {
			req.State = &updateState
		}
		if cmd.Flags().Changed("type") {
			wiType, err := resolveWorkItemType(updateType)
			if err != nil {
				return err
			}
			req.Type = &wiType
		}
		if cmd.Flags().Changed("tags") {
			req.Tags = &updateTags
		}
		if cmd.Flags().Changed("desc") {
			req.Description = &updateDesc
		}
		if cmd.Flags().Changed("repro") {
			req.ReproSteps = &updateRepro
		}
		if cmd.Flags().Changed("est") {
			req.Estimate = &updateEstimate
		}
		if cmd.Flags().Changed("remaining") {
			req.Remaining = &updateRemaining
		}
		if cmd.Flags().Changed("assign") {
			req.AssignedTo = &updateAssign
		}
		if cmd.Flags().Changed("area") {
			req.Area = &updateArea
		}
		if cmd.Flags().Changed("iteration") {
			req.Iteration = &updateIteration
		}
		if cmd.Flags().Changed("comment") {
			req.Comment = &updateComment
		}
		if len(updateFields) > 0 {
			req.Fields = map[string]string{}
			for _, kv := range updateFields {
				name, value, ok := strings.Cut(kv, "=")
				if !ok || strings.TrimSpace(name) == "" {
					return fmt.Errorf("invalid --field %q: want ReferenceName=value", kv)
				}
				req.Fields[strings.TrimSpace(name)] = value
			}
		}
		for _, id := range updateLinkPRs {
			if id <= 0 {
				return fmt.Errorf("invalid PR id %d", id)
			}
		}
		req.LinkPRs = updateLinkPRs
		for _, u := range updateLinkURLs {
			if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
				return fmt.Errorf("invalid --link-url %q: want an http(s) URL", u)
			}
		}
		req.LinkURLs = updateLinkURLs
		for _, id := range updatePreds {
			if id <= 0 {
				return fmt.Errorf("invalid predecessor id %d", id)
			}
		}
		req.Predecessors = updatePreds
		if cmd.Flags().Changed("parent") {
			if updateParent < 0 {
				return fmt.Errorf("invalid parent id %d", updateParent)
			}
			req.Parent = &updateParent
		}

		return mediator.Send(context.Background(), req, os.Stdout)
	},
}

func init() {
	updateCmd.Flags().StringVarP(&updateTitle, "title", "T", "", "new title")
	updateCmd.Flags().StringVarP(&updateState, "state", "s", "", "new state (e.g. New, Active, Closed)")
	updateCmd.Flags().StringVarP(&updateType, "type", "t", "", "change the work item type: task, bug, epic, feature, issue, user story (pair with --state valid for the new type)")
	updateCmd.Flags().StringVar(&updateTags, "tags", "", "tags (semicolon-separated; replaces existing)")
	updateCmd.Flags().StringVarP(&updateDesc, "desc", "d", "", "description (HTML or plain text; replaces existing)")
	updateCmd.Flags().StringVar(&updateRepro, "repro", "", "bug repro steps (HTML or plain text; replaces existing)")
	updateCmd.Flags().Float64VarP(&updateEstimate, "est", "e", 0, "original estimate (hours)")
	updateCmd.Flags().Float64Var(&updateRemaining, "remaining", 0, "remaining work (hours)")
	updateCmd.Flags().StringVarP(&updateAssign, "assign", "a", "", `assignee (display name or email; "" unassigns)`)
	updateCmd.Flags().StringVar(&updateArea, "area", "", "area path")
	updateCmd.Flags().StringVarP(&updateIteration, "iteration", "i", "", "iteration path (see also: ado move)")
	updateCmd.Flags().StringVarP(&updateComment, "comment", "c", "", "add a comment to the discussion")
	updateCmd.Flags().IntVarP(&updateParent, "parent", "p", 0, "parent work item ID (0 removes the parent link)")
	updateCmd.Flags().IntSliceVar(&updateLinkPRs, "link-pr", nil, "bind pull request(s) to the work item (repeatable or comma-separated)")
	updateCmd.Flags().StringSliceVar(&updateLinkURLs, "link-url", nil, "add web link(s), e.g. the SA / SD wiki page (repeatable or comma-separated)")
	updateCmd.Flags().IntSliceVar(&updatePreds, "predecessor", nil, "link predecessor work item(s) that must finish first (repeatable or comma-separated)")
	updateCmd.Flags().StringArrayVarP(&updateFields, "field", "f", nil, "set any field by reference name: Ref.Name=value (repeatable)")
	updateCmd.Flags().BoolVar(&updateJSON, "json", false, "output result as JSON")
	rootCmd.AddCommand(updateCmd)
}

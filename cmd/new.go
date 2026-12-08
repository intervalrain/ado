package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rainhu/ado/internal/features/create"
	"github.com/spf13/cobra"
)

var (
	newType     string
	newDesc     string
	newRepro    string
	newEstimate float64
	newTags     string
	newParent   int
)

var validTypes = map[string]string{
	"task":       "Task",
	"bug":        "Bug",
	"epic":       "Epic",
	"feature":    "Feature",
	"issue":      "Issue",
	"user story": "User Story",
	"userstory":  "User Story",
	"story":      "User Story",
}

var newCmd = &cobra.Command{
	Use:   "new <title>",
	Short: "Create a new work item",
	Long: `Create a new work item in Azure DevOps.

Examples:
  ado new "Fix login bug"
  ado new "Add feature" --type bug
  ado new "Remote command" --type feature --parent 44187
  ado new "Implement API" --desc "REST API for users" --est 8
  ado new "[DM] Wrong reason code" -t bug --repro "$(cat repro.html)"`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		title := strings.Join(args, " ")

		wiType, err := resolveWorkItemType(newType)
		if err != nil {
			return err
		}

		estimate := newEstimate
		if !cmd.Flags().Changed("est") {
			estimate = defaultEstimate(wiType)
		}

		req := &create.CreateWorkItemRequest{
			Title:       title,
			Type:        wiType,
			Description: newDesc,
			ReproSteps:  newRepro,
			Estimate:    estimate,
			Tags:        newTags,
			ParentID:    newParent,
		}
		return mediator.Send(context.Background(), req, os.Stdout)
	},
}

// resolveWorkItemType maps a case-insensitive CLI type to its Azure DevOps name.
func resolveWorkItemType(t string) (string, error) {
	if wiType, ok := validTypes[strings.ToLower(strings.TrimSpace(t))]; ok {
		return wiType, nil
	}
	return "", fmt.Errorf("invalid type %q, valid types: task, bug, epic, feature, issue, user story", t)
}

// defaultEstimate is the estimate a new item gets when --est is not given:
// 6 h for a Task, none for any other type (a story's size is its points).
func defaultEstimate(wiType string) float64 {
	if wiType == "Task" {
		return 6
	}
	return 0
}

func init() {
	newCmd.Flags().StringVarP(&newType, "type", "t", "task", "work item type: task, bug, epic, feature, issue, user story")
	newCmd.Flags().StringVarP(&newDesc, "desc", "d", "", "description")
	newCmd.Flags().StringVar(&newRepro, "repro", "", "repro steps (HTML or plain text); the field a Bug's form shows")
	newCmd.Flags().Float64VarP(&newEstimate, "est", "e", 0, "original estimate (hours), also sets remaining work (default 6 for a task, none otherwise)")
	newCmd.Flags().StringVar(&newTags, "tags", "", "tags (semicolon-separated)")
	newCmd.Flags().IntVarP(&newParent, "parent", "p", 0, "parent work item ID to link under")
	rootCmd.AddCommand(newCmd)
}

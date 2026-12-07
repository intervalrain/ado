package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/rainhu/ado/internal/features/tree"
	"github.com/spf13/cobra"
)

var (
	treeOpen bool
	treeJSON bool
)

var treeCmd = &cobra.Command{
	Use:   "tree <id>",
	Short: "Show a work item and all its descendants (Epic > Feature > Story > Task)",
	Long: `Walk a work item's child links down to the leaves and print the hierarchy
with each item's state, assignee and remaining work, then how many are still open.
Closed, Removed, Done, Resolved and Rejected count as finished.

Examples:
  ado tree 43038
  ado tree 43038 --open          # only unfinished items and the branches leading to them
  ado tree 43038 --open --json   # flat list with each item's ancestor path`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("invalid work item id %q", args[0])
		}
		return mediator.Send(context.Background(), &tree.TreeRequest{ID: id, Open: treeOpen, JSON: treeJSON}, os.Stdout)
	},
}

func init() {
	treeCmd.Flags().BoolVar(&treeOpen, "open", false, "only unfinished items and their ancestors")
	treeCmd.Flags().BoolVar(&treeJSON, "json", false, "output a flat JSON list with ancestor paths")
	rootCmd.AddCommand(treeCmd)
}

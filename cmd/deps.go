package cmd

import (
	"fmt"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/features/web"
	"github.com/spf13/cobra"
)

var (
	depsOpen bool
	depsJSON bool
)

var depsCmd = &cobra.Command{
	Use:   "deps <id | !prId>",
	Short: "Show everything upstream that blocks a work item or pull request",
	Long: `Walk upstream from a work item or a pull request and print what blocks it,
directly or not, as a tree rooted at it:

  - a work item is blocked by its Predecessor links, its children, the pull
    requests linked to it and the spec wiki pages it links to
  - a pull request (!123) is blocked by the predecessors of its work items
  - every blocker is walked the same way, to the end (cycles end, at most 600 nodes)

Each line shows <kind> = why the node blocks the one above it: predecessor,
child, pr, wiki or item (the PR's own work item). What the root blocks is left
out: see the dependency tab of ado web for both directions.

Examples:
  ado deps 43038
  ado deps 43038 --open          # hide finished items, merged/abandoned PRs, wiki pages
  ado deps '!10886' --open --json   # nodes with depth and the keys they block`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client := api.NewClient(cfg)
		webBase := fmt.Sprintf("%s/%s/_workitems/edit/", client.BaseURL(), client.Project())
		g, err := web.Upstream(client, webBase, args[0])
		if err != nil {
			return err
		}
		if depsJSON {
			return g.WriteJSON(cmd.OutOrStdout(), depsOpen)
		}
		g.WriteTree(cmd.OutOrStdout(), depsOpen)
		return nil
	},
}

func init() {
	depsCmd.Flags().BoolVar(&depsOpen, "open", false, "hide finished blockers and what is behind them")
	depsCmd.Flags().BoolVar(&depsJSON, "json", false, "output the nodes with depth and blocked keys as JSON")
	rootCmd.AddCommand(depsCmd)
}

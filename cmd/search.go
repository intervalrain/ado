package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/features/search"
	"github.com/spf13/cobra"
)

var (
	searchTypes  []string
	searchStates []string
	searchTags   []string
	searchMine   bool
	searchSince  string
	searchTop    int
	searchJSON   bool
)

var searchCmd = &cobra.Command{
	Use:   "search [term...]",
	Short: "Find work items across the project by title or tag",
	Long: `Find work items across the whole project, not only the ones in your saved
queries. Each term matches the title or the tags (case-insensitive substring);
several terms are ORed. Filters are ANDed. Newest change first.

Examples:
  ado search sensorId "FP-113"
  ado search "data type" -t story,feature --since 2026-09-01
  ado search --tag ROS2-Bridge -t story -s New,Active
  ado search shadow --mine --json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		types, err := resolveSearchTypes(searchTypes)
		if err != nil {
			return err
		}
		if searchTop < 1 {
			return fmt.Errorf("--top must be at least 1")
		}
		req := &search.SearchWorkItemsRequest{
			Criteria: api.SearchCriteria{
				Terms:  args,
				Types:  types,
				States: searchStates,
				Tags:   searchTags,
				Mine:   searchMine,
				Since:  searchSince,
			},
			Top:  searchTop,
			JSON: searchJSON,
		}
		return mediator.Send(context.Background(), req, os.Stdout)
	},
}

// resolveSearchTypes maps each -t value (repeatable, comma-separated) to its
// ADO type name, accepting the same aliases as `ado new -t`.
func resolveSearchTypes(vals []string) ([]string, error) {
	var out []string
	for _, v := range vals {
		for _, t := range strings.Split(v, ",") {
			if strings.TrimSpace(t) == "" {
				continue
			}
			wiType, err := resolveWorkItemType(t)
			if err != nil {
				return nil, err
			}
			out = append(out, wiType)
		}
	}
	return out, nil
}

func init() {
	searchCmd.Flags().StringSliceVarP(&searchTypes, "type", "t", nil, "work item types, e.g. story,feature (same names as ado new)")
	searchCmd.Flags().StringSliceVarP(&searchStates, "state", "s", nil, "states, e.g. New,Active")
	searchCmd.Flags().StringArrayVar(&searchTags, "tag", nil, "require this tag (repeatable)")
	searchCmd.Flags().BoolVar(&searchMine, "mine", false, "only items assigned to me")
	searchCmd.Flags().StringVar(&searchSince, "since", "", "created on or after YYYY-MM-DD")
	searchCmd.Flags().IntVar(&searchTop, "top", 50, "maximum number of results")
	searchCmd.Flags().BoolVar(&searchJSON, "json", false, "output work items as JSON")
	rootCmd.AddCommand(searchCmd)
}

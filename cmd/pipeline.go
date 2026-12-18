package cmd

import (
	"context"
	"os"

	"github.com/rainhu/ado/internal/features/pipeline"
	"github.com/spf13/cobra"
)

var (
	pipelineDefID int
	pipelineTop   int
	pipelineRun   string
	pipelineFail  int
)

var pipelineCmd = &cobra.Command{
	Use:   "pipeline",
	Short: "List pipeline definitions and their latest builds",
	Long: `Without flags: list all pipeline definitions with their latest build status.
With -i: show recent builds for a specific pipeline definition.
With -i and --run: queue a run of that pipeline on a branch (its parameter defaults apply).
With --failures: show the failed stages, jobs and tasks of a build and their errors.

Examples:
  ado pipeline
  ado pipeline -i 42
  ado pipeline -i 42 -t 10
  ado pipeline -i 42 --run release/v1.3.0
  ado pipeline --failures 40136`,
	RunE: func(cmd *cobra.Command, args []string) error {
		req := &pipeline.ListPipelinesRequest{
			DefinitionID: pipelineDefID,
			Top:          pipelineTop,
			RunBranch:    pipelineRun,
			FailuresOf:   pipelineFail,
		}
		return mediator.Send(context.Background(), req, os.Stdout)
	},
}

func init() {
	pipelineCmd.Flags().IntVarP(&pipelineDefID, "id", "i", 0, "pipeline definition ID (show recent builds)")
	pipelineCmd.Flags().IntVarP(&pipelineTop, "top", "t", 5, "number of recent builds to show (used with -i)")
	pipelineCmd.Flags().StringVar(&pipelineRun, "run", "", "queue a run on this branch or ref (needs -i)")
	pipelineCmd.Flags().IntVar(&pipelineFail, "failures", 0, "show why this build (its number) failed")
	rootCmd.AddCommand(pipelineCmd)
}

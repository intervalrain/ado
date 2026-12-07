package cmd

import (
	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/behaviors"
	"github.com/rainhu/ado/internal/config"
	"github.com/rainhu/ado/internal/cqrs"
	"github.com/rainhu/ado/internal/features/create"
	"github.com/rainhu/ado/internal/features/move"
	"github.com/rainhu/ado/internal/features/pipeline"
	"github.com/rainhu/ado/internal/features/pr"
	"github.com/rainhu/ado/internal/features/query"
	"github.com/rainhu/ado/internal/features/remove"
	"github.com/rainhu/ado/internal/features/search"
	"github.com/rainhu/ado/internal/features/show"
	"github.com/rainhu/ado/internal/features/summary"
	"github.com/rainhu/ado/internal/features/tree"
	"github.com/rainhu/ado/internal/features/update"
	"github.com/rainhu/ado/internal/features/wiki"
	"github.com/rainhu/ado/internal/llm"
	"github.com/spf13/cobra"
)

var (
	mediator  *cqrs.Mediator
	cfg       *config.Config
	llmClient llm.Client
)

var rootCmd = &cobra.Command{
	Use:   "ado",
	Short: "Azure DevOps CLI tool",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		var err error
		cfg, err = config.Load()
		if err != nil {
			return err
		}

		// TUI and model management can start without org/pat — TUI has its
		// own Settings screen; `ado model ...` only touches profile files.
		if !skipValidate(cmd) {
			if err := cfg.Validate(); err != nil {
				return err
			}
		}

		client := api.NewClient(cfg)
		mediator = cqrs.NewMediator()

		// Register behaviors (pipeline)
		mediator.Use(&behaviors.LoggingBehavior{})

		// Register handlers
		mediator.Register(query.RequestName, query.NewGetQueryHandler(client))
		mediator.Register(create.RequestName, create.NewCreateWorkItemHandler(client))
		mediator.Register(update.RequestName, update.NewUpdateWorkItemHandler(client))
		mediator.Register(move.RequestName, move.NewMoveWorkItemHandler(client))
		mediator.Register(remove.RequestName, remove.NewRemoveWorkItemHandler(client))
		mediator.Register(show.RequestName, show.NewShowWorkItemHandler(client))
		mediator.Register(search.RequestName, search.NewSearchWorkItemsHandler(client))
		mediator.Register(tree.RequestName, tree.NewTreeHandler(client))
		mediator.Register(pr.ListRequestName, pr.NewListMyPRsHandler(client))
		mediator.Register(pr.CreateRequestName, pr.NewCreatePRHandler(client))
		mediator.Register(pr.UpdateRequestName, pr.NewUpdatePRHandler(client))
		mediator.Register(pr.ShowRequestName, pr.NewShowPRHandler(client))
		mediator.Register(pr.CommentRequestName, pr.NewCommentPRHandler(client))
		mediator.Register(pr.VoteRequestName, pr.NewVotePRHandler(client))
		mediator.Register(pr.AbandonRequestName, pr.NewAbandonPRHandler(client))
		mediator.Register(pipeline.ListRequestName, pipeline.NewListPipelinesHandler(client))
		mediator.Register(wiki.ListCommentsRequestName, wiki.NewListCommentsHandler(client))
		mediator.Register(wiki.AddCommentRequestName, wiki.NewAddCommentHandler(client))
		mediator.Register(wiki.DeleteCommentRequestName, wiki.NewDeleteCommentHandler(client))

		// LLM client (non-fatal if API key missing)
		apiKey := cfg.LLM.ResolvedAPIKey()
		if apiKey != "" {
			llmClient, _ = llm.New(llm.Config{
				Provider:  cfg.LLM.Provider,
				Model:     cfg.LLM.Model,
				APIKey:    apiKey,
				BaseURL:   cfg.LLM.BaseURL,
				MaxTokens: cfg.LLM.MaxTokens,
			})
		}
		mediator.Register(summary.GenerateRequestName, summary.NewGenerateSummaryHandler(client, llmClient, cfg))
		mediator.Register(summary.ResolveRequestName, summary.NewResolveSummaryItemsHandler(client))

		return nil
	},
}

func Execute() error {
	return rootCmd.Execute()
}

// skipValidate returns true for commands that don't need ADO credentials
// (TUI has an in-app Settings screen; `ado model ...` only edits profiles).
func skipValidate(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "tui", "model", "models", "commits":
			return true
		}
	}
	return false
}

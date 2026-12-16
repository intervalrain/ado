package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/features/pr"
	"github.com/spf13/cobra"
)

var (
	prBranch       string
	prDesc         string
	prReviewer     string
	prOptional     string
	prAutoComplete bool
	prDraft        bool

	prAssigned bool
	prCreated  bool
	prRequired bool
	prRepo     string

	prUpdate  int
	prTitle   string
	prPublish bool

	prShow int
	prJSON bool

	prComment int
	prThread  int
	prResolve bool

	prAbandon int

	prVote   int
	prVoteAs string
)

var prCmd = &cobra.Command{
	Use:   "pr [title]",
	Short: "List pull requests, or create a new one",
	Long: `Without arguments: list active PRs. By default lists PRs where you are a
required reviewer; use a category flag to change the set:
  --required   PRs where you are a required reviewer (default)
  --assigned   PRs where you are any reviewer
  --created    PRs you created
  --repo NAME  active PRs in a specific repository

With a title: create a new PR from the current branch.

With --show <id>: print one PR in full — status, branches, reviewers and
their votes, linked work items and the description. Works from any directory.

With --comment <id>: add one comment thread (markdown, from -d) to a PR.
@<Display.Name> in -d tags that person.
Works from any directory.

With --vote <id> --as <vote>: cast your vote on a PR (approve, suggest,
wait, reject, reset); -d also posts a comment thread first. Approving a PR
with auto-complete set lets it complete. Works from any directory.

With --abandon <id>: abandon an active PR. Works from any directory.

With --update <id>: edit an existing PR in the current repo. Only the fields you
pass are changed, so updating a description leaves the title alone.

Examples:
  ado pr
  ado pr --created
  ado pr --assigned
  ado pr --repo my-service
  ado pr --show 7308
  ado pr --show 7308 --json
  ado pr "Add login feature" -n main -r "John Doe" -o "Jane Doe" --auto-complete
  ado pr "Fix bug" -d "Fixes issue #123"
  ado pr "Fix bug" -d "Fixes issue #123" --draft
  ado pr --comment 7308 -d "$(cat review.md)"
  ado pr --comment 7308 --thread 40033 -d "Fixed in abc123."   # reply in a thread
  ado pr --comment 7308 --thread 40033 -d "Fixed." --resolve   # reply and resolve it
  ado pr --vote 7308 --as approve
  ado pr --vote 7308 --as wait -d "$(cat review.md)"
  ado pr --abandon 7308
  ado pr --update 7308 -d "$(cat pr.md)"
  ado pr --update 7308 --title "fix(api): new title"
  ado pr --update 7308 --publish                    # draft -> active, reviewers notified
  ado pr --update 7308 -r "Jane Doe" -o "John Roe"   # add reviewers
  ado pr --update 7308 -n develop                   # retarget (e.g. a stacked PR)`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if prAbandon > 0 {
			if prVote > 0 || prComment > 0 || prShow > 0 || prUpdate > 0 || len(args) > 0 {
				return fmt.Errorf("--abandon cannot be combined with --vote, --comment, --show, --update or a title")
			}
			return mediator.Send(context.Background(), &pr.AbandonPRRequest{PRID: prAbandon}, os.Stdout)
		}
		if prVote > 0 {
			if prComment > 0 || prShow > 0 || prUpdate > 0 || len(args) > 0 {
				return fmt.Errorf("--vote cannot be combined with --comment, --show, --update or a title")
			}
			vote, err := pr.ParseVote(prVoteAs)
			if err != nil {
				return err
			}
			req := &pr.VotePRRequest{PRID: prVote, Vote: vote, Comment: prDesc}
			return mediator.Send(context.Background(), req, os.Stdout)
		}
		if prVoteAs != "" {
			return fmt.Errorf("--as is only used with --vote")
		}
		if prThread > 0 && prComment <= 0 {
			return fmt.Errorf("--thread is only used with --comment")
		}
		if prResolve && (prComment <= 0 || prThread <= 0) {
			return fmt.Errorf("--resolve is only used with --comment <pr> --thread <id>")
		}
		if prComment > 0 {
			if prShow > 0 || prUpdate > 0 || len(args) > 0 {
				return fmt.Errorf("--comment cannot be combined with --show, --update or a title")
			}
			if prDesc == "" && !prResolve {
				return fmt.Errorf("--comment needs the comment text in -d")
			}
			req := &pr.CommentPRRequest{PRID: prComment, ThreadID: prThread, Content: prDesc, Resolve: prResolve}
			return mediator.Send(context.Background(), req, os.Stdout)
		}
		if prShow > 0 {
			if prUpdate > 0 || len(args) > 0 {
				return fmt.Errorf("--show cannot be combined with --update or a title")
			}
			req := &pr.ShowPRRequest{PRID: prShow, JSON: prJSON}
			return mediator.Send(context.Background(), req, os.Stdout)
		}
		if prJSON {
			return fmt.Errorf("--json is only supported with --show")
		}

		if prUpdate > 0 {
			title := prTitle
			if title == "" && len(args) > 0 {
				title = args[0]
			}
			req := &pr.UpdatePRRequest{
				PRID:         prUpdate,
				Title:        title,
				Description:  prDesc,
				Reviewer:     prReviewer,
				OptReviewer:  prOptional,
				TargetBranch: prBranch,
				Publish:      prPublish,
			}
			return mediator.Send(context.Background(), req, os.Stdout)
		}
		if prPublish {
			return fmt.Errorf("--publish is only supported with --update")
		}

		if len(args) == 0 {
			req := &pr.ListMyPRsRequest{Category: prListCategory()}
			if req.Category == pr.PRRepo {
				req.RepoName = prRepo
			}
			return mediator.Send(context.Background(), req, os.Stdout)
		}

		if err := checkPRTitle(args); err != nil {
			return err
		}
		req := &pr.CreatePRRequest{
			Title:        args[0],
			TargetBranch: prBranch,
			Description:  prDesc,
			Reviewer:     prReviewer,
			OptReviewer:  prOptional,
			AutoComplete: prAutoComplete,
			Draft:        prDraft,
		}
		return mediator.Send(context.Background(), req, os.Stdout)
	},
}

// prReadActions are bare words that name a read action. As the whole title of
// a new PR they are almost certainly a mistyped subcommand ("ado pr show 7308"
// for "ado pr --show 7308"), so creating a PR would be the wrong side effect.
var prReadActions = map[string]bool{
	"show": true, "list": true, "view": true, "get": true, "status": true, "ls": true,
}

// checkPRTitle refuses a PR title that is a single bare read-action word,
// before any git push or API call. Multi-word titles are always accepted.
func checkPRTitle(args []string) error {
	if len(args) == 0 {
		return nil
	}
	word := strings.ToLower(strings.TrimSpace(args[0]))
	if !prReadActions[word] {
		return nil
	}
	hint := "ado pr --show <id>"
	if len(args) > 1 {
		if id, err := strconv.Atoi(strings.TrimSpace(args[1])); err == nil && id > 0 {
			hint = fmt.Sprintf("ado pr --show %d", id)
		}
	} else if word == "list" || word == "ls" || word == "status" {
		hint = "ado pr"
	}
	return fmt.Errorf("%q looks like a command, not a PR title; did you mean: %s?", strings.TrimSpace(args[0]), hint)
}

// prListCategory resolves the listing category from the mutually-exclusive
// category flags. Precedence: --repo > --created > --assigned > --required.
func prListCategory() pr.PRCategory {
	switch {
	case prRepo != "":
		return pr.PRRepo
	case prCreated:
		return pr.PRCreated
	case prAssigned:
		return pr.PRAssigned
	default:
		return pr.PRRequired
	}
}

func init() {
	prCmd.Flags().StringVarP(&prBranch, "branch", "n", "", "target branch (default: repo default branch)")
	prCmd.Flags().StringVarP(&prDesc, "desc", "d", "", "PR description")
	prCmd.Flags().StringVarP(&prReviewer, "reviewer", "r", "", "required reviewer (display name or email)")
	prCmd.Flags().StringVarP(&prOptional, "optional", "o", "", "optional reviewer (display name or email)")
	prCmd.Flags().BoolVar(&prAutoComplete, "auto-complete", false, "set auto-complete (squash merge, delete source branch)")
	prCmd.Flags().BoolVar(&prDraft, "draft", false, "create the PR as a draft (no reviewer is notified until it is published)")
	prCmd.Flags().IntVar(&prUpdate, "update", 0, "update the PR with this ID instead of creating one")
	prCmd.Flags().StringVar(&prTitle, "title", "", "new title, used with --update")
	prCmd.Flags().BoolVar(&prPublish, "publish", false, "publish a draft PR (notifies its reviewers), used with --update")
	prCmd.Flags().IntVar(&prShow, "show", 0, "show full details of the PR with this ID")
	prCmd.Flags().IntVar(&prComment, "comment", 0, "add a comment thread (text from -d) to the PR with this ID")
	prCmd.Flags().IntVar(&prThread, "thread", 0, "with --comment: reply in this existing thread instead of opening a new one")
	prCmd.Flags().BoolVar(&prResolve, "resolve", false, "with --comment --thread: set the thread to fixed (after the reply in -d, if any)")
	prCmd.Flags().IntVar(&prAbandon, "abandon", 0, "abandon the active PR with this ID")
	prCmd.Flags().IntVar(&prVote, "vote", 0, "cast your vote on the PR with this ID (with --as)")
	prCmd.Flags().StringVar(&prVoteAs, "as", "", "vote for --vote: approve, suggest, wait, reject, reset")
	prCmd.Flags().BoolVar(&prJSON, "json", false, "output as JSON, used with --show")

	// Listing category flags (no args).
	prCmd.Flags().BoolVar(&prAssigned, "assigned", false, "list PRs where you are any reviewer")
	prCmd.Flags().BoolVar(&prCreated, "created", false, "list PRs you created")
	prCmd.Flags().BoolVar(&prRequired, "required", false, "list PRs where you are a required reviewer (default)")
	prCmd.Flags().StringVar(&prRepo, "repo", "", "list active PRs in the named repository")
	rootCmd.AddCommand(prCmd)
}

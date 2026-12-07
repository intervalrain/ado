package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/rainhu/ado/internal/features/wiki"
	"github.com/spf13/cobra"
)

var (
	wikiName     string
	wikiText     string
	wikiTextFile string
	wikiReplyTo  int
	wikiDelete   int
)

var wikiCmd = &cobra.Command{
	Use:   "wiki",
	Short: "Read and add comments on wiki pages",
	Long: `Comments on Azure DevOps wiki pages. A page is named by its ID, the number in
its URL (.../_wiki/wikis/<wiki>/<page id>/<title>). The wiki defaults to the
project wiki (<project, spaces as dashes>.wiki); use --wiki for another.

Examples:
  ado wiki comments 24927
  ado wiki comment 24927 -f review.md               # new top-level comment
  ado wiki comment 24927 --reply 1234 -d "Fixed."   # reply under comment 1234
  ado wiki comment 24927 --delete 1235              # delete comment 1235`,
}

var wikiCommentsCmd = &cobra.Command{
	Use:   "comments <page id>",
	Short: "List a wiki page's comments, replies under their parent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := pageID(args[0])
		if err != nil {
			return err
		}
		return mediator.Send(context.Background(), &wiki.ListCommentsRequest{Wiki: wikiName, PageID: id}, os.Stdout)
	},
}

var wikiCommentCmd = &cobra.Command{
	Use:   "comment <page id>",
	Short: "Add a markdown comment to a wiki page (text from -d or -f), or delete one with --delete",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := pageID(args[0])
		if err != nil {
			return err
		}
		if wikiDelete > 0 {
			if wikiText != "" || wikiTextFile != "" || wikiReplyTo > 0 {
				return fmt.Errorf("--delete takes no text and no --reply")
			}
			return mediator.Send(context.Background(),
				&wiki.DeleteCommentRequest{Wiki: wikiName, PageID: id, CommentID: wikiDelete}, os.Stdout)
		}
		text := wikiText
		if wikiTextFile != "" {
			if text != "" {
				return fmt.Errorf("use -d or -f, not both")
			}
			b, err := os.ReadFile(wikiTextFile)
			if err != nil {
				return fmt.Errorf("read comment file: %w", err)
			}
			text = string(b)
		}
		return mediator.Send(context.Background(),
			&wiki.AddCommentRequest{Wiki: wikiName, PageID: id, Text: text, ParentID: wikiReplyTo}, os.Stdout)
	},
}

func pageID(s string) (int, error) {
	id, err := strconv.Atoi(s)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid wiki page id %q", s)
	}
	return id, nil
}

func init() {
	wikiCmd.PersistentFlags().StringVar(&wikiName, "wiki", "", "wiki identifier (default: the project wiki)")
	wikiCommentCmd.Flags().StringVarP(&wikiText, "desc", "d", "", "comment text (markdown)")
	wikiCommentCmd.Flags().StringVarP(&wikiTextFile, "file", "f", "", "read the comment text (markdown) from this file")
	wikiCommentCmd.Flags().IntVar(&wikiReplyTo, "reply", 0, "reply under this comment ID instead of adding a top-level comment")
	wikiCommentCmd.Flags().IntVar(&wikiDelete, "delete", 0, "delete this comment ID instead of adding one")
	wikiCmd.AddCommand(wikiCommentsCmd, wikiCommentCmd)
	rootCmd.AddCommand(wikiCmd)
}

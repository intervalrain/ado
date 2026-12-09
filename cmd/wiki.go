package cmd

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rainhu/ado/internal/api"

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
its URL (.../_wiki/wikis/<wiki>/<page id>/<title>), or by its path: the page
path ("/Weekly Meeting/...") or its file in the wiki's git checkout. The wiki defaults to the
project wiki (<project, spaces as dashes>.wiki); use --wiki for another.

Examples:
  ado wiki comments 24927
  ado wiki comments "Weekly-Meeting/IoT-Bus/Rain-Hu/2026%2D12%2D09-Weekly-Meeting.md"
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

// pageID takes a page ID, or a page path: either the page path itself
// ("/Weekly Meeting/...") or a file of the wiki's git checkout ("...%2D....md").
func pageID(s string) (int, error) {
	if id, err := strconv.Atoi(s); err == nil {
		if id <= 0 {
			return 0, fmt.Errorf("invalid wiki page id %q", s)
		}
		return id, nil
	}
	path := s
	if strings.HasSuffix(s, ".md") || strings.Contains(s, "%2D") || !strings.Contains(s, " ") {
		path = api.WikiPagePathFromFile(s)
	}
	client := api.NewClient(cfg)
	w := wikiName
	if w == "" {
		w = client.DefaultWikiID()
	}
	return client.WikiPageIDByPath(w, path)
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

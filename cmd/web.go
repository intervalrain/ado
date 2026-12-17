package cmd

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/features/web"
	"github.com/spf13/cobra"
)

var (
	webPort   int
	webDays   int
	webNoOpen bool
)

var webCmd = &cobra.Command{
	Use:   "web",
	Short: "Open a local dashboard of my work items: progress, gantt, open items per epic, burndown, pull requests, dependency tree, inline edits",
	Long: `Serve a single-user dashboard on 127.0.0.1 and open it in the browser:

  - my progress: this sprint, open / active / overdue, remaining hours
  - my gantt chart, grouped Epic > Feature > Story > Task
  - for each of my epics, the descendants that are not Closed
  - a burndown of my remaining work in a sprint, replayed from item history
  - active pull requests: waiting for my review, created by me, already voted
  - the dependency tree of a work item or pull request: what blocks it, what it blocks
  - change an item's state or remaining work right on the page

The page talks only to this process, which holds the PAT; nothing is exposed
beyond the loopback interface. Stop it with Ctrl-C.

Examples:
  ado web
  ado web --port 7500 --days 30 --no-open`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := api.NewClient(cfg)
		webBase := fmt.Sprintf("%s/%s/_workitems/edit/", client.BaseURL(), client.Project())
		srv, err := web.NewServer(client, webBase, webDays)
		if err != nil {
			return err
		}
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(webPort)))
		if err != nil {
			return fmt.Errorf("listen on port %d (try --port): %w", webPort, err)
		}
		url := "http://" + ln.Addr().String() + "/"
		fmt.Fprintf(cmd.OutOrStdout(), "ado web: %s  (Ctrl-C to stop)\n", url)
		if !webNoOpen {
			openBrowser(url)
		}
		hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
		return hs.Serve(ln)
	},
}

func openBrowser(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}

func init() {
	webCmd.Flags().IntVar(&webPort, "port", 7420, "port on 127.0.0.1")
	webCmd.Flags().IntVar(&webDays, "days", 60, "also show my items closed within this many days")
	webCmd.Flags().BoolVar(&webNoOpen, "no-open", false, "do not open the browser")
	rootCmd.AddCommand(webCmd)
}

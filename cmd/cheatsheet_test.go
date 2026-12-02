package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	cheatStart = "<!-- cheat:start -->"
	cheatEnd   = "<!-- cheat:end -->"
)

// The README cheat sheet must list every command and every flag, so a new
// command or flag cannot ship without a row there.
func TestReadmeCheatSheet_ListsEveryCommandAndFlag(t *testing.T) {
	raw, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	readme := string(raw)
	start, end := strings.Index(readme, cheatStart), strings.Index(readme, cheatEnd)
	if start < 0 || end < start {
		t.Fatalf("README has no %s … %s section", cheatStart, cheatEnd)
	}
	sheet := readme[start:end]

	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" || sub.Name() == "completion" {
				continue
			}
			path := sub.CommandPath()
			rows := rowsFor(sheet, path)
			if rows == "" {
				t.Errorf("cheat sheet has no row for %q", path)
			}
			sub.LocalFlags().VisitAll(func(f *pflag.Flag) {
				if f.Name == "help" || f.Hidden {
					return
				}
				if !strings.Contains(rows, "--"+f.Name) {
					t.Errorf("cheat sheet rows for %q are missing flag --%s", path, f.Name)
				}
			})
			walk(sub)
		}
	}
	walk(rootCmd)
}

// rowsFor returns the table rows whose first cell is the command path, alone
// or followed by arguments (`ado pr --show <id>` is a row of "ado pr").
func rowsFor(sheet, path string) string {
	var b strings.Builder
	for _, line := range strings.Split(sheet, "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}
		first := strings.TrimSpace(cells[1])
		if first == "`"+path+"`" || strings.HasPrefix(first, "`"+path+" ") {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

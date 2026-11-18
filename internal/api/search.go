package api

import (
	"fmt"
	"strings"
	"time"
)

// SearchCriteria describes an ad-hoc work item search across the project.
// Terms are ORed and each matches the title or the tags; every other filter
// is ANDed.
type SearchCriteria struct {
	Terms  []string
	Types  []string
	States []string
	Tags   []string
	Mine   bool
	Since  string // YYYY-MM-DD, compared with System.CreatedDate
}

// BuildSearchWIQL turns the criteria into a WIQL query, newest change first.
func BuildSearchWIQL(c SearchCriteria) (string, error) {
	terms := nonBlank(c.Terms)
	tags := nonBlank(c.Tags)
	if len(terms) == 0 && len(tags) == 0 {
		return "", fmt.Errorf("nothing to search for: give at least one term or --tag")
	}

	var b strings.Builder
	b.WriteString("SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project")

	if len(terms) > 0 {
		parts := make([]string, 0, len(terms)*2)
		for _, t := range terms {
			lit := wiqlString(t)
			parts = append(parts,
				"[System.Title] CONTAINS "+lit,
				"[System.Tags] CONTAINS "+lit)
		}
		b.WriteString(" AND (" + strings.Join(parts, " OR ") + ")")
	}
	if types := nonBlank(c.Types); len(types) > 0 {
		b.WriteString(" AND [System.WorkItemType] IN (" + wiqlList(types) + ")")
	}
	if states := nonBlank(c.States); len(states) > 0 {
		b.WriteString(" AND [System.State] IN (" + wiqlList(states) + ")")
	}
	for _, t := range tags {
		b.WriteString(" AND [System.Tags] CONTAINS " + wiqlString(t))
	}
	if c.Mine {
		b.WriteString(" AND [System.AssignedTo] = @me")
	}
	if s := strings.TrimSpace(c.Since); s != "" {
		if _, err := time.Parse("2006-01-02", s); err != nil {
			return "", fmt.Errorf("--since %q: want YYYY-MM-DD", s)
		}
		b.WriteString(" AND [System.CreatedDate] >= " + wiqlString(s))
	}
	b.WriteString(" ORDER BY [System.ChangedDate] DESC")
	return b.String(), nil
}

// RunWIQL runs an ad-hoc WIQL query and returns at most top work item refs.
func (c *Client) RunWIQL(wiql string, top int) (*QueryResult, error) {
	url := fmt.Sprintf("%s/%s/_apis/wit/wiql?$top=%d&api-version=7.1", c.BaseURL(), c.Project(), top)
	var result QueryResult
	if err := c.post(url, map[string]string{"query": wiql}, &result); err != nil {
		return nil, fmt.Errorf("run wiql: %w", err)
	}
	return &result, nil
}

func wiqlString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func wiqlList(vals []string) string {
	quoted := make([]string, len(vals))
	for i, v := range vals {
		quoted[i] = wiqlString(v)
	}
	return strings.Join(quoted, ", ")
}

func nonBlank(vals []string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

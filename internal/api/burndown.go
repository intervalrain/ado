package api

import (
	"fmt"
)

// IdentityID returns the id of an identity field (e.g. System.AssignedTo), or "".
func (r RawItem) IdentityID(name string) string {
	if m, ok := r.Fields[name].(map[string]any); ok {
		s, _ := m["id"].(string)
		return s
	}
	return ""
}

// BuildSprintItemsWIQL selects every item that was ever in the iteration and
// ever assigned to the caller, so an item moved out of the sprint or handed
// over mid-sprint still shows in the burndown for the days it counted.
func BuildSprintItemsWIQL(iterationPath string) string {
	return "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project" +
		" AND [System.IterationPath] EVER " + wiqlString(iterationPath) +
		" AND [System.AssignedTo] EVER @me"
}

// SprintItemIDs returns the IDs BuildSprintItemsWIQL selects.
func (c *Client) SprintItemIDs(iterationPath string) ([]int, error) {
	res, err := c.RunWIQL(BuildSprintItemsWIQL(iterationPath), 19999)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(res.WorkItems))
	for i, w := range res.WorkItems {
		ids[i] = w.ID
	}
	return ids, nil
}

// ItemRevisions returns every revision of a work item, oldest first; each
// carries the full field set as of that revision (System.ChangedDate is when).
func (c *Client) ItemRevisions(id int) ([]RawItem, error) {
	const page = 200
	var out []RawItem
	for skip := 0; ; skip += page {
		url := fmt.Sprintf("%s/%s/_apis/wit/workitems/%d/revisions?$top=%d&$skip=%d&api-version=7.1",
			c.BaseURL(), c.Project(), id, page, skip)
		var res struct {
			Value []RawItem `json:"value"`
		}
		if err := c.get(url, &res); err != nil {
			return nil, fmt.Errorf("read revisions of #%d: %w", id, err)
		}
		out = append(out, res.Value...)
		if len(res.Value) < page {
			return out, nil
		}
	}
}

// MyIdentityID returns the id of the identity the PAT belongs to.
func (c *Client) MyIdentityID() (string, error) {
	var res struct {
		AuthenticatedUser struct {
			ID string `json:"id"`
		} `json:"authenticatedUser"`
	}
	if err := c.get(c.BaseURL()+"/_apis/connectionData", &res); err != nil {
		return "", fmt.Errorf("read my identity: %w", err)
	}
	if res.AuthenticatedUser.ID == "" {
		return "", fmt.Errorf("read my identity: empty authenticatedUser")
	}
	return res.AuthenticatedUser.ID, nil
}

package api

import (
	"fmt"
	"net/url"
	"strings"
)

const wikiCommentsAPIVersion = "7.1-preview.1"

// WikiComment is one comment on a wiki page; ParentID is 0 for a top-level comment.
type WikiComment struct {
	ID          int      `json:"id"`
	ParentID    int      `json:"parentId"`
	Text        string   `json:"text"`
	CreatedBy   Identity `json:"createdBy"`
	CreatedDate string   `json:"createdDate"`
	IsDeleted   bool     `json:"isDeleted"`
	Replies     *struct {
		Comments []WikiComment `json:"comments"`
	} `json:"replies,omitempty"`
}

// DefaultWikiID returns the project wiki's identifier: the project name with
// spaces as dashes, plus ".wiki" (e.g. "IoT Platform" -> "IoT-Platform.wiki").
func (c *Client) DefaultWikiID() string {
	p := c.Project()
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	return strings.ReplaceAll(p, " ", "-") + ".wiki"
}

func (c *Client) wikiCommentsURL(wikiID string, pageID int) string {
	return fmt.Sprintf("%s/%s/_apis/wiki/wikis/%s/pages/%d/comments",
		c.BaseURL(), c.Project(), url.PathEscape(wikiID), pageID)
}

// ListWikiPageComments returns a page's comments in thread order: each
// top-level comment followed by its replies. Deleted comments are dropped.
func (c *Client) ListWikiPageComments(wikiID string, pageID int) ([]WikiComment, error) {
	u := c.wikiCommentsURL(wikiID, pageID) + "?$expand=children&$top=200&api-version=" + wikiCommentsAPIVersion
	var result struct {
		Comments []WikiComment `json:"comments"`
	}
	if err := c.get(u, &result); err != nil {
		return nil, err
	}
	var out []WikiComment
	var walk func([]WikiComment)
	walk = func(cs []WikiComment) {
		for _, cm := range cs {
			replies := cm.Replies
			cm.Replies = nil
			if !cm.IsDeleted {
				out = append(out, cm)
			}
			if replies != nil {
				walk(replies.Comments)
			}
		}
	}
	walk(result.Comments)
	return out, nil
}

// AddWikiPageComment posts a markdown comment on a wiki page, as a reply to
// parentID when it is > 0, and returns the new comment's ID.
func (c *Client) AddWikiPageComment(wikiID string, pageID int, text string, parentID int) (int, error) {
	if strings.TrimSpace(text) == "" {
		return 0, fmt.Errorf("comment is empty")
	}
	body := map[string]any{"text": text}
	if parentID > 0 {
		body["parentId"] = parentID
	}
	var result struct {
		ID int `json:"id"`
	}
	if err := c.post(c.wikiCommentsURL(wikiID, pageID)+"?api-version="+wikiCommentsAPIVersion, body, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// DeleteWikiPageComment deletes one comment of a wiki page by its ID.
func (c *Client) DeleteWikiPageComment(wikiID string, pageID, commentID int) error {
	if commentID <= 0 {
		return fmt.Errorf("invalid comment id %d", commentID)
	}
	u := fmt.Sprintf("%s/%d?api-version=%s", c.wikiCommentsURL(wikiID, pageID), commentID, wikiCommentsAPIVersion)
	return c.delete(u, nil)
}

// WikiPageIDByPath returns the ID of the wiki page at path (e.g.
// "/Weekly Meeting/IoT Bus/Rain Hu/2026-12-09 Weekly Meeting").
func (c *Client) WikiPageIDByPath(wikiID, path string) (int, error) {
	u := fmt.Sprintf("%s/%s/_apis/wiki/wikis/%s/pages?path=%s&api-version=7.1",
		c.BaseURL(), c.Project(), url.PathEscape(wikiID), url.QueryEscape(path))
	var result struct {
		ID int `json:"id"`
	}
	if err := c.get(u, &result); err != nil {
		return 0, fmt.Errorf("look up wiki page %q: %w", path, err)
	}
	if result.ID <= 0 {
		return 0, fmt.Errorf("wiki page %q has no id", path)
	}
	return result.ID, nil
}

// WikiPagePathFromFile turns a file path of the wiki's git checkout into the
// page path: each segment's "-" becomes a space, then %XX escapes are decoded
// (%2D a dash, %3A a colon), and a trailing ".md" is dropped.
func WikiPagePathFromFile(file string) string {
	file = strings.TrimSuffix(strings.Trim(file, "/"), ".md")
	segs := strings.Split(file, "/")
	for i, s := range segs {
		s = strings.ReplaceAll(s, "-", " ")
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
		segs[i] = s
	}
	return "/" + strings.Join(segs, "/")
}

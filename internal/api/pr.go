package api

import (
	"fmt"
	"strings"
	"time"
)

type Repository struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Project ProjectRef `json:"project"`
}

// ProjectRef is the project a repository belongs to.
type ProjectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PRArtifactURL is the artifact URL Azure DevOps uses to bind a pull request to
// a work item (an ArtifactLink relation named "Pull Request").
func PRArtifactURL(projectID, repoID string, prID int) string {
	return fmt.Sprintf("vstfs:///Git/PullRequestId/%s%%2F%s%%2F%d", projectID, repoID, prID)
}

type reposResult struct {
	Value []Repository `json:"value"`
}

type PullRequest struct {
	ID                int          `json:"pullRequestId"`
	Title             string       `json:"title"`
	Status            string       `json:"status"`
	CreatedBy         Identity     `json:"createdBy"`
	SourceRefName     string       `json:"sourceRefName"`
	TargetRefName     string       `json:"targetRefName"`
	Reviewers         []PRReviewer `json:"reviewers"`
	Repository        Repository   `json:"repository"`
	AutoCompleteSetBy *Identity    `json:"autoCompleteSetBy,omitempty"`
	Description       string       `json:"description"`
	IsDraft           bool         `json:"isDraft"`
	MergeStatus       string       `json:"mergeStatus"`
	CreationDate      time.Time    `json:"creationDate"`
	ClosedDate        time.Time    `json:"closedDate"`
}

type PRReviewer struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Vote        int    `json:"vote"`
	IsRequired  bool   `json:"isRequired"`
}

// VoteLabel returns a human-readable label for the reviewer's vote.
func (r PRReviewer) VoteLabel() string {
	switch {
	case r.Vote == 10:
		return "Approved"
	case r.Vote == 5:
		return "Approved w/ suggestions"
	case r.Vote == 0:
		return "No vote"
	case r.Vote == -5:
		return "Waiting"
	case r.Vote == -10:
		return "Rejected"
	default:
		return fmt.Sprintf("Vote(%d)", r.Vote)
	}
}

// RequiredLabel returns "Required" or "Optional".
func (r PRReviewer) RequiredLabel() string {
	if r.IsRequired {
		return "Required"
	}
	return "Optional"
}

type pullRequestsResult struct {
	Value []PullRequest `json:"value"`
}

// ListRepositories returns all Git repositories in the project, including
// hidden ones: project wikis are hidden repos, and without includeHidden a PR
// into a wiki fails with "repository ... not found in project".
func (c *Client) ListRepositories() ([]Repository, error) {
	url := fmt.Sprintf(
		"%s/%s/_apis/git/repositories?includeHidden=true&api-version=7.1",
		c.BaseURL(), c.Project(),
	)
	var result reposResult
	if err := c.get(url, &result); err != nil {
		return nil, err
	}
	return result.Value, nil
}

// ListPullRequests returns active pull requests for a repository.
func (c *Client) ListPullRequests(repoID string) ([]PullRequest, error) {
	url := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests?searchCriteria.status=active&api-version=7.1",
		c.BaseURL(), c.Project(), repoID,
	)
	var result pullRequestsResult
	if err := c.get(url, &result); err != nil {
		return nil, err
	}
	return result.Value, nil
}

// PRWebURL builds the browser URL for a pull request.
func (c *Client) PRWebURL(repoName string, prID int) string {
	return fmt.Sprintf("%s/%s/_git/%s/pullrequest/%d",
		c.BaseURL(), c.Project(), repoName, prID)
}

// ResolveMyIdentity resolves the current user's identity and caches it.
func (c *Client) ResolveMyIdentity() (*IdentitySearchResult, error) {
	return c.SearchIdentity(c.cfg.Assignee)
}

// ListMyCreatedPullRequests returns active PRs created by the current user.
func (c *Client) ListMyCreatedPullRequests() ([]PullRequest, error) {
	me, err := c.ResolveMyIdentity()
	if err != nil {
		return nil, fmt.Errorf("resolve own identity: %w", err)
	}

	u := fmt.Sprintf(
		"%s/%s/_apis/git/pullrequests?searchCriteria.status=active&searchCriteria.creatorId=%s&api-version=7.1",
		c.BaseURL(), c.Project(), me.ID,
	)
	var result pullRequestsResult
	if err := c.get(u, &result); err != nil {
		return nil, err
	}
	return result.Value, nil
}

// ListMyReviewPullRequests returns active PRs where the current user is a reviewer.
func (c *Client) ListMyReviewPullRequests() ([]PullRequest, error) {
	me, err := c.ResolveMyIdentity()
	if err != nil {
		return nil, fmt.Errorf("resolve own identity: %w", err)
	}

	u := fmt.Sprintf(
		"%s/%s/_apis/git/pullrequests?searchCriteria.status=active&searchCriteria.reviewerId=%s&api-version=7.1",
		c.BaseURL(), c.Project(), me.ID,
	)
	var result pullRequestsResult
	if err := c.get(u, &result); err != nil {
		return nil, err
	}
	return result.Value, nil
}

// ListMyPullRequests returns active PRs where the current user is a required reviewer.
func (c *Client) ListMyPullRequests() ([]PullRequest, error) {
	me, err := c.ResolveMyIdentity()
	if err != nil {
		return nil, fmt.Errorf("resolve own identity: %w", err)
	}

	u := fmt.Sprintf(
		"%s/%s/_apis/git/pullrequests?searchCriteria.status=active&searchCriteria.reviewerId=%s&api-version=7.1",
		c.BaseURL(), c.Project(), me.ID,
	)
	var result pullRequestsResult
	if err := c.get(u, &result); err != nil {
		return nil, err
	}

	// Filter: only keep PRs where I am a required reviewer
	var filtered []PullRequest
	for _, pr := range result.Value {
		for _, r := range pr.Reviewers {
			if r.IsRequired && r.ID == me.ID {
				filtered = append(filtered, pr)
				break
			}
		}
	}
	return filtered, nil
}

// IdentitySearchResult represents an identity from the identity picker API.
type IdentitySearchResult struct {
	ID            string `json:"localId"`
	DisplayName   string `json:"displayName"`
	SignInAddress string `json:"signInAddress"`
}

type identitySearchResponse struct {
	Results []struct {
		Identities []IdentitySearchResult `json:"identities"`
	} `json:"results"`
}

// SearchIdentity finds a user identity by display name or email prefix.
func (c *Client) SearchIdentity(query string) (*IdentitySearchResult, error) {
	found, err := c.searchIdentities(query)
	if err != nil {
		return nil, err
	}
	return &found[0], nil
}

// FindIdentity finds the one user whose display name is name (case-insensitive). The
// picker matches prefixes, so its first hit may be someone else.
func (c *Client) FindIdentity(name string) (*IdentitySearchResult, error) {
	found, err := c.searchIdentities(name)
	if err != nil {
		return nil, err
	}
	var match *IdentitySearchResult
	for i := range found {
		if !strings.EqualFold(found[i].DisplayName, name) || (match != nil && match.ID == found[i].ID) {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("more than one user is named %q", name)
		}
		match = &found[i]
	}
	if match == nil || match.ID == "" {
		return nil, fmt.Errorf("no user is named exactly %q", name)
	}
	return match, nil
}

// searchIdentities returns the identity picker's hits, at least one.
func (c *Client) searchIdentities(query string) ([]IdentitySearchResult, error) {
	u := fmt.Sprintf(
		"%s/_apis/identitypicker/identities?api-version=7.1-preview.1",
		c.BaseURL(),
	)
	body := map[string]any{
		"query":           query,
		"identityTypes":   []string{"user"},
		"operationScopes": []string{"ims", "source"},
		"options":         map[string]any{"MinResults": 1, "MaxResults": 5},
		// Without properties the picker returns displayName as null.
		"properties": []string{"DisplayName", "SignInAddress"},
	}
	var resp identitySearchResponse
	if err := c.post(u, body, &resp); err != nil {
		return nil, fmt.Errorf("identity search: %w", err)
	}
	if len(resp.Results) == 0 || len(resp.Results[0].Identities) == 0 {
		return nil, fmt.Errorf("no identity found for %q", query)
	}
	return resp.Results[0].Identities, nil
}

// CreatePullRequestInput holds the parameters for creating a PR.
type CreatePullRequestInput struct {
	RepoID       string
	Title        string
	Description  string
	SourceBranch string
	TargetBranch string
	IsDraft      bool
}

// CreatePullRequest creates a new pull request.
func (c *Client) CreatePullRequest(input CreatePullRequestInput) (*PullRequest, error) {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests?api-version=7.1",
		c.BaseURL(), c.Project(), input.RepoID,
	)
	body := map[string]any{
		"sourceRefName": "refs/heads/" + input.SourceBranch,
		"targetRefName": "refs/heads/" + input.TargetBranch,
		"title":         input.Title,
		"description":   input.Description,
	}
	if input.IsDraft {
		body["isDraft"] = true
	}
	var pr PullRequest
	if err := c.post(u, body, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// AddPRReviewer adds a reviewer to a pull request.
func (c *Client) AddPRReviewer(repoID string, prID int, reviewerID string, isRequired bool) error {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d/reviewers/%s?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID, reviewerID,
	)
	body := map[string]any{
		"vote":       0,
		"isRequired": isRequired,
	}
	return c.put(u, body, nil)
}

// SetAutoComplete enables auto-complete on a PR (merges when all policies pass).
func (c *Client) SetAutoComplete(repoID string, prID int, creatorID string) error {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID,
	)
	ops := map[string]any{
		"autoCompleteSetBy": map[string]string{"id": creatorID},
		"completionOptions": map[string]any{
			"deleteSourceBranch": true,
			"mergeStrategy":      "squash",
		},
	}
	return c.patchJSON(u, ops, nil)
}

// UpdatePullRequestInput holds the fields that can be changed on an existing PR.
// A zero-valued field is omitted, so callers only send what they mean to change.
type UpdatePullRequestInput struct {
	RepoID      string
	PRID        int
	Title       string
	Description string
	// TargetBranch retargets the PR (short name, e.g. "develop").
	TargetBranch string
	// Publish clears isDraft, so a draft PR becomes active and its reviewers are notified.
	Publish bool
}

// UpdatePullRequest edits an open pull request in place. Azure DevOps expects a
// plain JSON body on this endpoint (not JSON Patch), so this uses patchJSON.
func (c *Client) UpdatePullRequest(input UpdatePullRequestInput) (*PullRequest, error) {
	body := map[string]any{}
	if input.Title != "" {
		body["title"] = input.Title
	}
	if input.Description != "" {
		body["description"] = input.Description
	}
	if input.TargetBranch != "" {
		body["targetRefName"] = "refs/heads/" + strings.TrimPrefix(input.TargetBranch, "refs/heads/")
	}
	if input.Publish {
		body["isDraft"] = false
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("nothing to update: pass a title, a description, a target branch or publish")
	}

	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d?api-version=7.1",
		c.BaseURL(), c.Project(), input.RepoID, input.PRID,
	)
	var pr PullRequest
	if err := c.patchJSON(u, body, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// AbandonPullRequest sets an active pull request to abandoned. Only the status is
// sent, so the title, description and reviewers stay as they are.
func (c *Client) AbandonPullRequest(repoID string, prID int) (*PullRequest, error) {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID,
	)
	var pr PullRequest
	if err := c.patchJSON(u, map[string]any{"status": "abandoned"}, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

// GetPullRequest fetches a single pull request by ID. The project-scoped
// endpoint needs no repository, so it works from any directory.
func (c *Client) GetPullRequest(prID int) (*PullRequest, error) {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/pullrequests/%d?api-version=7.1",
		c.BaseURL(), c.Project(), prID,
	)
	var pr PullRequest
	if err := c.get(u, &pr); err != nil {
		return nil, err
	}
	return &pr, nil
}

type resourceRefsResult struct {
	Value []struct {
		ID string `json:"id"`
	} `json:"value"`
}

// ListPRWorkItemIDs returns the IDs of the work items linked to a pull request.
func (c *Client) ListPRWorkItemIDs(repoID string, prID int) ([]string, error) {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d/workitems?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID,
	)
	var result resourceRefsResult
	if err := c.get(u, &result); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(result.Value))
	for _, ref := range result.Value {
		ids = append(ids, ref.ID)
	}
	return ids, nil
}

// PRThread is one comment thread on a pull request. ThreadContext is set only
// for a thread anchored on a file line.
type PRThread struct {
	ID            int              `json:"id"`
	Status        string           `json:"status"`
	ThreadContext *PRThreadContext `json:"threadContext"`
	Comments      []PRComment      `json:"comments"`
}

type PRThreadContext struct {
	FilePath       string          `json:"filePath"`
	RightFileStart *PRFilePosition `json:"rightFileStart"`
}

type PRFilePosition struct {
	Line int `json:"line"`
}

type PRComment struct {
	ID          int      `json:"id"`
	Author      Identity `json:"author"`
	Content     string   `json:"content"`
	CommentType string   `json:"commentType"`
	IsDeleted   bool     `json:"isDeleted"`
}

func (t PRThread) FilePath() string {
	if t.ThreadContext == nil {
		return ""
	}
	return t.ThreadContext.FilePath
}

func (t PRThread) Line() int {
	if t.ThreadContext == nil || t.ThreadContext.RightFileStart == nil {
		return 0
	}
	return t.ThreadContext.RightFileStart.Line
}

// ListPRThreads returns the review threads of a pull request: system comments
// (votes, pushes, reviewer changes) and deleted comments are dropped, and a
// thread left with no comment is dropped with them.
func (c *Client) ListPRThreads(repoID string, prID int) ([]PRThread, error) {
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullRequests/%d/threads?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID,
	)
	var result struct {
		Value []PRThread `json:"value"`
	}
	if err := c.get(u, &result); err != nil {
		return nil, err
	}
	threads := make([]PRThread, 0, len(result.Value))
	for _, t := range result.Value {
		var kept []PRComment
		for _, cm := range t.Comments {
			if cm.IsDeleted || cm.CommentType == "system" {
				continue
			}
			kept = append(kept, cm)
		}
		if len(kept) == 0 {
			continue
		}
		t.Comments = kept
		threads = append(threads, t)
	}
	return threads, nil
}

// CreatePRThread opens a new active comment thread on a pull request with one
// text comment (markdown) and returns the thread ID.
func (c *Client) CreatePRThread(repoID string, prID int, content string) (int, error) {
	if strings.TrimSpace(content) == "" {
		return 0, fmt.Errorf("comment is empty")
	}
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullRequests/%d/threads?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID,
	)
	body := map[string]any{
		"status": "active",
		"comments": []map[string]any{
			{"parentCommentId": 0, "content": content, "commentType": "text"},
		},
	}
	var result struct {
		ID int `json:"id"`
	}
	if err := c.post(u, body, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// ReplyPRThread adds a text comment (markdown) to an existing thread, as a
// reply to the thread's first comment, and returns the new comment's ID.
func (c *Client) ReplyPRThread(repoID string, prID, threadID int, content string) (int, error) {
	if strings.TrimSpace(content) == "" {
		return 0, fmt.Errorf("reply is empty")
	}
	if threadID <= 0 {
		return 0, fmt.Errorf("invalid thread id %d", threadID)
	}
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullRequests/%d/threads/%d/comments?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID, threadID,
	)
	body := map[string]any{"parentCommentId": 1, "content": content, "commentType": "text"}
	var result struct {
		ID int `json:"id"`
	}
	if err := c.post(u, body, &result); err != nil {
		return 0, err
	}
	return result.ID, nil
}

// SetPRThreadStatus sets the status of a PR comment thread (active, fixed,
// wontFix, closed, byDesign, pending). Only the status is sent.
func (c *Client) SetPRThreadStatus(repoID string, prID, threadID int, status string) error {
	if threadID <= 0 {
		return fmt.Errorf("invalid thread id %d", threadID)
	}
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullRequests/%d/threads/%d?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID, threadID,
	)
	return c.patchJSON(u, map[string]any{"status": status}, nil)
}

// SetPRVote records a reviewer's vote on a pull request: 10 approve, 5 approve
// with suggestions, 0 reset, -5 wait for author, -10 reject. isRequired is sent
// back as the reviewer already has it, since the PUT replaces the record.
func (c *Client) SetPRVote(repoID string, prID int, reviewerID string, vote int, isRequired bool) error {
	switch vote {
	case 10, 5, 0, -5, -10:
	default:
		return fmt.Errorf("invalid vote %d (want 10, 5, 0, -5 or -10)", vote)
	}
	u := fmt.Sprintf(
		"%s/%s/_apis/git/repositories/%s/pullrequests/%d/reviewers/%s?api-version=7.1",
		c.BaseURL(), c.Project(), repoID, prID, reviewerID,
	)
	body := map[string]any{"vote": vote, "isRequired": isRequired}
	return c.put(u, body, nil)
}

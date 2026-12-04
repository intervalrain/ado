package pr

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rainhu/ado/internal/api"
	"github.com/rainhu/ado/internal/cqrs"
	"github.com/rainhu/ado/internal/git"
)

const UpdateRequestName = "UpdatePR"

// UpdatePRRequest edits an existing pull request. Only the non-empty fields are
// sent, so updating a description never disturbs the title. TargetBranch retargets
// the PR, e.g. a stacked PR onto develop once its base has merged. Reviewers are added
// to the ones the PR already has; none is removed. Publish turns a draft into an
// active PR, which notifies its reviewers.
type UpdatePRRequest struct {
	PRID         int
	Title        string
	Description  string
	Reviewer     string
	OptReviewer  string
	TargetBranch string
	Publish      bool
}

func (r *UpdatePRRequest) RequestName() string { return UpdateRequestName }

type UpdatePRHandler struct {
	client *api.Client
}

func NewUpdatePRHandler(client *api.Client) *UpdatePRHandler {
	return &UpdatePRHandler{client: client}
}

func (h *UpdatePRHandler) Handle(ctx context.Context, req cqrs.Request, w io.Writer) error {
	r := req.(*UpdatePRRequest)
	if err := r.validate(); err != nil {
		return err
	}
	repoName, err := git.RepoName()
	if err != nil {
		return err
	}
	return h.update(w, repoName, r)
}

func (r *UpdatePRRequest) validate() error {
	if r.Title == "" && r.Description == "" && r.Reviewer == "" && r.OptReviewer == "" && r.TargetBranch == "" && !r.Publish {
		return fmt.Errorf("nothing to update: pass --title, --desc, -n, -r, -o or --publish")
	}
	return nil
}

func (h *UpdatePRHandler) update(w io.Writer, repoName string, r *UpdatePRRequest) error {
	if err := r.validate(); err != nil {
		return err
	}

	repoID, err := h.resolveRepoID(repoName)
	if err != nil {
		return err
	}

	var changed []string
	title := ""
	if r.Title != "" || r.Description != "" || r.TargetBranch != "" || r.Publish {
		updated, err := h.client.UpdatePullRequest(api.UpdatePullRequestInput{
			RepoID:       repoID,
			PRID:         r.PRID,
			Title:        r.Title,
			Description:  r.Description,
			TargetBranch: r.TargetBranch,
			Publish:      r.Publish,
		})
		if err != nil {
			return fmt.Errorf("update PR #%d: %w", r.PRID, err)
		}
		title = updated.Title
		if r.Title != "" {
			changed = append(changed, "title")
		}
		if r.Description != "" {
			changed = append(changed, "description")
		}
		if r.TargetBranch != "" {
			changed = append(changed, "target branch → "+strings.TrimPrefix(r.TargetBranch, "refs/heads/"))
		}
		if r.Publish {
			changed = append(changed, "published")
		}
	}

	for _, rv := range []struct {
		name     string
		required bool
	}{{r.Reviewer, true}, {r.OptReviewer, false}} {
		if rv.name == "" {
			continue
		}
		label, err := addPRReviewer(h.client, w, repoID, r.PRID, rv.name, rv.required)
		if err != nil {
			return fmt.Errorf("add reviewer %q to PR #%d: %w", rv.name, r.PRID, err)
		}
		changed = append(changed, label+" reviewer")
	}

	if title != "" {
		fmt.Fprintf(w, "Updated PR #%d (%s): %s\n", r.PRID, joinWords(changed), title)
	} else {
		fmt.Fprintf(w, "Updated PR #%d (%s)\n", r.PRID, joinWords(changed))
	}
	fmt.Fprintf(w, "\n%s\n", h.client.PRWebURL(repoName, r.PRID))
	return nil
}

func (h *UpdatePRHandler) resolveRepoID(repoName string) (string, error) {
	repos, err := h.client.ListRepositories()
	if err != nil {
		return "", fmt.Errorf("list repos: %w", err)
	}
	for _, r := range repos {
		if r.Name == repoName {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("repository %q not found in project", repoName)
}

// joinWords renders a short list as "a", "a and b".
func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	default:
		return words[0] + " and " + joinWords(words[1:])
	}
}

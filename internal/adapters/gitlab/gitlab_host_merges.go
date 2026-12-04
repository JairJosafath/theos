/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package gitlab

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// Pull requests on GitLab are merge requests (#296), numbered by their iid,
// which GitLab counts apart from the issues' own. A merge squashes the
// branch into one commit and merges that into the base, the project's
// merge method being "merge" as EnsureRepository makes it, so a branch
// behind its base merges without a rebase; the base's new head is the merge
// commit.

// mergeRequestBody is a merge request as GitLab's API has it.
type mergeRequestBody struct {
	IID                 int     `json:"iid"`
	WebURL              string  `json:"web_url"`
	SourceBranch        string  `json:"source_branch"`
	SHA                 string  `json:"sha"`
	State               string  `json:"state"`
	MergeStatus         string  `json:"merge_status"`
	HasConflicts        bool    `json:"has_conflicts"`
	MergeCommitSHA      *string `json:"merge_commit_sha"`
	SquashCommitSHA     *string `json:"squash_commit_sha"`
	ChangesCount        string  `json:"changes_count"`
	DivergedCommitCount int     `json:"diverged_commits_count"`
}

// GitLab's states of a merge request.
const (
	mrOpened = "opened"
	mrMerged = "merged"
)

func (m mergeRequestBody) pullRequest() ports.PullRequest {
	pr := ports.PullRequest{Number: m.IID, URL: m.WebURL, Head: m.SourceBranch, HeadSHA: m.SHA, State: stateClosed,
		Merged: m.State == mrMerged, Mergeable: m.MergeStatus == "can_be_merged" && !m.HasConflicts,
		Behind: m.DivergedCommitCount > 0}
	if m.State == mrOpened {
		pr.State = "open"
	}
	switch {
	case m.MergeCommitSHA != nil && *m.MergeCommitSHA != "":
		pr.MergeCommit = *m.MergeCommitSHA
	case m.SquashCommitSHA != nil && *m.SquashCommitSHA != "" && pr.Merged:
		pr.MergeCommit = *m.SquashCommitSHA
	}
	// GitLab says "1000+" past its limit; a count that is no 32-bit number
	// is none, as the status the controllers keep holds an int32.
	if n, err := strconv.ParseInt(strings.TrimSuffix(m.ChangesCount, "+"), 10, 32); err == nil {
		pr.ChangedFiles = int(n)
	}
	return pr
}

func mergeRequestPath(repo ports.Repository, number int) string {
	return projectPath(repo) + "/merge_requests/" + strconv.Itoa(number)
}

// OpenPullRequest opens a merge request of head into base, or returns the
// one open already. Its branch goes with its merge.
func (h *host) OpenPullRequest(ctx context.Context, repo ports.Repository, head, base, title, body string) (
	ports.PullRequest, error) {
	what := "listing the merge requests of " + head + " in " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/merge_requests",
		url.Values{keyState: {mrOpened}, "source_branch": {head}, "target_branch": {base}})
	if err != nil {
		return ports.PullRequest{}, err
	}
	open, err := decode[mergeRequestBody](items, what)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if len(open) > 0 {
		return h.GetPullRequest(ctx, repo, open[0].IID)
	}
	var made mergeRequestBody
	if _, err := h.call(ctx, "opening a merge request of "+head+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/merge_requests", map[string]any{"source_branch": head, "target_branch": base,
			keyTitle: title, keyDescription: body, "remove_source_branch": true, "squash": true}, &made,
		http.StatusCreated); err != nil {
		return ports.PullRequest{}, err
	}
	return h.GetPullRequest(ctx, repo, made.IID)
}

// GetPullRequest reads merge request number; ErrPullRequestNotFound when
// there is none. GitLab tests its mergeability in the background: until it
// has, the merge request is not Mergeable.
func (h *host) GetPullRequest(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest, error) {
	var m mergeRequestBody
	a, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodGet, mergeRequestPath(repo, number)+"?include_diverged_commits_count=true", nil, &m,
		http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if a.status == http.StatusNotFound {
		return ports.PullRequest{}, ports.ErrPullRequestNotFound
	}
	return m.pullRequest(), nil
}

// CommentPullRequest adds a comment to merge request number.
func (h *host) CommentPullRequest(ctx context.Context, repo ports.Repository, number int, body string) error {
	_, err := h.call(ctx, "commenting on merge request !"+strconv.Itoa(number), http.MethodPost,
		mergeRequestPath(repo, number)+"/notes", map[string]string{"body": body}, nil, http.StatusCreated)
	return err
}

// merge squashes and merges merge request number at headSHA: GitLab
// refuses it when the branch moved past headSHA, as it does a merge its
// project's settings forbid.
func (h *host) merge(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	text := title
	if message != "" {
		text += "\n\n" + message
	}
	_, err := h.call(ctx, "merging merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodPut, mergeRequestPath(repo, number)+"/merge", map[string]any{keySHA: headSHA, "squash": true,
			"squash_commit_message": text, "merge_commit_message": text, "should_remove_source_branch": true}, nil,
		http.StatusOK)
	return err
}

// MergePullRequest squashes and merges merge request number at headSHA,
// once the target's kept rule passes (refusal): no file under a protected
// path, and every check it names passed on the head. GitLab holds who may
// merge.
func (h *host) MergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title,
	message string) error {
	pr, target, err := h.mergeRequestTarget(ctx, repo, number)
	if err != nil {
		return err
	}
	if pr.Merged {
		return h.merge(ctx, repo, number, headSHA, title, message)
	}
	why, err := h.refusal(ctx, repo, target, number, headSHA)
	if err != nil {
		return err
	}
	if why != "" {
		return fmt.Errorf("gitlab: merging merge request !%d of %s/%s is refused by the rule of %s: %s", number,
			repo.Owner, repo.Name, target, why)
	}
	return h.merge(ctx, repo, number, headSHA, title, message)
}

// mergeRequestTarget reads merge request number and the branch it merges
// into.
func (h *host) mergeRequestTarget(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest,
	string, error) {
	var m struct {
		mergeRequestBody
		TargetBranch string `json:"target_branch"`
	}
	a, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodGet, mergeRequestPath(repo, number), nil, &m, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.PullRequest{}, "", err
	}
	if a.status == http.StatusNotFound {
		return ports.PullRequest{}, "", ports.ErrPullRequestNotFound
	}
	return m.pullRequest(), m.TargetBranch, nil
}

// ForceMergePullRequest merges past the kept rule: the operator's own
// Standard, operations and release merges, whose files it read itself.
// GitLab's protected branch still holds who merges.
func (h *host) ForceMergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title,
	message string) error {
	return h.merge(ctx, repo, number, headSHA, title, message)
}

// UpdatePullRequest rebases merge request number's branch on its base,
// which GitLab does in the background; ErrConflict when they conflict.
func (h *host) UpdatePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	var m mergeRequestBody
	if _, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number), http.MethodGet,
		mergeRequestPath(repo, number), nil, &m, http.StatusOK); err != nil {
		return err
	}
	if m.HasConflicts {
		return ports.ErrConflict
	}
	_, err := h.call(ctx, "rebasing merge request !"+strconv.Itoa(number), http.MethodPut,
		mergeRequestPath(repo, number)+"/rebase", nil, nil, http.StatusAccepted)
	return err
}

// PullRequestFiles lists the paths merge request number changes, the old
// path of a renamed or deleted file too.
func (h *host) PullRequestFiles(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	what := "listing the files of merge request !" + strconv.Itoa(number)
	items, err := h.list(ctx, what, mergeRequestPath(repo, number)+"/diffs", nil)
	if err != nil {
		return nil, err
	}
	type diff struct {
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
	}
	diffs, err := decode[diff](items, what)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range diffs {
		for _, p := range []string{d.NewPath, d.OldPath} {
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// PullRequestCommits lists merge request number's commits.
func (h *host) PullRequestCommits(ctx context.Context, repo ports.Repository, number int) ([]ports.PullCommit, error) {
	what := "listing the commits of merge request !" + strconv.Itoa(number)
	items, err := h.list(ctx, what, mergeRequestPath(repo, number)+"/commits", nil)
	if err != nil {
		return nil, err
	}
	type commit struct {
		ID          string   `json:"id"`
		AuthorEmail string   `json:"author_email"`
		ParentIDs   []string `json:"parent_ids"`
	}
	commits, err := decode[commit](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.PullCommit, 0, len(commits))
	for _, c := range commits {
		out = append(out, ports.PullCommit{SHA: c.ID, AuthorEmail: c.AuthorEmail, Parents: len(c.ParentIDs)})
	}
	return out, nil
}

// ClosePullRequest closes merge request number unmerged.
func (h *host) ClosePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	_, err := h.call(ctx, "closing merge request !"+strconv.Itoa(number), http.MethodPut,
		mergeRequestPath(repo, number), map[string]string{keyStateEvent: eventClose}, nil, http.StatusOK)
	return err
}

// ReviewPullRequest approves merge request number at commit, GitLab
// refusing an approval of another head; a review that asks for changes or
// comments is a comment, as GitLab has no such review on every tier. A body
// is a comment beside an approval.
func (h *host) ReviewPullRequest(ctx context.Context, repo ports.Repository, number int, commit, event,
	body string) error {
	if event == ports.ReviewApprove {
		if _, err := h.call(ctx, "approving merge request !"+strconv.Itoa(number), http.MethodPost,
			mergeRequestPath(repo, number)+"/approve", map[string]string{keySHA: commit}, nil,
			http.StatusOK, http.StatusCreated); err != nil {
			return err
		}
		if body == "" {
			return nil
		}
	}
	return h.CommentPullRequest(ctx, repo, number, body)
}

// PullRequestReviews lists the approvals of merge request number, each of
// its head: GitLab keeps an approval no older one.
func (h *host) PullRequestReviews(ctx context.Context, repo ports.Repository, number int) ([]ports.PullReview, error) {
	var approvals struct {
		ApprovedBy []struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"approved_by"`
	}
	if _, err := h.call(ctx, "reading the approvals of merge request !"+strconv.Itoa(number), http.MethodGet,
		mergeRequestPath(repo, number)+"/approvals", nil, &approvals, http.StatusOK); err != nil {
		return nil, err
	}
	pr, err := h.GetPullRequest(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	out := make([]ports.PullReview, 0, len(approvals.ApprovedBy))
	for _, a := range approvals.ApprovedBy {
		out = append(out, ports.PullReview{User: a.User.Username, State: ports.ReviewApprove, Commit: pr.HeadSHA})
	}
	return out, nil
}

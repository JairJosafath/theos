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

package gitea

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// agentTokenName is the name of the access token made for an agent bot user
// with AgentTokenScopes. The name carries the scopes, so a token made with
// other ones, by an operator before an upgrade, keeps its own name: making the
// new one doesn't revoke the old one a running sandbox may still use.
// RevokeOldAgentTokens does, once none does.
var agentTokenName = func() string {
	sum := sha256.Sum256([]byte(ports.AgentTokenScopes))
	return agentTokenPrefix + "-" + hex.EncodeToString(sum[:4])
}()

// agentTokenPrefix starts the name of every token the operator made for an
// agent bot, with whatever scopes.
const agentTokenPrefix = "thopus-agent"

// ProtectBranch makes branch accept changes only through pull requests whose
// status checks matching statusContexts (glob patterns) pass, that change no
// protected path, and that have the approvals the rule asks for, merged by
// the token's account or one of the rule's Mergers. Gitea's settings, as its
// documentation names them: required approvals, the approvals allowlist,
// the merge allowlist and protected file patterns; an approval of an older
// head is dismissed (#298). Gitea leaves out of an allowlist, without a
// word, an account that may not write to the repository.
func (g *gitea) ProtectBranch(ctx context.Context, repo ports.Repository, branch string, rule ports.BranchRule) error {
	login, err := g.Login(ctx)
	if err != nil {
		return err
	}
	patterns := make([]string, 0, len(rule.ProtectedPaths))
	for _, p := range rule.ProtectedPaths {
		if strings.HasSuffix(p, "/") {
			p += "**"
		}
		patterns = append(patterns, p)
	}
	body, _ := json.Marshal(map[string]any{
		"rule_name":                    branch,
		"enable_push":                  rule.OperatorPushes,
		"enable_push_whitelist":        rule.OperatorPushes,
		"push_whitelist_usernames":     pushers(rule, login),
		"enable_status_check":          len(rule.StatusContexts) > 0,
		"status_check_contexts":        rule.StatusContexts,
		"block_on_outdated_branch":     false,
		"enable_merge_whitelist":       true,
		"merge_whitelist_usernames":    append([]string{login}, rule.Mergers...),
		"protected_file_patterns":      strings.Join(patterns, ";"),
		"required_approvals":           rule.RequiredApprovals,
		"enable_approvals_whitelist":   len(rule.Approvers) > 0,
		"approvals_whitelist_username": append([]string{}, rule.Approvers...),
		"dismiss_stale_approvals":      rule.RequiredApprovals > 0,
	})
	base := "/api/v1/repos/" + repoPath(repo) + "/branch_protections"
	status, data, err := g.do(ctx, http.MethodPost, base, body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated:
		return nil
	case http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity:
		// The rule exists already: bring it up to date.
		status, data, err = g.do(ctx, http.MethodPatch, base+"/"+url.PathEscape(branch), body)
		if err != nil {
			return err
		}
		if status == http.StatusOK {
			return nil
		}
	}
	return fmt.Errorf("gitea: protecting %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
}

// pushers are the users that may push to a branch under rule.
func pushers(rule ports.BranchRule, operator string) []string {
	if rule.OperatorPushes {
		return []string{operator}
	}
	return []string{}
}

// Login is the Secret's username, or, when it names none, the login of the
// account the token is of, as /api/v1/user reports it (#268).
func (g *gitea) Login(ctx context.Context) (string, error) {
	if g.creds.Username != "" {
		return g.creds.Username, nil
	}
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/user", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("gitea: reading the token's account failed (HTTP %d): %s", status, apiMessage(data))
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(data, &user); err != nil || user.Login == "" {
		return "", errors.New("gitea: reading the token's account: no login in the answer")
	}
	return user.Login, nil
}

// ProtectTags lets only the provider's user push tags matching pattern.
func (g *gitea) ProtectTags(ctx context.Context, repo ports.Repository, pattern string) error {
	login, err := g.Login(ctx)
	if err != nil {
		return err
	}
	base := "/api/v1/repos/" + repoPath(repo) + "/tag_protections"
	status, data, err := g.do(ctx, http.MethodGet, base, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: listing tag protections of %s failed (HTTP %d): %s", repoPath(repo), status, apiMessage(data))
	}
	var rules []struct {
		ID          int64  `json:"id"`
		NamePattern string `json:"name_pattern"`
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("gitea: reading tag protections of %s: %w", repoPath(repo), err)
	}
	body, _ := json.Marshal(map[string]any{"name_pattern": pattern, "whitelist_usernames": []string{login}})
	method, path, want := http.MethodPost, base, http.StatusCreated
	for _, r := range rules {
		if r.NamePattern == pattern {
			method, path, want = http.MethodPatch, base+"/"+strconv.FormatInt(r.ID, 10), http.StatusOK
		}
	}
	status, data, err = g.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	if status != want {
		return fmt.Errorf("gitea: protecting tags %s of %s failed (HTTP %d): %s", pattern, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

// CombinedStatus returns the combined state of the checks on ref, and the latest
// state of each check by its context.
func (g *gitea) CombinedStatus(ctx context.Context, repo ports.Repository, ref string) (ports.CheckStatus, error) {
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/commits/"+url.PathEscape(ref)+"/status", nil)
	if err != nil {
		return ports.CheckStatus{}, err
	}
	if status != http.StatusOK {
		return ports.CheckStatus{}, fmt.Errorf("gitea: reading checks of %s at %s failed (HTTP %d): %s",
			repoPath(repo), ref, status, apiMessage(data))
	}
	var combined struct {
		State      string `json:"state"`
		SHA        string `json:"sha"`
		TotalCount int    `json:"total_count"`
		Statuses   []struct {
			Status    string `json:"status"`
			TargetURL string `json:"target_url"`
			Context   string `json:"context"`
		} `json:"statuses"`
	}
	if err := json.Unmarshal(data, &combined); err != nil {
		return ports.CheckStatus{}, fmt.Errorf("gitea: reading checks of %s: %w", repoPath(repo), err)
	}
	out := ports.CheckStatus{Commit: combined.SHA}
	if combined.TotalCount == 0 || len(combined.Statuses) == 0 {
		return out, nil
	}
	out.State = combined.State
	out.Contexts = make(map[string]string, len(combined.Statuses))
	for _, s := range combined.Statuses {
		out.Contexts[s.Context] = s.Status
	}
	// Point at the check that decided the state, else the first one.
	out.URL = combined.Statuses[0].TargetURL
	for _, s := range combined.Statuses {
		if s.Status == combined.State && s.TargetURL != "" {
			out.URL = s.TargetURL
			break
		}
	}
	return out, nil
}

// EnsureAgentAccess makes user a restricted bot account that can write to repo
// and nothing else, and returns a fresh access token for it. It needs an admin
// token. Calling it again rotates the token of these scopes and leaves
// tokens made with other scopes alone (see agentTokenName).
func (g *gitea) EnsureAgentAccess(ctx context.Context, repo ports.Repository, user string) (ports.Credentials, error) {
	password, err := randomSecret()
	if err != nil {
		return ports.Credentials{}, err
	}
	account := map[string]any{
		"login_name":           user,
		"source_id":            0,
		"email":                model.AgentEmail(user),
		"password":             password,
		"must_change_password": false,
		"restricted":           true,
		"visibility":           "private",
	}
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/users/"+url.PathEscape(user), nil)
	if err != nil {
		return ports.Credentials{}, err
	}
	switch status {
	case http.StatusNotFound:
		account["username"] = user
		body, _ := json.Marshal(account)
		status, data, err = g.do(ctx, http.MethodPost, "/api/v1/admin/users", body)
		if err != nil {
			return ports.Credentials{}, err
		}
		if status != http.StatusCreated {
			return ports.Credentials{}, fmt.Errorf("gitea: creating agent user %s failed (HTTP %d): %s", user, status, apiMessage(data))
		}
	case http.StatusOK:
		// Existing user: set a password we know, so we can make its token.
		body, _ := json.Marshal(account)
		status, data, err = g.do(ctx, http.MethodPatch, "/api/v1/admin/users/"+url.PathEscape(user), body)
		if err != nil {
			return ports.Credentials{}, err
		}
		if status != http.StatusOK {
			return ports.Credentials{}, fmt.Errorf("gitea: updating agent user %s failed (HTTP %d): %s", user, status, apiMessage(data))
		}
	default:
		return ports.Credentials{}, fmt.Errorf("gitea: reading user %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}

	body, _ := json.Marshal(map[string]string{"permission": "write"})
	status, data, err = g.do(ctx, http.MethodPut,
		"/api/v1/repos/"+repoPath(repo)+"/collaborators/"+url.PathEscape(user), body)
	if err != nil {
		return ports.Credentials{}, err
	}
	if status != http.StatusNoContent {
		return ports.Credentials{}, fmt.Errorf("gitea: adding %s to %s failed (HTTP %d): %s", user, repoPath(repo), status, apiMessage(data))
	}

	// Tokens are made by the user itself, with basic auth.
	as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &ports.Credentials{Username: user, Token: password}}
	tokens := "/api/v1/users/" + url.PathEscape(user) + "/tokens"
	if _, _, err := as.do(ctx, http.MethodDelete, tokens+"/"+agentTokenName, nil); err != nil {
		return ports.Credentials{}, err
	}
	body, _ = json.Marshal(map[string]any{"name": agentTokenName, "scopes": strings.Split(ports.AgentTokenScopes, ",")})
	status, data, err = as.do(ctx, http.MethodPost, tokens, body)
	if err != nil {
		return ports.Credentials{}, err
	}
	if status != http.StatusCreated {
		return ports.Credentials{}, fmt.Errorf("gitea: making a token for %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if err := json.Unmarshal(data, &token); err != nil || token.SHA1 == "" {
		return ports.Credentials{}, fmt.Errorf("gitea: reading the token for %s: %v", user, err)
	}
	return ports.Credentials{Username: user, Token: token.SHA1}, nil
}

// RevokeOldAgentTokens deletes the tokens the operator made for user with
// other scopes than AgentTokenScopes, before an upgrade, and keeps the current
// one. A user that doesn't exist is no error. It needs an admin token.
func (g *gitea) RevokeOldAgentTokens(ctx context.Context, user string) error {
	password, err := randomSecret()
	if err != nil {
		return err
	}
	// Tokens are listed and deleted by the user itself, with basic auth: set a
	// password we know.
	body, _ := json.Marshal(map[string]any{"login_name": user, "source_id": 0, "password": password,
		"must_change_password": false})
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/admin/users/"+url.PathEscape(user), body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil
	default:
		return fmt.Errorf("gitea: updating agent user %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &ports.Credentials{Username: user, Token: password}}
	tokens := "/api/v1/users/" + url.PathEscape(user) + "/tokens"
	status, data, err = as.do(ctx, http.MethodGet, tokens+"?limit=50", nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("gitea: listing the tokens of %s failed (HTTP %d): %s", user, status, apiMessage(data))
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return fmt.Errorf("gitea: reading the tokens of %s: %w", user, err)
	}
	for _, t := range list {
		if t.Name == agentTokenName || !strings.HasPrefix(t.Name, agentTokenPrefix) {
			continue
		}
		status, data, err := as.do(ctx, http.MethodDelete, tokens+"/"+url.PathEscape(t.Name), nil)
		if err != nil {
			return err
		}
		if status != http.StatusNoContent && status != http.StatusNotFound {
			return fmt.Errorf("gitea: revoking token %s of %s failed (HTTP %d): %s", t.Name, user, status, apiMessage(data))
		}
	}
	return nil
}

// RemoveAgentAccess deletes the bot user EnsureAgentAccess made, which drops its
// collaborator rights and tokens. It does not purge: what the bot wrote stays,
// shown as Gitea's ghost user. It needs an admin token.
func (g *gitea) RemoveAgentAccess(ctx context.Context, repo ports.Repository, user string) error {
	status, data, err := g.do(ctx, http.MethodDelete, "/api/v1/admin/users/"+url.PathEscape(user), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("gitea: deleting agent user %s of %s failed (HTTP %d): %s", user, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

type giteaPull struct {
	Number    int    `json:"number"`
	HTMLURL   string `json:"html_url"`
	State     string `json:"state"`
	Merged    bool   `json:"merged"`
	Mergeable bool   `json:"mergeable"`
	// MergeCommit is merge_commit_sha, set once the pull request is merged.
	MergeCommit *string `json:"merge_commit_sha"`
	// MergeBase is where the branch last took in its base.
	MergeBase string `json:"merge_base"`
	Head      struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	// Base.SHA is the base branch's head now, while the pull request is open.
	Base struct {
		SHA string `json:"sha"`
	} `json:"base"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
	ChangedFiles int `json:"changed_files"`
}

func (p giteaPull) pullRequest() ports.PullRequest {
	out := ports.PullRequest{Number: p.Number, URL: p.HTMLURL, Head: p.Head.Ref, HeadSHA: p.Head.SHA, State: p.State,
		Merged: p.Merged, Mergeable: p.Mergeable, Additions: p.Additions, Deletions: p.Deletions,
		ChangedFiles: p.ChangedFiles,
		Behind:       p.State == "open" && !p.Merged && p.MergeBase != "" && p.Base.SHA != "" && p.MergeBase != p.Base.SHA}
	if p.MergeCommit != nil {
		out.MergeCommit = *p.MergeCommit
	}
	return out
}

// OpenPullRequest opens a pull request from head into base, or returns the open
// one that already exists for head.
func (g *gitea) OpenPullRequest(ctx context.Context, repo ports.Repository, head, base, title, body string) (ports.PullRequest, error) {
	payload, _ := json.Marshal(map[string]string{"head": head, "base": base, "title": title, fieldBody: body})
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/repos/"+repoPath(repo)+"/pulls", payload)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if status == http.StatusCreated {
		var pull giteaPull
		if err := json.Unmarshal(data, &pull); err != nil {
			return ports.PullRequest{}, fmt.Errorf("gitea: reading the new pull request: %w", err)
		}
		return pull.pullRequest(), nil
	}
	if status != http.StatusConflict && status != http.StatusUnprocessableEntity {
		return ports.PullRequest{}, fmt.Errorf("gitea: opening a pull request from %s failed (HTTP %d): %s", head, status, apiMessage(data))
	}
	// One is open already.
	status, data, err = g.do(ctx, http.MethodGet, "/api/v1/repos/"+repoPath(repo)+"/pulls?state=open&limit=50", nil)
	if err != nil {
		return ports.PullRequest{}, err
	}
	var pulls []giteaPull
	if status != http.StatusOK || json.Unmarshal(data, &pulls) != nil {
		return ports.PullRequest{}, fmt.Errorf("gitea: listing pull requests of %s failed (HTTP %d): %s", repoPath(repo), status, apiMessage(data))
	}
	for _, p := range pulls {
		if p.Head.Ref == head {
			return p.pullRequest(), nil
		}
	}
	return ports.PullRequest{}, fmt.Errorf("gitea: opening a pull request from %s was refused and none is open", head)
}

// GetPullRequest reads a pull request.
func (g *gitea) GetPullRequest(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest, error) {
	status, data, err := g.do(ctx, http.MethodGet, "/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number), nil)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if status == http.StatusNotFound {
		return ports.PullRequest{}, fmt.Errorf("gitea: pull request %d of %s: %w", number, repoPath(repo), ports.ErrPullRequestNotFound)
	}
	var pull giteaPull
	if status != http.StatusOK || json.Unmarshal(data, &pull) != nil {
		return ports.PullRequest{}, fmt.Errorf("gitea: reading pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status, apiMessage(data))
	}
	return pull.pullRequest(), nil
}

// CommentPullRequest adds a comment to a pull request.
func (g *gitea) CommentPullRequest(ctx context.Context, repo ports.Repository, number int, body string) error {
	return g.CommentIssue(ctx, repo, number, body)
}

// MergePullRequest squashes a pull request into its base and deletes its branch.
func (g *gitea) MergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	return g.merge(ctx, repo, number, headSHA, title, message, false)
}

// ForceMergePullRequest is MergePullRequest overriding the branch protection,
// which the admin user may do.
func (g *gitea) ForceMergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	return g.merge(ctx, repo, number, headSHA, title, message, true)
}

func (g *gitea) merge(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string, force bool) error {
	body := map[string]any{
		"Do":                        "squash",
		"head_commit_id":            headSHA,
		"merge_title_field":         title,
		"merge_message_field":       message,
		"delete_branch_after_merge": true,
	}
	if force {
		body["force_merge"] = true
	}
	payload, _ := json.Marshal(body)
	// While Gitea checks the pull request again, as it does after a refused
	// merge, it answers HTTP 405 "Please try again later": try again, for up
	// to branchSettleTimeout. It answers the same for a conflicted pull
	// request, which fails once the time is up, with Gitea's message.
	deadline := time.Now().Add(branchSettleTimeout)
	var failed error
	for {
		status, data, err := g.do(ctx, http.MethodPost,
			"/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number)+"/merge", payload)
		if err != nil {
			// A context that ends during a retry keeps Gitea's last answer in
			// the error, as one that ends during the pause does.
			if failed != nil && ctx.Err() != nil {
				return fmt.Errorf("%w (%w)", failed, err)
			}
			return err
		}
		if status == http.StatusOK {
			return nil
		}
		failed = fmt.Errorf("gitea: merging pull request %d failed (HTTP %d): %s", number, status, apiMessage(data))
		if status != http.StatusMethodNotAllowed || apiMessage(data) != "Please try again later" ||
			time.Now().After(deadline) {
			return failed
		}
		if err := pause(ctx); err != nil {
			return fmt.Errorf("%w (%w)", failed, err)
		}
	}
}

// UpdatePullRequest merges the base into the pull request's branch, as Gitea's
// "Update branch" button does.
func (g *gitea) UpdatePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	status, data, err := g.do(ctx, http.MethodPost,
		"/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number)+"/update?style=merge", nil)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("gitea: updating pull request %d of %s: %w", number, repoPath(repo), ports.ErrConflict)
	}
	return fmt.Errorf("gitea: updating pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status,
		apiMessage(data))
}

// PullRequestFiles returns the paths a pull request changes, both the old and the
// new path of a renamed file. A list that fills all maxIssuePages pages is
// ErrTooManyFiles, not cut short: the caller may be checking every path.
func (g *gitea) PullRequestFiles(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	var out []string
	for page := 1; ; page++ {
		if page > maxIssuePages {
			return nil, fmt.Errorf("gitea: pull request %d of %s changes %d files or more: %w",
				number, repoPath(repo), maxIssuePages*issuePageSize, ports.ErrTooManyFiles)
		}
		status, data, err := g.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/pulls/%d/files?page=%d&limit=%d",
			repoPath(repo), number, page, issuePageSize), nil)
		if err != nil {
			return nil, err
		}
		var files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
		}
		if status != http.StatusOK || json.Unmarshal(data, &files) != nil {
			return nil, fmt.Errorf("gitea: listing the files of pull request %d of %s failed (HTTP %d): %s",
				number, repoPath(repo), status, apiMessage(data))
		}
		for _, f := range files {
			out = append(out, f.Filename)
			if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
				out = append(out, f.PreviousFilename) // a rename deletes its old path
			}
		}
		if len(files) < issuePageSize {
			return out, nil
		}
	}
}

// PullRequestCommits returns a pull request's commits, oldest first, with
// their authors' emails and parent counts, without their files.
func (g *gitea) PullRequestCommits(ctx context.Context, repo ports.Repository, number int) ([]ports.PullCommit, error) {
	var out []ports.PullCommit
	for page := 1; ; page++ {
		if page > maxIssuePages {
			return nil, fmt.Errorf("gitea: pull request %d of %s has %d commits or more", number, repoPath(repo),
				maxIssuePages*issuePageSize)
		}
		status, data, err := g.do(ctx, http.MethodGet, fmt.Sprintf(
			"/api/v1/repos/%s/pulls/%d/commits?page=%d&limit=%d&verification=false&files=false",
			repoPath(repo), number, page, issuePageSize), nil)
		if err != nil {
			return nil, err
		}
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("gitea: pull request %d of %s: %w", number, repoPath(repo), ports.ErrPullRequestNotFound)
		}
		var commits []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Author struct {
					Email string `json:"email"`
				} `json:"author"`
			} `json:"commit"`
			Parents []struct {
				SHA string `json:"sha"`
			} `json:"parents"`
		}
		if status != http.StatusOK || json.Unmarshal(data, &commits) != nil {
			return nil, fmt.Errorf("gitea: listing the commits of pull request %d of %s failed (HTTP %d): %s",
				number, repoPath(repo), status, apiMessage(data))
		}
		for _, c := range commits {
			out = append(out, ports.PullCommit{SHA: c.SHA, AuthorEmail: c.Commit.Author.Email, Parents: len(c.Parents)})
		}
		if len(commits) < issuePageSize {
			return out, nil
		}
	}
}

// ClosePullRequest closes a pull request without merging it.
func (g *gitea) ClosePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	payload, _ := json.Marshal(struct {
		State string `json:"state"`
	}{stateClosed})
	status, data, err := g.do(ctx, http.MethodPatch, "/api/v1/repos/"+repoPath(repo)+"/pulls/"+strconv.Itoa(number), payload)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return fmt.Errorf("gitea: closing pull request %d of %s failed (HTTP %d): %s", number, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

func (g *gitea) DeleteBranch(ctx context.Context, repo ports.Repository, branch string) error {
	status, data, err := g.do(ctx, http.MethodDelete, branchPath(repo, branch), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent && status != http.StatusNotFound {
		return fmt.Errorf("gitea: deleting branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

func (g *gitea) HasBranch(ctx context.Context, repo ports.Repository, branch string) (bool, error) {
	status, data, err := g.do(ctx, http.MethodGet, branchPath(repo, branch), nil)
	if err != nil {
		return false, err
	}
	switch status {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("gitea: reading branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
}

func (g *gitea) BranchCommit(ctx context.Context, repo ports.Repository, branch string) (string, error) {
	status, data, err := g.do(ctx, http.MethodGet, branchPath(repo, branch), nil)
	if err != nil {
		return "", err
	}
	if status == http.StatusNotFound {
		return "", nil
	}
	var b struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &b) != nil || b.Commit.ID == "" {
		return "", fmt.Errorf("gitea: reading branch %s of %s failed (HTTP %d): %s", branch, repoPath(repo), status, apiMessage(data))
	}
	return b.Commit.ID, nil
}

// CreateBranch creates branch at commit: Gitea takes a commit ID as the ref
// to branch from.
func (g *gitea) CreateBranch(ctx context.Context, repo ports.Repository, branch, commit string) error {
	payload, _ := json.Marshal(map[string]string{"new_branch_name": branch, "old_ref_name": commit})
	status, data, err := g.do(ctx, http.MethodPost, "/api/v1/repos/"+repoPath(repo)+"/branches", payload)
	if err != nil {
		return err
	}
	if status != http.StatusCreated {
		return fmt.Errorf("gitea: creating branch %s at %s in %s failed (HTTP %d): %s", branch, commit, repoPath(repo), status, apiMessage(data))
	}
	return nil
}

// branchPath is the API path of branch in repo. Gitea takes the branch's
// slashes as they are; each segment is escaped.
func branchPath(repo ports.Repository, branch string) string {
	segments := strings.Split(branch, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "/api/v1/repos/" + repoPath(repo) + "/branches/" + strings.Join(segments, "/")
}

func repoPath(repo ports.Repository) string {
	return url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name)
}

func randomSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CheckLog returns the log of the CI job a check status links to, such as
// /apps/app/actions/runs/27/jobs/27, or ErrNoCILog when the job started and
// Gitea has no log of it.
func (g *gitea) CheckLog(ctx context.Context, repo ports.Repository, checkURL string) (string, error) {
	_, job, ok := strings.Cut(checkURL, "/jobs/")
	job = strings.Trim(job, "/")
	if !ok || job == "" || strings.Contains(job, "/") {
		return "", fmt.Errorf("gitea: %q does not link to a CI job", checkURL)
	}
	status, data, err := g.do(ctx, http.MethodGet,
		"/api/v1/repos/"+repoPath(repo)+"/actions/jobs/"+url.PathEscape(job)+"/logs", nil)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusNotFound && strings.Contains(apiMessage(data), "logs not found"),
		status == http.StatusOK && strings.TrimSpace(string(data)) == "":
		// Gitea has no log file for a job whose runner sent no line.
		return "", fmt.Errorf("gitea: job %s: %w", job, ports.ErrNoCILog)
	case status != http.StatusOK:
		return "", fmt.Errorf("gitea: reading the log of job %s failed (HTTP %d): %s", job, status, apiMessage(data))
	}
	return string(data), nil
}

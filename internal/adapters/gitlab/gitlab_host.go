/*
Copyright 2026 The theos Authors.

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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/JairJosafath/theos/internal/adapters/git"
	"github.com/JairJosafath/theos/internal/model"
	"github.com/JairJosafath/theos/internal/ports"
	"github.com/JairJosafath/theos/internal/scaffold"
)

// The GitLab side of the Git host ports, for a project without a cluster
// (docs/plans/no-cluster.md, step 9; #296): contract.NoCluster's subset of
// GitHost, Issues and IssueComments. Repositories are projects of the
// owner's namespace, a group or the token's user; pull requests are merge
// requests, numbered by their iid; issues are numbered by theirs. Git goes
// over HTTPS as here, the rest through the REST API at <url>/api/v4, so a
// self-managed instance under a path works as gitlab.com does.
//
// Files and branches go over Git, as on GitHub (internal/adapters/git), in
// gitlab_host.go with the statuses; merge
// requests are in gitlab_host_merges.go and issues, labels, dependencies,
// comments and milestones in gitlab_host_issues.go, and the branch and tag
// rules in gitlab_host_rules.go. What a host without a
// cluster is never asked (contract.NoCluster) answers errNotServed: the
// accounts' access, the source at a tag and releases. GitLab as a
// cluster's host, #299, builds on this and serves them.

// gitUsername is the user name GitLab takes over Git with a token as the
// password: an OAuth token needs it, and a personal access token takes any.
const gitUsername = "oauth2"

// The keys and values GitLab's API takes more than once.
const (
	keyRef         = "ref"
	keyDescription = "description"
	keyState       = "state"
	keyName        = "name"
	keyTitle       = "title"
	keyStateEvent  = "state_event"
	stateClosed    = "closed"
	eventClose     = "close"
)

// pageSize is how many items a listing asks GitLab for at once, its most.
const pageSize = 100

// maxBody bounds an answer's body: a page of 100 issues with their bodies.
const maxBody = 32 << 20

// errNotServed is the error of a call GitLab's adapter does not serve yet:
// no project without a cluster makes it (contract.NoCluster), and GitLab as
// a cluster's host is #299.
var errNotServed = errors.New("gitlab: not served without a cluster yet (GitLab as a cluster's host is #299)")

// Host is what the GitLab adapter serves of a Git host: GitHost, Issues and
// IssueComments, contract.NoCluster's subset in full.
type Host interface {
	ports.GitHost
	ports.Issues
	ports.IssueComments
}

// host is the Host of one owner, a group (or a subgroup, group/sub) or the
// token's user, on gitlab.com or a self-managed instance.
type host struct {
	// api is the REST API's root, .../api/v4; web is where projects are
	// browsed and cloned from.
	api, web *url.URL
	owner    string
	token    string
	creds    ports.Credentials
	http     *http.Client
	packages ports.Packages
}

// GitHost returns the GitHost of cfg's owner, as Host does.
func (c Client) GitHost(cfg ports.Config) (ports.GitHost, error) { return c.Host(cfg) }

// Host returns the GitHost, Issues and IssueComments of cfg's owner. cfg.URL
// is the instance, https://gitlab.com when "" (model.GitLabWeb), or a
// self-managed one at any address, a path under it included; its API is
// <url>/api/v4. cfg.Credentials.Token is a token of an account that may
// create projects in the owner's namespace and maintain them: a personal,
// group or OAuth token, sent as a bearer token to the API and as the
// password of oauth2 over Git.
func (c Client) Host(cfg ports.Config) (Host, error) {
	if cfg.Owner == "" {
		return nil, errors.New("gitlab: owner is required")
	}
	if cfg.Credentials.Token == "" {
		return nil, errors.New("gitlab: token is required")
	}
	hosts := model.GitLabHostsOf(cfg.URL)
	web, err := url.Parse(hosts.Web)
	if err != nil || (web.Scheme != "https" && web.Scheme != "http") || web.Host == "" {
		return nil, fmt.Errorf("gitlab: invalid URL %q", cfg.URL)
	}
	api, err := url.Parse(hosts.API)
	if err != nil {
		return nil, fmt.Errorf("gitlab: invalid URL %q", cfg.URL)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{}
	}
	return &host{api: api, web: web, owner: strings.Trim(cfg.Owner, "/"), token: cfg.Credentials.Token,
		creds: ports.Credentials{Username: gitUsername, Token: cfg.Credentials.Token}, http: client,
		packages: cfg.Packages}, nil
}

// Repository returns the project's addresses without asking GitLab. GitLab
// serves a Go module from its repository, so the owner's modules are the
// paths below GoPrivate. Its npm registry is the instance's, under the
// scope of the owner's top-level group unless the GitProvider names
// others; it has a Python index only where the GitProvider names one.
func (h *host) Repository(name string) ports.Repository {
	at := h.web.JoinPath(h.owner, name).String()
	scope, registry := h.packages.NpmScope, h.packages.NpmRegistry
	if scope == "" {
		top, _, _ := strings.Cut(h.owner, "/")
		scope = "@" + strings.ToLower(top)
	}
	if registry == "" {
		registry = h.api.JoinPath("packages", "npm").String() + "/"
	}
	return ports.Repository{Owner: h.owner, Name: name, CloneURL: at + ".git", WebURL: at,
		GoPrivate: h.web.Hostname() + "/" + h.owner, NpmScope: scope, NpmRegistry: registry,
		PyPIIndex: h.packages.PyPIIndex, PyPIUpload: h.packages.PyPIUpload}
}

// projectPath is the API's path of repo's project, its full path escaped as
// GitLab's :id takes it.
func projectPath(repo ports.Repository) string {
	return "/projects/" + url.PathEscape(repo.Owner+"/"+repo.Name)
}

// answer is a response GitLab gave.
type answer struct {
	status int
	data   []byte
	header http.Header
}

// do sends one API call and returns GitLab's answer; an error is the
// network's.
func (h *host) do(ctx context.Context, method, path string, body any) (answer, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return answer{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.api.String()+path, reader)
	if err != nil {
		return answer{}, err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "theos")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.http.Do(req) //nolint:gosec // to the configured GitLab API
	if err != nil {
		return answer{}, fmt.Errorf("gitlab: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return answer{}, fmt.Errorf("gitlab: %s %s: %w", method, path, err)
	}
	return answer{status: resp.StatusCode, data: data, header: resp.Header}, nil
}

// failed is the error of a call GitLab answered a with, when it wanted another.
func failed(what string, a answer) error {
	resp := &http.Response{StatusCode: a.status}
	return fmt.Errorf("gitlab: %s failed (HTTP %d): %s", what, a.status, gitlabMessage(resp, a.data))
}

// call sends one API call, wants one of statuses back and decodes its body
// into out, unless out is nil.
func (h *host) call(ctx context.Context, what, method, path string, body, out any, statuses ...int) (answer, error) {
	a, err := h.do(ctx, method, path, body)
	if err != nil {
		return a, err
	}
	for _, s := range statuses {
		if a.status == s {
			if out != nil && json.Unmarshal(a.data, out) != nil {
				return a, fmt.Errorf("gitlab: %s: unreadable answer", what)
			}
			return a, nil
		}
	}
	return a, failed(what, a)
}

// list reads every page of a listing at path, with query, into items.
func (h *host) list(ctx context.Context, what, path string, query url.Values) ([]json.RawMessage, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("per_page", strconv.Itoa(pageSize))
	var out []json.RawMessage
	for page := 1; ; {
		query.Set("page", strconv.Itoa(page))
		var items []json.RawMessage
		a, err := h.call(ctx, what, http.MethodGet, path+"?"+query.Encode(), nil, &items, http.StatusOK)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		next, err := strconv.Atoi(a.header.Get("X-Next-Page"))
		if err != nil || next <= page {
			// No next page: GitLab sends an empty X-Next-Page on the last.
			return out, nil
		}
		page = next
	}
}

// decode decodes each item into a T.
func decode[T any](items []json.RawMessage, what string) ([]T, error) {
	out := make([]T, 0, len(items))
	for _, raw := range items {
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("gitlab: %s: unreadable answer", what)
		}
		out = append(out, v)
	}
	return out, nil
}

// EnsureRepository returns the owner's project name, making it, private and
// empty, when the owner has none. Merge requests squash, and a merged
// branch goes with its merge.
func (h *host) EnsureRepository(ctx context.Context, name, description string) (ports.Repository, error) {
	repo := h.Repository(name)
	what := "reading project " + h.owner + "/" + name
	a, err := h.call(ctx, what, http.MethodGet, projectPath(repo), nil, nil, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.Repository{}, err
	}
	if a.status == http.StatusOK {
		return repo, nil
	}
	var namespace struct {
		ID int64 `json:"id"`
	}
	a, err = h.call(ctx, "reading namespace "+h.owner, http.MethodGet, "/namespaces/"+url.PathEscape(h.owner), nil,
		&namespace, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.Repository{}, err
	}
	if a.status == http.StatusNotFound {
		return ports.Repository{}, fmt.Errorf("gitlab: %s is neither a group the token may see nor the token's "+
			"own namespace", h.owner)
	}
	create := map[string]any{keyName: name, "path": name, "namespace_id": namespace.ID, keyDescription: description,
		"visibility": "private", "initialize_with_readme": false, "default_branch": ports.DefaultBranch,
		"squash_option": "always", "remove_source_branch_after_merge": true, "merge_method": "merge"}
	if _, err := h.call(ctx, "creating project "+h.owner+"/"+name, http.MethodPost, "/projects", create, nil,
		http.StatusCreated); err != nil {
		return ports.Repository{}, err
	}
	return repo, nil
}

// Login returns the username of the account the token is of.
func (h *host) Login(ctx context.Context) (string, error) {
	var user struct {
		Username string `json:"username"`
	}
	if _, err := h.call(ctx, "reading the token's account", http.MethodGet, "/user", nil, &user,
		http.StatusOK); err != nil {
		return "", err
	}
	if user.Username == "" {
		return "", errors.New("gitlab: reading the token's account: no username in the answer")
	}
	return user.Username, nil
}

// History returns the default branch's newest commits over Git.
func (h *host) History(ctx context.Context, repo ports.Repository, limit int) ([]ports.Commit, error) {
	return git.History(ctx, repo.CloneURL, &h.creds, limit)
}

// PushInitialCommit pushes files as the repository's first commit, on main.
func (h *host) PushInitialCommit(ctx context.Context, repo ports.Repository, files scaffold.Tree, message string,
	author ports.Signature) (string, error) {
	return git.PushInitialCommit(ctx, repo.CloneURL, &h.creds, files, message, author)
}

// ReadFiles reads paths from branch over Git, at the commit it is at now.
func (h *host) ReadFiles(ctx context.Context, repo ports.Repository, branch string, paths []string) (scaffold.Tree,
	string, error) {
	return git.ReadFiles(ctx, repo.CloneURL, &h.creds, branch, paths)
}

// PushBranch builds one commit on base over Git and force-pushes it as branch.
func (h *host) PushBranch(ctx context.Context, repo ports.Repository, base, branch string, files scaffold.Tree,
	removes []string, message string, author ports.Signature) (string, error) {
	return git.PushBranch(ctx, repo.CloneURL, &h.creds, base, branch, files, removes, message, author)
}

// PushDefaultBranch builds one commit on base over Git and pushes it to the
// default branch without force.
func (h *host) PushDefaultBranch(ctx context.Context, repo ports.Repository, base string, files scaffold.Tree,
	removes []string, message string, author ports.Signature) (string, error) {
	return git.PushDefaultBranch(ctx, repo.CloneURL, &h.creds, base, files, removes, message, author)
}

// commitBody is a commit as GitLab's API has it.
type commitBody struct {
	ID string `json:"id"`
}

// commitOf returns the commit ref (a SHA, a branch or a tag) names, "" for a
// ref the project doesn't have or a project with no commit.
func (h *host) commitOf(ctx context.Context, repo ports.Repository, ref string) (string, error) {
	var c commitBody
	a, err := h.call(ctx, "reading "+ref+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/repository/commits/"+url.PathEscape(ref), nil, &c, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return "", err
	}
	return c.ID, nil
}

// branchPath is the API's path of branch in repo.
func branchPath(repo ports.Repository, branch string) string {
	return projectPath(repo) + "/repository/branches/" + url.PathEscape(branch)
}

// HasBranch reports whether the repository has branch.
func (h *host) HasBranch(ctx context.Context, repo ports.Repository, branch string) (bool, error) {
	sha, err := h.BranchCommit(ctx, repo, branch)
	return sha != "", err
}

// BranchCommit returns the commit branch is at, or "" without the branch.
func (h *host) BranchCommit(ctx context.Context, repo ports.Repository, branch string) (string, error) {
	var b struct {
		Commit commitBody `json:"commit"`
	}
	a, err := h.call(ctx, "reading branch "+branch+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		branchPath(repo, branch), nil, &b, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return "", err
	}
	return b.Commit.ID, nil
}

// CreateBranch makes branch at commit; a branch that exists is an error.
// GitLab creates a branch once: of several creations at once, one goes
// through, which is what a claim rests on (decision 8).
func (h *host) CreateBranch(ctx context.Context, repo ports.Repository, branch, commit string) error {
	_, err := h.call(ctx, "creating branch "+branch+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/repository/branches", map[string]string{"branch": branch, keyRef: commit}, nil,
		http.StatusCreated)
	return err
}

// DeleteBranch deletes branch; one that is gone already is no error.
func (h *host) DeleteBranch(ctx context.Context, repo ports.Repository, branch string) error {
	_, err := h.call(ctx, "deleting branch "+branch+" of "+repo.Owner+"/"+repo.Name, http.MethodDelete,
		branchPath(repo, branch), nil, nil, http.StatusNoContent, http.StatusNotFound)
	return err
}

// GetTag returns the commit tag names, or "" without the tag.
func (h *host) GetTag(ctx context.Context, repo ports.Repository, tag string) (string, error) {
	var t struct {
		Commit commitBody `json:"commit"`
	}
	a, err := h.call(ctx, "reading tag "+tag+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/repository/tags/"+url.PathEscape(tag), nil, &t, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return "", err
	}
	return t.Commit.ID, nil
}

// CreateTag makes the annotated tag at commit, with message; a tag that
// exists is an error, and is never moved.
func (h *host) CreateTag(ctx context.Context, repo ports.Repository, tag, commit, message string) error {
	_, err := h.call(ctx, "creating tag "+tag+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/repository/tags", map[string]string{"tag_name": tag, keyRef: commit, "message": message},
		nil, http.StatusCreated)
	return err
}

// statusBody is a commit status as GitLab has it: a job's, under the job's
// name, or one another system set.
type statusBody struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	TargetURL   string `json:"target_url"`
	Description string `json:"description"`
}

// checkState is the port's state of a GitLab status: a job that runs or
// waits is pending, a failed one a failure, a canceled one an error.
func checkState(status string) string {
	switch status {
	case "success":
		return ports.CheckSuccess
	case "failed":
		return ports.CheckFailure
	case "canceled":
		return ports.CheckError
	case "skipped":
		return "skipped"
	default:
		return ports.CheckPending
	}
}

// gitlabState is the GitLab status of the port's state.
func gitlabState(state string) string {
	switch state {
	case ports.CheckSuccess:
		return "success"
	case ports.CheckFailure, ports.CheckError:
		return "failed"
	default:
		return "pending"
	}
}

// statuses returns the newest status of each name on sha.
func (h *host) statuses(ctx context.Context, repo ports.Repository, sha string) ([]statusBody, error) {
	what := "reading the statuses of " + sha + " in " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/repository/commits/"+url.PathEscape(sha)+"/statuses",
		url.Values{"all": {"true"}})
	if err != nil {
		return nil, err
	}
	all, err := decode[statusBody](items, what)
	if err != nil {
		return nil, err
	}
	newest := map[string]statusBody{}
	var names []string
	for _, s := range all {
		old, seen := newest[s.Name]
		if !seen {
			names = append(names, s.Name)
		}
		if !seen || s.ID > old.ID {
			newest[s.Name] = s
		}
	}
	out := make([]statusBody, 0, len(names))
	for _, n := range names {
		out = append(out, newest[n])
	}
	return out, nil
}

// CombinedStatus combines the newest status of each name on the commit ref
// names: a failure or an error fails it, then one pending keeps it pending,
// and it passes when every one passed or was skipped; "" with none.
func (h *host) CombinedStatus(ctx context.Context, repo ports.Repository, ref string) (ports.CheckStatus, error) {
	sha, err := h.commitOf(ctx, repo, ref)
	if err != nil || sha == "" {
		return ports.CheckStatus{Commit: sha, Contexts: map[string]string{}}, err
	}
	list, err := h.statuses(ctx, repo, sha)
	if err != nil {
		return ports.CheckStatus{}, err
	}
	st := ports.CheckStatus{Commit: sha, Contexts: map[string]string{}}
	failing, pending := false, false
	for _, s := range list {
		state := checkState(s.Status)
		st.Contexts[s.Name] = state
		switch state {
		case ports.CheckFailure, ports.CheckError:
			failing = true
		case ports.CheckPending:
			pending = true
		}
	}
	switch {
	case len(list) == 0:
	case failing:
		st.State = ports.CheckFailure
	case pending:
		st.State = ports.CheckPending
	default:
		st.State = ports.CheckSuccess
	}
	return st, nil
}

// CommitStatuses returns the newest status of each name on sha.
func (h *host) CommitStatuses(ctx context.Context, repo ports.Repository, sha string) ([]ports.CommitStatus, error) {
	list, err := h.statuses(ctx, repo, sha)
	if err != nil {
		return nil, err
	}
	out := make([]ports.CommitStatus, 0, len(list))
	for _, s := range list {
		out = append(out, ports.CommitStatus{Context: s.Name, State: checkState(s.Status), TargetURL: s.TargetURL,
			Description: s.Description})
	}
	return out, nil
}

// SetCommitStatus writes status onto sha under its context, as an external
// system's: GitLab keeps it beside its jobs' own.
func (h *host) SetCommitStatus(ctx context.Context, repo ports.Repository, sha string, status ports.CommitStatus) error {
	body := map[string]string{keyState: gitlabState(status.State), keyName: status.Context}
	if status.TargetURL != "" {
		body["target_url"] = status.TargetURL
	}
	if status.Description != "" {
		body[keyDescription] = status.Description
	}
	_, err := h.call(ctx, "setting status "+status.Context+" on "+sha, http.MethodPost,
		projectPath(repo)+"/statuses/"+url.PathEscape(sha), body, nil, http.StatusCreated, http.StatusOK)
	return err
}

// CommitTree is not served: GitLab's commits API names no tree.
func (h *host) CommitTree(context.Context, ports.Repository, string) (string, error) {
	return "", errNotServed
}

// AccountAccess is not served without a cluster (#299).
func (h *host) AccountAccess(context.Context, ports.Repository, string) (ports.Access, error) {
	return "", errNotServed
}

// GiveWriteAccess is not served without a cluster (#299).
func (h *host) GiveWriteAccess(context.Context, ports.Repository, string) error { return errNotServed }

// RemoveAccountAccess is not served without a cluster (#299).
func (h *host) RemoveAccountAccess(context.Context, ports.Repository, string) error {
	return errNotServed
}

// GetRelease is not served without a cluster: a release is a tag a person
// pushes there (#299).
func (h *host) GetRelease(context.Context, ports.Repository, string) (*ports.Release, error) {
	return nil, errNotServed
}

// OpenReleaseAsset is not served without a cluster (#299).
func (h *host) OpenReleaseAsset(context.Context, ports.Repository, ports.ReleaseAsset) (io.ReadCloser, int64, error) {
	return nil, 0, errNotServed
}

// SetReleaseBody is not served without a cluster (#299).
func (h *host) SetReleaseBody(context.Context, ports.Repository, int64, string) error {
	return errNotServed
}

// ReadSource is not served without a cluster (#299).
func (h *host) ReadSource(context.Context, ports.Repository, string, func(ports.SourceFile, io.Reader) error) error {
	return errNotServed
}

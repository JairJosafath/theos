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

package gitlabtest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi" //nolint:gosec // a test fake on Go 1.26, long past the 1.6.3 Httpoxy fix
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Host is a fake GitLab for the Git host adapter (#296), apart from Server,
// the deploy target's: each project's Git is a bare repository on disk,
// served by Git's own git-http-backend at URL() + "/<namespace>/<name>.git",
// so a push and a clone are real ones, and the REST API is under URL() +
// "/api/v4". It serves, as GitLab documents them (docs.gitlab.com/api/):
//
//	GET    /user, /users?username=          the token's account; a user by name
//	GET    /namespaces/:id                  a group or a user's namespace, 404 without it
//	POST   /projects; GET, PUT /projects/:id make a project in a namespace; read one, 404 without it; set merge settings
//	GET, POST, DELETE .../repository/branches[/:branch]  a branch; make one once (400 when it exists); delete
//	GET    .../repository/commits/:ref      the commit a SHA, a branch or a tag names, 404 without it
//	GET    .../repository/commits/:sha/statuses, POST .../statuses/:sha  a commit's statuses, oldest first; set one
//	GET, POST .../repository/tags[/:tag]    a tag; make one once
//	POST, DELETE .../protected_branches[/:name], POST .../protected_tags (409 when there)
//
// and, in host_merges.go, merge requests with their diffs, commits, notes,
// approvals and merges, and, in host_issues.go, labels, issues with their
// notes, and milestones. A list answers 100 a page at most, with
// X-Next-Page. Every API call needs a token New or AddUser made, as a
// bearer token or PRIVATE-TOKEN, and Git the same token as the password.
// What it doesn't serve answers 404, and Unserved lists those calls.
type Host struct {
	srv  *httptest.Server
	root string
	// dir holds the bare repositories, <namespace>/<name>.git.
	dir string
	git *cgi.Handler

	mu sync.Mutex
	// tokens are the tokens the instance takes, each with its account's
	// username; users number the accounts and groups the groups.
	tokens   map[string]string
	users    map[string]int64
	groups   map[string]int64
	projects map[string]*hostProject
	nextID   int64
	clock    time.Time
	unserved []string
	acting   string
	// admin is the instance's first account, which administers every
	// project (host_cluster.go has the roles of the others).
	admin            string
	projectTokens    map[int64]*projectToken
	groupHooks       map[string][]*hostHook
	outbox           []delivery
	groupHooksOff    bool
	projectTokensOff bool
	// registry is the container registry's host, "" for none.
	registry string
}

// hostProject is what the fake keeps of a project beside its Git.
type hostProject struct {
	id                  int64
	namespace, name     string
	description         string
	onlyIfPipelinePass  bool
	protectedBranches   map[string]protectedBranch
	protectedTags       []string
	statuses            map[string][]hostStatus
	labels              []*hostLabel
	issues              []*hostIssue
	milestones          []*hostMilestone
	mergeRequests       []*hostMergeRequest
	nextIssue, nextMRID int
	members             map[string]int
	variables           map[string]string
	releases            []*hostRelease
	packages            map[string][]byte
	pipelines           []*hostPipeline
	hooks               []*hostHook
}

type protectedBranch struct {
	Name            string `json:"name"`
	PushAccessLevel int    `json:"push_access_level"`
	MergeAccess     int    `json:"merge_access_level"`
	AllowForcePush  bool   `json:"allow_force_push"`
}

type hostStatus struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	TargetURL   string `json:"target_url"`
	Description string `json:"description"`
}

// The words the fake host's API says more than once.
const (
	hostEventClose       = "close"
	hostClosed           = "closed"
	hostOpened           = "opened"
	hostActive           = "active"
	segCommits           = "commits"
	segNotes             = "notes"
	segUser              = "user"
	segProjects          = "projects"
	segRepositoryH       = "repository"
	segTags              = "tags"
	keyUsername          = "username"
	keyWebURL            = "web_url"
	keyDescription       = "description"
	keyMessage           = "message"
	keyTitle             = "title"
	keyPath              = "path"
	segStatuses          = "statuses"
	segProtectedBranches = "protected_branches"
)

// NewHost starts a fake GitLab whose user username holds token, an
// administrator of every project, closed when t ends. It skips the test
// where Git has no git-http-backend.
func NewHost(t *testing.T, username, token string) *Host { return NewHostUnder(t, "", username, token) }

// NewHostUnder is NewHost under the relative URL root root ("/gitlab"), as
// a self-managed instance served under a path.
func NewHostUnder(t *testing.T, root, username, token string) *Host {
	t.Helper()
	dir := t.TempDir()
	h, err := StartHost(dir, root, username, token)
	if errors.Is(err, ErrNoGitBackend) {
		t.Skip(err.Error())
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

// ErrNoGitBackend is StartHost's error where Git has no git-http-backend.
var ErrNoGitBackend = errors.New("git has no git-http-backend")

// StartHost starts a fake GitLab under root, its repositories in dir, as
// NewHostUnder does, for a suite with no testing.T; Close stops it.
func StartHost(dir, root, username, token string) (*Host, error) {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return nil, fmt.Errorf("%w: no git on PATH: %w", ErrNoGitBackend, err)
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoGitBackend, err)
	}
	root = strings.TrimRight(root, "/")
	h := &Host{root: root, dir: dir, tokens: map[string]string{}, users: map[string]int64{},
		groups: map[string]int64{}, projects: map[string]*hostProject{}, admin: username,
		projectTokens: map[int64]*projectToken{}, groupHooks: map[string][]*hostHook{},
		clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	h.git = &cgi.Handler{Path: backend, Root: root,
		Env: []string{"GIT_PROJECT_ROOT=" + h.dir, "GIT_HTTP_EXPORT_ALL=1"}}
	h.AddUser(username, token)
	h.srv = httptest.NewServer(http.HandlerFunc(h.serve))
	return h, nil
}

// Close stops the fake.
func (h *Host) Close() { h.srv.Close() }

// URL is the instance's address, its relative root included: a
// GitProvider's spec.url.
func (h *Host) URL() string { return h.srv.URL + h.root }

// AddUser makes an account with a token of its own, which the API and Git
// take, and a namespace of its username.
func (h *Host) AddUser(username, token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tokens[token] = username
	h.nextID++
	h.users[username] = h.nextID
}

// AddGroup makes a group, a namespace projects can be made in.
func (h *Host) AddGroup(path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID++
	h.groups[path] = h.nextID
}

// Unserved lists the calls the fake answered 404 because it has no such
// endpoint, as "METHOD /path".
func (h *Host) Unserved() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.unserved)
}

// SetStatus reports state for name on sha in the project at full path, as a
// job does.
func (h *Host) SetStatus(full, sha, name, state string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.projects[full]
	h.nextID++
	p.statuses[sha] = append(p.statuses[sha], hostStatus{ID: h.nextID, Name: name, Status: state})
}

// tick is the time of the next thing the fake stamps, a second after the last.
func (h *Host) tick() time.Time {
	h.clock = h.clock.Add(time.Second)
	return h.clock
}

func (h *Host) serve(w http.ResponseWriter, r *http.Request) {
	path, ok := strings.CutPrefix(r.URL.EscapedPath(), h.root+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if strings.Contains(path, ".git/") {
		h.serveGit(w, r, path)
		return
	}
	api, ok := strings.CutPrefix(path, "api/v4/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	token := r.Header.Get("PRIVATE-TOKEN")
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		token = bearer
	}
	defer h.flush()
	h.mu.Lock()
	defer h.mu.Unlock()
	user, known := h.tokens[token]
	if !known {
		reply(w, http.StatusUnauthorized, msg("401 Unauthorized"))
		return
	}
	h.acting = user
	seg := strings.Split(api, "/")
	for i, s := range seg {
		if u, err := url.PathUnescape(s); err == nil {
			seg[i] = u
		}
	}
	switch {
	case r.Method == http.MethodGet && api == segUser:
		reply(w, http.StatusOK, map[string]any{"id": h.users[user], keyUsername: user})
	case r.Method == http.MethodGet && api == "users":
		h.findUser(w, r)
	case r.Method == http.MethodGet && len(seg) == 2 && seg[0] == "namespaces":
		h.namespace(w, seg[1])
	case r.Method == http.MethodPost && api == segProjects:
		h.createProject(w, r)
	case len(seg) >= 3 && seg[0] == "groups" && seg[2] == "hooks":
		h.groupHooksAPI(w, r, seg[1], seg[3:])
	case len(seg) >= 2 && seg[0] == segProjects:
		p := h.projects[seg[1]]
		if p == nil {
			for _, q := range h.projects {
				if strconv.FormatInt(q.id, 10) == seg[1] {
					p = q
				}
			}
		}
		if p == nil || h.level(p, user) == 0 {
			reply(w, http.StatusNotFound, msg("404 Project Not Found"))
			return
		}
		h.project(w, r, p, seg[2:])
	default:
		h.notServed(w, r)
	}
}

func (h *Host) notServed(w http.ResponseWriter, r *http.Request) {
	h.unserved = append(h.unserved, r.Method+" "+r.URL.Path)
	reply(w, http.StatusNotFound, msg("404 Not Found"))
}

// decodeBody reads a JSON body into v; GitLab takes form and query
// parameters too, which the adapter doesn't send.
func decodeBody(r *http.Request, v any) bool {
	return json.NewDecoder(r.Body).Decode(v) == nil
}

func (h *Host) findUser(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get(keyUsername)
	out := []map[string]any{}
	if id, ok := h.users[name]; ok {
		out = append(out, map[string]any{"id": id, keyUsername: name})
	}
	reply(w, http.StatusOK, out)
}

func (h *Host) namespace(w http.ResponseWriter, path string) {
	if id, ok := h.groups[path]; ok {
		reply(w, http.StatusOK, map[string]any{"id": id, "full_path": path, "kind": "group"})
		return
	}
	if id, ok := h.users[path]; ok && path == h.acting {
		reply(w, http.StatusOK, map[string]any{"id": id, "full_path": path, "kind": segUser})
		return
	}
	reply(w, http.StatusNotFound, msg("404 Namespace Not Found"))
}

// namespaceOf is the path of the namespace id, "" when none has it.
func (h *Host) namespaceOf(id int64) string {
	for path, g := range h.groups {
		if g == id {
			return path
		}
	}
	for user, u := range h.users {
		if u == id && user == h.acting {
			return user
		}
	}
	return ""
}

// repoDir is where a project's bare repository is: named by its ID, so no
// request names a directory; serveGit maps the project's path to it.
func (h *Host) repoDir(p *hostProject) string {
	return filepath.Join(h.dir, strconv.FormatInt(p.id, 10)+".git")
}

func (h *Host) createProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Path        string `json:"path"`
		NamespaceID int64  `json:"namespace_id"`
		Description string `json:"description"`
		InitReadme  bool   `json:"initialize_with_readme"`
	}
	if !decodeBody(r, &body) || !projectName.MatchString(body.Path) {
		reply(w, http.StatusBadRequest, msg("path is missing"))
		return
	}
	namespace := h.namespaceOf(body.NamespaceID)
	if namespace == "" {
		reply(w, http.StatusNotFound, msg("404 Namespace Not Found"))
		return
	}
	full := namespace + "/" + body.Path
	if _, ok := h.projects[full]; ok {
		reply(w, http.StatusBadRequest, map[string]any{keyMessage: map[string][]string{keyPath: {"has already been taken"}}})
		return
	}
	h.nextID++
	p := &hostProject{id: h.nextID, namespace: namespace, name: body.Path, description: body.Description,
		protectedBranches: map[string]protectedBranch{}, statuses: map[string][]hostStatus{},
		members: map[string]int{}, variables: map[string]string{}, packages: map[string][]byte{}}
	dir := h.repoDir(p)
	for _, args := range [][]string{{"init", "--quiet", "--bare", "--initial-branch=main", dir},
		{"-C", dir, "config", "http.receivepack", "true"}} {
		//nolint:gosec // a test fake running git on its own temporary repositories
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			reply(w, http.StatusInternalServerError, msg(fmt.Sprintf("git %v: %v: %s", args, err, out)))
			return
		}
	}
	// The project's protected branches and tags hold a push in this hook.
	hook := filepath.Join(dir, "hooks", "pre-receive")
	err := os.MkdirAll(filepath.Dir(hook), 0o750)
	if err == nil {
		//nolint:gosec // a hook has to be executable, and the directory is the test's own
		err = os.WriteFile(hook, []byte(preReceive), 0o700)
	}
	if err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	h.projects[full] = p
	reply(w, http.StatusCreated, h.projectJSON(p))
}

func (h *Host) projectJSON(p *hostProject) map[string]any {
	full := p.namespace + "/" + p.name
	return map[string]any{"id": p.id, keyPath: p.name, keyFullPath: full, keyDescription: p.description,
		keyWebURL: h.URL() + "/" + full, "http_url_to_repo": h.URL() + "/" + full + ".git", "default_branch": "main",
		"only_allow_merge_if_pipeline_succeeds": p.onlyIfPipelinePass, "visibility": "private",
		"container_registry_image_prefix": h.imagePrefix(p)}
}

// serveGit serves Git's smart HTTP on a project to a token's account: a
// project's bot reaches its own project alone, and a push meets the
// project's protected branches and tags in the pre-receive hook.
func (h *Host) serveGit(w http.ResponseWriter, r *http.Request, path string) {
	_, password, ok := r.BasicAuth()
	defer h.flush()
	h.mu.Lock()
	user, known := h.tokens[password]
	full, rest, _ := strings.Cut(path, ".git/")
	p, exists := h.projects[full]
	held := ""
	var before map[string]string
	push := strings.HasSuffix(rest, "git-receive-pack") && r.Method == http.MethodPost
	if exists && known {
		exists = h.level(p, user) > 0
		held = h.held(p, user)
		if push {
			before = h.refs(p)
		}
	}
	h.mu.Unlock()
	switch {
	case !ok || !known:
		w.Header().Set("WWW-Authenticate", `Basic realm="GitLab"`)
		http.Error(w, "HTTP Basic: Access denied", http.StatusUnauthorized)
	case !exists:
		http.Error(w, "The project you were looking for could not be found.", http.StatusNotFound)
	default:
		// git-http-backend serves the repository at the project's ID.
		in := r.Clone(r.Context())
		in.URL.Path = h.root + "/" + strconv.FormatInt(p.id, 10) + ".git/" + rest
		in.URL.RawPath = ""
		git := *h.git
		git.Env = append(slices.Clone(h.git.Env), "GITLAB_FAKE_HELD="+held)
		git.ServeHTTP(w, in)
		if push {
			h.mu.Lock()
			h.pushed(p, before, h.refs(p))
			h.mu.Unlock()
		}
	}
}

// gitIn runs git in a project's repository and returns its trimmed output.
// Its arguments are the fake's own words and what git printed: a name a
// request gave goes to git on its input, gitStdin's, never as an argument.
func (h *Host) gitIn(p *hostProject, args ...string) (string, error) {
	return h.gitStdin(p, "", args...)
}

// gitStdin is gitIn with input on git's standard input.
func (h *Host) gitStdin(p *hostProject, input string, args ...string) (string, error) {
	//nolint:gosec // a test fake running git on its own temporary repositories
	cmd := exec.Command("git", append([]string{"-C", h.repoDir(p)}, args...)...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_NAME=gitlab", "GIT_COMMITTER_EMAIL=noreply@gitlab.test",
		"GIT_AUTHOR_NAME=gitlab", "GIT_AUTHOR_EMAIL=noreply@gitlab.test",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// projectName is a project's path the fake takes: one segment, as GitLab's,
// so no request names a directory outside the fake's own.
var projectName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// refName is a branch, a tag or a commit the fake takes from a request:
// what git takes as a name, never an option or a path out of refs/.
var refName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)

// validRef says whether ref is a name the fake hands git.
func validRef(ref string) bool {
	return refName.MatchString(ref) && !strings.Contains(ref, "..")
}

// commitOf is the commit the first of names that names one is, "" when
// none does: git reads the names on its input.
func (h *Host) commitOf(p *hostProject, names ...string) string {
	var input strings.Builder
	for _, n := range names {
		input.WriteString(n + "^{commit}\n")
	}
	out, err := h.gitStdin(p, input.String(), "cat-file", "--batch-check=%(objectname)")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(out, "\n") {
		if commitName.MatchString(line) {
			return line
		}
	}
	return ""
}

// commitName is a commit's full name, as git prints it.
var commitName = regexp.MustCompile(`^[0-9a-f]{40}$`)

// resolve is the commit ref names (a SHA, a branch or a tag), "" when none.
func (h *Host) resolve(p *hostProject, ref string) string {
	if !validRef(ref) {
		return ""
	}
	return h.commitOf(p, "refs/heads/"+ref, "refs/tags/"+ref, ref)
}

// branch is the commit branch is at, and whether there is the branch.
func (h *Host) branch(p *hostProject, name string) (string, bool) {
	if !validRef(name) {
		return "", false
	}
	c := h.commitOf(p, "refs/heads/"+name)
	return c, c != ""
}

// updateRefs runs update-ref's commands, one a line, all or none.
func (h *Host) updateRefs(p *hostProject, commands ...string) error {
	_, err := h.gitStdin(p, strings.Join(commands, "\n")+"\n", "update-ref", "--stdin")
	return err
}

func (h *Host) project(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	get, put := r.Method == http.MethodGet, r.Method == http.MethodPut
	n := len(rest)
	switch {
	case get && n == 0:
		reply(w, http.StatusOK, h.projectJSON(p))
	case put && n == 0:
		var body struct {
			OnlyIfPipeline *bool `json:"only_allow_merge_if_pipeline_succeeds"`
		}
		if !decodeBody(r, &body) {
			reply(w, http.StatusBadRequest, msg("unreadable body"))
			return
		}
		if body.OnlyIfPipeline != nil {
			p.onlyIfPipelinePass = *body.OnlyIfPipeline
		}
		reply(w, http.StatusOK, h.projectJSON(p))
	case get && n == 2 && rest[0] == segRepositoryH && rest[1] == "archive.zip":
		h.archive(w, r, p)
	case n >= 2 && rest[0] == segRepositoryH || n == 2 && rest[0] == segStatuses:
		h.repository(w, r, p, rest)
	case n >= 1 && (rest[0] == segProtectedBranches || rest[0] == "protected_tags"):
		h.protections(w, r, p, rest)
	case n >= 1 && rest[0] == "merge_requests":
		h.mergeRequests(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "labels":
		h.labelsAPI(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "issues":
		h.issuesAPI(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "milestones":
		h.milestonesAPI(w, r, p, rest[1:])
	default:
		h.clusterAPI(w, r, p, rest)
	}
}

// repository serves a project's branches, commits, statuses and tags.
func (h *Host) repository(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	get, post, n := r.Method == http.MethodGet, r.Method == http.MethodPost, len(rest)
	switch {
	case n >= 2 && rest[0] == segRepositoryH && rest[1] == "branches":
		h.branches(w, r, p, rest[2:])
	case get && n == 3 && rest[0] == segRepositoryH && rest[1] == segCommits:
		sha := h.resolve(p, rest[2])
		if sha == "" {
			reply(w, http.StatusNotFound, msg("404 Commit Not Found"))
			return
		}
		reply(w, http.StatusOK, map[string]any{"id": sha})
	case get && n == 4 && rest[0] == segRepositoryH && rest[1] == segCommits && rest[3] == segStatuses:
		page(w, r, slices.Clone(p.statuses[rest[2]]))
	case post && n == 2 && rest[0] == segStatuses:
		h.setStatus(w, r, p, rest[1])
	case n >= 2 && rest[0] == segRepositoryH && rest[1] == segTags:
		h.tags(w, r, p, rest[2:])
	case get && n == 4 && rest[0] == segRepositoryH && rest[1] == "files" && rest[3] == "raw":
		h.rawFile(w, r, p, rest[2])
	default:
		h.notServed(w, r)
	}
}

// protections serves a project's protected branches and tags.
func (h *Host) protections(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	post, del, n := r.Method == http.MethodPost, r.Method == http.MethodDelete, len(rest)
	switch {
	case post && n == 1 && rest[0] == segProtectedBranches:
		var body protectedBranch
		if !decodeBody(r, &body) || body.Name == "" {
			reply(w, http.StatusBadRequest, msg("name is missing"))
			return
		}
		if _, ok := p.protectedBranches[body.Name]; ok {
			reply(w, http.StatusConflict, msg("Protected branch '"+body.Name+"' already exists"))
			return
		}
		p.protectedBranches[body.Name] = body
		reply(w, http.StatusCreated, body)
	case del && n == 2 && rest[0] == segProtectedBranches:
		if _, ok := p.protectedBranches[rest[1]]; !ok {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		delete(p.protectedBranches, rest[1])
		w.WriteHeader(http.StatusNoContent)
	case post && n == 1 && rest[0] == "protected_tags":
		var body struct {
			Name string `json:"name"`
		}
		if !decodeBody(r, &body) || body.Name == "" {
			reply(w, http.StatusBadRequest, msg("name is missing"))
			return
		}
		if slices.Contains(p.protectedTags, body.Name) {
			reply(w, http.StatusConflict, msg("Protected tag '"+body.Name+"' already exists"))
			return
		}
		p.protectedTags = append(p.protectedTags, body.Name)
		reply(w, http.StatusCreated, map[string]string{keyName: body.Name})
	default:
		h.notServed(w, r)
	}
}

func (h *Host) branches(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	switch {
	case r.Method == http.MethodGet && len(rest) == 1:
		sha, ok := h.branch(p, rest[0])
		if !ok {
			reply(w, http.StatusNotFound, msg("404 Branch Not Found"))
			return
		}
		reply(w, http.StatusOK, map[string]any{keyName: rest[0], keyCommit: map[string]string{"id": sha},
			"protected": p.protectedBranches[rest[0]].Name != ""})
	case r.Method == http.MethodPost && len(rest) == 0:
		var body struct {
			Branch string `json:"branch"`
			Ref    string `json:"ref"`
		}
		if !decodeBody(r, &body) || !validRef(body.Branch) || body.Ref == "" {
			reply(w, http.StatusBadRequest, msg("branch is missing, ref is missing"))
			return
		}
		if _, ok := h.branch(p, body.Branch); ok {
			reply(w, http.StatusBadRequest, msg("Branch already exists"))
			return
		}
		sha := h.resolve(p, body.Ref)
		if sha == "" {
			reply(w, http.StatusBadRequest, msg("Invalid reference name: "+body.Ref))
			return
		}
		// Created only where there is no such branch: of creations at once,
		// one goes through.
		if err := h.updateRefs(p, "create refs/heads/"+body.Branch+" "+sha); err != nil {
			reply(w, http.StatusBadRequest, msg("Branch already exists"))
			return
		}
		reply(w, http.StatusCreated, map[string]any{keyName: body.Branch, keyCommit: map[string]string{"id": sha}})
	case r.Method == http.MethodDelete && len(rest) == 1:
		if _, ok := h.branch(p, rest[0]); !ok {
			reply(w, http.StatusNotFound, msg("404 Branch Not Found"))
			return
		}
		if err := h.updateRefs(p, "delete refs/heads/"+rest[0]); err != nil {
			reply(w, http.StatusInternalServerError, msg(err.Error()))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		h.notServed(w, r)
	}
}

func (h *Host) tags(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	switch {
	case r.Method == http.MethodGet && len(rest) == 1 && validRef(rest[0]):
		sha := h.commitOf(p, "refs/tags/"+rest[0])
		if sha == "" {
			reply(w, http.StatusNotFound, msg("404 Tag Not Found"))
			return
		}
		reply(w, http.StatusOK, map[string]any{keyName: rest[0], keyCommit: map[string]string{"id": sha}})
	case r.Method == http.MethodPost && len(rest) == 0:
		var body struct {
			Tag     string `json:"tag_name"`
			Ref     string `json:"ref"`
			Message string `json:"message"`
		}
		if !decodeBody(r, &body) || !validRef(body.Tag) {
			reply(w, http.StatusBadRequest, msg("tag_name is missing"))
			return
		}
		if h.commitOf(p, "refs/tags/"+body.Tag) != "" {
			reply(w, http.StatusBadRequest, msg("Tag "+body.Tag+" already exists"))
			return
		}
		sha := h.resolve(p, body.Ref)
		if sha == "" {
			reply(w, http.StatusBadRequest, msg("Target "+body.Ref+" is invalid"))
			return
		}
		// A tag with a message is an annotated one; git reads the tag's
		// name and message on its input.
		object := sha
		if body.Message != "" {
			tag, err := h.gitStdin(p, fmt.Sprintf("object %s\ntype commit\ntag %s\ntagger gitlab <noreply@gitlab.test> %d +0000\n\n%s\n",
				sha, body.Tag, h.tick().Unix(), body.Message), "mktag")
			if err != nil {
				reply(w, http.StatusInternalServerError, msg(err.Error()))
				return
			}
			object = tag
		}
		if err := h.updateRefs(p, "create refs/tags/"+body.Tag+" "+object); err != nil {
			reply(w, http.StatusInternalServerError, msg(err.Error()))
			return
		}
		reply(w, http.StatusCreated, map[string]any{keyName: body.Tag, keyCommit: map[string]string{"id": sha}})
	default:
		h.notServed(w, r)
	}
}

func (h *Host) setStatus(w http.ResponseWriter, r *http.Request, p *hostProject, sha string) {
	var body struct {
		State       string `json:"state"`
		Name        string `json:"name"`
		TargetURL   string `json:"target_url"`
		Description string `json:"description"`
	}
	if !decodeBody(r, &body) || body.State == "" {
		reply(w, http.StatusBadRequest, msg("state is missing"))
		return
	}
	if h.resolve(p, sha) != sha {
		reply(w, http.StatusNotFound, msg("404 References Not Found"))
		return
	}
	if body.Name == "" {
		body.Name = "default"
	}
	h.nextID++
	s := hostStatus{ID: h.nextID, Name: body.Name, Status: body.State, TargetURL: body.TargetURL,
		Description: body.Description}
	p.statuses[sha] = append(p.statuses[sha], s)
	// An external status runs in a pipeline of its own, on the branch whose
	// head the commit is, when one is.
	ref := ""
	for name, at := range h.refs(p) {
		if branch, ok := strings.CutPrefix(name, "refs/heads/"); ok && at == sha {
			ref = branch
		}
	}
	h.emit(p, "Pipeline Hook", map[string]any{keyObjectKind: "pipeline",
		keyObjectAttributes: map[string]any{keyRef: ref, keySHA: sha, "tag": false, keyStatus: body.State}})
	reply(w, http.StatusCreated, s)
}

// page answers the page of items r's page and per_page ask for, saying the
// next in X-Next-Page, as GitLab does: 20 a page unless asked, 100 at most.
func page[T any](w http.ResponseWriter, r *http.Request, items []T) {
	q := r.URL.Query()
	per, err := strconv.Atoi(q.Get("per_page"))
	if err != nil || per <= 0 {
		per = 20
	}
	per = min(per, 100)
	n, err := strconv.Atoi(q.Get("page"))
	if err != nil || n <= 0 {
		n = 1
	}
	start := min((n-1)*per, len(items))
	end := min(start+per, len(items))
	if end < len(items) {
		w.Header().Set("X-Next-Page", strconv.Itoa(n+1))
	} else {
		w.Header().Set("X-Next-Page", "")
	}
	out := items[start:end]
	if out == nil {
		out = []T{}
	}
	reply(w, http.StatusOK, out)
}

// reply answers status with v as JSON.
func reply(w http.ResponseWriter, status int, v any) { writeJSON(w, status, v) }

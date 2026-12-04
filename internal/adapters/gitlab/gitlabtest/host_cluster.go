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
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What a cluster's operator asks of GitLab beyond a project without a
// cluster (#299), as docs.gitlab.com/api/ documents it:
//
//	GET, POST .../members, GET .../members/all/:user_id, PUT, DELETE .../members/:user_id
//	                                         a project's members; one, inherited ones too; 409 for one there
//	GET, POST .../access_tokens, DELETE .../access_tokens/:id
//	                                         project access tokens: a bot account of the project, its role and expiry
//	GET, POST .../variables, PUT, DELETE .../variables/:key  a project's CI/CD variables, maintainers alone
//	GET, PUT .../releases/:tag; GET .../releases  a release with its links
//	GET, HEAD, PUT .../packages/generic/:name/:version/:file  the generic package registry
//	GET .../repository/archive.zip?sha=      git archive's zip, one top directory
//	GET .../pipelines?sha=&ref=, .../pipelines/:id/jobs, POST .../pipelines/:id/retry, GET .../jobs/:id/trace
//	GET, POST .../hooks, PUT, DELETE .../hooks/:id  a project's webhooks, and a group's at /groups/:id/hooks
//
// A protected branch holds a push in the repository's pre-receive hook: an
// account whose role is below its push_access_level is refused, and nobody
// pushes past allow_force_push: false. A bot of a project access token
// reaches its own project alone, and only to its role. A webhook delivers
// the events its flags ask for, signed with its signing_token as Standard
// Webhooks sign (webhook-id, webhook-timestamp, webhook-signature), after
// the call that caused them has been answered.

// The words the fake's cluster endpoints say more than once.
const (
	keySelf             = "self"
	keyFullPath         = "path_with_namespace"
	keyRef              = "ref"
	keyStatus           = "status"
	keyObjectKind       = "object_kind"
	keyObjectAttributes = "object_attributes"
	keyIID              = "iid"
	keySHA              = "sha"
	jobPending          = "pending"
	jobFailed           = "failed"
	stateAll            = "all"
	pushHook            = "Push Hook"
	tagPushHook         = "Tag Push Hook"
	jobRunning          = "running"
)

// GitLab's roles.
const (
	roleGuest      = 10
	roleDeveloper  = 30
	roleMaintainer = 40
	roleOwner      = 50
)

// projectToken is a project access token the fake made.
type projectToken struct {
	id        int64
	project   int64
	name      string
	user      string
	level     int
	scopes    []string
	expiresAt string
	revoked   bool
}

// hostRelease is a release of a project.
type hostRelease struct {
	tag, name, description string
	links                  []hostLink
}

type hostLink struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// hostPipeline is a pipeline the test started, with its jobs.
type hostPipeline struct {
	id          int64
	sha, ref    string
	tag         bool
	source      string
	status      string
	jobs        []*hostJob
	retried     int
	startedAt   time.Time
	finishedAt  time.Time
	projectPath string
}

type hostJob struct {
	id     int64
	name   string
	status string
	trace  string
}

// hostHook is a project's or a group's webhook.
type hostHook struct {
	ID           int64  `json:"id"`
	URL          string `json:"url"`
	signing      string
	Issues       bool `json:"issues_events"`
	MergeReqs    bool `json:"merge_requests_events"`
	Notes        bool `json:"note_events"`
	Pipelines    bool `json:"pipeline_events"`
	Jobs         bool `json:"job_events"`
	Pushes       bool `json:"push_events"`
	TagPushes    bool `json:"tag_push_events"`
	Releases     bool `json:"releases_events"`
	SSLVerifying bool `json:"enable_ssl_verification"`
}

// delivery is a webhook's request the fake sends once the call that caused
// it is answered.
type delivery struct {
	url, signing, event string
	body                []byte
}

// level is the role user has in p: the instance's first account
// administers everything, a project's bot has its token's role there and
// none elsewhere, a member has its role, and every other account the
// developer's, as the accounts of #296's suites did.
func (h *Host) level(p *hostProject, user string) int {
	if user == h.admin {
		return roleOwner
	}
	for _, t := range h.projectTokens {
		if t.user == user {
			if t.project != p.id || t.revoked {
				return 0
			}
			return t.level
		}
	}
	if l, ok := p.members[user]; ok {
		return l
	}
	return roleDeveloper
}

// Accounts the fake makes for its tests.

// SetMember gives username level in the project at full path, as an
// owner does in GitLab's pages: 40 makes a maintainer, 50 an owner.
func (h *Host) SetMember(full, username string, level int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.projects[full].members[username] = level
}

// AddRelease makes the release of tag at commit, with description and one
// link to a generic package file named asset holding content, as a
// release job does.
func (h *Host) AddRelease(full, tag, commit, description, asset, content string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.projects[full]
	if h.commitOf(p, "refs/tags/"+tag) == "" {
		if err := h.updateRefs(p, "create refs/tags/"+tag+" "+commit); err != nil {
			return err
		}
	}
	version := strings.TrimPrefix(tag, "v")
	url := h.packageURL(p, "release", version, asset)
	p.packages["release/"+version+"/"+asset] = []byte(content)
	h.nextID++
	p.releases = append(p.releases, &hostRelease{tag: tag, name: tag, description: description,
		links: []hostLink{{ID: h.nextID, Name: asset, URL: url}}})
	return nil
}

// StartPipeline starts a pipeline of sha on ref (a branch, or a tag when
// tag), from source ("push", "merge_request_event"), with one job a name
// of jobs, each with status and, unless "", a trace; it returns the
// pipeline's ID and its jobs' IDs, in order.
func (h *Host) StartPipeline(full, sha, ref string, tag bool, source string, jobs ...Job) (int64, []int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.projects[full]
	h.nextID++
	pl := &hostPipeline{id: h.nextID, sha: sha, ref: ref, tag: tag, source: source, projectPath: full,
		startedAt: h.tick()}
	ids := make([]int64, 0, len(jobs))
	for _, j := range jobs {
		h.nextID++
		pl.jobs = append(pl.jobs, &hostJob{id: h.nextID, name: j.Name, status: j.Status, trace: j.Trace})
		ids = append(ids, h.nextID)
	}
	pl.status = pipelineStatus(pl.jobs)
	if pl.status != jobRunning && pl.status != jobPending {
		pl.finishedAt = h.tick()
	}
	p.pipelines = append(p.pipelines, pl)
	return pl.id, ids
}

// Job is a job of a pipeline StartPipeline starts.
type Job struct {
	Name, Status, Trace string
}

// Retried says how many times the pipeline id was retried.
func (h *Host) Retried(full string, id int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, pl := range h.projects[full].pipelines {
		if pl.id == id {
			return pl.retried
		}
	}
	return 0
}

// Hooks lists the URLs of the webhooks of the group or the project at full
// path.
func (h *Host) Hooks(full string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	hooks := h.groupHooks[full]
	if p := h.projects[full]; p != nil {
		hooks = p.hooks
	}
	out := make([]string, 0, len(hooks))
	for _, k := range hooks {
		out = append(out, k.URL)
	}
	return out
}

// NoGroupHooks makes the instance refuse group webhooks, as GitLab's free
// tier does.
func (h *Host) NoGroupHooks() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.groupHooksOff = true
}

// NoProjectTokens makes the instance refuse project access tokens, as
// gitlab.com's free tier does.
func (h *Host) NoProjectTokens() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.projectTokensOff = true
}

func pipelineStatus(jobs []*hostJob) string {
	status := "success"
	for _, j := range jobs {
		switch j.status {
		case jobFailed:
			return jobFailed
		case jobRunning, jobPending, "created":
			status = jobRunning
		}
	}
	return status
}

// members serves a project's members.
func (h *Host) membersAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	byID := func(s string) (string, bool) {
		id, err := strconv.ParseInt(s, 10, 64)
		for name, uid := range h.users {
			if err == nil && uid == id {
				return name, true
			}
		}
		return "", false
	}
	member := func(name string, level int) map[string]any {
		return map[string]any{"id": h.users[name], keyUsername: name, "access_level": level}
	}
	switch n := len(rest); {
	case r.Method == http.MethodGet && n == 2 && rest[0] == stateAll:
		name, ok := byID(rest[1])
		level, member0 := p.members[name], false
		if ok {
			_, member0 = p.members[name]
		}
		if ok && name == h.admin {
			level, member0 = roleOwner, true
		}
		if !member0 {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		reply(w, http.StatusOK, member(name, level))
	case r.Method == http.MethodPost && n == 0:
		var body struct {
			UserID int64 `json:"user_id"`
			Level  int   `json:"access_level"`
		}
		if !decodeBody(r, &body) || body.Level == 0 {
			reply(w, http.StatusBadRequest, msg("access_level is missing"))
			return
		}
		name, ok := byID(strconv.FormatInt(body.UserID, 10))
		if !ok {
			reply(w, http.StatusNotFound, msg("404 User Not Found"))
			return
		}
		if _, there := p.members[name]; there {
			reply(w, http.StatusConflict, msg("Member already exists"))
			return
		}
		p.members[name] = body.Level
		reply(w, http.StatusCreated, member(name, body.Level))
	case r.Method == http.MethodPut && n == 1:
		var body struct {
			Level int `json:"access_level"`
		}
		name, ok := byID(rest[0])
		if _, there := p.members[name]; !ok || !there || !decodeBody(r, &body) {
			reply(w, http.StatusNotFound, msg("404 Member Not Found"))
			return
		}
		p.members[name] = body.Level
		reply(w, http.StatusOK, member(name, body.Level))
	case r.Method == http.MethodDelete && n == 1:
		name, ok := byID(rest[0])
		if _, there := p.members[name]; !ok || !there {
			reply(w, http.StatusNotFound, msg("404 Member Not Found"))
			return
		}
		delete(p.members, name)
		w.WriteHeader(http.StatusNoContent)
	default:
		h.notServed(w, r)
	}
}

// accessTokens serves a project's access tokens; a maintainer manages them.
func (h *Host) accessTokens(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if h.level(p, h.acting) < roleMaintainer {
		reply(w, http.StatusForbidden, msg("403 Forbidden"))
		return
	}
	if h.projectTokensOff {
		reply(w, http.StatusNotFound, msg("404 Not Found"))
		return
	}
	tokenJSON := func(t *projectToken) map[string]any {
		return map[string]any{"id": t.id, keyName: t.name, "scopes": t.scopes, "access_level": t.level,
			"expires_at": t.expiresAt, "revoked": t.revoked, "active": !t.revoked, "user_id": h.users[t.user]}
	}
	switch {
	case r.Method == http.MethodGet && len(rest) == 0:
		var out []map[string]any
		for _, t := range h.projectTokens {
			if t.project == p.id {
				out = append(out, tokenJSON(t))
			}
		}
		page(w, r, out)
	case r.Method == http.MethodPost && len(rest) == 0:
		var body struct {
			Name      string   `json:"name"`
			Scopes    []string `json:"scopes"`
			Level     int      `json:"access_level"`
			ExpiresAt string   `json:"expires_at"`
		}
		if !decodeBody(r, &body) || body.Name == "" || len(body.Scopes) == 0 {
			reply(w, http.StatusBadRequest, msg("name, scopes are missing"))
			return
		}
		if body.Level == 0 {
			body.Level = roleMaintainer
		}
		if _, err := time.Parse(time.DateOnly, body.ExpiresAt); err != nil {
			reply(w, http.StatusBadRequest, msg("expires_at is invalid"))
			return
		}
		h.nextID++
		t := &projectToken{id: h.nextID, project: p.id, name: body.Name, level: body.Level, scopes: body.Scopes,
			expiresAt: body.ExpiresAt, user: fmt.Sprintf("project_%d_bot_%d", p.id, h.nextID)}
		h.nextID++
		h.users[t.user] = h.nextID
		h.projectTokens[t.id] = t
		secret := "glpat-" + rand.Text()
		h.tokens[secret] = t.user
		out := tokenJSON(t)
		out["token"] = secret
		reply(w, http.StatusCreated, out)
	case r.Method == http.MethodDelete && len(rest) == 1:
		id, _ := strconv.ParseInt(rest[0], 10, 64)
		t := h.projectTokens[id]
		if t == nil || t.project != p.id || t.revoked {
			reply(w, http.StatusNotFound, msg("404 Not Found"))
			return
		}
		t.revoked = true
		for secret, user := range h.tokens {
			if user == t.user {
				delete(h.tokens, secret)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		h.notServed(w, r)
	}
}

// variables serves a project's CI/CD variables, a maintainer's to read and
// write.
func (h *Host) variables(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if h.level(p, h.acting) < roleMaintainer {
		reply(w, http.StatusForbidden, msg("403 Forbidden"))
		return
	}
	type variable struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	switch {
	case r.Method == http.MethodGet && len(rest) == 1:
		v, ok := p.variables[rest[0]]
		if !ok {
			reply(w, http.StatusNotFound, msg("404 Variable Not Found"))
			return
		}
		reply(w, http.StatusOK, variable{Key: rest[0], Value: v})
	case r.Method == http.MethodPost && len(rest) == 0:
		var body variable
		if !decodeBody(r, &body) || body.Key == "" {
			reply(w, http.StatusBadRequest, msg("key is missing"))
			return
		}
		if _, ok := p.variables[body.Key]; ok {
			reply(w, http.StatusBadRequest, map[string]any{keyMessage: map[string][]string{"key": {
				"(" + body.Key + ") has already been taken"}}})
			return
		}
		p.variables[body.Key] = body.Value
		reply(w, http.StatusCreated, body)
	case r.Method == http.MethodPut && len(rest) == 1:
		var body variable
		if _, ok := p.variables[rest[0]]; !ok || !decodeBody(r, &body) {
			reply(w, http.StatusNotFound, msg("404 Variable Not Found"))
			return
		}
		p.variables[rest[0]] = body.Value
		reply(w, http.StatusOK, variable{Key: rest[0], Value: body.Value})
	case r.Method == http.MethodDelete && len(rest) == 1:
		if _, ok := p.variables[rest[0]]; !ok {
			reply(w, http.StatusNotFound, msg("404 Variable Not Found"))
			return
		}
		delete(p.variables, rest[0])
		w.WriteHeader(http.StatusNoContent)
	default:
		h.notServed(w, r)
	}
}

// SetVariable sets the CI/CD variable key of the project at full path, as a
// maintainer does in GitLab's pages.
func (h *Host) SetVariable(full, key, value string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.projects[full].variables[key] = value
}

func (h *Host) packageURL(p *hostProject, name, version, file string) string {
	return h.URL() + "/api/v4/projects/" + strconv.FormatInt(p.id, 10) + "/packages/generic/" + name + "/" +
		version + "/" + file
}

func (h *Host) releaseJSON(p *hostProject, rel *hostRelease) map[string]any {
	links := slices.Clone(rel.links)
	if links == nil {
		links = []hostLink{}
	}
	full := p.namespace + "/" + p.name
	return map[string]any{"tag_name": rel.tag, keyName: rel.name, keyDescription: rel.description,
		"upcoming_release": false, "_links": map[string]string{keySelf: h.URL() + "/" + full + "/-/releases/" + rel.tag},
		"assets": map[string]any{"links": links}}
}

func (h *Host) releasesAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	find := func(tag string) *hostRelease {
		for _, rel := range p.releases {
			if rel.tag == tag {
				return rel
			}
		}
		return nil
	}
	switch {
	case r.Method == http.MethodGet && len(rest) == 0:
		out := make([]map[string]any, 0, len(p.releases))
		for _, rel := range slices.Backward(p.releases) {
			out = append(out, h.releaseJSON(p, rel))
		}
		page(w, r, out)
	case r.Method == http.MethodGet && len(rest) == 1:
		rel := find(rest[0])
		if rel == nil {
			reply(w, http.StatusNotFound, msg("404 Not Found"))
			return
		}
		reply(w, http.StatusOK, h.releaseJSON(p, rel))
	case r.Method == http.MethodPut && len(rest) == 1:
		rel := find(rest[0])
		var body struct {
			Description *string `json:"description"`
		}
		if rel == nil || !decodeBody(r, &body) {
			reply(w, http.StatusNotFound, msg("404 Not Found"))
			return
		}
		if body.Description != nil {
			rel.description = *body.Description
		}
		reply(w, http.StatusOK, h.releaseJSON(p, rel))
	default:
		h.notServed(w, r)
	}
}

// genericPackages serves the generic package registry's files.
func (h *Host) genericPackages(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if len(rest) != 3 {
		h.notServed(w, r)
		return
	}
	key := strings.Join(rest, "/")
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		data, ok := p.packages[key]
		if !ok {
			reply(w, http.StatusNotFound, msg("404 Package Not Found"))
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	default:
		h.notServed(w, r)
	}
}

// archive serves git archive's zip of a project at a ref.
func (h *Host) archive(w http.ResponseWriter, r *http.Request, p *hostProject) {
	ref := r.URL.Query().Get(keySHA)
	sha := h.resolve(p, ref)
	if sha == "" {
		reply(w, http.StatusNotFound, msg("404 File Not Found"))
		return
	}
	prefix := p.name + "-" + path.Base(ref) + "-" + sha + "/"
	//nolint:gosec // a test fake running git on its own temporary repositories, a resolved SHA
	cmd := exec.Command("git", "-C", h.repoDir(p), "archive", "--format=zip", "--prefix="+prefix, sha)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	_, _ = w.Write(out.Bytes())
}

func (h *Host) pipelineJSON(pl *hostPipeline) map[string]any {
	out := map[string]any{"id": pl.id, keySHA: pl.sha, keyRef: pl.ref, "tag": pl.tag, "source": pl.source,
		keyStatus: pl.status, keyWebURL: h.URL() + "/" + pl.projectPath + "/-/pipelines/" + strconv.FormatInt(pl.id, 10),
		"started_at": pl.startedAt.Format(time.RFC3339)}
	if !pl.finishedAt.IsZero() {
		out["finished_at"] = pl.finishedAt.Format(time.RFC3339)
	}
	return out
}

func (h *Host) pipelinesAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	find := func(s string) *hostPipeline {
		id, _ := strconv.ParseInt(s, 10, 64)
		for _, pl := range p.pipelines {
			if pl.id == id {
				return pl
			}
		}
		return nil
	}
	switch {
	case r.Method == http.MethodGet && len(rest) == 0:
		q := r.URL.Query()
		var out []map[string]any
		for _, pl := range slices.Backward(p.pipelines) {
			if q.Get(keySHA) != "" && q.Get(keySHA) != pl.sha || q.Get(keyRef) != "" && q.Get(keyRef) != pl.ref {
				continue
			}
			out = append(out, h.pipelineJSON(pl))
		}
		page(w, r, out)
	case r.Method == http.MethodGet && len(rest) == 2 && rest[1] == "jobs":
		pl := find(rest[0])
		if pl == nil {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		var out []map[string]any
		for _, j := range pl.jobs {
			job := map[string]any{"id": j.id, keyName: j.name, keyStatus: j.status,
				keyWebURL: h.URL() + "/" + pl.projectPath + "/-/jobs/" + strconv.FormatInt(j.id, 10)}
			if j.status != jobPending && j.status != "created" {
				job["runner"] = map[string]any{"id": 7, keyDescription: "shared-runner"}
			}
			if !pl.finishedAt.IsZero() {
				job["finished_at"] = pl.finishedAt.Format(time.RFC3339)
			}
			out = append(out, job)
		}
		page(w, r, out)
	case r.Method == http.MethodPost && len(rest) == 2 && rest[1] == "retry":
		pl := find(rest[0])
		if pl == nil {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		pl.retried++
		for _, j := range pl.jobs {
			if j.status == jobFailed {
				j.status = jobPending
			}
		}
		pl.status, pl.finishedAt = pipelineStatus(pl.jobs), time.Time{}
		reply(w, http.StatusCreated, h.pipelineJSON(pl))
	default:
		h.notServed(w, r)
	}
}

func (h *Host) jobsAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if r.Method != http.MethodGet || len(rest) != 2 || rest[1] != "trace" {
		h.notServed(w, r)
		return
	}
	id, _ := strconv.ParseInt(rest[0], 10, 64)
	for _, pl := range p.pipelines {
		for _, j := range pl.jobs {
			if j.id == id {
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte(j.trace))
				return
			}
		}
	}
	reply(w, http.StatusNotFound, msg("404 Not found"))
}

// hooksAPI serves the webhooks in *hooks, a project's or a group's.
func (h *Host) hooksAPI(w http.ResponseWriter, r *http.Request, hooks *[]*hostHook, rest []string) {
	type hookBody struct {
		URL          string `json:"url"`
		Signing      string `json:"signing_token"`
		Issues       *bool  `json:"issues_events"`
		MergeReqs    *bool  `json:"merge_requests_events"`
		Notes        *bool  `json:"note_events"`
		Pipelines    *bool  `json:"pipeline_events"`
		Jobs         *bool  `json:"job_events"`
		Pushes       *bool  `json:"push_events"`
		TagPushes    *bool  `json:"tag_push_events"`
		Releases     *bool  `json:"releases_events"`
		SSLVerifying *bool  `json:"enable_ssl_verification"`
	}
	apply := func(k *hostHook, b hookBody) {
		if b.URL != "" {
			k.URL = b.URL
		}
		if b.Signing != "" {
			k.signing = b.Signing
		}
		for _, f := range []struct {
			to   *bool
			from *bool
		}{{&k.Issues, b.Issues}, {&k.MergeReqs, b.MergeReqs}, {&k.Notes, b.Notes}, {&k.Pipelines, b.Pipelines},
			{&k.Jobs, b.Jobs}, {&k.Pushes, b.Pushes}, {&k.TagPushes, b.TagPushes}, {&k.Releases, b.Releases},
			{&k.SSLVerifying, b.SSLVerifying}} {
			if f.from != nil {
				*f.to = *f.from
			}
		}
	}
	find := func(s string) int {
		id, _ := strconv.ParseInt(s, 10, 64)
		return slices.IndexFunc(*hooks, func(k *hostHook) bool { return k.ID == id })
	}
	switch {
	case r.Method == http.MethodGet && len(rest) == 0:
		page(w, r, slices.Clone(*hooks))
	case r.Method == http.MethodPost && len(rest) == 0:
		var b hookBody
		if !decodeBody(r, &b) || b.URL == "" {
			reply(w, http.StatusBadRequest, errMsg("url is missing"))
			return
		}
		h.nextID++
		k := &hostHook{ID: h.nextID, Pushes: true, SSLVerifying: true}
		apply(k, b)
		*hooks = append(*hooks, k)
		reply(w, http.StatusCreated, k)
	case r.Method == http.MethodPut && len(rest) == 1:
		i := find(rest[0])
		var b hookBody
		if i < 0 || !decodeBody(r, &b) {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		apply((*hooks)[i], b)
		reply(w, http.StatusOK, (*hooks)[i])
	case r.Method == http.MethodDelete && len(rest) == 1:
		i := find(rest[0])
		if i < 0 {
			reply(w, http.StatusNotFound, msg("404 Not found"))
			return
		}
		*hooks = slices.Delete(*hooks, i, i+1)
		w.WriteHeader(http.StatusNoContent)
	default:
		h.notServed(w, r)
	}
}

// groupHooks serves /groups/:id/hooks; a maintainer of the group (the
// instance's first account) manages them.
func (h *Host) groupHooksAPI(w http.ResponseWriter, r *http.Request, group string, rest []string) {
	if _, ok := h.groups[group]; !ok || h.groupHooksOff {
		reply(w, http.StatusNotFound, msg("404 Group Not Found"))
		return
	}
	if h.acting != h.admin {
		reply(w, http.StatusForbidden, msg("403 Forbidden"))
		return
	}
	hooks := h.groupHooks[group]
	h.hooksAPI(w, r, &hooks, rest)
	h.groupHooks[group] = hooks
}

// emit queues kind's delivery of payload, about p, to each hook of p and of
// the groups p is in that asks for it.
func (h *Host) emit(p *hostProject, kind string, payload map[string]any) {
	full := p.namespace + "/" + p.name
	payload["project"] = map[string]any{"id": p.id, keyFullPath: full}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	hooks := slices.Clone(p.hooks)
	for group, gh := range h.groupHooks {
		if p.namespace == group || strings.HasPrefix(p.namespace, group+"/") {
			hooks = append(hooks, gh...)
		}
	}
	for _, k := range hooks {
		wants := map[string]bool{"Issue Hook": k.Issues, "Merge Request Hook": k.MergeReqs, "Note Hook": k.Notes,
			"Pipeline Hook": k.Pipelines, "Job Hook": k.Jobs, pushHook: k.Pushes, tagPushHook: k.TagPushes,
			"Release Hook": k.Releases}[kind]
		if wants {
			h.outbox = append(h.outbox, delivery{url: k.URL, signing: k.signing, event: kind, body: body})
		}
	}
}

// flush sends what the last call queued, each delivery signed as Standard
// Webhooks sign: HMAC-SHA256 of "<id>.<timestamp>.<body>" with the signing
// token's key, the base64 after "whsec_".
func (h *Host) flush() {
	h.mu.Lock()
	out := h.outbox
	h.outbox = nil
	h.mu.Unlock()
	for _, d := range out {
		req, err := http.NewRequest(http.MethodPost, d.url, bytes.NewReader(d.body))
		if err != nil {
			continue
		}
		id, ts := "msg_"+rand.Text(), strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Gitlab-Event", d.event)
		req.Header.Set("webhook-id", id)
		req.Header.Set("webhook-timestamp", ts)
		if key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(d.signing, "whsec_")); err == nil &&
			d.signing != "" {
			mac := hmac.New(sha256.New, key)
			mac.Write([]byte(id + "." + ts + "." + string(d.body)))
			req.Header.Set("webhook-signature", "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}
}

// pushed queues the push events of what a push to p moved, before → after.
func (h *Host) pushed(p *hostProject, before, after map[string]string) {
	for ref, sha := range after {
		if before[ref] == sha {
			continue
		}
		kind := pushHook
		if strings.HasPrefix(ref, "refs/tags/") {
			kind = tagPushHook
		}
		h.emit(p, kind, map[string]any{keyObjectKind: map[string]string{pushHook: "push",
			tagPushHook: "tag_push"}[kind], keyRef: ref, "after": sha})
	}
}

// refs are p's branches and tags, by name.
func (h *Host) refs(p *hostProject) map[string]string {
	out, err := h.gitIn(p, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads", "refs/tags")
	refs := map[string]string{}
	if err != nil {
		return refs
	}
	for line := range strings.SplitSeq(out, "\n") {
		if name, sha, ok := strings.Cut(line, " "); ok {
			refs[name] = sha
		}
	}
	return refs
}

// held lists what p's protected branches and tags hold user to on a push,
// for the pre-receive hook: "deny <ref pattern>" for a ref user may not
// push, "noforce <ref pattern>" for one nobody rewrites.
func (h *Host) held(p *hostProject, user string) string {
	level := h.level(p, user)
	var lines []string
	for name, b := range p.protectedBranches {
		if b.PushAccessLevel == 0 || level < b.PushAccessLevel {
			lines = append(lines, "deny refs/heads/"+name)
		}
		if !b.AllowForcePush {
			lines = append(lines, "noforce refs/heads/"+name)
		}
	}
	for _, t := range p.protectedTags {
		if level < roleMaintainer {
			lines = append(lines, "deny refs/tags/"+t)
		}
	}
	return strings.Join(lines, "\n")
}

// preReceive refuses the refs GITLAB_FAKE_HELD holds the pusher to, in
// GitLab's words.
const preReceive = `#!/bin/sh
set -f
zero=0000000000000000000000000000000000000000
fields=$IFS
lines='
'
denied=0
while read -r old new ref; do
	IFS=$lines
	for line in $GITLAB_FAKE_HELD; do
		rule=${line%% *}
		pattern=${line#* }
		case "$ref" in
		$pattern) ;;
		*) continue ;;
		esac
		if [ "$rule" = noforce ]; then
			[ "$old" = "$zero" ] || [ "$new" = "$zero" ] && continue
			git merge-base --is-ancestor "$old" "$new" && continue
			echo "GitLab: You are not allowed to force push code to a protected branch on this project." >&2
		else
			echo "GitLab: You are not allowed to push code to protected branches on this project." >&2
		fi
		denied=1
	done
	IFS=$fields
done
exit $denied
`

// SetRegistry names the instance's container registry, host[:port].
func (h *Host) SetRegistry(host string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.registry = host
}

// imagePrefix is p's image repository in the registry, "" without one.
func (h *Host) imagePrefix(p *hostProject) string {
	if h.registry == "" {
		return ""
	}
	return h.registry + "/" + strings.ToLower(p.namespace+"/"+p.name)
}

// rawFile serves a file's bytes at the ref the query names.
func (h *Host) rawFile(w http.ResponseWriter, r *http.Request, p *hostProject, file string) {
	sha := h.resolve(p, r.URL.Query().Get(keyRef))
	if sha == "" || strings.HasPrefix(file, "-") || strings.Contains(file, "..") {
		reply(w, http.StatusNotFound, msg("404 File Not Found"))
		return
	}
	out, err := h.gitStdin(p, sha+":"+file+"\n", "cat-file", "--batch")
	header, data, _ := strings.Cut(out, "\n")
	if err != nil || !strings.Contains(header, " blob ") {
		reply(w, http.StatusNotFound, msg("404 File Not Found"))
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(data + "\n"))
}

// MergeRequests counts the merge requests of the project at full path.
func (h *Host) MergeRequests(full string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.projects[full]; p != nil {
		return len(p.mergeRequests)
	}
	return 0
}

// ProtectedBranches lists the protected branches of the project at full
// path.
func (h *Host) ProtectedBranches(full string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	if p := h.projects[full]; p != nil {
		for name := range p.protectedBranches {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// clusterAPI serves a project's calls a cluster's operator makes (#299).
func (h *Host) clusterAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	n := len(rest)
	switch {
	case n >= 1 && rest[0] == "members":
		h.membersAPI(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "access_tokens":
		h.accessTokens(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "variables":
		h.variables(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "releases":
		h.releasesAPI(w, r, p, rest[1:])
	case n >= 2 && rest[0] == "packages" && rest[1] == "generic":
		h.genericPackages(w, r, p, rest[2:])
	case n >= 1 && rest[0] == "pipelines":
		h.pipelinesAPI(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "jobs":
		h.jobsAPI(w, r, p, rest[1:])
	case n >= 1 && rest[0] == "hooks":
		h.hooksAPI(w, r, &p.hooks, rest[1:])
	default:
		h.notServed(w, r)
	}
}

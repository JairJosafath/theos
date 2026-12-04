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
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Merge requests, as docs.gitlab.com/api/merge_requests documents them:
//
//	GET, POST   .../merge_requests                 list (state, source_branch, target_branch); open one
//	GET, PUT    .../merge_requests/:iid            read one, 404 without it; close it (state_event)
//	PUT         .../merge_requests/:iid/merge      squash and merge at sha (409 when the head moved, 405 when it can't merge)
//	GET         .../merge_requests/:iid/diffs      its files, without rename detection
//	GET         .../merge_requests/:iid/commits    its commits
//	POST        .../merge_requests/:iid/notes      comment
//	POST        .../merge_requests/:iid/approve    approve at sha (401 for its author); GET .../approvals
//	PUT         .../merge_requests/:iid/rebase     rebase on its target
//
// A merge squashes the branch into one commit on where it left its target
// and merges that into the target, the project's merge method "merge"; the
// target's new head is the merge commit. GitLab tests a merge request's
// mergeability in the background; the fake knows it at once.

// hostMergeRequest is what the fake keeps of a merge request.
type hostMergeRequest struct {
	iid                    int
	title, description     string
	source, target, author string
	sha                    string
	state                  string
	fork                   string
	mergeCommit, squash    string
	removeSource           bool
	approvedBy             []string
	notes                  []*hostNote
}

func (h *Host) mergeRequest(p *hostProject, iid int) *hostMergeRequest {
	for _, m := range p.mergeRequests {
		if m.iid == iid {
			return m
		}
	}
	return nil
}

// follow moves an open merge request's head to where its branch is now.
func (h *Host) follow(p *hostProject, m *hostMergeRequest) {
	if m.state != hostOpened {
		return
	}
	if sha, ok := h.branch(p, m.source); ok && sha != m.sha {
		m.sha = sha
		_ = h.updateRefs(p, "update refs/merge-requests/"+strconv.Itoa(m.iid)+"/head "+sha)
	}
}

// forkPoint is where the merge request's branch left its target.
func (h *Host) forkPoint(p *hostProject, m *hostMergeRequest) string {
	if m.fork != "" {
		return m.fork
	}
	target, _ := h.branch(p, m.target)
	if mb, err := h.gitIn(p, "merge-base", target, m.sha); err == nil {
		return mb
	}
	return target
}

// mergeTree is the tree of ours with theirs merged in, and false when they
// conflict.
func (h *Host) mergeTree(p *hostProject, ours, theirs string) (string, bool) {
	tree, err := h.gitIn(p, "merge-tree", "--write-tree", ours, theirs)
	return tree, err == nil
}

func (h *Host) mergeRequestJSON(p *hostProject, m *hostMergeRequest) map[string]any {
	h.follow(p, m)
	status, conflicts := "can_be_merged", false
	diverged := 0
	if m.state == hostOpened {
		target, _ := h.branch(p, m.target)
		if _, clean := h.mergeTree(p, target, m.sha); !clean {
			status, conflicts = "cannot_be_merged", true
		}
		if out, err := h.gitIn(p, "rev-list", "--count", m.sha+".."+target); err == nil {
			diverged, _ = strconv.Atoi(out)
		}
	}
	var mergeCommit, squash any
	if m.state == "merged" {
		mergeCommit, squash = m.mergeCommit, m.squash
	}
	changes := 0
	if out, err := h.gitIn(p, "diff", "--name-only", "--no-renames", h.forkPoint(p, m), m.sha); err == nil && out != "" {
		changes = len(strings.Split(out, "\n"))
	}
	full := p.namespace + "/" + p.name
	return map[string]any{keyIID: m.iid, keyTitle: m.title, keyDescription: m.description, "state": m.state,
		"source_branch": m.source, "target_branch": m.target, keySHA: m.sha, "merge_status": status,
		"has_conflicts": conflicts, "merge_commit_sha": mergeCommit, "squash_commit_sha": squash,
		"changes_count": strconv.Itoa(changes), "diverged_commits_count": diverged,
		"author":  map[string]string{keyUsername: m.author},
		keyWebURL: h.URL() + "/" + full + "/-/merge_requests/" + strconv.Itoa(m.iid)}
}

func (h *Host) mergeRequests(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query()
			var out []map[string]any
			for _, m := range p.mergeRequests {
				h.follow(p, m)
				if s := q.Get("state"); s != "" && s != stateAll && s != m.state ||
					q.Get("source_branch") != "" && q.Get("source_branch") != m.source ||
					q.Get("target_branch") != "" && q.Get("target_branch") != m.target {
					continue
				}
				out = append(out, h.mergeRequestJSON(p, m))
			}
			page(w, r, out)
		case http.MethodPost:
			h.openMergeRequest(w, r, p)
		default:
			h.notServed(w, r)
		}
		return
	}
	iid, err := strconv.Atoi(rest[0])
	m := h.mergeRequest(p, iid)
	if err != nil || m == nil {
		reply(w, http.StatusNotFound, msg("404 Not found"))
		return
	}
	h.follow(p, m)
	h.oneMergeRequest(w, r, p, m, strings.Join(rest[1:], "/"))
}

// oneMergeRequest serves merge request m's own calls, sub the path after it.
func (h *Host) oneMergeRequest(w http.ResponseWriter, r *http.Request, p *hostProject, m *hostMergeRequest, sub string) {
	get, post, put := r.Method == http.MethodGet, r.Method == http.MethodPost, r.Method == http.MethodPut
	switch {
	case get && sub == "":
		reply(w, http.StatusOK, h.mergeRequestJSON(p, m))
	case put && sub == "":
		var body struct {
			StateEvent string `json:"state_event"`
		}
		if !decodeBody(r, &body) {
			reply(w, http.StatusBadRequest, msg("unreadable body"))
			return
		}
		if body.StateEvent == hostEventClose && m.state == hostOpened {
			m.state = hostClosed
		}
		reply(w, http.StatusOK, h.mergeRequestJSON(p, m))
	case put && sub == "merge":
		h.merge(w, r, p, m)
	case get && sub == "diffs":
		h.diffs(w, r, p, m)
	case get && sub == segCommits:
		h.mergeCommits(w, r, p, m)
	case post && sub == segNotes:
		h.addNote(w, r, &m.notes)
	case get && sub == segNotes:
		page(w, r, notesJSON(m.notes, r))
	case post && sub == "approve":
		h.approve(w, r, m)
	case get && sub == "approvals":
		reply(w, http.StatusOK, h.approvals(m))
	case put && sub == "rebase":
		h.rebase(w, p, m)
	default:
		h.notServed(w, r)
	}
}

func (h *Host) approvals(m *hostMergeRequest) map[string]any {
	by := make([]map[string]any, 0, len(m.approvedBy))
	for _, u := range m.approvedBy {
		by = append(by, map[string]any{segUser: map[string]string{keyUsername: u}})
	}
	return map[string]any{"approved_by": by}
}

func (h *Host) openMergeRequest(w http.ResponseWriter, r *http.Request, p *hostProject) {
	var body struct {
		Source       string `json:"source_branch"`
		Target       string `json:"target_branch"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		RemoveSource bool   `json:"remove_source_branch"`
	}
	if !decodeBody(r, &body) || body.Source == "" || body.Target == "" || body.Title == "" {
		reply(w, http.StatusBadRequest, msg("source_branch, target_branch and title are required"))
		return
	}
	sha, ok := h.branch(p, body.Source)
	if _, target := h.branch(p, body.Target); !ok || !target {
		reply(w, http.StatusBadRequest, msg("Source branch or target branch does not exist"))
		return
	}
	for _, m := range p.mergeRequests {
		if m.state == hostOpened && m.source == body.Source && m.target == body.Target {
			reply(w, http.StatusConflict, msg("Another open merge request already exists for this source branch: !"+
				strconv.Itoa(m.iid)))
			return
		}
	}
	p.nextMRID++
	m := &hostMergeRequest{iid: p.nextMRID, title: body.Title, description: body.Description, source: body.Source,
		target: body.Target, author: h.acting, sha: sha, state: hostOpened, removeSource: body.RemoveSource}
	p.mergeRequests = append(p.mergeRequests, m)
	_ = h.updateRefs(p, "update refs/merge-requests/"+strconv.Itoa(m.iid)+"/head "+sha)
	h.emit(p, "Merge Request Hook", map[string]any{keyObjectKind: "merge_request",
		keyObjectAttributes: map[string]any{keyIID: m.iid, "source_branch": m.source, "target_branch": m.target}})
	reply(w, http.StatusCreated, h.mergeRequestJSON(p, m))
}

func (h *Host) merge(w http.ResponseWriter, r *http.Request, p *hostProject, m *hostMergeRequest) {
	var body struct {
		SHA           string `json:"sha"`
		Squash        bool   `json:"squash"`
		SquashMessage string `json:"squash_commit_message"`
		MergeMessage  string `json:"merge_commit_message"`
		RemoveSource  *bool  `json:"should_remove_source_branch"`
	}
	if !decodeBody(r, &body) {
		reply(w, http.StatusBadRequest, msg("unreadable body"))
		return
	}
	if m.state != hostOpened {
		reply(w, http.StatusMethodNotAllowed, msg("405 Method Not Allowed"))
		return
	}
	if b, ok := p.protectedBranches[m.target]; ok && h.level(p, h.acting) < b.MergeAccess {
		reply(w, http.StatusUnauthorized, msg("401 Unauthorized"))
		return
	}
	if body.SHA != "" && body.SHA != m.sha {
		reply(w, http.StatusConflict, msg("SHA does not match HEAD of source branch: "+m.sha))
		return
	}
	target, _ := h.branch(p, m.target)
	tree, clean := h.mergeTree(p, target, m.sha)
	if !clean {
		reply(w, http.StatusMethodNotAllowed, msg("405 Method Not Allowed"))
		return
	}
	if p.onlyIfPipelinePass && !h.pipelinePassed(p, m.sha) {
		reply(w, http.StatusMethodNotAllowed, msg("405 Method Not Allowed"))
		return
	}
	fork := h.forkPoint(p, m)
	head := m.sha
	if body.Squash {
		headTree, err := h.gitIn(p, "rev-parse", m.sha+"^{tree}")
		if err == nil {
			head, err = h.gitStdin(p, orTitle(body.SquashMessage, m.title), "commit-tree", headTree, "-p", fork, "-F", "-")
		}
		if err != nil {
			reply(w, http.StatusInternalServerError, msg(err.Error()))
			return
		}
	}
	commit, err := h.gitStdin(p, orTitle(body.MergeMessage, "Merge branch '"+m.source+"' into '"+m.target+"'"),
		"commit-tree", tree, "-p", target, "-p", head, "-F", "-")
	if err == nil {
		err = h.updateRefs(p, "update refs/heads/"+m.target+" "+commit+" "+target)
	}
	if err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	m.state, m.mergeCommit, m.fork = "merged", commit, fork
	if body.Squash {
		m.squash = head
	}
	if body.RemoveSource != nil && *body.RemoveSource || body.RemoveSource == nil && m.removeSource {
		_ = h.updateRefs(p, "delete refs/heads/"+m.source)
	}
	reply(w, http.StatusOK, h.mergeRequestJSON(p, m))
}

func orTitle(message, title string) string {
	if message == "" {
		return title
	}
	return message
}

// pipelinePassed says whether sha's newest status of each name passed, and
// it has one at all.
func (h *Host) pipelinePassed(p *hostProject, sha string) bool {
	newest := map[string]hostStatus{}
	for _, s := range p.statuses[sha] {
		newest[s.Name] = s
	}
	if len(newest) == 0 {
		return false
	}
	for _, s := range newest {
		if s.Status != "success" && s.Status != "skipped" {
			return false
		}
	}
	return true
}

func (h *Host) diffs(w http.ResponseWriter, r *http.Request, p *hostProject, m *hostMergeRequest) {
	type diff struct {
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
		NewFile bool   `json:"new_file"`
		Deleted bool   `json:"deleted_file"`
	}
	var out []diff
	text, err := h.gitIn(p, "diff", "--name-status", "--no-renames", h.forkPoint(p, m), m.sha)
	if err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 2 {
			continue
		}
		out = append(out, diff{OldPath: fields[1], NewPath: fields[1], NewFile: fields[0] == "A",
			Deleted: fields[0] == "D"})
	}
	page(w, r, out)
}

func (h *Host) mergeCommits(w http.ResponseWriter, r *http.Request, p *hostProject, m *hostMergeRequest) {
	type commit struct {
		ID          string   `json:"id"`
		AuthorEmail string   `json:"author_email"`
		ParentIDs   []string `json:"parent_ids"`
	}
	var out []commit
	text, err := h.gitIn(p, "log", "--format=%H%x09%ae%x09%P", h.forkPoint(p, m)+".."+m.sha)
	if err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			continue
		}
		out = append(out, commit{ID: fields[0], AuthorEmail: fields[1], ParentIDs: strings.Fields(fields[2])})
	}
	page(w, r, out)
}

func (h *Host) rebase(w http.ResponseWriter, p *hostProject, m *hostMergeRequest) {
	target, _ := h.branch(p, m.target)
	tree, clean := h.mergeTree(p, target, m.sha)
	if !clean {
		reply(w, http.StatusAccepted, map[string]bool{"rebase_in_progress": false})
		return
	}
	// The branch's commits replayed on the target, as one: what the fake
	// needs of a rebase is the target in the branch.
	commit, err := h.gitStdin(p, "Rebased "+m.source, "commit-tree", tree, "-p", target, "-F", "-")
	if err == nil {
		err = h.updateRefs(p, "update refs/heads/"+m.source+" "+commit+" "+m.sha)
	}
	if err != nil {
		reply(w, http.StatusInternalServerError, msg(err.Error()))
		return
	}
	m.sha = commit
	reply(w, http.StatusAccepted, map[string]bool{"rebase_in_progress": false})
}

// hostNote is a comment on an issue or a merge request.
type hostNote struct {
	id      int64
	author  string
	body    string
	created time.Time
	system  bool
}

func (h *Host) addNote(w http.ResponseWriter, r *http.Request, notes *[]*hostNote) {
	var body struct {
		Body string `json:"body"`
	}
	if !decodeBody(r, &body) || body.Body == "" {
		reply(w, http.StatusBadRequest, msg("body is missing"))
		return
	}
	h.nextID++
	n := &hostNote{id: h.nextID, author: h.acting, body: body.Body, created: h.tick()}
	*notes = append(*notes, n)
	reply(w, http.StatusCreated, noteJSON(n))
}

func noteJSON(n *hostNote) map[string]any {
	return map[string]any{"id": n.id, "body": n.body, "system": n.system,
		"created_at": n.created.Format(time.RFC3339Nano), "author": map[string]string{keyUsername: n.author}}
}

// notesJSON lists notes in the order r asks for: sort=asc oldest first, the
// newest first otherwise, as GitLab's default.
func notesJSON(notes []*hostNote, r *http.Request) []map[string]any {
	out := make([]map[string]any, 0, len(notes))
	for _, n := range notes {
		out = append(out, noteJSON(n))
	}
	if r.URL.Query().Get("sort") != "asc" {
		slices.Reverse(out)
	}
	return out
}

// approve approves m as the acting account, at the sha asked for.
func (h *Host) approve(w http.ResponseWriter, r *http.Request, m *hostMergeRequest) {
	var body struct {
		SHA string `json:"sha"`
	}
	_ = decodeBody(r, &body)
	switch {
	case h.acting == m.author:
		reply(w, http.StatusUnauthorized, msg("401 Unauthorized"))
	case body.SHA != "" && body.SHA != m.sha:
		reply(w, http.StatusConflict, msg("SHA does not match HEAD of source branch"))
	default:
		if !slices.Contains(m.approvedBy, h.acting) {
			m.approvedBy = append(m.approvedBy, h.acting)
		}
		reply(w, http.StatusCreated, h.approvals(m))
	}
}

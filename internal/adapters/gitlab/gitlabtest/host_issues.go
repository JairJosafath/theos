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
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Labels, issues and milestones, as docs.gitlab.com/api/labels, /issues,
// /notes and /milestones document them:
//
//	GET, POST .../labels; PUT .../labels/:id        list, make one (409 when there), change its description
//	GET, POST .../issues; GET, PUT .../issues/:iid  list (state, labels: every one), file; read, 404 without it;
//	                                                 change title, description, labels (add_labels,
//	                                                 remove_labels), assignee_ids, milestone_id, state_event
//	GET, POST .../issues/:iid/notes                 comments, sort=asc oldest first; comment
//	GET, POST .../milestones; PUT .../milestones/:id; GET .../milestones/:id/issues
//
// A label's name on an issue matches without case. Issues are numbered by
// their iid, apart from merge requests.

type hostLabel struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type hostIssue struct {
	id, iid     int64
	title, body string
	state       string
	labels      []string
	assignees   []string
	milestone   int64
	closedAt    time.Time
	notes       []*hostNote
}

type hostMilestone struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	DueDate     string `json:"due_date,omitempty"`
}

func (h *Host) labelsAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	switch {
	case r.Method == http.MethodGet && len(rest) == 0:
		out := make([]hostLabel, 0, len(p.labels))
		for _, l := range p.labels {
			out = append(out, *l)
		}
		page(w, r, out)
	case r.Method == http.MethodPost && len(rest) == 0:
		var body hostLabel
		if !decodeBody(r, &body) || body.Name == "" || body.Color == "" {
			reply(w, http.StatusBadRequest, msg("name is missing, color is missing"))
			return
		}
		if h.label(p, body.Name) != nil {
			reply(w, http.StatusConflict, msg("Label already exists"))
			return
		}
		h.nextID++
		body.ID = h.nextID
		p.labels = append(p.labels, &body)
		reply(w, http.StatusCreated, body)
	case r.Method == http.MethodPut && len(rest) == 1:
		var l *hostLabel
		for _, x := range p.labels {
			if strconv.FormatInt(x.ID, 10) == rest[0] || x.Name == rest[0] {
				l = x
			}
		}
		var body struct {
			Description *string `json:"description"`
		}
		if l == nil {
			reply(w, http.StatusNotFound, msg("404 Label Not Found"))
			return
		}
		if !decodeBody(r, &body) {
			reply(w, http.StatusBadRequest, msg("unreadable body"))
			return
		}
		if body.Description != nil {
			l.Description = *body.Description
		}
		reply(w, http.StatusOK, l)
	default:
		h.notServed(w, r)
	}
}

func (h *Host) label(p *hostProject, name string) *hostLabel {
	for _, l := range p.labels {
		if strings.EqualFold(l.Name, name) {
			return l
		}
	}
	return nil
}

func (h *Host) issue(p *hostProject, iid string) *hostIssue {
	for _, i := range p.issues {
		if strconv.FormatInt(i.iid, 10) == iid {
			return i
		}
	}
	return nil
}

func (h *Host) milestone(p *hostProject, id int64) *hostMilestone {
	for _, m := range p.milestones {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (h *Host) issueJSON(p *hostProject, i *hostIssue) map[string]any {
	full := p.namespace + "/" + p.name
	out := map[string]any{"id": i.id, keyIID: i.iid, keyTitle: i.title, keyDescription: i.body, "state": i.state,
		"labels": slices.Clone(i.labels), keyWebURL: h.URL() + "/" + full + "/-/issues/" + strconv.FormatInt(i.iid, 10),
		"milestone": nil}
	if i.labels == nil {
		out["labels"] = []string{}
	}
	if !i.closedAt.IsZero() {
		out["closed_at"] = i.closedAt.Format(time.RFC3339)
	}
	if m := h.milestone(p, i.milestone); m != nil {
		out["milestone"] = m
	}
	assignees := make([]map[string]string, 0, len(i.assignees))
	for _, a := range i.assignees {
		assignees = append(assignees, map[string]string{keyUsername: a})
	}
	out["assignees"] = assignees
	return out
}

// names splits GitLab's comma-separated list of labels.
func names(list string) []string {
	var out []string
	for n := range strings.SplitSeq(list, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func hasLabel(i *hostIssue, name string) bool {
	return slices.ContainsFunc(i.labels, func(l string) bool { return strings.EqualFold(l, name) })
}

func (h *Host) issuesAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query()
			var out []map[string]any
			for _, i := range p.issues {
				if s := q.Get("state"); s != "" && s != stateAll && s != i.state {
					continue
				}
				if !allLabels(i, names(q.Get("labels"))) {
					continue
				}
				out = append(out, h.issueJSON(p, i))
			}
			page(w, r, out)
		case http.MethodPost:
			h.fileIssue(w, r, p)
		default:
			h.notServed(w, r)
		}
		return
	}
	i := h.issue(p, rest[0])
	if i == nil {
		reply(w, http.StatusNotFound, msg("404 Not found"))
		return
	}
	switch sub := strings.Join(rest[1:], "/"); {
	case r.Method == http.MethodGet && sub == "":
		reply(w, http.StatusOK, h.issueJSON(p, i))
	case r.Method == http.MethodPut && sub == "":
		h.editIssue(w, r, p, i)
	case r.Method == http.MethodGet && sub == segNotes:
		page(w, r, notesJSON(i.notes, r))
	case r.Method == http.MethodPost && sub == segNotes:
		h.addNote(w, r, &i.notes)
	default:
		h.notServed(w, r)
	}
}

func allLabels(i *hostIssue, want []string) bool {
	for _, l := range want {
		if !hasLabel(i, l) {
			return false
		}
	}
	return true
}

func (h *Host) fileIssue(w http.ResponseWriter, r *http.Request, p *hostProject) {
	var body struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Labels      string `json:"labels"`
		Milestone   int64  `json:"milestone_id"`
	}
	if !decodeBody(r, &body) || body.Title == "" {
		reply(w, http.StatusBadRequest, msg("title is missing"))
		return
	}
	if body.Milestone != 0 && h.milestone(p, body.Milestone) == nil {
		reply(w, http.StatusNotFound, msg("404 Milestone Not Found"))
		return
	}
	h.nextID++
	p.nextIssue++
	i := &hostIssue{id: h.nextID, iid: int64(p.nextIssue), title: body.Title, body: body.Description, state: hostOpened,
		milestone: body.Milestone}
	h.addLabels(p, i, names(body.Labels))
	p.issues = append(p.issues, i)
	h.emit(p, "Issue Hook", map[string]any{keyObjectKind: "issue", keyObjectAttributes: map[string]any{keyIID: i.iid}})
	reply(w, http.StatusCreated, h.issueJSON(p, i))
}

// addLabels puts labels on i, making each the project lacks, as GitLab does.
func (h *Host) addLabels(p *hostProject, i *hostIssue, labels []string) {
	for _, name := range labels {
		l := h.label(p, name)
		if l == nil {
			h.nextID++
			l = &hostLabel{ID: h.nextID, Name: name, Color: "#6699cc"}
			p.labels = append(p.labels, l)
		}
		if !hasLabel(i, l.Name) {
			i.labels = append(i.labels, l.Name)
		}
	}
}

func (h *Host) editIssue(w http.ResponseWriter, r *http.Request, p *hostProject, i *hostIssue) {
	var body map[string]json.RawMessage
	if !decodeBody(r, &body) {
		reply(w, http.StatusBadRequest, msg("unreadable body"))
		return
	}
	str := func(key string) (string, bool) {
		raw, ok := body[key]
		var s string
		return s, ok && json.Unmarshal(raw, &s) == nil
	}
	if s, ok := str(keyTitle); ok {
		i.title = s
	}
	if s, ok := str(keyDescription); ok {
		i.body = s
	}
	if s, ok := str("remove_labels"); ok {
		for _, name := range names(s) {
			i.labels = slices.DeleteFunc(i.labels, func(l string) bool { return strings.EqualFold(l, name) })
		}
	}
	if s, ok := str("add_labels"); ok {
		h.addLabels(p, i, names(s))
	}
	if raw, ok := body["milestone_id"]; ok {
		var id int64
		if json.Unmarshal(raw, &id) != nil || id != 0 && h.milestone(p, id) == nil {
			reply(w, http.StatusNotFound, msg("404 Milestone Not Found"))
			return
		}
		i.milestone = id
	}
	if raw, ok := body["assignee_ids"]; ok {
		var ids []int64
		if json.Unmarshal(raw, &ids) != nil {
			reply(w, http.StatusBadRequest, msg("assignee_ids is invalid"))
			return
		}
		i.assignees = nil
		for _, id := range ids {
			for name, uid := range h.users {
				if uid == id {
					i.assignees = append(i.assignees, name)
				}
			}
		}
	}
	if s, ok := str("state_event"); ok {
		switch s {
		case hostEventClose:
			if i.state != hostClosed {
				i.state, i.closedAt = hostClosed, h.tick()
			}
		case "reopen":
			i.state, i.closedAt = hostOpened, time.Time{}
		}
	}
	h.emit(p, "Issue Hook", map[string]any{keyObjectKind: "issue", keyObjectAttributes: map[string]any{keyIID: i.iid}})
	reply(w, http.StatusOK, h.issueJSON(p, i))
}

func (h *Host) milestonesAPI(w http.ResponseWriter, r *http.Request, p *hostProject, rest []string) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			var out []hostMilestone
			for _, m := range p.milestones {
				if s := r.URL.Query().Get("state"); s != "" && s != m.State {
					continue
				}
				out = append(out, *m)
			}
			page(w, r, out)
		case http.MethodPost:
			var body hostMilestone
			if !decodeBody(r, &body) || body.Title == "" {
				reply(w, http.StatusBadRequest, msg("title is missing"))
				return
			}
			for _, m := range p.milestones {
				if m.Title == body.Title {
					reply(w, http.StatusBadRequest, msg("Milestone already exists"))
					return
				}
			}
			h.nextID++
			body.ID, body.State = h.nextID, hostActive
			p.milestones = append(p.milestones, &body)
			reply(w, http.StatusCreated, body)
		default:
			h.notServed(w, r)
		}
		return
	}
	id, _ := strconv.ParseInt(rest[0], 10, 64)
	m := h.milestone(p, id)
	if m == nil {
		reply(w, http.StatusNotFound, msg("404 Milestone Not Found"))
		return
	}
	switch sub := strings.Join(rest[1:], "/"); {
	case r.Method == http.MethodPut && sub == "":
		var body struct {
			Title       *string `json:"title"`
			Description *string `json:"description"`
			StateEvent  string  `json:"state_event"`
		}
		if !decodeBody(r, &body) {
			reply(w, http.StatusBadRequest, msg("unreadable body"))
			return
		}
		if body.Title != nil {
			m.Title = *body.Title
		}
		if body.Description != nil {
			m.Description = *body.Description
		}
		switch body.StateEvent {
		case hostEventClose:
			m.State = hostClosed
		case "activate":
			m.State = hostActive
		}
		reply(w, http.StatusOK, m)
	case r.Method == http.MethodGet && sub == "issues":
		var out []map[string]any
		for _, i := range p.issues {
			if i.milestone == m.ID {
				out = append(out, h.issueJSON(p, i))
			}
		}
		page(w, r, out)
	default:
		h.notServed(w, r)
	}
}

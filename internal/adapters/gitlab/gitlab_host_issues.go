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
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The Issues port on GitLab (#296). Two things GitLab's free tier lacks are
// done here, as GitHub's adapter does them:
//
//   - An exclusive scoped label. GitLab's scoped labels ("scope::value") are
//     a paid tier's, and the factory's are "scope/value", so the label's
//     description ends in exclusiveNote, and AddIssueLabel takes the
//     issue's other labels of the scope off.
//   - A dependency. GitLab's "blocks" links are a paid tier's, so an issue's
//     dependencies are markers at the end of its description, one
//     "<!-- thopus:blocked-by group/project#3 -->" each, which GitLab renders
//     as nothing. The adapter reads them off every issue it returns and
//     keeps them through EditIssueBody, and CloseIssue refuses an issue one
//     of whose dependencies is open, ErrOpenDependencies.

// exclusiveNote ends the description of a label whose scope is exclusive.
const exclusiveNote = " (one per issue)"

// blockedBy is one dependency's marker, group/project#iid.
var blockedBy = regexp.MustCompile(`<!-- thopus:blocked-by ([^ #]+/[^ #]+)#([0-9]+) -->`)

// markers is the run of dependency markers that ends a description.
var markers = regexp.MustCompile(`(?:\n*<!-- thopus:blocked-by [^ #]+/[^ #]+#[0-9]+ -->)+\n*\z`)

// issueBody is an issue as GitLab's API has it.
type issueBody struct {
	IID         int       `json:"iid"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	State       string    `json:"state"`
	Labels      []string  `json:"labels"`
	WebURL      string    `json:"web_url"`
	ClosedAt    time.Time `json:"closed_at"`
	Milestone   *struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		DueDate string `json:"due_date"`
	} `json:"milestone"`
}

// dueLayout is how GitLab writes a due date.
const dueLayout = time.DateOnly

// own splits a description into the body a person wrote and its markers.
func own(description string) (body, marks string) {
	loc := markers.FindStringIndex(description)
	if loc == nil {
		return description, ""
	}
	return description[:loc[0]], strings.TrimSpace(description[loc[0]:])
}

func (i issueBody) issue() ports.Issue {
	body, _ := own(i.Description)
	state := "open"
	if i.State == stateClosed {
		state = stateClosed
	}
	out := ports.Issue{Number: i.IID, Title: i.Title, Body: body, State: state, Labels: slices.Clone(i.Labels),
		URL: i.WebURL, ClosedAt: i.ClosedAt}
	if out.Labels == nil {
		out.Labels = []string{}
	}
	if i.Milestone != nil {
		out.Milestone, out.MilestoneTitle = i.Milestone.ID, i.Milestone.Title
		out.MilestoneDue, _ = time.Parse(dueLayout, i.Milestone.DueDate)
	}
	return out
}

func issuePath(repo ports.Repository, number int) string {
	return projectPath(repo) + "/issues/" + strconv.Itoa(number)
}

// getIssue reads issue number as GitLab has it; ErrIssueNotFound without it.
func (h *host) getIssue(ctx context.Context, repo ports.Repository, number int) (issueBody, error) {
	var i issueBody
	a, err := h.call(ctx, "reading issue #"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		issuePath(repo, number), nil, &i, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return issueBody{}, err
	}
	if a.status == http.StatusNotFound {
		return issueBody{}, ports.ErrIssueNotFound
	}
	return i, nil
}

// GetIssue reads one issue; ErrIssueNotFound when there is none.
func (h *host) GetIssue(ctx context.Context, repo ports.Repository, number int) (ports.Issue, error) {
	i, err := h.getIssue(ctx, repo, number)
	if err != nil {
		return ports.Issue{}, err
	}
	return i.issue(), nil
}

// putIssue changes issue number's fields.
func (h *host) putIssue(ctx context.Context, repo ports.Repository, number int, what string, fields any) error {
	_, err := h.call(ctx, what+" of issue #"+strconv.Itoa(number)+" in "+repo.Owner+"/"+repo.Name, http.MethodPut,
		issuePath(repo, number), fields, nil, http.StatusOK)
	return err
}

// listIssues lists the issues of path with query, every page.
func (h *host) listIssues(ctx context.Context, what, path string, query url.Values) ([]ports.Issue, error) {
	items, err := h.list(ctx, what, path, query)
	if err != nil {
		return nil, err
	}
	bodies, err := decode[issueBody](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Issue, 0, len(bodies))
	for _, b := range bodies {
		out = append(out, b.issue())
	}
	return out, nil
}

// ListIssues returns the open issues of repo labelled label, or all of them
// when label is "". GitLab lists merge requests apart.
func (h *host) ListIssues(ctx context.Context, repo ports.Repository, label string) ([]ports.Issue, error) {
	query := url.Values{keyState: {"opened"}}
	if label != "" {
		query.Set("labels", label)
	}
	return h.listIssues(ctx, "listing the issues of "+repo.Owner+"/"+repo.Name, projectPath(repo)+"/issues", query)
}

// CreateIssue files an issue with labels, in milestone, or none when 0.
func (h *host) CreateIssue(ctx context.Context, repo ports.Repository, title, body string, labels []string,
	milestone int64) (ports.Issue, error) {
	fields := map[string]any{keyTitle: title, keyDescription: body, "labels": strings.Join(labels, ",")}
	if milestone != 0 {
		fields["milestone_id"] = milestone
	}
	var made issueBody
	if _, err := h.call(ctx, "filing an issue in "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/issues", fields, &made, http.StatusCreated); err != nil {
		return ports.Issue{}, err
	}
	return made.issue(), nil
}

// labelBody is a label as GitLab's API has it.
type labelBody struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// labels lists repo's labels.
func (h *host) labels(ctx context.Context, repo ports.Repository) ([]labelBody, error) {
	what := "listing the labels of " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/labels", nil)
	if err != nil {
		return nil, err
	}
	return decode[labelBody](items, what)
}

// EnsureLabels creates the labels repo doesn't have yet and makes the
// exclusive note of those it has match the one asked for. A label's colour
// and description beside the note are left as they are.
func (h *host) EnsureLabels(ctx context.Context, repo ports.Repository, labels []ports.Label) error {
	existing, err := h.labels(ctx, repo)
	if err != nil {
		return err
	}
	for _, want := range labels {
		i := slices.IndexFunc(existing, func(l labelBody) bool { return strings.EqualFold(l.Name, want.Name) })
		if i < 0 {
			description := want.Description
			if want.Exclusive {
				description += exclusiveNote
			}
			if _, err := h.call(ctx, "creating label "+want.Name+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
				projectPath(repo)+"/labels", map[string]string{keyName: want.Name, "color": want.Color,
					keyDescription: description}, nil, http.StatusCreated); err != nil {
				return err
			}
			continue
		}
		l := existing[i]
		if exclusive := strings.HasSuffix(l.Description, exclusiveNote); exclusive != want.Exclusive {
			description := strings.TrimSuffix(l.Description, exclusiveNote)
			if want.Exclusive {
				description += exclusiveNote
			}
			if _, err := h.call(ctx, "updating label "+l.Name+" in "+repo.Owner+"/"+repo.Name, http.MethodPut,
				projectPath(repo)+"/labels/"+strconv.FormatInt(l.ID, 10), map[string]string{keyDescription: description},
				nil, http.StatusOK); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddIssueLabel adds a label. One whose scope is exclusive takes the
// issue's other labels of its scope off.
func (h *host) AddIssueLabel(ctx context.Context, repo ports.Repository, number int, label string) error {
	fields := map[string]string{"add_labels": label}
	if scope, _, scoped := strings.Cut(label, "/"); scoped {
		labels, err := h.labels(ctx, repo)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(labels, func(l labelBody) bool { return strings.EqualFold(l.Name, label) })
		if i >= 0 && strings.HasSuffix(labels[i].Description, exclusiveNote) {
			issue, err := h.getIssue(ctx, repo, number)
			if err != nil {
				return err
			}
			var off []string
			for _, l := range issue.Labels {
				if strings.HasPrefix(l, scope+"/") && !strings.EqualFold(l, label) {
					off = append(off, l)
				}
			}
			if len(off) > 0 {
				fields["remove_labels"] = strings.Join(off, ",")
			}
		}
	}
	return h.putIssue(ctx, repo, number, "labelling "+label, fields)
}

// RemoveIssueLabel removes a label from an issue, if it has it.
func (h *host) RemoveIssueLabel(ctx context.Context, repo ports.Repository, number int, label string) error {
	return h.putIssue(ctx, repo, number, "unlabelling "+label, map[string]string{"remove_labels": label})
}

// noteBody is a comment as GitLab's API has it.
type noteBody struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	System    bool      `json:"system"`
	CreatedAt time.Time `json:"created_at"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (n noteBody) comment() ports.IssueComment {
	return ports.IssueComment{ID: n.ID, Author: n.Author.Username, Created: n.CreatedAt, Body: n.Body}
}

// CommentIssue adds a comment to an issue. On GitLab a merge request's
// comments are CommentPullRequest's: the two are numbered apart.
func (h *host) CommentIssue(ctx context.Context, repo ports.Repository, number int, body string) error {
	_, err := h.PostIssueComment(ctx, repo, number, body)
	return err
}

// PostIssueComment adds a comment to an issue and returns it as GitLab
// stamped it.
func (h *host) PostIssueComment(ctx context.Context, repo ports.Repository, number int, body string) (
	ports.IssueComment, error) {
	var n noteBody
	if _, err := h.call(ctx, "commenting on issue #"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodPost, issuePath(repo, number)+"/notes", map[string]string{"body": body}, &n,
		http.StatusCreated); err != nil {
		return ports.IssueComment{}, err
	}
	return n.comment(), nil
}

// ListIssueComments returns an issue's comments, oldest first, every page,
// without GitLab's system notes ("added label ..."); ErrIssueNotFound
// without the issue.
func (h *host) ListIssueComments(ctx context.Context, repo ports.Repository, number int) ([]ports.IssueComment,
	error) {
	if _, err := h.getIssue(ctx, repo, number); err != nil {
		return nil, err
	}
	what := "listing the comments of issue #" + strconv.Itoa(number)
	items, err := h.list(ctx, what, issuePath(repo, number)+"/notes",
		url.Values{"sort": {"asc"}, "order_by": {"created_at"}})
	if err != nil {
		return nil, err
	}
	notes, err := decode[noteBody](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.IssueComment, 0, len(notes))
	for _, n := range notes {
		if !n.System {
			out = append(out, n.comment())
		}
	}
	slices.SortStableFunc(out, func(a, b ports.IssueComment) int {
		return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// CloseIssue closes an issue; ErrOpenDependencies while an issue it depends
// on is open.
func (h *host) CloseIssue(ctx context.Context, repo ports.Repository, number int) error {
	open, err := h.OpenBlockers(ctx, repo, number)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return fmt.Errorf("%w: %s", ports.ErrOpenDependencies, strings.Join(open, ", "))
	}
	return h.putIssue(ctx, repo, number, "closing", map[string]string{keyStateEvent: eventClose})
}

// EditIssueBody replaces an issue's body, keeping its dependencies' markers.
func (h *host) EditIssueBody(ctx context.Context, repo ports.Repository, number int, body string) error {
	i, err := h.getIssue(ctx, repo, number)
	if err != nil {
		return err
	}
	_, marks := own(i.Description)
	return h.putIssue(ctx, repo, number, "editing the body", map[string]string{keyDescription: withMarks(body, marks)})
}

// withMarks is body with the markers marks after it.
func withMarks(body, marks string) string {
	if marks == "" {
		return body
	}
	if body == "" {
		return marks
	}
	return strings.TrimRight(body, "\n") + "\n\n" + marks
}

// SetIssueMilestone moves an issue into milestone, or out of every one at 0.
func (h *host) SetIssueMilestone(ctx context.Context, repo ports.Repository, number int, milestone int64) error {
	return h.putIssue(ctx, repo, number, "setting the milestone", map[string]int64{"milestone_id": milestone})
}

// AssignIssue makes users the issue's assignees, none for an empty list.
func (h *host) AssignIssue(ctx context.Context, repo ports.Repository, number int, users []string) error {
	ids := make([]int64, 0, len(users))
	for _, u := range users {
		what := "finding user " + u
		items, err := h.list(ctx, what, "/users", url.Values{"username": {u}})
		if err != nil {
			return err
		}
		found, err := decode[struct {
			ID int64 `json:"id"`
		}](items, what)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return fmt.Errorf("gitlab: assigning issue #%d: no user %s", number, u)
		}
		ids = append(ids, found[0].ID)
	}
	return h.putIssue(ctx, repo, number, "assigning", map[string][]int64{"assignee_ids": ids})
}

// dependency is a marker's issue: its project's full path and its iid.
type dependency struct {
	project string
	iid     int
}

// dependencies reads the markers of a description.
func dependencies(description string) []dependency {
	_, marks := own(description)
	var out []dependency
	for _, m := range blockedBy.FindAllStringSubmatch(marks, -1) {
		iid, err := strconv.Atoi(m[2])
		if err == nil {
			out = append(out, dependency{project: m[1], iid: iid})
		}
	}
	return out
}

// OpenBlockers returns the open issues issue number depends on: "#3" in
// repo, "group/project#3" in another project. One gone counts as closed.
func (h *host) OpenBlockers(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	i, err := h.getIssue(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	var open []string
	for _, d := range dependencies(i.Description) {
		owner, name := splitProject(d.project)
		blocker, err := h.getIssue(ctx, ports.Repository{Owner: owner, Name: name}, d.iid)
		if errors.Is(err, ports.ErrIssueNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if blocker.State == stateClosed {
			continue
		}
		ref := d.project + "#" + strconv.Itoa(d.iid)
		if d.project == repo.Owner+"/"+repo.Name {
			ref = "#" + strconv.Itoa(d.iid)
		}
		open = append(open, ref)
	}
	return open, nil
}

// splitProject splits a full path into its namespace and its name.
func splitProject(full string) (owner, name string) {
	i := strings.LastIndex(full, "/")
	return full[:i], full[i+1:]
}

// AddIssueDependency makes issue number of repo depend on issue blocker of
// blockerRepo, with a marker at the end of its description. It is safe to
// repeat.
func (h *host) AddIssueDependency(ctx context.Context, repo ports.Repository, number int, blockerRepo ports.Repository,
	blocker int) error {
	if _, err := h.getIssue(ctx, blockerRepo, blocker); err != nil {
		return fmt.Errorf("gitlab: the dependency %s/%s#%d: %w", blockerRepo.Owner, blockerRepo.Name, blocker, err)
	}
	i, err := h.getIssue(ctx, repo, number)
	if err != nil {
		return err
	}
	want := dependency{project: blockerRepo.Owner + "/" + blockerRepo.Name, iid: blocker}
	if slices.Contains(dependencies(i.Description), want) {
		return nil
	}
	body, marks := own(i.Description)
	mark := fmt.Sprintf("<!-- thopus:blocked-by %s#%d -->", want.project, want.iid)
	if marks != "" {
		mark = marks + "\n" + mark
	}
	return h.putIssue(ctx, repo, number, "adding a dependency", map[string]string{keyDescription: withMarks(body, mark)})
}

// milestoneBody is a milestone as GitLab's API has it.
type milestoneBody struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	DueDate     string `json:"due_date"`
}

func (m milestoneBody) milestone() ports.Milestone {
	due, _ := time.Parse(dueLayout, m.DueDate)
	return ports.Milestone{ID: m.ID, Title: m.Title, Due: due, Description: m.Description, Closed: m.State == stateClosed}
}

// milestones lists repo's milestones in state ("active", stateClosed, or ""
// for both).
func (h *host) milestones(ctx context.Context, repo ports.Repository, state string) ([]ports.Milestone, error) {
	what := "listing the milestones of " + repo.Owner + "/" + repo.Name
	query := url.Values{}
	if state != "" {
		query.Set(keyState, state)
	}
	items, err := h.list(ctx, what, projectPath(repo)+"/milestones", query)
	if err != nil {
		return nil, err
	}
	bodies, err := decode[milestoneBody](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Milestone, 0, len(bodies))
	for _, b := range bodies {
		out = append(out, b.milestone())
	}
	return out, nil
}

// ListMilestones returns repo's open milestones.
func (h *host) ListMilestones(ctx context.Context, repo ports.Repository) ([]ports.Milestone, error) {
	return h.milestones(ctx, repo, "active")
}

// ListAllMilestones returns repo's milestones, open and closed.
func (h *host) ListAllMilestones(ctx context.Context, repo ports.Repository) ([]ports.Milestone, error) {
	return h.milestones(ctx, repo, "")
}

// EnsureMilestone returns the ID of repo's milestone titled title, open or
// closed, creating it when there is none.
func (h *host) EnsureMilestone(ctx context.Context, repo ports.Repository, title, description string) (int64, error) {
	all, err := h.ListAllMilestones(ctx, repo)
	if err != nil {
		return 0, err
	}
	if i := slices.IndexFunc(all, func(m ports.Milestone) bool { return m.Title == title }); i >= 0 {
		return all[i].ID, nil
	}
	made, err := h.CreateMilestone(ctx, repo, title, description, time.Time{})
	return made.ID, err
}

// CreateMilestone creates an open milestone, due on due's day in UTC, or
// with no due date when due is zero.
func (h *host) CreateMilestone(ctx context.Context, repo ports.Repository, title, description string,
	due time.Time) (ports.Milestone, error) {
	fields := map[string]string{keyTitle: title, keyDescription: description}
	if !due.IsZero() {
		fields["due_date"] = due.UTC().Format(dueLayout)
	}
	var made milestoneBody
	if _, err := h.call(ctx, "creating milestone "+title+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/milestones", fields, &made, http.StatusCreated); err != nil {
		return ports.Milestone{}, err
	}
	return made.milestone(), nil
}

// MilestoneIssues returns the open and the closed issues in milestone id.
func (h *host) MilestoneIssues(ctx context.Context, repo ports.Repository, id int64) ([]ports.Issue, error) {
	return h.listIssues(ctx, "listing the issues of milestone "+strconv.FormatInt(id, 10),
		projectPath(repo)+"/milestones/"+strconv.FormatInt(id, 10)+"/issues", nil)
}

// putMilestone changes milestone id's fields.
func (h *host) putMilestone(ctx context.Context, repo ports.Repository, id int64, what string, fields any) error {
	_, err := h.call(ctx, what+" milestone "+strconv.FormatInt(id, 10)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodPut, projectPath(repo)+"/milestones/"+strconv.FormatInt(id, 10), fields, nil, http.StatusOK)
	return err
}

// CloseMilestone closes milestone id. It is safe to repeat.
func (h *host) CloseMilestone(ctx context.Context, repo ports.Repository, id int64) error {
	return h.putMilestone(ctx, repo, id, "closing", map[string]string{keyStateEvent: eventClose})
}

// DescribeMilestone replaces milestone id's description.
func (h *host) DescribeMilestone(ctx context.Context, repo ports.Repository, id int64, description string) error {
	return h.putMilestone(ctx, repo, id, "describing", map[string]string{keyDescription: description})
}

// EditMilestoneTitle retitles milestone id.
func (h *host) EditMilestoneTitle(ctx context.Context, repo ports.Repository, id int64, title string) error {
	return h.putMilestone(ctx, repo, id, "retitling", map[string]string{keyTitle: title})
}

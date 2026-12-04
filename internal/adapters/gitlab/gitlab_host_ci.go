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
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

// CI on GitLab CI (#299): a run is a pipeline, its jobs the pipeline's.
// GitLab's own runners, or the instance's shared ones, take the jobs, so
// the adapter is no ports.JobRunners and doesn't know how many runners are
// online. A pipeline of a merge request names refs/merge-requests/<iid>/head,
// GitLab's own ref of it; a branch's is refs/heads/<branch> and a tag's
// refs/tags/<tag>.

// gitlabEntry is the file GitLab reads its pipeline from, a run's Workflow.
const gitlabEntry = ".gitlab-ci.yml"

// maxCheckLog bounds the job log CheckLog reads.
const maxCheckLog = 8 << 20

type pipelineBody struct {
	ID         int64      `json:"id"`
	SHA        string     `json:"sha"`
	Ref        string     `json:"ref"`
	Tag        bool       `json:"tag"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	WebURL     string     `json:"web_url"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// runStatus is the port's status and conclusion of GitLab's status of a
// pipeline or a job.
func runStatus(status string) (state, conclusion string) {
	switch status {
	case "running":
		return "in_progress", ""
	case glSuccess:
		return runCompleted, glSuccess
	case glFailed:
		return runCompleted, "failure"
	case "canceled", "canceling":
		return runCompleted, "cancelled"
	case glSkipped, "manual":
		return runCompleted, glSkipped
	default: // created, waiting_for_resource, preparing, pending, scheduled
		return "queued", ""
	}
}

func (p pipelineBody) run() ports.WorkflowRun {
	out := ports.WorkflowRun{ID: p.ID, Workflow: gitlabEntry, Event: p.Source, URL: p.WebURL}
	switch {
	case p.Tag:
		out.Ref = "refs/tags/" + p.Ref
	case strings.HasPrefix(p.Ref, "refs/"):
		out.Ref = p.Ref
	default:
		out.Ref = "refs/heads/" + p.Ref
	}
	if p.Source == "merge_request_event" {
		out.Event = "pull_request"
	}
	out.Status, out.Conclusion = runStatus(p.Status)
	if p.StartedAt != nil && out.Status != "queued" {
		out.Started = *p.StartedAt
	}
	return out
}

// pipelines lists the pipelines query selects, newest first.
func (h *host) pipelines(ctx context.Context, repo ports.Repository, query url.Values) ([]pipelineBody, error) {
	what := "listing the pipelines of " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/pipelines", query)
	if err != nil {
		return nil, err
	}
	return decode[pipelineBody](items, what)
}

// CommitRuns lists the pipelines of commit.
func (h *host) CommitRuns(ctx context.Context, repo ports.Repository, commit string) ([]ports.WorkflowRun, error) {
	list, err := h.pipelines(ctx, repo, url.Values{keySHA: {commit}})
	if err != nil {
		return nil, err
	}
	out := make([]ports.WorkflowRun, 0, len(list))
	for _, p := range list {
		out = append(out, p.run())
	}
	return out, nil
}

// TagRuns lists the pipelines of the push of tag at commit.
func (h *host) TagRuns(ctx context.Context, repo ports.Repository, tag, commit string) ([]ports.WorkflowRun, error) {
	list, err := h.pipelines(ctx, repo, url.Values{keySHA: {commit}, keyRef: {tag}})
	if err != nil {
		return nil, err
	}
	var out []ports.WorkflowRun
	for _, p := range list {
		if p.Tag {
			out = append(out, p.run())
		}
	}
	return out, nil
}

// RunJobs lists pipeline id's jobs.
func (h *host) RunJobs(ctx context.Context, repo ports.Repository, id int64) ([]ports.WorkflowJob, error) {
	what := "listing the jobs of pipeline " + strconv.FormatInt(id, 10)
	items, err := h.list(ctx, what, projectPath(repo)+"/pipelines/"+strconv.FormatInt(id, 10)+"/jobs", nil)
	if err != nil {
		return nil, err
	}
	type jobBody struct {
		ID         int64      `json:"id"`
		Status     string     `json:"status"`
		FinishedAt *time.Time `json:"finished_at"`
		Runner     *struct {
			ID          int64  `json:"id"`
			Description string `json:"description"`
		} `json:"runner"`
	}
	jobs, err := decode[jobBody](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.WorkflowJob, 0, len(jobs))
	for _, j := range jobs {
		job := ports.WorkflowJob{ID: j.ID}
		job.Status, job.Conclusion = runStatus(j.Status)
		if j.Runner != nil {
			job.RunnerID, job.RunnerName = j.Runner.ID, j.Runner.Description
		}
		if j.FinishedAt != nil {
			job.Completed = *j.FinishedAt
		}
		out = append(out, job)
	}
	return out, nil
}

// RerunFailedJobs retries pipeline id's failed jobs.
func (h *host) RerunFailedJobs(ctx context.Context, repo ports.Repository, id int64) error {
	_, err := h.call(ctx, "retrying pipeline "+strconv.FormatInt(id, 10), http.MethodPost,
		projectPath(repo)+"/pipelines/"+strconv.FormatInt(id, 10)+"/retry", nil, nil, http.StatusCreated,
		http.StatusOK)
	return err
}

// CheckLog reads the log of the job checkURL links to, .../-/jobs/<id>.
// A job that sent no line has none, ErrNoCILog.
func (h *host) CheckLog(ctx context.Context, repo ports.Repository, checkURL string) (string, error) {
	_, job, ok := strings.Cut(checkURL, "/-/jobs/")
	job, _, _ = strings.Cut(job, "?")
	job = strings.Trim(job, "/")
	if _, err := strconv.ParseInt(job, 10, 64); !ok || err != nil {
		return "", fmt.Errorf("gitlab: %q does not link to a job of GitLab CI", checkURL)
	}
	resp, err := h.download(ctx, http.MethodGet, h.api.String()+projectPath(repo)+"/jobs/"+job+"/trace")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCheckLog))
	if err != nil {
		return "", fmt.Errorf("gitlab: reading the log of job %s: %w", job, err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusOK && strings.TrimSpace(string(data)) == "":
		return "", fmt.Errorf("gitlab: job %s of %s/%s: %w", job, repo.Owner, repo.Name, ports.ErrNoCILog)
	case resp.StatusCode != http.StatusOK:
		return "", failed("reading the log of job "+job+" of "+repo.Owner+"/"+repo.Name,
			answer{status: resp.StatusCode, data: data})
	}
	return string(data), nil
}

// RunnersOnline doesn't know: GitLab's runners are the instance's or the
// owner's, none the factory keeps.
func (h *host) RunnersOnline(context.Context) (int, bool) { return 0, false }

// RunnerOnline doesn't know, as RunnersOnline.
func (h *host) RunnerOnline(context.Context, int64) (bool, bool) { return false, false }

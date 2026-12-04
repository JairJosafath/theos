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

package controller

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/taskfacts"
)

// ConditionReleased says whether a Crew's next release went out, and why not.
const ConditionReleased = "Released"

// Reasons of the Released condition besides the model's.
const (
	reasonReleased          = "Released"
	reasonNoReleaseDone     = "NoReleaseDone"
	reasonReleaseGitFailure = "GitHostUnavailable"
	reasonPreparingRelease  = "PreparingRelease"
	reasonReleaseRunFailed  = "ReleaseRunFailed"
	reasonReleaseRunPassed  = "ReleaseRunSucceeded" //nolint:gosec // a condition's reason
	reasonReleaseRunOverdue = "ReleaseRunOverdue"
)

// Reasons of the Events answering a Crew's rerun-release annotation.
const (
	reasonReleaseRerun        = "ReleaseRunRerun"
	reasonReleaseRerunFailed  = "ReleaseRunRerunFailed"
	reasonReleaseNothingRerun = "NoFailedReleaseRun"
)

// runOverdueNote ends the Released condition's message while the last
// release's runs are past model.ReleaseRunBound.
const runOverdueNote = "; its runs have not ended an hour after tagging"

// tagRelease looks after the Crew's first open release, as its switches say:
// with prepareReleases, once the release is done with merged work and has no
// prepare issue, it files one; with tagReleases, once it is done, it tags the
// merge commit of its most recently merged issue and closes its milestone,
// after its full check passed there when the Container's checks are
// BeforeRelease. A release that is done but can't go out is a Warning Event,
// once per release and reason. It returns the prepare issue it filed, as a
// ready issue, or nil, and the release whose prepare issue waits for the Tasks
// at work to end, or "".
func (r *CrewReconciler) tagRelease(ctx context.Context, crew *c4v1beta1.Crew, container *c4v1beta1.Container,
	status *c4v1beta1.CrewStatus, provider interface {
		ports.GitHost
		ports.Issues
		ports.CI
	}, repo ports.Repository,
	tasks []c4v1beta1.Task) (*model.Issue, string) {
	log := logf.FromContext(ctx)
	gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	facts, titles, milestones, err := releaseFacts(gitCtx, provider, repo, tasks)
	facts.Prepare = crew.Spec.PrepareReleases
	if check := status.FullCheck; check != nil && check.Rerun {
		facts.FullCheckRerun = &model.FullCheckAt{Tag: check.Tag, Commit: check.Commit}
	}
	cutFacts(&facts, crewCadence(crew), status, milestones, r.now())
	var step model.ReleaseStep
	var filed ports.Issue
	var carriedInto string
	if err == nil {
		step = model.NextRelease(facts)
		step, filed, carriedInto, err = r.takeStep(gitCtx, crew, container, status, provider, repo, step, facts,
			titles, milestones)
	}
	cadenceStatus(status, facts, step, err == nil)
	if step.File && err == nil {
		message := fmt.Sprintf("Filed #%d to prepare %s", filed.Number, step.Tag)
		log.Info("Filed release preparation", "tag", step.Tag, "issue", filed.Number)
		r.event(crew, corev1.EventTypeNormal, reasonPreparingRelease, "PrepareRelease", message)
		if crew.Spec.TagReleases {
			r.setReleased(crew, status, metav1.ConditionTrue, reasonPreparingRelease, message)
		}
		return &model.Issue{Number: filed.Number, Title: filed.Title, Body: filed.Body, Prepare: true,
			Release: releaseOf(facts, step.Milestone), Labels: slices.Clone(filed.Labels)}, ""
	}
	var preparing string
	if err == nil && step.Reason == model.ReleasePrepareWaits {
		preparing = step.Tag
	}
	if !crew.Spec.TagReleases {
		if err != nil {
			log.Error(err, "Failed to prepare a release", "container", crew.Spec.ContainerRef.Name, "tag", step.Tag)
		}
		return nil, preparing
	}
	switch {
	case err != nil:
		log.Error(err, "Failed to tag a release", "container", crew.Spec.ContainerRef.Name, "tag", step.Tag)
		r.setReleased(crew, status, metav1.ConditionFalse, reasonReleaseGitFailure,
			"Could not tag the next release: "+err.Error())
	case step.Cut != nil:
		message := model.CutMessage(step, carriedInto)
		log.Info("Cut the release", "tag", step.Tag, "retitle", step.Cut.Retitle, "carried", len(step.Cut.Carry),
			"into", carriedInto, "untagged", step.Cut.Untagged)
		r.event(crew, corev1.EventTypeNormal, reasonReleaseCut, "CutRelease", message)
		r.releaseSaid.Store(crew.UID, reasonReleaseCut+"\n"+message)
		r.setReleased(crew, status, metav1.ConditionTrue, reasonReleaseCut, message)
	case step.Commit != "":
		message := model.ReleasedMessage(step)
		for _, m := range step.Moved {
			log.Info("Moved an issue into the release", "tag", step.Tag, "issue", m.Issue, "from", m.From)
		}
		log.Info("Released milestone", "tag", step.Tag, "commit", step.Commit, "created", step.CreateTag)
		r.event(crew, corev1.EventTypeNormal, reasonReleased, "TagRelease", message)
		r.notePublishSkipped(ctx, crew, status.LastRelease)
		status.LastRelease = &c4v1beta1.CrewRelease{Tag: step.Tag, Commit: step.Commit, Time: metav1.NewTime(r.now()),
			Run: model.RunWaiting}
		r.releaseSaid.Store(crew.UID, reasonReleased+"\n"+message)
		r.tagged.Store(crew.UID, step.Tag)
		r.setReleased(crew, status, metav1.ConditionTrue, reasonReleased, message)
	case step.Held != "":
		// The last poll's status write can fail after its Event, so the
		// Reconciler remembers what it said too.
		said := step.Reason + "\n" + step.Held
		prev := apimeta.FindStatusCondition(status.Conditions, ConditionReleased)
		last, _ := r.releaseSaid.Load(crew.UID)
		// A full check that runs is no warning: its start had a Normal Event.
		if (prev == nil || prev.Reason != step.Reason || prev.Message != step.Held) && last != said &&
			step.Reason != model.FullCheckRunning && step.Reason != model.ReleasePrepareWaits &&
			step.Reason != model.ReleaseWaitingForCut {
			log.Info("Left a release to a person", "tag", step.Tag, "reason", step.Reason)
			r.event(crew, corev1.EventTypeWarning, step.Reason, "TagRelease", step.Held)
		}
		r.releaseSaid.Store(crew.UID, said)
		r.setReleased(crew, status, metav1.ConditionFalse, step.Reason, step.Held)
	default:
		// The cached Crew can miss the release the last poll wrote.
		last, _ := r.releaseSaid.Load(crew.UID)
		if said, ok := last.(string); ok && strings.HasPrefix(said, reasonReleased+"\n") {
			r.setReleased(crew, status, metav1.ConditionTrue, reasonReleased,
				strings.TrimPrefix(said, reasonReleased+"\n"))
		} else if prev := apimeta.FindStatusCondition(status.Conditions, ConditionReleased); prev == nil ||
			prev.Reason != reasonReleased && prev.Reason != model.FullCheckFailed {
			// A failed full check's issue reopened the release: the condition
			// keeps saying why until the release is done again.
			r.setReleased(crew, status, metav1.ConditionTrue, reasonNoReleaseDone, "No open release is done")
		}
	}
	return nil, preparing
}

// takeStep does what step says: it files the prepare issue, cuts the release
// (cutRelease), or, with tagReleases, tags it (takeReleaseStep). It returns
// the step as it went, the prepare issue filed and the release a cut
// carried open issues into.
func (r *CrewReconciler) takeStep(ctx context.Context, crew *c4v1beta1.Crew, container *c4v1beta1.Container,
	status *c4v1beta1.CrewStatus, provider interface {
		ports.GitHost
		ports.Issues
		ports.CI
	}, repo ports.Repository, step model.ReleaseStep, facts model.ReleaseFacts, titles map[int]string,
	milestones []ports.Milestone) (model.ReleaseStep, ports.Issue, string, error) {
	switch {
	case step.File:
		filed, err := filePrepareIssue(ctx, provider, repo, step, titles)
		return step, filed, "", err
	case step.Cut != nil:
		into, err := cutRelease(ctx, crew, provider, repo, step, milestones)
		return step, ports.Issue{}, into, err
	case crew.Spec.TagReleases:
		step, err := r.takeReleaseStep(ctx, crew, container, status, provider, repo, step,
			milestoneOf(facts, step.Milestone))
		return step, ports.Issue{}, "", err
	}
	return step, ports.Issue{}, "", nil
}

// takeReleaseStep tags release step's commit when step says so, after its full
// check passed there when the Container's checks are BeforeRelease, then
// deletes the full check's branch and settles the milestones. It returns the
// step that holds the release instead while its full check hasn't passed.
func (r *CrewReconciler) takeReleaseStep(ctx context.Context, crew *c4v1beta1.Crew,
	container *c4v1beta1.Container, status *c4v1beta1.CrewStatus, provider interface {
		ports.GitHost
		ports.Issues
		ports.CI
	},
	repo ports.Repository, step model.ReleaseStep, release *model.ReleaseMilestone) (model.ReleaseStep, error) {
	var err error
	if step.CreateTag && checksBeforeRelease(container) {
		if step, err = r.fullCheck(ctx, crew, status, provider, repo, step, release); err != nil {
			return step, err
		}
	}
	if step.CreateTag {
		if err := provider.CreateTag(ctx, repo, step.Tag, step.Commit, "Release "+step.Tag); err != nil {
			return step, err
		}
	}
	if step.Commit == "" {
		return step, nil
	}
	// The full check's issues a person's re-run passed over: the comment goes
	// first, so a failed close is commented again.
	for _, n := range step.Closes {
		if err := provider.CommentIssue(ctx, repo, n, model.FullCheckRerunPassed(step.Tag, step.Commit)); err != nil {
			return step, fmt.Errorf("commenting on #%d: %w", n, err)
		}
		if err := provider.CloseIssue(ctx, repo, n); err != nil {
			return step, fmt.Errorf("closing #%d: %w", n, err)
		}
	}
	if err := endFullCheck(ctx, status, provider, repo, step.Tag); err != nil {
		return step, err
	}
	return step, settleMilestones(ctx, provider, repo, step)
}

// endFullCheck deletes the branch of release tag's full check once the tag is
// made, whoever made it, and forgets the check.
func endFullCheck(ctx context.Context, status *c4v1beta1.CrewStatus, provider ports.GitHost,
	repo ports.Repository, tag string) error {
	if status.FullCheck == nil || status.FullCheck.Tag != tag {
		return nil
	}
	if err := provider.DeleteBranch(ctx, repo, model.FullCheckBranch(tag)); err != nil {
		return fmt.Errorf("deleting %s: %w", model.FullCheckBranch(tag), err)
	}
	status.FullCheck = nil
	return nil
}

// settleMilestones moves the later releases' issues the tag carries into its
// milestone, each with a comment, closes each later milestone left empty right
// after its last move, then the earlier releases with no issue at all (#2025),
// and last the tagged release's own. The tag is made
// first, so a poll that fails half way finds it and moves the rest. A comment
// goes before its move, so a failed one is made again; a failure between a
// release's last move and closing it leaves that release empty, to a person.
func settleMilestones(ctx context.Context, provider ports.Issues, repo ports.Repository,
	step model.ReleaseStep) error {
	for i, m := range step.Moved {
		if err := provider.CommentIssue(ctx, repo, m.Issue, model.MovedComment(step, m)); err != nil {
			return fmt.Errorf("commenting on #%d: %w", m.Issue, err)
		}
		if err := provider.SetIssueMilestone(ctx, repo, m.Issue, step.Milestone); err != nil {
			return fmt.Errorf("moving #%d into %s: %w", m.Issue, step.Tag, err)
		}
		if i+1 < len(step.Moved) && step.Moved[i+1].From == m.From {
			continue
		}
		for _, e := range step.Emptied {
			if e.Title != m.From {
				continue
			}
			if err := provider.CloseMilestone(ctx, repo, e.ID); err != nil {
				return fmt.Errorf("closing %s: %w", e.Title, err)
			}
		}
	}
	for _, e := range step.Skipped {
		if err := provider.CloseMilestone(ctx, repo, e.ID); err != nil {
			return fmt.Errorf("closing %s: %w", e.Title, err)
		}
	}
	return provider.CloseMilestone(ctx, repo, step.Milestone)
}

// releaseOf is the release of milestone id among the facts' releases.
func releaseOf(facts model.ReleaseFacts, id int64) *model.Release {
	if m := milestoneOf(facts, id); m != nil {
		return &m.Release
	}
	return nil
}

// milestoneOf is milestone id among the facts' releases.
func milestoneOf(facts model.ReleaseFacts, id int64) *model.ReleaseMilestone {
	for i, m := range facts.Milestones {
		if m.ID == id {
			return &facts.Milestones[i]
		}
	}
	return nil
}

// filePrepareIssue files release step.Tag's prepare issue in its milestone,
// labelled kind/release and ready.
func filePrepareIssue(ctx context.Context, provider ports.Issues, repo ports.Repository,
	step model.ReleaseStep, titles map[int]string) (ports.Issue, error) {
	l := model.ReleaseLabel()
	labels := append(issueLabels(),
		ports.Label{Name: l.Name, Color: l.Color, Description: l.Description, Exclusive: l.Exclusive})
	if err := provider.EnsureLabels(ctx, repo, labels); err != nil {
		return ports.Issue{}, err
	}
	title, body := model.PrepareIssue(step.Tag, step.Merged, titles)
	return provider.CreateIssue(ctx, repo, title, body, []string{model.LabelRelease, model.LabelReady}, step.Milestone)
}

// maxPreviousTags bounds the closed releases a poll reads the tags of to find
// the previous release: closed without a tag, a release was dropped.
const maxPreviousTags = 5

// releaseFacts reads the open releases, their issues and tags, the newest
// tagged closed release before them, and the Tasks' merges, and the titles of
// the releases' issues, and returns the repository's milestones, open and
// closed. Under a cadence, a release marked cut is Cut, and an issue
// labelled release/now or a fix is among ReleaseNow or Fixes
// (docs/plans/done/release-cadence.md).
func releaseFacts(ctx context.Context, provider interface {
	ports.GitHost
	ports.Issues
}, repo ports.Repository,
	tasks []c4v1beta1.Task) (model.ReleaseFacts, map[int]string, []ports.Milestone, error) {
	var facts model.ReleaseFacts
	titles := map[int]string{}
	milestones, err := provider.ListAllMilestones(ctx, repo)
	if err != nil {
		return facts, nil, nil, fmt.Errorf("milestones: %w", err)
	}
	var closed []model.Release
	for _, m := range milestones {
		facts.Titles = append(facts.Titles, m.Title)
		if !model.IsReleaseTitle(m.Title) || m.Due.IsZero() {
			continue
		}
		if m.Closed {
			closed = append(closed, model.Release{Title: m.Title, Due: m.Due})
			continue
		}
		issues, err := provider.MilestoneIssues(ctx, repo, m.ID)
		if err != nil {
			return facts, nil, nil, fmt.Errorf("issues of milestone %s: %w", m.Title, err)
		}
		_, cut := model.CutMarkTime(m.Description)
		release := model.ReleaseMilestone{Release: model.Release{Title: m.Title, Due: m.Due}, ID: m.ID, Cut: cut}
		for _, i := range issues {
			if model.IsReleaseNow(i.Labels) {
				facts.ReleaseNow = append(facts.ReleaseNow, i.Number)
			}
			if model.IsFix(i.Labels) {
				facts.Fixes = append(facts.Fixes, i.Number)
			}
			if i.State == stateClosed {
				release.Closed = append(release.Closed, i.Number)
			} else {
				release.Open = append(release.Open, i.Number)
			}
			if slices.Contains(i.Labels, model.LabelRelease) {
				release.Prepared = append(release.Prepared, i.Number)
			}
			if commit, ok := model.FullCheckCommit(m.Title, i.Body); ok {
				release.FullChecks = append(release.FullChecks, model.FullCheckFix{Issue: i.Number, Commit: commit})
			}
			titles[i.Number] = i.Title
		}
		facts.Milestones = append(facts.Milestones, release)
		commit, err := provider.GetTag(ctx, repo, m.Title)
		if err != nil {
			return facts, nil, nil, fmt.Errorf("tag %s: %w", m.Title, err)
		}
		if commit != "" {
			if facts.Tags == nil {
				facts.Tags = map[string]string{}
			}
			facts.Tags[m.Title] = commit
		}
	}
	for _, r := range model.PreviousReleases(closed, facts.Milestones, maxPreviousTags) {
		commit, err := provider.GetTag(ctx, repo, r.Title)
		if err != nil {
			return facts, nil, nil, fmt.Errorf("tag %s: %w", r.Title, err)
		}
		if commit != "" {
			facts.Previous = &model.ReleasedTag{Release: r, Commit: commit}
			break
		}
	}
	for _, t := range tasks {
		if !isFinal(t.Status.Phase) && t.Status.Phase != c4v1beta1.TaskBlocked {
			facts.Working = append(facts.Working, t.Name)
		}
		switch {
		case t.Spec.Issue == 0:
		case !isFinal(t.Status.Phase):
			facts.Active = append(facts.Active, int(t.Spec.Issue))
		case mergedItsIssue(&t):
			merged := model.MergedTask{Name: t.Name, Issue: int(t.Spec.Issue), Commit: t.Status.MergeCommit}
			if t.Status.CompletedAt != nil {
				merged.At = t.Status.CompletedAt.Time
			}
			done := apimeta.FindStatusCondition(t.Status.Conditions, ConditionSucceeded)
			if done != nil && done.Reason == reasonDoneByStandardChange && t.Status.StandardChange != nil {
				merged.DoneBy = int(t.Status.StandardChange.Issue)
			}
			facts.Merged = append(facts.Merged, merged)
		}
	}
	return facts, titles, milestones, nil
}

// mergedItsIssue reports whether the Task's merge is its issue's, for a
// release. A spec's merge leaves its issue open; the build's merge is the
// issue's. It asks model.MergedChange, as the metrics, the report and the chat
// do (#220): a Task that found nothing to do merged nothing (its issue closed
// with no change, and no release waits for a merge commit there never was,
// #72), nor did a Triage Task, which has no pull request. One a Standard change
// did counts, by the change's record: the release waits for the change's merge.
func mergedItsIssue(t *c4v1beta1.Task) bool {
	return !isSpec(t) && model.MergedChange(taskfacts.Metric(t))
}

func (r *CrewReconciler) setReleased(crew *c4v1beta1.Crew, status *c4v1beta1.CrewStatus,
	value metav1.ConditionStatus, reason, message string) {
	setCondition(&status.Conditions, crew.Generation, ConditionReleased, value, reason, message)
}

func (r *CrewReconciler) event(crew *c4v1beta1.Crew, eventType, reason, action, note string) {
	if r.Recorder != nil {
		r.Recorder.Eventf(crew, nil, eventType, reason, action, "%s", note)
	}
}

// rerunRelease answers the Crew's factory.thopus.io/rerun-release annotation, once
// per value: while a failed full check holds the next release, it re-runs
// that (rerunHeldFullCheck); while its last release's run Failed, it re-runs the failed jobs of
// that release's failed runs, and the watch follows their new attempts;
// otherwise it says with a Normal Event that there is nothing to re-run. It
// runs with spec.tagReleases, as the watch does. A
// re-run the Git host refuses is a Warning Event, and a new value tries again:
// when it refused only some runs, the release stays Failed, and a new value
// re-runs those.
func (r *CrewReconciler) rerunRelease(ctx context.Context, crew *c4v1beta1.Crew, status *c4v1beta1.CrewStatus,
	provider ports.CI, repo ports.Repository) {
	value := crew.Annotations[c4v1beta1.AnnotationRerunRelease]
	release := status.LastRelease
	run := ""
	if release != nil {
		run = release.Run
	}
	if said, _ := r.rerunSaid.Load(crew.UID); value != "" && said == value {
		status.RerunRelease = value
	}
	fullCheck := ""
	if status.FullCheck != nil {
		fullCheck = status.FullCheck.Run
	}
	step := model.ReleaseRerun(value, status.RerunRelease, run, fullCheck)
	if step == model.RerunNone {
		return
	}
	status.RerunRelease = value
	r.rerunSaid.Store(crew.UID, value)
	log := logf.FromContext(ctx)
	if step == model.RerunFullCheck {
		r.rerunHeldFullCheck(ctx, crew, status.FullCheck, provider, repo)
		return
	}
	if step == model.RerunNothingFailed {
		note := "No release run failed, so there is nothing to re-run"
		if release != nil {
			note = fmt.Sprintf("Release runs of %s are %s, not Failed, so there is nothing to re-run", release.Tag, run)
		}
		log.Info("Skipped the release re-run", "value", value, "run", run)
		r.event(crew, corev1.EventTypeNormal, reasonReleaseNothingRerun, "RerunRelease", note)
		return
	}
	gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	found, err := provider.TagRuns(gitCtx, repo, release.Tag, release.Commit)
	var rerun, refused []string
	if err == nil {
		runs := make([]model.ReleaseRun, 0, len(found))
		for _, f := range found {
			runs = append(runs, model.ReleaseRun{ID: f.ID, Workflow: f.Workflow, Status: f.Status,
				Conclusion: f.Conclusion, URL: f.URL})
		}
		for _, failed := range model.FailedReleaseRuns(runs) {
			if rerr := provider.RerunFailedJobs(gitCtx, repo, failed.ID); rerr != nil {
				err = cmp.Or(err, rerr)
				refused = append(refused, failed.Workflow)
				continue
			}
			rerun = append(rerun, failed.Workflow)
		}
	}
	if len(rerun) > 0 {
		// The watch reads the runs' new attempts from here. A run the host
		// refused still failed, so the release stays Failed and a new value
		// re-runs only that one: the others aren't failed any more.
		now := metav1.NewTime(r.now())
		release.RerunTime = &now
		if err == nil {
			release.Run = model.RunRunning
		}
	}
	if err != nil {
		log.Error(err, "Failed to re-run the release runs", "tag", release.Tag, "rerun", rerun, "refused", refused)
		note := fmt.Sprintf("Could not re-run the failed runs of %s: %v; set a new %s value to try again",
			release.Tag, err, c4v1beta1.AnnotationRerunRelease)
		if len(rerun) > 0 {
			note = fmt.Sprintf("Re-ran %s of %s, but could not re-run %s: %v; set a new %s value to try those again",
				strings.Join(rerun, ", "), release.Tag, strings.Join(refused, ", "), err,
				c4v1beta1.AnnotationRerunRelease)
		}
		r.event(crew, corev1.EventTypeWarning, reasonReleaseRerunFailed, "RerunRelease", note)
		return
	}
	if len(rerun) == 0 {
		// Someone re-ran them already, on the Git host: the watch follows those.
		log.Info("Skipped the release re-run", "value", value, "tag", release.Tag)
		r.event(crew, corev1.EventTypeNormal, reasonReleaseNothingRerun, "RerunRelease",
			fmt.Sprintf("No run of %s failed any more, so there is nothing to re-run", release.Tag))
		return
	}
	log.Info("Re-ran the release runs", "tag", release.Tag, "workflows", rerun)
	r.event(crew, corev1.EventTypeNormal, reasonReleaseRerun, "RerunRelease",
		fmt.Sprintf("Re-ran the failed runs of %s: %s", release.Tag, strings.Join(rerun, ", ")))
}

// rerunHeldFullCheck answers a rerun-release value while a failed full check
// holds the next release (#2028): it re-runs the check's failed runs and marks
// the check Rerun, so its issue holds the release no more until it fails
// again, and is closed if it passes. A re-run the Git host refuses is a
// Warning Event, and a new value tries again.
func (r *CrewReconciler) rerunHeldFullCheck(ctx context.Context, crew *c4v1beta1.Crew,
	check *c4v1beta1.CrewFullCheck, provider ports.CI, repo ports.Repository) {
	log := logf.FromContext(ctx)
	gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	runs, err := fullCheckRuns(gitCtx, provider, repo, check.Tag, check.Commit)
	var rerun []string
	if err == nil {
		rerun, err = rerunFullCheck(gitCtx, provider, repo, runs)
	}
	if len(rerun) > 0 {
		check.Rerun, check.Run = true, model.RunRunning
	}
	if err != nil {
		log.Error(err, "Failed to re-run the full check", "tag", check.Tag, "rerun", rerun)
		r.event(crew, corev1.EventTypeWarning, reasonReleaseRerunFailed, "RerunRelease",
			fmt.Sprintf("Could not re-run the failed full check of %s at %s: %v; set a new %s value to try again",
				check.Tag, check.Commit, err, c4v1beta1.AnnotationRerunRelease))
		return
	}
	if len(rerun) == 0 {
		log.Info("Skipped the full check re-run", "tag", check.Tag)
		r.event(crew, corev1.EventTypeNormal, reasonReleaseNothingRerun, "RerunRelease",
			fmt.Sprintf("No run of the full check of %s failed any more, so there is nothing to re-run", check.Tag))
		return
	}
	log.Info("Re-ran the full check", "tag", check.Tag, "commit", check.Commit, "workflows", rerun)
	r.event(crew, corev1.EventTypeNormal, reasonReleaseRerun, "RerunRelease",
		fmt.Sprintf("Re-ran the failed full check of %s at %s: %s; its issue holds the release no more unless "+
			"it fails again", check.Tag, check.Commit, strings.Join(rerun, ", ")))
}

// watchReleaseRun reads how the CI workflow runs on the Crew's last release
// went, until they all ended well, and reports a run that failed with a Warning
// Event and one that ended well with a Normal Event, once per change.
func (r *CrewReconciler) watchReleaseRun(ctx context.Context, crew *c4v1beta1.Crew, status *c4v1beta1.CrewStatus,
	provider ports.CI, repo ports.Repository) {
	release := status.LastRelease
	if release == nil || release.Run == model.RunSucceeded {
		return
	}
	log := logf.FromContext(ctx)
	gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	found, err := provider.TagRuns(gitCtx, repo, release.Tag, release.Commit)
	if err != nil {
		// Each poll would fail alike while the host's Actions can't be read, so
		// the Crew logs each error once.
		if last, _ := r.runErrSaid.Load(crew.UID); last != err.Error() {
			log.Error(err, "Failed to read the release run", "tag", release.Tag)
		}
		r.runErrSaid.Store(crew.UID, err.Error())
		return
	}
	r.runErrSaid.Delete(crew.UID)
	runs := make([]model.ReleaseRun, 0, len(found))
	for _, run := range found {
		runs = append(runs, model.ReleaseRun{ID: run.ID, Workflow: run.Workflow, Status: run.Status,
			Conclusion: run.Conclusion, URL: run.URL})
	}
	result, run := model.ReleaseRunResult(runs)
	// The last poll's status write can fail after its Event, so the Reconciler
	// remembers what it said too.
	said := release.Tag + "\n" + result
	last, _ := r.runSaid.Load(crew.UID)
	if result != release.Run && last != said {
		switch result {
		case model.RunFailed:
			log.Info("Release run failed", "tag", release.Tag, "workflow", run.Workflow,
				"conclusion", run.Conclusion, "url", run.URL)
			r.event(crew, corev1.EventTypeWarning, reasonReleaseRunFailed, "WatchReleaseRun",
				fmt.Sprintf("Release run %s of %s ended %s: %s", run.Workflow, release.Tag, run.Conclusion, run.URL))
		case model.RunSucceeded:
			log.Info("Release run succeeded", "tag", release.Tag, "url", run.URL)
			r.event(crew, corev1.EventTypeNormal, reasonReleaseRunPassed, "WatchReleaseRun",
				fmt.Sprintf("Release runs of %s succeeded: %s", release.Tag, run.URL))
		}
	}
	r.runSaid.Store(crew.UID, said)
	release.Run, release.RunURL = result, run.URL
}

// noteOverdueRun reports a last release whose runs haven't ended
// model.ReleaseRunBound after tagging, such as one no runner picks up: one
// Warning Event per release, and while the Released condition names that
// release, a note on its message until the runs end. The watch carries on, so
// a later end is reported as usual.
func (r *CrewReconciler) noteOverdueRun(ctx context.Context, crew *c4v1beta1.Crew, status *c4v1beta1.CrewStatus) {
	release := status.LastRelease
	if release == nil {
		return
	}
	started := release.Time.Time
	if release.RerunTime != nil {
		started = release.RerunTime.Time
	}
	late := model.ReleaseRunLate(release.Run, started, r.now())
	// A re-run's runs get their own hour, and their own report.
	lateKey := release.Tag + "\n" + started.UTC().Format(time.RFC3339)
	// The Crew as read says whether an earlier process reported it already.
	read := apimeta.FindStatusCondition(crew.Status.Conditions, ConditionReleased)
	noted := read != nil && read.Reason == reasonReleased && strings.HasSuffix(read.Message, runOverdueNote)
	if last, _ := r.runLateSaid.Load(crew.UID); late && !noted && last != lateKey {
		note := fmt.Sprintf("Release runs of %s have not ended an hour after tagging, %s", release.Tag, release.Run)
		if release.RunURL != "" {
			note += ": " + release.RunURL
		}
		logf.FromContext(ctx).Info("Release run overdue", "tag", release.Tag, "run", release.Run,
			"url", release.RunURL)
		r.event(crew, corev1.EventTypeWarning, reasonReleaseRunOverdue, "WatchReleaseRun", note)
	}
	if late {
		r.runLateSaid.Store(crew.UID, lateKey)
	}
	cond := apimeta.FindStatusCondition(status.Conditions, ConditionReleased)
	if cond == nil || cond.Reason != reasonReleased {
		return
	}
	message := strings.TrimSuffix(cond.Message, runOverdueNote)
	if late {
		message += runOverdueNote
	}
	r.setReleased(crew, status, metav1.ConditionTrue, reasonReleased, message)
}

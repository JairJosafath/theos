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
	"context"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// reasonTriaged is the Succeeded reason of a Triage Task whose decision the
// operator applied, or found a person had made already.
const reasonTriaged = "Triaged"

// reconcileTriage takes the next step of a Triage Task (docs/design.md,
// "Triage"): one triager run on the issue, on a clone it pushes nothing from,
// then the operator applies its decision to the issue. Its Crew made the
// Task; like an Implement Task, it is adopted by its Container.
func (r *TaskReconciler) reconcileTriage(ctx context.Context, task *c4v1beta1.Task) (ctrl.Result, error) {
	status := task.Status.DeepCopy()
	if status.Phase == "" {
		status.Phase = c4v1beta1.TaskPending
	}
	var container c4v1beta1.Container
	err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.ContainerRef.Name}, &container)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "ContainerNotFound",
			"Container "+task.Spec.ContainerRef.Name+" not found")
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	ctx = withHostEvents(ctx, r.Client, task.Namespace, container.Spec.GitProviderRef.Name)
	labels := projectLabels(task.Namespace)
	labels[c4v1beta1.LabelContainer] = container.Name
	if err := adopt(ctx, r.Client, r.Scheme, &container, task, labels); err != nil {
		return ctrl.Result{}, err
	}
	// Adopting reads the Task back: its status is the newer one (#591).
	status = task.Status.DeepCopy()
	if status.Phase == "" {
		status.Phase = c4v1beta1.TaskPending
	}
	if isFinal(status.Phase) {
		if err := r.answerTriage(ctx, task, status, &container); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	var agent c4v1beta1.Agent
	err = r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.AgentRef.Name}, &agent)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "AgentNotFound", "Agent "+task.Spec.AgentRef.Name+" not found")
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	outside, stopped, err := r.outsideOrStop(ctx, task, status)
	if stopped || err != nil {
		return ctrl.Result{}, err
	}

	// The engine's Task tick reads the facts, decides and carries out the
	// step, the decision's writes to the issue through the Task's host;
	// what it says in the status is the reconciler's (task_kinds.go). An
	// external triager's turn is offered on the issue and read back from
	// its markers (#311): its done carries the decision.
	turn := r.newTaskTurn(task, status, &container, taskAgents{implementer: &agent, reviewer: &agent})
	if outside != nil {
		turn.goOutside(outside)
	}
	return r.tickKind(ctx, turn)
}

// triageFacts gathers what a Triage Task's next step depends on: its one
// run, which the engine's Task tick read through the Task's Workers, the
// slots, and its Crew's cost cap and pause.
func (r *TaskReconciler) triageFacts(ctx context.Context, task *c4v1beta1.Task,
	status *c4v1beta1.TaskStatus, run model.RunState) (model.TaskFacts, error) {
	facts := model.TaskFacts{
		Phase:     string(status.Phase),
		Container: task.Spec.ContainerRef.Name,
		Round:     int(status.Round),
		MaxRounds: 1,
		Reruns:    int(status.Reruns),
		Resumes:   int(status.Resumes),
		Feedback:  status.Feedback,
		Triage:    true,
		Run:       run,
	}
	if status.PhaseChangedAt != nil {
		facts.InPhase = r.now().Sub(status.PhaseChangedAt.Time)
	}
	if status.AgentBackAt != nil {
		facts.AgentBackIn = status.AgentBackAt.Sub(r.now())
	}
	if r.MaxSandboxes > 0 {
		noSlot, err := r.noFreeSlot(ctx, task)
		if err != nil {
			return facts, err
		}
		facts.NoFreeSlot = noSlot
	}
	if _, err := r.crewFacts(ctx, task, status, &facts); err != nil {
		return facts, err
	}
	return facts, nil
}

// failedTriages counts the failed Triage Tasks of task's issue, task with
// them.
func (r *TaskReconciler) failedTriages(ctx context.Context, task *c4v1beta1.Task) (int, error) {
	var tasks c4v1beta1.TaskList
	if err := r.List(ctx, &tasks, client.InNamespace(task.Namespace),
		client.MatchingFields{indexTaskContainer: task.Spec.ContainerRef.Name}); err != nil {
		return 0, err
	}
	failed := 1
	for _, t := range tasks.Items {
		if t.Name != task.Name && t.Spec.Kind == c4v1beta1.TaskTriage && t.Spec.Issue == task.Spec.Issue &&
			t.Status.Phase == c4v1beta1.TaskFailed {
			failed++
		}
	}
	return failed, nil
}

// answerTriage takes a person's answer from chat to the question of the
// Task's parked issue, its factory.thopus.io/answer annotation, to the issue
// (model.PlanChatAnswer): a comment naming who answered, the person the
// annotation's -by companion names, which the admission policy holds to
// whoever wrote it, and the issue back to status/proposed, which the Crew
// then triages again, as the Task recorded the answer in status. An answer
// to no question, or from nobody, is left as it is; one answer is taken.
func (r *TaskReconciler) answerTriage(ctx context.Context, task *c4v1beta1.Task, status *c4v1beta1.TaskStatus,
	container *c4v1beta1.Container) error {
	if status.Triage == nil {
		return nil
	}
	answer := model.ChatWordOf(task.Annotations, model.ChatAnnotationAnswer)
	// Planned for an issue unread first: only an answer to take reads it.
	plan := model.PlanChatAnswer(status.Triage.Decision, status.Triage.AnsweredBy, answer, model.TriageIssue{})
	if plan.Ignore != "" {
		logf.FromContext(ctx).Info("Left an answer from chat as it is", "reason", plan.Ignore)
		return nil
	}
	if plan.Answered == "" {
		return nil
	}
	provider, repo, err := r.gitRepo(ctx, container)
	if err != nil {
		return err
	}
	n := int(task.Spec.Issue)
	var issue ports.Issue
	if err := r.gitCall(ctx, func(ctx context.Context) (err error) {
		issue, err = provider.GetIssue(ctx, repo, n)
		return err
	}); err != nil {
		return err
	}
	plan = model.PlanChatAnswer(status.Triage.Decision, status.Triage.AnsweredBy, answer,
		model.TriageIssue{Number: n, Body: issue.Body, Labels: issue.Labels, Closed: issue.State == stateClosed})
	var calls []func(context.Context) error
	if plan.Comment != "" {
		calls = append(calls, func(ctx context.Context) error { return provider.CommentIssue(ctx, repo, n, plan.Comment) })
	}
	if plan.Relabel {
		calls = append(calls,
			func(ctx context.Context) error { return provider.EnsureLabels(ctx, repo, issueLabels()) },
			func(ctx context.Context) error { return provider.AddIssueLabel(ctx, repo, n, model.LabelProposed) },
			// The exclusive scope drops it too, but not where the labels came
			// over non-exclusive from a migration (#2039).
			func(ctx context.Context) error { return provider.RemoveIssueLabel(ctx, repo, n, model.LabelNeedsHuman) })
	}
	for _, call := range calls {
		if err := r.gitCall(ctx, call); err != nil {
			return err
		}
	}
	status.Triage.AnsweredBy, status.Triage.Answered = answer.By, plan.Answered
	logf.FromContext(ctx).Info("Took an answer from chat to the issue", "issue", n, "by", answer.By,
		"answered", plan.Answered)
	return nil
}

// isTriage reports whether t is a Triage Task.
func isTriage(t *c4v1beta1.Task) bool { return t.Spec.Kind == c4v1beta1.TaskTriage }

// triageTasks are a Crew's Container's Triage Tasks as model.NextTriage
// reads them, and the rest.
func triageTasks(tasks []c4v1beta1.Task) (triage []model.TriageTask, rest []c4v1beta1.Task) {
	for i := range tasks {
		t := &tasks[i]
		if !isTriage(t) {
			rest = append(rest, *t)
			continue
		}
		triage = append(triage, model.TriageTask{Name: t.Name, Issue: int(t.Spec.Issue),
			Final: isFinal(t.Status.Phase), Failed: t.Status.Phase == c4v1beta1.TaskFailed,
			Answered: t.Status.Triage != nil && t.Status.Triage.AnsweredBy != ""})
	}
	slices.SortFunc(triage, func(a, b model.TriageTask) int { return a.Issue - b.Issue })
	return triage, rest
}

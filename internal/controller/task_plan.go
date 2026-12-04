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
	"fmt"
	"strconv"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reconcilePlan takes the next step of a Plan Task, one round of a Brief
// (docs/plans/done/brief.md, step 5): the planner pushes a plan to the brief
// repository's plan/<round>, and the Brief checks it. The Brief made the Task,
// owned and labelled; its verdict comes back as annotations on the Task.
func (r *TaskReconciler) reconcilePlan(ctx context.Context, task *c4v1beta1.Task) (ctrl.Result, error) {
	status := task.Status.DeepCopy()
	if status.Phase == "" {
		status.Phase = c4v1beta1.TaskPending
	}
	if isFinal(status.Phase) {
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}

	var brief c4v1beta1.Brief
	err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.BriefRef.Name}, &brief)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "BriefNotFound", "Brief "+task.Spec.BriefRef.Name+" not found")
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	round, err := strconv.Atoi(task.Labels[c4v1beta1.LabelBriefRound])
	if err != nil || round < 1 {
		message := fmt.Sprintf("A Plan Task needs label %s with the Brief's round, a number from 1; it has %q",
			c4v1beta1.LabelBriefRound, task.Labels[c4v1beta1.LabelBriefRound])
		if err := r.failPlan(ctx, task, status, model.TaskStep{Action: model.ActionFail, Message: message}); err != nil {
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
	if stop, _, err := r.stopsOutside(ctx, task, status); stop || err != nil {
		if err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
	}

	// The engine's Task tick reads the facts, decides and carries out the
	// step; what it says in the status is the reconciler's (task_kinds.go).
	turn := r.newTaskTurn(task, status, nil, taskAgents{implementer: &agent, reviewer: &agent})
	turn.brief, turn.briefRound = &brief, round
	return r.tickKind(ctx, turn)
}

// planFacts gathers what a Plan Task's next step depends on, with run the
// planner's run, which the engine's Task tick read through the Task's
// Workers.
func (r *TaskReconciler) planFacts(ctx context.Context, task *c4v1beta1.Task, status *c4v1beta1.TaskStatus,
	agent *c4v1beta1.Agent, run model.RunState) (model.TaskFacts, error) {
	facts := model.TaskFacts{
		Phase:     string(status.Phase),
		Round:     int(status.Round),
		MaxRounds: int(agent.Spec.MaxRounds),
		Reruns:    int(status.Reruns),
		Resumes:   int(status.Resumes),
		Feedback:  status.Feedback,
		Plan:      true,
		Run:       run,
	}
	if facts.MaxRounds == 0 {
		facts.MaxRounds = 3
	}
	// A verdict counts only for the plan this try pushed.
	if checked := task.Annotations[c4v1beta1.AnnotationPlanChecked]; checked != "" && checked == status.Commit {
		facts.PlanChecked = true
		facts.PlanRefusals = task.Annotations[c4v1beta1.AnnotationPlanRefusals]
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
	return facts, nil
}

// failPlan ends the run and fails the Plan Task; its Brief reads why from it.
func (r *TaskReconciler) failPlan(ctx context.Context, task *c4v1beta1.Task, status *c4v1beta1.TaskStatus,
	step model.TaskStep) error {
	if err := r.endRun(ctx, task, status); err != nil {
		return err
	}
	status.Feedback = step.Feedback
	r.finish(task, status, c4v1beta1.TaskFailed, metav1.ConditionFalse, "Failed", step.Message)
	logf.FromContext(ctx).Info("Failed Task", "reason", "Failed", "message", step.Message)
	return nil
}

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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reconcileScore takes the next step of a Score Task
// (docs/plans/done/measure-and-improve.md, step 4): one judge run on the judged
// change, on a clone it pushes nothing from, whose verdicts the Task keeps.
// Its Scorer made and owns it, so its Container doesn't adopt it; a failed run
// fails it with every criterion Unclear, and no second try.
func (r *TaskReconciler) reconcileScore(ctx context.Context, task *c4v1beta1.Task) (ctrl.Result, error) {
	status := task.Status.DeepCopy()
	if status.Phase == "" {
		status.Phase = c4v1beta1.TaskPending
	}
	if isFinal(status.Phase) {
		return ctrl.Result{}, r.writeStatus(ctx, task, status)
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
	return r.tickKind(ctx, r.newTaskTurn(task, status, &container, taskAgents{implementer: &agent, reviewer: &agent}))
}

// scoreFacts gathers what a Score Task's next step depends on: its one run,
// which the engine's Task tick read through the Task's Workers, and the
// slots.
func (r *TaskReconciler) scoreFacts(ctx context.Context, task *c4v1beta1.Task,
	status *c4v1beta1.TaskStatus, run model.RunState) (model.TaskFacts, error) {
	facts := model.TaskFacts{
		Phase:     string(status.Phase),
		Container: task.Spec.ContainerRef.Name,
		Round:     int(status.Round),
		MaxRounds: 1,
		Reruns:    int(status.Reruns),
		Resumes:   int(status.Resumes),
		Feedback:  status.Feedback,
		Score:     true,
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
	return facts, nil
}

// scoreStatus is the verdicts as a Score Task keeps them, under the criteria's
// own texts.
func scoreStatus(criteria []string, verdicts []model.ScoreCriterion) c4v1beta1.TaskScoreStatus {
	out := c4v1beta1.TaskScoreStatus{}
	for i, v := range verdicts {
		if i >= len(criteria) {
			break
		}
		out.Criteria = append(out.Criteria, c4v1beta1.TaskScoreCriterion{Criterion: criteria[i],
			Verdict: c4v1beta1.ScoreVerdict(v.Verdict), Reason: v.Reason})
	}
	return out
}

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
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/engine"
	"github.com/JairJosafath/thopus/internal/model"
)

// kindTask is a Task of kind in namespace apps; a Score Task judges
// add-orders on criteria.
func kindTask(kind c4v1beta1.TaskKind, criteria ...string) *c4v1beta1.Task {
	task := &c4v1beta1.Task{ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "kind-task"},
		Spec: c4v1beta1.TaskSpec{Kind: kind, AgentRef: c4v1beta1.LocalRef{Name: "agent"}}}
	if kind == c4v1beta1.TaskScore {
		task.Spec.Score = &c4v1beta1.TaskScoreSpec{TaskRef: c4v1beta1.LocalRef{Name: "add-orders"}, Criteria: criteria}
	}
	return task
}

// #336: what a Triage or Score Task's run decided goes into the status
// through the engine's Outcome, as their reconcilers kept it: the triager's
// decision and what was applied of it, the judge's verdicts under the
// criteria's own texts. A failure's words (kindEnding) keep the feedback, a
// judge run's criteria all Unclear with why, and nothing for any other step.
func TestTaskTurnKeepsWhatAKindsRunDecided336(t *testing.T) {
	ctx := context.Background()
	r := &TaskReconciler{}

	triage := &taskTurn{r: r, task: kindTask(c4v1beta1.TaskTriage), status: &c4v1beta1.TaskStatus{}}
	if err := triage.outcome(ctx, engine.Outcome{Triage: &model.Triage{Decision: model.TriageReady, Reason: "Clear.",
		Criteria: []string{"It validates orders."}, Risk: "high"}, Applied: "Labelled status/ready"}); err != nil {
		t.Fatal(err)
	}
	if d := triage.status.Triage; d == nil || d.Decision != model.TriageReady || d.Reason != "Clear." ||
		len(d.Criteria) != 1 || d.Risk != "high" || d.Applied != "Labelled status/ready" ||
		triage.status.Summary != "Clear." {
		t.Errorf("triage status %+v, summary %q; want the decision, what was applied, and its reason",
			triage.status.Triage, triage.status.Summary)
	}

	criteria := []string{"It validates orders.", "It logs."}
	score := &taskTurn{r: r, task: kindTask(c4v1beta1.TaskScore, criteria...), status: &c4v1beta1.TaskStatus{}}
	if err := score.outcome(ctx, engine.Outcome{Score: []model.ScoreCriterion{
		{Criterion: "as the judge wrote it", Verdict: model.ScorePass, Reason: "Validates."},
		{Verdict: model.ScoreFail, Reason: "No logs."}, {Verdict: model.ScorePass}}}); err != nil {
		t.Fatal(err)
	}
	if got := score.status.Score.Criteria; len(got) != 2 || got[0].Criterion != criteria[0] ||
		got[0].Verdict != c4v1beta1.ScorePass || got[1].Verdict != c4v1beta1.ScoreFail || got[1].Reason != "No logs." {
		t.Errorf("score %+v, want the verdicts under the criteria's texts, none past them", got)
	}

	score = &taskTurn{r: r, task: kindTask(c4v1beta1.TaskScore, criteria...), status: &c4v1beta1.TaskStatus{}}
	if err := score.kindEnding(ctx, model.TaskStep{Action: model.ActionFail, Feedback: "the judge reported no verdicts",
		Message: "The judge run failed: the judge reported no verdicts"}); err != nil {
		t.Fatal(err)
	}
	if got := score.status.Score.Criteria; len(got) != 2 || got[0].Verdict != c4v1beta1.ScoreUnclear ||
		got[0].Reason != "The judge run failed: the judge reported no verdicts" ||
		score.status.Feedback != "the judge reported no verdicts" {
		t.Errorf("failed score %+v, feedback %q; want every criterion Unclear with why", got, score.status.Feedback)
	}

	plan := &taskTurn{r: r, task: kindTask(c4v1beta1.TaskPlan), status: &c4v1beta1.TaskStatus{}}
	if err := plan.kindEnding(ctx, model.TaskStep{Action: model.ActionRetry, Feedback: "refused"}); err != nil ||
		plan.status.Feedback != "" {
		t.Errorf("a plan's round not accepted: %v, feedback %q; want nothing said", err, plan.status.Feedback)
	}
	if err := plan.kindEnding(ctx, model.TaskStep{Action: model.ActionFail, Feedback: "still refused",
		Message: "Failed after 2 rounds: still refused"}); err != nil || plan.status.Feedback != "still refused" {
		t.Errorf("a plan's failure: %v, feedback %q; want the feedback kept for its Brief", err, plan.status.Feedback)
	}
}

// #336: a Plan Task's wait for its Brief's check, and the plan it pushed,
// say WaitingForBrief and look again at nothing: the Brief's verdict wakes
// the Task. A Plan, Triage or Score Task's run is the planner's, triager's
// or judge's while it implements, which the Workers read and settle.
func TestTaskTurnSaysWhatAKindsStepSays336(t *testing.T) {
	ctx := context.Background()
	r := &TaskReconciler{}
	wait := model.TaskStep{Action: model.ActionWait, Message: "Waiting for the Brief to check the plan"}
	turn := &taskTurn{r: r, task: kindTask(c4v1beta1.TaskPlan),
		status: &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskChecking, Round: 1}}
	turn.decided(ctx, model.TaskFacts{}, wait)
	turn.waited(ctx, wait)
	cond := apimeta.FindStatusCondition(turn.status.Conditions, ConditionProgressing)
	if cond == nil || cond.Reason != "WaitingForBrief" || cond.Message != wait.Message || turn.result.RequeueAfter != 0 {
		t.Errorf("Progressing = %+v, requeue %v; want WaitingForBrief and no requeue", cond, turn.result.RequeueAfter)
	}

	pushed := model.TaskStep{Action: model.ActionAwaitPlanCheck,
		Message: "The planner pushed sha-p1; waiting for the Brief to check the plan"}
	turn = &taskTurn{r: r, task: kindTask(c4v1beta1.TaskPlan),
		status: &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskChecking, Round: 1, Commit: "sha-p1"}}
	turn.kindCarried(ctx, pushed)
	if cond := apimeta.FindStatusCondition(turn.status.Conditions, ConditionProgressing); cond == nil ||
		cond.Reason != "WaitingForBrief" || cond.Message != pushed.Message {
		t.Errorf("Progressing after a pushed plan = %+v, want WaitingForBrief: %q", cond, pushed.Message)
	}

	for kind, role := range map[c4v1beta1.TaskKind]string{c4v1beta1.TaskPlan: model.RolePlanner,
		c4v1beta1.TaskTriage: model.RoleTriager, c4v1beta1.TaskScore: model.RoleScorer,
		c4v1beta1.TaskImplement: model.RoleImplementer, c4v1beta1.TaskKindSpec: model.RoleImplementer} {
		task := kindTask(kind)
		if got := taskRunRole(task, c4v1beta1.TaskImplementing); got != role {
			t.Errorf("taskRunRole(%s, Implementing) = %q, want %q", kind, got, role)
		}
		if got := taskRunRole(task, c4v1beta1.TaskReviewing); got != model.RoleReviewer {
			t.Errorf("taskRunRole(%s, Reviewing) = %q, want the reviewer's", kind, got)
		}
		owned := kind == c4v1beta1.TaskPlan || kind == c4v1beta1.TaskTriage || kind == c4v1beta1.TaskScore
		if got := (&taskTurn{task: task}).isKind(); got != owned {
			t.Errorf("isKind(%s) = %v, want %v", kind, got, owned)
		}
	}
}

// #336: a Plan Task's run is readied as its reconciler readied it: the
// Agent's credentials and the Brief bot's Secret, which the Brief makes; not
// there, the Task says so and looks again. Readied for an offer, the run
// works on the Brief round's branch; a resume leaves the branch as it is.
func TestTaskTurnReadiesAPlanRunAsItsReconcilerDid336(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(checkpointScheme(t)).Build()
	r := &TaskReconciler{Client: c, APIReader: c, Now: func() time.Time { return time.Now() }}
	brief := &c4v1beta1.Brief{ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "cel-lens"}}
	agent := &c4v1beta1.Agent{ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "planner"}}
	turn := &taskTurn{r: r, task: kindTask(c4v1beta1.TaskPlan), status: &c4v1beta1.TaskStatus{},
		agents: taskAgents{implementer: agent, reviewer: agent}, brief: brief, briefRound: 2}

	ready, err := turn.prepareKind(ctx, model.RolePlanner, true)
	cond := apimeta.FindStatusCondition(turn.status.Conditions, ConditionProgressing)
	if err != nil || ready || cond == nil || cond.Reason != "CredentialsNotFound" ||
		turn.result.RequeueAfter != r.secretRecheck() {
		t.Fatalf("prepareKind() with no Brief Secret = %v, %v, Progressing %+v, requeue %v; want held, "+
			"CredentialsNotFound, looking again", ready, err, cond, turn.result.RequeueAfter)
	}
	if _, err := turn.buildKind(ctx, model.RolePlanner, "kind-task-r1-plan"); err == nil {
		t.Error("buildKind() of a run not readied = nil, want an error")
	}

	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "apps",
		Name: briefGitSecret(brief.Name)}}); err != nil {
		t.Fatal(err)
	}
	if ready, err := turn.prepareKind(ctx, model.RolePlanner, false); err != nil || !ready ||
		turn.status.Branch != "" {
		t.Errorf("prepareKind() for a resume = %v, %v, branch %q; want ready, the branch left as it is",
			ready, err, turn.status.Branch)
	}
	if ready, err := turn.prepareKind(ctx, model.RolePlanner, true); err != nil || !ready ||
		turn.status.Branch != "plan/2" {
		t.Errorf("prepareKind() for an offer = %v, %v, branch %q; want ready on plan/2", ready, err,
			turn.status.Branch)
	}
}

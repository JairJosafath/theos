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

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/engine"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// #336: the store of one Task's reconcile is its status in memory: the
// record reads from it and saves into it, a final phase ends the Task as the
// reconciler ends one, and another Task, a list or a start is refused.
func TestStatusStoreKeepsTheReconcilesStatus336(t *testing.T) {
	ctx := context.Background()
	task := workersTask("apps")
	since := metav1.NewTime(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC))
	status := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskChecking, Round: 2, Commit: "abc1234", PullRequest: 7,
		PullRequestURL: "https://git.example/pulls/7", Summary: "Added the orders.", PhaseChangedAt: &since,
		Feedback: "Handle an empty order."}
	r := &TaskReconciler{Now: func() time.Time { return since.Add(time.Hour) }}
	s := &statusStore{r: r, task: task, status: status}

	rec, err := s.Progress(ctx, task.Name)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Progress.Phase != model.TaskChecking || rec.Progress.Round != 2 || rec.Progress.Commit != "abc1234" ||
		rec.PullRequest != 7 || rec.Summary != "Added the orders." || !rec.PhaseSince.Equal(since.Time) ||
		rec.Progress.Feedback != "Handle an empty order." {
		t.Fatalf("record = %+v, want the status's", rec)
	}

	rec.Progress = model.StartRun(rec.Progress, model.RoleReviewer)
	rec.PhaseSince = since.Add(time.Minute)
	if err := s.SaveProgress(ctx, task.Name, rec); err != nil {
		t.Fatal(err)
	}
	if status.Phase != c4v1beta1.TaskReviewing || status.Round != 2 || status.PullRequest != 7 {
		t.Errorf("status = %+v, want reviewing round 2 with its pull request", status)
	}
	if !status.PhaseChangedAt.Equal(&since) {
		t.Errorf("phaseChangedAt = %v, want it left to writeStatus", status.PhaseChangedAt)
	}

	rec.Progress.Phase, rec.Reason, rec.Message = model.TaskFailed, "IssueClosed", "Issue #3 was closed"
	if err := s.SaveProgress(ctx, task.Name, rec); err != nil {
		t.Fatal(err)
	}
	cond := apimeta.FindStatusCondition(status.Conditions, ConditionSucceeded)
	if status.Phase != c4v1beta1.TaskFailed || status.CompletedAt == nil || cond == nil ||
		cond.Status != metav1.ConditionFalse || cond.Reason != "IssueClosed" {
		t.Errorf("status = %+v, want the Task ended Failed, IssueClosed", status)
	}

	if _, err := s.Progress(ctx, "orders-api-4-1"); err == nil {
		t.Error("Progress() of another Task = nil, want an error")
	}
	if err := s.SaveProgress(ctx, "orders-api-4-1", rec); err == nil {
		t.Error("SaveProgress() of another Task = nil, want an error")
	}
	if _, err := s.Tasks(ctx, "orders-api"); err == nil {
		t.Error("Tasks() = nil, want it refused: the Crew's store lists Tasks")
	}
	if err := s.Start(ctx, "orders-api", model.IssueStart{Task: "orders-api-4-1", Issue: 4}); err == nil {
		t.Error("Start() = nil, want it refused: the Crew's store starts Tasks")
	}
}

// #336: the progress half of the store the tick runs on keeps every field of
// the record contract.TaskStore asks a store to keep, as the Crew's store
// keeps it (TestCrewTaskStoreContract): when the agent whose outage ended the
// turn is due back is kept in status.agentBackAt and read back, and forgotten
// once the record has none.
func TestStatusStoreKeepsWhenTheAgentIsBack336(t *testing.T) {
	ctx := context.Background()
	task := workersTask("apps")
	status := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskImplementing, Round: 1}
	s := &statusStore{r: &TaskReconciler{}, task: task, status: status}

	rec, err := s.Progress(ctx, task.Name)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.AgentBack.IsZero() {
		t.Fatalf("agent back = %v, want none from a status with none", rec.AgentBack)
	}
	back := time.Date(2026, 11, 30, 10, 30, 0, 0, time.UTC)
	rec.AgentBack = back
	if err := s.SaveProgress(ctx, task.Name, rec); err != nil {
		t.Fatal(err)
	}
	if status.AgentBackAt == nil || !status.AgentBackAt.Time.Equal(back) {
		t.Errorf("status.agentBackAt = %v, want %v", status.AgentBackAt, back)
	}
	if got, err := s.Progress(ctx, task.Name); err != nil || !got.AgentBack.Equal(back) {
		t.Errorf("agent back read back = %v, %v; want %v", got.AgentBack, err, back)
	}
	rec.AgentBack = time.Time{}
	if err := s.SaveProgress(ctx, task.Name, rec); err != nil {
		t.Fatal(err)
	}
	if status.AgentBackAt != nil {
		t.Errorf("status.agentBackAt = %v, want it forgotten", status.AgentBackAt)
	}
}

// #336: the Task's Workers ready a turn before the engine offers it, and say
// which Sandbox an offer made: the reconcile's first-run comments go with a
// Sandbox an offer made, never with one an offer found made (#906).
func TestSandboxWorkersPrepareAndSayWhatTheyMade336(t *testing.T) {
	w, _ := workersOn(t)
	ctx := context.Background()
	order := implementTurn(w)
	if ready, err := w.Prepare(ctx, order); err != nil || !ready {
		t.Fatalf("Prepare() with nothing to ready = %v, %v; want ready", ready, err)
	}
	var asked string
	w.prepare = func(_ context.Context, _ ports.WorkOrder, name string) (bool, error) {
		asked = name
		return false, nil
	}
	if ready, err := w.Prepare(ctx, order); err != nil || ready {
		t.Fatalf("Prepare() held = %v, %v; want not ready", ready, err)
	}
	if want := sandboxName(w.task, &c4v1beta1.TaskStatus{Round: 1}, model.RoleImplementer); asked != want {
		t.Errorf("readied sandbox = %q, want %q, the name the offer gives it", asked, want)
	}
	other := order
	other.Task = "orders-api-4-1"
	if _, err := w.Prepare(ctx, other); err == nil {
		t.Error("Prepare() of another Task's turn = nil, want an error")
	}

	if err := w.Offer(ctx, order); err != nil {
		t.Fatal(err)
	}
	if w.created == "" || w.created != w.status.Sandbox {
		t.Fatalf("created = %q, want the sandbox the offer made, %q", w.created, w.status.Sandbox)
	}
	// The status write after the offer failed: the next pass's offer finds
	// the Sandbox, names it again and makes nothing.
	made := w.status.Sandbox
	w.status.Sandbox, w.status.AgentBackAt = "", &metav1.Time{Time: time.Now()}
	if err := w.Offer(ctx, order); err != nil {
		t.Fatal(err)
	}
	if w.created != "" || w.status.Sandbox != made || w.status.AgentBackAt != nil {
		t.Errorf("created %q, sandbox %q, agentBackAt %v; want none made, %q named, agentBackAt forgotten",
			w.created, w.status.Sandbox, w.status.AgentBackAt, made)
	}
}

// #336: the reconciler carries out every step but a turn's start, which it
// leaves to the engine to offer through the Workers.
func TestTaskTurnLeavesTheEngineTheStarts336(t *testing.T) {
	for action, engines := range map[model.TaskAction]bool{
		model.ActionStartImplement: true, model.ActionStartReview: true, model.ActionStartVerify: true,
		model.ActionWait: false, model.ActionOpenPR: false, model.ActionRerun: false, model.ActionRetry: false,
		model.ActionMerge: false, model.ActionSuspendRun: false, model.ActionResumeRun: false,
		model.ActionFail: false,
	} {
		if got := offers(action); got != engines {
			t.Errorf("offers(%s) = %v, want %v", action, got, engines)
		}
	}
}

// #336: a turn's end and restart (engine.TurnEnd) are the engine's, which
// the reconciler, told the step decided, notes for what it says after the
// tick, whatever Sandbox the status names: a status that forgot its
// Sandbox, or names another, is the Workers' to settle
// (TestSandboxWorkersSettleAStatusThatNamesAnotherSandbox336). Before slice
// 8 such a status was apply's (endsAsTheEngine), and these rows said so.
func TestTaskTurnLeavesTheEngineATurnsEnd336(t *testing.T) {
	ctx := context.Background()
	task := workersTask("apps")
	implementing := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskImplementing, Round: 1, Reruns: 1}
	current := sandboxName(task, implementing, model.RoleImplementer)
	for _, sandbox := range []string{current, "", sandboxName(task, &c4v1beta1.TaskStatus{Round: 1},
		model.RoleImplementer)} {
		status := implementing.DeepCopy()
		status.Sandbox = sandbox
		turn := &taskTurn{task: task, status: status}
		turn.decided(ctx, model.TaskFacts{}, model.TaskStep{Action: model.ActionRerun})
		if !turn.endsTurn || turn.inPlace || turn.byHost || turn.merges || turn.changes {
			t.Errorf("sandbox %q: endsTurn %v (inPlace %v, byHost %v, merges %v, changes %v); want a turn's end",
				sandbox, turn.endsTurn, turn.inPlace, turn.byHost, turn.merges, turn.changes)
		}
	}
	for action, ends := range map[model.TaskAction]bool{
		model.ActionVerify: true, model.ActionRetryVerify: true, model.ActionRetry: true,
		model.ActionRetryReview: true, model.ActionRerun: true, model.ActionResolveConflicts: true,
		// Slice 4: a paused run's rerun, and an approval that ran out reviewed
		// again, are the engine's too. Slice 5: an Agent's outage too, as the
		// engine's record keeps when the agent is back (TaskRecord.AgentBack).
		model.ActionRerunPaused: true, model.ActionReviewAgain: true, model.ActionAgentUnavailable: true,
		model.ActionStartImplement: false, model.ActionFail: false, model.ActionMerge: false,
		// A run kept in place is not a turn's end (engine.InPlace).
		model.ActionSuspendRun: false, model.ActionResumeRun: false,
	} {
		if got := engine.TurnEnd(action); got != ends {
			t.Errorf("engine.TurnEnd(%s) = %v, want %v", action, got, ends)
		}
	}
}

// #336: what a turn's end the engine carried out says is the reconciler's:
// before the run ends, a round no agent judged drops an earlier verdict and
// a conflict to resolve keeps the review; after the tick, the status says
// the step's Progressing reason, as apply's own turn ends did (turnEnded),
// and nothing when the tick carried out another step.
func TestTaskTurnSaysWhatATurnsEndSays336(t *testing.T) {
	ctx := context.Background()
	task := workersTask("apps")
	review := &c4v1beta1.TaskReview{Verdict: model.VerdictApprove, Summary: "Looks right."}
	status := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskChecking, Round: 1, Review: review}
	turn := &taskTurn{r: &TaskReconciler{}, task: task, status: status}
	conflict := model.ConflictStep(1)
	if err := turn.ending(ctx, model.TaskFacts{}, conflict); err != nil {
		t.Fatal(err)
	}
	if status.Review != review {
		t.Errorf("review = %+v, want the approval kept as the change goes back", status.Review)
	}
	status.Verification = &c4v1beta1.TaskVerification{Verdict: model.VerdictApprove}
	if err := turn.ending(ctx, model.TaskFacts{}, model.TaskStep{Action: model.ActionRetry,
		Unreviewed: true}); err != nil {
		t.Fatal(err)
	}
	if status.Review != nil || status.Verification != nil {
		t.Errorf("review %+v, verification %+v; want an earlier round's verdicts dropped", status.Review,
			status.Verification)
	}

	for action, reason := range map[model.TaskAction]string{
		model.ActionVerify: model.ReasonVerifying, model.ActionRetryVerify: "VerifierFailed",
		model.ActionRetry: "NextRound", model.ActionRetryReview: "ReviewerFailed",
		model.ActionRerun: "Interrupted", model.ActionResolveConflicts: "ResolvingConflicts",
		model.ActionRerunPaused: "Interrupted", model.ActionReviewAgain: "ApprovalEnded",
	} {
		status := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskImplementing, Round: 1}
		step := model.TaskStep{Action: action, Message: "the step's message"}
		turn := &taskTurn{r: &TaskReconciler{}, task: task, status: status, step: step, endsTurn: true}
		turn.ended(ctx, model.TaskStep{Action: model.ActionWait, Reason: engine.ReasonOfferHeld})
		if cond := apimeta.FindStatusCondition(status.Conditions, ConditionProgressing); cond != nil {
			t.Errorf("%s: Progressing = %+v after another step, want none", action, cond)
		}
		turn.ended(ctx, step)
		cond := apimeta.FindStatusCondition(status.Conditions, ConditionProgressing)
		if cond == nil || cond.Status != metav1.ConditionTrue || cond.Reason != reason ||
			cond.Message != step.Message {
			t.Errorf("%s: Progressing = %+v, want True, %s, with the step's message", action, cond, reason)
		}
	}
}

// #336 (slice 8): a wait is the engine's, which does nothing; what it says
// and when the reconcile looks again is the reconciler's, after the tick, as
// apply's wait said it: the reason (Waiting, the step's own, OverBudget
// among them, WaitingForStandardChange while Blocked), and the requeue (the
// checks' recheck in Checking or for a step that rechecks, the Standard
// change's while Blocked, none for a reason the Crew's watch wakes). A round
// no agent judged drops an earlier verdict, told the wait. Nothing is said
// for a wait the tick turned another step into (an offer held), which says
// its own.
func TestTaskTurnSaysWhatAWaitSays336(t *testing.T) {
	ctx := context.Background()
	task := workersTask("apps")
	r := &TaskReconciler{}
	for _, tc := range []struct {
		name    string
		phase   c4v1beta1.TaskPhase
		step    model.TaskStep
		reason  string
		requeue time.Duration
	}{
		{"working", c4v1beta1.TaskImplementing, model.TaskStep{Action: model.ActionWait,
			Message: "The agent is working on round 1"}, "Waiting", 0},
		{"for the checks", c4v1beta1.TaskChecking, model.TaskStep{Action: model.ActionWait,
			Message: "Waiting for checks"}, "Waiting", r.checksRecheck()},
		{"over budget", c4v1beta1.TaskPending, model.TaskStep{Action: model.ActionWait,
			Reason: model.ReasonOverBudget, Message: "at the cap"}, model.ReasonOverBudget, 0},
		{"for a slot", c4v1beta1.TaskPending, model.TaskStep{Action: model.ActionWait, SlotWait: true,
			Message: "Waiting for a free agent slot"}, "WaitingForSlot", 0},
		{"on the Standard change", c4v1beta1.TaskBlocked, model.TaskStep{Action: model.ActionWait,
			Message: "Waiting for the Standard change"}, "WaitingForStandardChange", r.standardChangeRecheck()},
		{"for the host to find it merges", c4v1beta1.TaskReviewing, model.TaskStep{Action: model.ActionWait,
			Recheck: true, Unreviewed: true, Message: "waiting"}, "Waiting", r.checksRecheck()},
	} {
		status := &c4v1beta1.TaskStatus{Phase: tc.phase, Round: 1,
			Review: &c4v1beta1.TaskReview{Verdict: model.VerdictApprove}}
		turn := &taskTurn{r: r, task: task, status: status}
		turn.decided(ctx, model.TaskFacts{}, tc.step)
		turn.waited(ctx, tc.step)
		cond := apimeta.FindStatusCondition(status.Conditions, ConditionProgressing)
		if cond == nil || cond.Reason != tc.reason || cond.Message != tc.step.Message {
			t.Errorf("%s: Progressing = %+v, want %s: %q", tc.name, cond, tc.reason, tc.step.Message)
		}
		if turn.result.RequeueAfter != tc.requeue {
			t.Errorf("%s: requeue after %v, want %v", tc.name, turn.result.RequeueAfter, tc.requeue)
		}
		if (status.Review == nil) != tc.step.Unreviewed {
			t.Errorf("%s: review %+v, want it dropped only for a round no agent judged", tc.name, status.Review)
		}
	}
	status := &c4v1beta1.TaskStatus{Phase: c4v1beta1.TaskPending, Round: 1}
	turn := &taskTurn{r: r, task: task, status: status}
	turn.decided(ctx, model.TaskFacts{}, model.TaskStep{Action: model.ActionStartImplement})
	turn.waited(ctx, model.TaskStep{Action: model.ActionWait, Reason: engine.ReasonOfferHeld})
	if len(status.Conditions) != 0 || turn.result.RequeueAfter != 0 {
		t.Errorf("conditions %+v, requeue %v; want nothing said for an offer held", status.Conditions,
			turn.result.RequeueAfter)
	}
}

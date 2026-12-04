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

package engine_test

import (
	"context"
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/engine"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// A Plan Task's, a Score Task's and a Triage Task's own steps on the Task
// tick (#336, slice 9), as the operator's reconciles run them: the runtime
// gives the facts (TaskInput.Facts), says what a failure says
// (TaskInput.Ending) and keeps what a run decided (TaskInput.Outcome).

// tickWith runs one Task tick on host, which may be nil, failing on an error.
func (w *taskWorld) tickWith(host engine.TaskHost) engine.TaskResult {
	w.t.Helper()
	res, err := engine.TaskTick(context.Background(), w.rt, host, w.in)
	if err != nil {
		w.t.Fatalf("TaskTick: %v", err)
	}
	return res
}

// ended reports whether the world's Workers ended role's turn in round.
func (w *taskWorld) ended(round int, role string) bool {
	return slices.ContainsFunc(w.rt.Work.Ends(), func(e fake.End) bool { return e.Round == round && e.Role == role })
}

// #336: a Plan Task's planner runs on the Brief round's branch, its pushed
// plan waits in Checking for the runtime's check, a refused plan costs a
// round with the refusals as feedback, and an accepted one ends the Task
// Merged, PlanAccepted; none of it reaches the host. Before slice 9 the
// engine offered a Plan Task's round to its implementer, on the Task's
// branch, and waited NotBuilt where the plan was pushed and accepted.
func TestTaskTickRunsAPlanTaskToItsRuntimesCheck336(t *testing.T) {
	w := newTaskWorld(t)
	w.in.Plan, w.in.Branch, w.in.Issue = true, model.PlanBranch(2), 0
	var checked, refusals string
	w.in.Facts = func(_ context.Context, facts model.TaskFacts) (model.TaskFacts, error) {
		if !facts.Plan {
			t.Errorf("facts.Plan = false, want a Plan Task's facts")
		}
		facts.PlanChecked, facts.PlanRefusals = checked != "" && checked == "sha-p1", refusals
		return facts, nil
	}
	var said []model.TaskAction
	w.in.Ending = func(_ context.Context, _ model.TaskFacts, step model.TaskStep) error {
		said = append(said, step.Action)
		return nil
	}

	w.want(w.tickWith(nil), model.ActionStartImplement, model.TaskImplementing)
	offers := w.rt.Work.Offers()
	if len(offers) != 1 || offers[0].Role != model.RolePlanner || offers[0].Branch != "plan/2" {
		t.Fatalf("offers = %+v, want round 1 to the planner on plan/2", offers)
	}
	w.rt.Work.SetRun(w.in.Task, 1, model.RolePlanner, model.RunState{Started: true, Done: true,
		Result: &model.RunResult{Commit: "sha-p1", Summary: "Planned the linter."}})
	res := w.tickWith(nil)
	w.want(res, model.ActionAwaitPlanCheck, model.TaskChecking)
	if res.Record.Progress.Commit != "sha-p1" || res.Record.Summary != "Planned the linter." ||
		!w.ended(1, model.RolePlanner) {
		t.Fatalf("record %+v, ends %+v; want the pushed plan kept and the planner's run ended", res.Record,
			w.rt.Work.Ends())
	}
	w.want(w.tickWith(nil), model.ActionWait, model.TaskChecking)

	checked, refusals = "sha-p1", "Container/web: type is missing"
	res = w.tickWith(nil)
	w.want(res, model.ActionRetry, model.TaskImplementing)
	if res.Record.Progress.Round != 2 || res.Record.Progress.Feedback != "The Brief refused the plan:\n"+refusals {
		t.Fatalf("record %+v, want round 2 with the refusals as feedback", res.Record.Progress)
	}
	if !slices.Equal(said, []model.TaskAction{model.ActionRetry}) {
		t.Errorf("said %v, want the round not accepted in the runtime's words", said)
	}

	// Round 2's plan is accepted: the Task ends Merged.
	w.want(w.tickWith(nil), model.ActionStartImplement, model.TaskImplementing)
	w.rt.Work.SetRun(w.in.Task, 2, model.RolePlanner, model.RunState{Started: true, Done: true,
		Result: &model.RunResult{Commit: "sha-p1"}})
	w.want(w.tickWith(nil), model.ActionAwaitPlanCheck, model.TaskChecking)
	refusals = ""
	res = w.tickWith(nil)
	w.want(res, model.ActionPlanAccepted, model.TaskMerged)
	if res.Record.Reason != "PlanAccepted" || res.Record.Message != "The Brief accepted the plan" {
		t.Errorf("record %+v, want it ended PlanAccepted", res.Record)
	}
}

// #336: a Score Task's judge runs on main, its verdicts are kept where the
// runtime keeps them (TaskInput.Outcome) and end the Task Merged, Scored,
// saying how the judged change did; a judge run that gives none fails the
// Task at once, in the runtime's words, with no host reached. Before slice
// 9 the engine offered a Score Task's round to its implementer and waited
// NotBuilt where the verdicts came.
func TestTaskTickEndsAScoreTaskWithItsJudgesVerdicts336(t *testing.T) {
	criteria := []string{"It validates orders.", "It logs.", "It is fast."}
	verdicts := []model.ScoreCriterion{{Criterion: criteria[0], Verdict: model.ScorePass},
		{Criterion: criteria[1], Verdict: model.ScoreFail, Reason: "No logs."}}
	for _, tc := range []struct {
		name   string
		result *model.RunResult
		phase  string
		reason string
		msg    string
		said   []model.TaskAction
	}{
		{name: "scored", result: &model.RunResult{Score: verdicts}, phase: model.TaskMerged, reason: "Scored",
			msg: "Judged add-orders: 1 passed, 1 failed, 0 unclear"},
		{name: "no verdicts", result: &model.RunResult{Summary: "Looked."}, phase: model.TaskFailed,
			reason: model.ReasonFailed, msg: "The judge run failed: the judge reported no verdicts",
			said: []model.TaskAction{model.ActionFail}},
		{name: "run failed", result: &model.RunResult{Error: "claude failed"}, phase: model.TaskFailed,
			reason: model.ReasonFailed, msg: "The judge run failed: claude failed",
			said: []model.TaskAction{model.ActionFail}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newTaskWorld(t)
			w.in.Score, w.in.Judged, w.in.ScoreCriteria, w.in.Issue, w.in.MaxRounds = true, "add-orders", criteria, 0, 3
			w.in.Facts = func(_ context.Context, facts model.TaskFacts) (model.TaskFacts, error) { return facts, nil }
			var said []model.TaskAction
			w.in.Ending = func(_ context.Context, _ model.TaskFacts, step model.TaskStep) error {
				said = append(said, step.Action)
				return nil
			}
			var kept []engine.Outcome
			w.in.Outcome = func(_ context.Context, o engine.Outcome) error {
				kept = append(kept, o)
				return nil
			}

			w.want(w.tickWith(nil), model.ActionStartImplement, model.TaskImplementing)
			offers := w.rt.Work.Offers()
			if len(offers) != 1 || offers[0].Role != model.RoleScorer || offers[0].Branch != ports.DefaultBranch {
				t.Fatalf("offers = %+v, want round 1 to the judge on main", offers)
			}
			w.rt.Work.SetRun(w.in.Task, 1, model.RoleScorer, model.RunState{Started: true, Done: true,
				Result: tc.result})
			res := w.tickWith(nil)
			if res.Record.Progress.Phase != tc.phase || res.Record.Reason != tc.reason ||
				res.Record.Message != tc.msg {
				t.Fatalf("record %+v, want %s, %s: %q", res.Record, tc.phase, tc.reason, tc.msg)
			}
			if !w.ended(1, model.RoleScorer) {
				t.Errorf("ends %+v, want the judge's run ended", w.rt.Work.Ends())
			}
			if !slices.Equal(said, tc.said) {
				t.Errorf("said %v, want %v", said, tc.said)
			}
			if tc.phase == model.TaskMerged && (len(kept) != 1 || !slices.Equal(kept[0].Score, verdicts)) {
				t.Errorf("kept %+v, want the judge's verdicts", kept)
			}
			if tc.phase == model.TaskFailed && len(kept) != 0 {
				t.Errorf("kept %+v of a failed judge run, want nothing", kept)
			}
		})
	}
}

// #336: a Triage Task whose runtime has its own words (TaskInput.Ending)
// fails in them, the engine posting nothing on the issue, and one whose
// runtime keeps what a run decided (TaskInput.Outcome) is told the decision
// and what the tick applied of it before the Task ends. Before slice 9 the
// engine commented a triage's failure itself, whatever the runtime said.
func TestTaskTickLeavesATriagesWordsAndDecisionToTheRuntime336(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *model.RunResult
		phase  string
		said   []model.TaskAction
	}{
		{name: "failed", result: &model.RunResult{Error: "the triager gave no JSON decision"},
			phase: model.TaskFailed, said: []model.TaskAction{model.ActionFail}},
		{name: "decided", result: &model.RunResult{Triage: &model.Triage{Decision: model.TriageReady,
			Reason: "Clear.", Criteria: []string{"It validates orders."}}}, phase: model.TaskMerged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newTaskWorld(t)
			w.in.Triage = true
			w.in.Facts = func(_ context.Context, facts model.TaskFacts) (model.TaskFacts, error) { return facts, nil }
			var said []model.TaskAction
			w.in.Ending = func(_ context.Context, _ model.TaskFacts, step model.TaskStep) error {
				said = append(said, step.Action)
				return nil
			}
			var kept []engine.Outcome
			w.in.Outcome = func(_ context.Context, o engine.Outcome) error {
				kept = append(kept, o)
				return nil
			}
			// The issue is proposed, as a Crew's triage finds it.
			ctx := context.Background()
			if err := w.g.EnsureLabels(ctx, w.repo, engine.TriageLabels(model.TriageActions{})); err != nil {
				t.Fatal(err)
			}
			if err := w.g.RemoveIssueLabel(ctx, w.repo, w.in.Issue, model.LabelReady); err != nil {
				t.Fatal(err)
			}
			if err := w.g.AddIssueLabel(ctx, w.repo, w.in.Issue, model.LabelProposed); err != nil {
				t.Fatal(err)
			}

			w.want(w.tickWith(w.g), model.ActionStartImplement, model.TaskImplementing)
			w.rt.Work.SetRun(w.in.Task, 1, model.RoleTriager, model.RunState{Started: true, Done: true,
				Result: tc.result})
			before := len(w.g.Issue(owner, container, w.in.Issue).Comments)
			res := w.tickWith(w.g)
			if res.Record.Progress.Phase != tc.phase {
				t.Fatalf("record %+v, want %s", res.Record, tc.phase)
			}
			if !slices.Equal(said, tc.said) {
				t.Errorf("said %v, want %v", said, tc.said)
			}
			comments := w.g.Issue(owner, container, w.in.Issue).Comments
			switch tc.phase {
			case model.TaskFailed:
				if len(comments) != before {
					t.Errorf("issue comments %q, want none the engine posted: the failure is the runtime's to say",
						comments[before:])
				}
				if len(kept) != 0 {
					t.Errorf("kept %+v of a failed triage, want nothing", kept)
				}
			case model.TaskMerged:
				if len(kept) != 1 || kept[0].Triage == nil || kept[0].Triage.Decision != model.TriageReady ||
					kept[0].Applied == "" || res.Record.Message != "The triager decided ready: "+kept[0].Applied {
					t.Errorf("kept %+v, end %q; want the decision and what was applied of it", kept, res.Record.Message)
				}
			}
		})
	}
}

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

package engine

import (
	"context"

	"github.com/JairJosafath/thopus/internal/model"
)

// A Plan Task's and a Score Task's own steps on the Task tick (#336): the
// planner's pushed plan waits for the runtime's check of it, an accepted
// plan ends the Task, and a judge's verdicts end the Score Task. The
// decisions are model.NextTaskStep's (planStep, triageStep's judge run);
// none reaches the host.

// The reasons a Plan Task and a Score Task end Merged with.
const (
	reasonPlanAccepted = "PlanAccepted"
	reasonScored       = "Scored"
)

// planPushed ends the planner's run, which pushed a plan, and has the Task
// wait in Checking for the runtime's check of the commit it pushed
// (model.PlanPushed), the run's summary kept.
func (t *taskTick) planPushed(ctx context.Context, facts model.TaskFacts, role string) error {
	res := facts.Run.Result
	t.rec.Summary = res.Summary
	return t.next(ctx, role, model.PlanPushed(t.rec.Progress, res.Commit))
}

// scored keeps the judge's verdicts where the runtime keeps them
// (TaskInput.Outcome), ends the judge's run and the Score Task Merged,
// saying how the judged change did (model.ScoredMessage).
func (t *taskTick) scored(ctx context.Context, facts model.TaskFacts, step model.TaskStep,
	role string) (model.TaskStep, error) {
	verdicts := facts.Run.Result.Score
	if t.in.Outcome != nil {
		if err := t.in.Outcome(ctx, Outcome{Score: verdicts}); err != nil {
			return step, err
		}
		if err := t.reread(ctx); err != nil {
			return step, err
		}
	}
	step.Message = model.ScoredMessage(t.in.Judged, t.in.ScoreCriteria, verdicts)
	t.rec.Summary = step.Message
	return step, t.end(ctx, role, model.TaskEnd{Phase: model.TaskMerged, Reason: reasonScored,
		Message: step.Message})
}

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

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// "Nothing to do" is a result (docs/design.md, "Agents and Tasks"; #72). An
// implementer that finds its issue needs no change says so and changes
// nothing: a weekly dependency update with nothing to update is the common
// case. The Task ends done, with no pull request, no review and no merge,
// and its issue closes with the agent's words.

// withoutNothing is run with a "nothing to do" the Task can't end on turned
// into the failed round it was before (model.WithoutNothing): a Benchmark's
// Task, whose change is what is measured; a Task with no issue to close; and
// one with a pull request, whose branch a reviewer judges as it is.
func withoutNothing(task *c4v1beta1.Task, status *c4v1beta1.TaskStatus, run model.RunState) model.RunState {
	return model.WithoutNothing(run, int(task.Spec.Issue), status.PullRequest != 0, task.Spec.Benchmark != nil)
}

// closeNothing closes the Task's issue with its agent's reason, note, and how
// to reopen it.
func (r *TaskReconciler) closeNothing(ctx context.Context, provider ports.Issues, repo ports.Repository,
	task *c4v1beta1.Task, note string) {
	logNotes(ctx, task, r.endIssue(ctx, provider, repo, task, model.NothingComment(task.Name, note),
		"its agent found nothing to do"))
}

// logNothing says in the log that the Task ended with nothing to do.
func logNothing(ctx context.Context, task *c4v1beta1.Task, step model.TaskStep) {
	logf.FromContext(ctx).Info("Ended Task with nothing to do", "issue", task.Spec.Issue, "why", step.Feedback)
}

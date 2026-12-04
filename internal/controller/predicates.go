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
	"slices"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// createOrDelete passes only creations and deletions: enough for watches that
// resolve references by name.
func createOrDelete() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc:  func(event.UpdateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}

// specOrAsked passes a Container's creation, deletion and spec changes, and
// changes to the annotations a person asks with (retry, standard-take and
// standard-keep), but not the operator's own status and metadata writes: a
// Failed Container stays failed until one of its inputs changes or someone
// asks for a retry.
func specOrAsked() builder.Predicates {
	asked := predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			for _, key := range []string{c4v1beta1.AnnotationRetry, c4v1beta1.AnnotationStandardTake,
				c4v1beta1.AnnotationStandardKeep} {
				if e.ObjectOld.GetAnnotations()[key] != e.ObjectNew.GetAnnotations()[key] {
					return true
				}
			}
			return false
		},
	}
	return builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, asked))
}

// sessionPhaseChanges ignores heartbeats: a Session matters to its ancestors only
// when it appears, disappears or changes phase.
func sessionPhaseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldSession, ok1 := e.ObjectOld.(*c4v1beta1.Session)
			newSession, ok2 := e.ObjectNew.(*c4v1beta1.Session)
			return !ok1 || !ok2 || oldSession.Status.Phase != newSession.Status.Phase
		},
	})
}

// specChanged passes creations, deletions and spec changes, but not status or
// metadata writes such as adoption: resolving a reference reads only spec.
func specChanged() builder.WatchesOption {
	return builder.WithPredicates(predicate.GenerationChangedPredicate{})
}

// containerPhaseChanges passes a Container's creation, deletion and phase
// changes: all the Project roll-up reads from it.
func containerPhaseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldContainer, ok1 := e.ObjectOld.(*c4v1beta1.Container)
			newContainer, ok2 := e.ObjectNew.(*c4v1beta1.Container)
			return !ok1 || !ok2 || oldContainer.Status.Phase != newContainer.Status.Phase
		},
	})
}

// containerPhaseOrStandardRecorded passes what containerPhaseChanges passes,
// and a Container's Standard being recorded (status.standard going from unset
// to set): the Task and the Crew that wait for an adopted repository's
// Standard to be on main go on then, not at their next timed recheck (#97);
// and a change to its outside accounts' access (#308).
func containerPhaseOrStandardRecorded() builder.WatchesOption {
	return builder.WithPredicates(phaseOrStandardRecorded())
}

// phaseOrStandardRecorded is containerPhaseOrStandardRecorded's predicate.
func phaseOrStandardRecorded() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldContainer, ok1 := e.ObjectOld.(*c4v1beta1.Container)
			newContainer, ok2 := e.ObjectNew.(*c4v1beta1.Container)
			return !ok1 || !ok2 || oldContainer.Status.Phase != newContainer.Status.Phase ||
				(oldContainer.Status.Standard == nil && newContainer.Status.Standard != nil) ||
				// An outside account given, refused or taken away lets a Task
				// offer its run outside, or stops it (#308).
				!slices.Equal(oldContainer.Status.OutsideAccounts, newContainer.Status.OutsideAccounts)
		},
	}
}

// containerPhaseOrBehindChanges passes what containerPhaseChanges passes, and
// a change of the Container's Standard files waiting on a person: its Brief
// lists them under Needs you.
func containerPhaseOrBehindChanges() builder.WatchesOption {
	behind := func(c *c4v1beta1.Container) string {
		if cond := filesBehind(c); cond != nil {
			return cond.Message
		}
		return ""
	}
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldContainer, ok1 := e.ObjectOld.(*c4v1beta1.Container)
			newContainer, ok2 := e.ObjectNew.(*c4v1beta1.Container)
			return !ok1 || !ok2 || oldContainer.Status.Phase != newContainer.Status.Phase ||
				behind(oldContainer) != behind(newContainer)
		},
	})
}

// taskPhaseChanges passes a Task's creation, deletion and phase changes: a Task
// finishing lets the next one on its Container start.
func taskPhaseChanges() builder.Predicates {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTask, ok1 := e.ObjectOld.(*c4v1beta1.Task)
			newTask, ok2 := e.ObjectNew.(*c4v1beta1.Task)
			return !ok1 || !ok2 || oldTask.Status.Phase != newTask.Status.Phase
		},
	})
}

// crewBudgetOrPauseChanges passes a Crew's deletion, a change of its cost cap
// (spec.taskBudgetUSD), which resume its Tasks waiting at the cap (#1893), and
// a change of its pause of their runs (spec.paused with spec.pauseRuns).
func crewBudgetOrPauseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldCrew, ok1 := e.ObjectOld.(*c4v1beta1.Crew)
			newCrew, ok2 := e.ObjectNew.(*c4v1beta1.Crew)
			return !ok1 || !ok2 || oldCrew.Spec.TaskBudgetUSD != newCrew.Spec.TaskBudgetUSD ||
				crewPause(oldCrew) != crewPause(newCrew)
		},
	})
}

// briefPauseChanges passes a change of a Brief's pause of its runs
// (spec.paused with spec.pauseRuns), which pauses or resumes its planner's.
func briefPauseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldBrief, ok1 := e.ObjectOld.(*c4v1beta1.Brief)
			newBrief, ok2 := e.ObjectNew.(*c4v1beta1.Brief)
			return !ok1 || !ok2 || briefPause(oldBrief) != briefPause(newBrief)
		},
	})
}

// taskPhaseOrPausedChanges passes what taskPhaseChanges does, and a change of
// a Task's Paused condition: a paused Crew or Brief counts the runs still
// stopping.
func taskPhaseOrPausedChanges() builder.Predicates {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTask, ok1 := e.ObjectOld.(*c4v1beta1.Task)
			newTask, ok2 := e.ObjectNew.(*c4v1beta1.Task)
			return !ok1 || !ok2 || oldTask.Status.Phase != newTask.Status.Phase ||
				runsStopped(oldTask) != runsStopped(newTask)
		},
	})
}

// podFinished passes agent pods only, and of their updates only the ones that
// finish them: a sandbox's result is read once its pod is done.
func podFinished() builder.WatchesOption {
	isAgent := func(obj client.Object) bool { return obj.GetLabels()[LabelTask] != "" }
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return isAgent(e.Object) },
		DeleteFunc:  func(e event.DeleteEvent) bool { return isAgent(e.Object) },
		GenericFunc: func(e event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldPod, ok1 := e.ObjectOld.(*corev1.Pod)
			newPod, ok2 := e.ObjectNew.(*corev1.Pod)
			return ok1 && ok2 && isAgent(newPod) && oldPod.Status.Phase != newPod.Status.Phase
		},
	})
}

// labelChanged passes only updates that change one label's value, and
// creations that carry the label, such as a namespace made already labeled.
func labelChanged(label string) builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool { return e.Object.GetLabels()[label] != "" },
		UpdateFunc: func(e event.UpdateEvent) bool {
			return e.ObjectOld.GetLabels()[label] != e.ObjectNew.GetLabels()[label]
		},
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}

// briefSpecOrOperatorWait passes a Brief's creation, deletion and spec
// changes, and the status write that starts the operator's own wait. A
// GitProvider or Agent that comes back right after it went may reconcile a
// copy of the Brief from before that write, see nothing to clear, and write
// nothing (#783); the write reaching the cache reconciles the Brief again,
// and that reconcile sees the wait.
func briefSpecOrOperatorWait() builder.Predicates {
	return builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, startsOperatorWait()))
}

// startsOperatorWait passes the Brief updates that start the operator's own
// NeedsInput.
func startsOperatorWait() predicate.Funcs {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldBrief, ok1 := e.ObjectOld.(*c4v1beta1.Brief)
			newBrief, ok2 := e.ObjectNew.(*c4v1beta1.Brief)
			return ok1 && ok2 && !operatorWaits(&oldBrief.Status) && operatorWaits(&newBrief.Status)
		},
	}
}

/*
Copyright 2026 The theos Authors.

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

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	c4v1beta1 "github.com/JairJosafath/theos/api/v1beta1"
	"github.com/JairJosafath/theos/internal/model"
)

// externalAgent is what model.ExternalRun reads of an Agent.
func externalAgent(agent *c4v1beta1.Agent) model.ExternalAgent {
	out := model.ExternalAgent{Name: agent.Name, External: agent.Spec.Harness == c4v1beta1.HarnessExternal}
	if agent.Spec.External != nil {
		for _, role := range agent.Spec.External.Roles {
			out.Roles = append(out.Roles, model.Spot(role))
		}
	}
	return out
}

// crewSpots are the spots a Crew names its Agents in, its routes' included.
func crewSpots(spec *c4v1beta1.CrewSpec) []model.NamedSpot {
	var spots []model.NamedSpot
	add := func(spot model.Spot, ref *c4v1beta1.LocalRef) {
		if ref != nil {
			spots = append(spots, model.NamedSpot{Spot: spot, Agent: ref.Name})
		}
	}
	add(model.SpotImplementer, &spec.Implementer)
	add(model.SpotReviewer, &spec.Reviewer)
	add(model.SpotVerifier, spec.Verifier)
	add(model.SpotTriager, spec.Triager)
	add(model.SpotSpecWriter, spec.SpecWriter)
	for _, route := range spec.Routes {
		add(model.SpotImplementer, route.Implementer)
		add(model.SpotReviewer, route.Reviewer)
		add(model.SpotVerifier, route.Verifier)
	}
	return spots
}

// externalRefused is why one of spots names an external Agent where it may
// not stand, or empty. A Crew's work always has an issue; a Task's has one
// when hasIssue. An Agent that is missing is skipped: AgentNotFound is the
// caller's.
func externalRefused(ctx context.Context, c client.Client, ns string, spots []model.NamedSpot,
	hasIssue bool) (refused string, outside []model.NamedSpot, err error) {
	for _, spot := range spots {
		var agent c4v1beta1.Agent
		err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: spot.Agent}, &agent)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		isOutside, refused := model.ExternalRun(spot.Spot, externalAgent(&agent), hasIssue)
		if refused != "" {
			return refused, nil, nil
		}
		if isOutside {
			outside = append(outside, spot)
		}
	}
	return "", outside, nil
}

// stopsOutside stops a Task that names an external Agent: where it may not
// stand, ExternalNotAllowed, and where it may, ExternalNotBuilt, as the
// operator has no outside path yet (docs/plans/external-agents.md, step 4).
// Either way nothing runs, and the Agent's change wakes the Task.
func (r *TaskReconciler) stopsOutside(ctx context.Context, task *c4v1beta1.Task,
	status *c4v1beta1.TaskStatus) (bool, error) {
	work := model.TaskWork{Kind: string(task.Spec.Kind), Benchmark: task.Spec.Benchmark != nil,
		Agent: task.Spec.AgentRef.Name}
	if task.Spec.ReviewerRef != nil {
		work.Reviewer = task.Spec.ReviewerRef.Name
	}
	if task.Spec.VerifierRef != nil {
		work.Verifier = task.Spec.VerifierRef.Name
	}
	refused, outside, err := externalRefused(ctx, r.Client, task.Namespace, model.TaskSpots(work), task.Spec.Issue != 0)
	if err != nil {
		return false, err
	}
	if refused != "" {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, refused)
		return true, nil
	}
	if len(outside) > 0 {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotBuilt,
			fmt.Sprintf("Agent %s is external, and the operator does not offer a run outside the cluster yet",
				outside[0].Agent))
		return true, nil
	}
	return false, nil
}

// agentCreateDeleteOrExternal passes an Agent's creation and deletion, and a
// change to its spec.external: the roles it lists decide where it may stand.
func agentCreateDeleteOrExternal() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, okOld := e.ObjectOld.(*c4v1beta1.Agent)
			cur, okNew := e.ObjectNew.(*c4v1beta1.Agent)
			return okOld && okNew && !equality.Semantic.DeepEqual(old.Spec.External, cur.Spec.External)
		},
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}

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
	"slices"
	"strings"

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

// stopsOutside stops a Task that names an external Agent where it may not
// stand, ExternalNotAllowed. Where it may, an implementer's or a spec
// writer's run is offered outside (#308): the Task goes on, with outside the
// external Agent, once a Crew of its Container names the Agent in that spot
// and the Container lists its account's access as given; until then it
// waits, saying why. A triager outside waits for step 7, ExternalNotBuilt.
// Either way nothing runs while it stops, and the Agent's change, the
// Crew's and the Container's wake the Task.
func (r *TaskReconciler) stopsOutside(ctx context.Context, task *c4v1beta1.Task,
	status *c4v1beta1.TaskStatus) (bool, *c4v1beta1.Agent, error) {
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
		return false, nil, err
	}
	if refused != "" {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, refused)
		return true, nil, nil
	}
	if len(outside) == 0 {
		return false, nil, nil
	}
	spot := outside[0]
	if spot.Spot == model.SpotTriager {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotBuilt,
			fmt.Sprintf("Agent %s is external, and the operator does not offer a triage outside the cluster yet",
				spot.Agent))
		return true, nil, nil
	}
	named, err := crewNames(ctx, r.Client, task.Namespace, task.Spec.ContainerRef.Name, spot)
	if err != nil {
		return false, nil, err
	}
	if !named {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, fmt.Sprintf(
			"Agent %s is external, and no Crew of Container %s names it as its %s: a Crew gives its account "+
				"access to the repository", spot.Agent, task.Spec.ContainerRef.Name, spot.Spot))
		return true, nil, nil
	}
	var agent c4v1beta1.Agent
	if err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: spot.Agent}, &agent); err != nil {
		return false, nil, err
	}
	var container c4v1beta1.Container
	if err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.ContainerRef.Name},
		&container); err != nil {
		return false, nil, client.IgnoreNotFound(err)
	}
	if reason, message := outsideAccessWait(&container, &agent); reason != "" {
		r.progress(task, status, metav1.ConditionFalse, reason, message)
		return true, nil, nil
	}
	return false, &agent, nil
}

// outsideOrStop is stopsOutside for the Task's reconcile: the external
// Agent whose turns run outside, nil for none, or stopped once the status
// that says why is written.
func (r *TaskReconciler) outsideOrStop(ctx context.Context, task *c4v1beta1.Task,
	status *c4v1beta1.TaskStatus) (*c4v1beta1.Agent, bool, error) {
	stop, outside, err := r.stopsOutside(ctx, task, status)
	if err != nil {
		return nil, true, err
	}
	if stop {
		return nil, true, r.writeStatus(ctx, task, status)
	}
	return outside, false, nil
}

// outsideAccessWait says why agent's run waits for its account's access to
// container's repository: not recorded yet, refused (decision 7), or not
// accepted. Empty once given.
func outsideAccessWait(container *c4v1beta1.Container, agent *c4v1beta1.Agent) (reason, message string) {
	account := agent.Spec.External.Account
	for _, a := range container.Status.OutsideAccounts {
		if a.Agent != agent.Name || !strings.EqualFold(a.Account, account) {
			continue
		}
		switch a.State {
		case c4v1beta1.OutsideAccessGiven:
			return "", ""
		case c4v1beta1.OutsideAccessNotInvited:
			return model.ReasonAccountNotInvited, fmt.Sprintf("Account %s was invited to the repository of %s; "+
				"waiting for it to accept the invitation", account, container.Name)
		}
		return a.Reason, a.Message
	}
	return model.ReasonWaitingForAccess, fmt.Sprintf("Waiting for Container %s to give account %s of Agent %s "+
		"write access to its repository", container.Name, account, agent.Name)
}

// crewNames reports whether a Crew of container names spot's Agent in that
// spot: a Crew is what gives an outside account its access (decision 13).
func crewNames(ctx context.Context, c client.Client, ns, container string, spot model.NamedSpot) (bool, error) {
	var crews c4v1beta1.CrewList
	if err := c.List(ctx, &crews, client.InNamespace(ns)); err != nil {
		return false, err
	}
	for i := range crews.Items {
		crew := &crews.Items[i]
		if crew.Spec.ContainerRef.Name != container || !crew.DeletionTimestamp.IsZero() {
			continue
		}
		if slices.Contains(crewSpots(&crew.Spec), spot) {
			return true, nil
		}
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

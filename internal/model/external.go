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

package model

import (
	"fmt"
	"slices"
)

// Spot is where an Agent is named: a Crew's spot, or the role it plays in a
// Task (docs/plans/external-agents.md, decisions 4 and 5).
type Spot string

// Spots. Implementer, SpecWriter and Triager are the ones an external
// Agent may fill: each is judged after it, by CI and the reviewer or by
// TriageProblem. The others decide a merge or are the measure, and always
// run in the cluster.
const (
	SpotImplementer Spot = "implementer"
	SpotSpecWriter  Spot = "specWriter"
	SpotTriager     Spot = "triager"
	SpotReviewer    Spot = "reviewer"
	SpotVerifier    Spot = "verifier"
	SpotPlanner     Spot = "planner"
	SpotJudge       Spot = "judge"
	SpotBenchmark   Spot = "benchmark"
)

// ReasonExternalNotAllowed stops a Crew or a Task that names an external
// Agent where it may not stand.
const ReasonExternalNotAllowed = "ExternalNotAllowed"

// ReasonExternalNotBuilt is a Task whose run would be outside the cluster,
// waiting for the operator's outside path (docs/plans/external-agents.md,
// step 4).
const ReasonExternalNotBuilt = "ExternalNotBuilt"

// ExternalAgent is what the rule reads of an Agent: its name, whether its
// harness is external, and the spots its spec.external.roles list.
type ExternalAgent struct {
	Name     string
	External bool
	Roles    []Spot
}

// externalSpots are the spots an external Agent may fill.
var externalSpots = []Spot{SpotImplementer, SpotSpecWriter, SpotTriager}

// spotWords names a spot an external Agent never fills, for the message.
var spotWords = map[Spot]string{
	SpotReviewer:  "a reviewer",
	SpotVerifier:  "a verifier",
	SpotPlanner:   "a planner",
	SpotJudge:     "a Scorer's judge",
	SpotBenchmark: "a Benchmark's Agent",
}

// ExternalRun says whether agent, named in spot, runs outside the cluster.
// It does only when the Agent is external, the spot is one an external
// Agent may fill and the Agent lists it, and the work has an issue, whose
// comments carry the run. An external Agent named anywhere else is refused:
// refused says why, and the Crew or Task stops with ExternalNotAllowed. An
// Agent that is not external runs in the cluster, refused empty.
func ExternalRun(spot Spot, agent ExternalAgent, hasIssue bool) (outside bool, refused string) {
	if !agent.External {
		return false, ""
	}
	if !slices.Contains(externalSpots, spot) {
		words, ok := spotWords[spot]
		if !ok {
			words = "the spot " + string(spot)
		}
		return false, fmt.Sprintf("Agent %s is external, and %s always runs in the cluster", agent.Name, words)
	}
	if !slices.Contains(agent.Roles, spot) {
		return false, fmt.Sprintf("Agent %s is external and its spec.external.roles do not list %s", agent.Name, spot)
	}
	if !hasIssue {
		return false, fmt.Sprintf("Agent %s is external, and an outside run needs a Task with an issue, not a goal", agent.Name)
	}
	return true, ""
}

// NamedSpot is an Agent named in a spot.
type NamedSpot struct {
	Spot  Spot
	Agent string
}

// TaskWork is what TaskSpots reads of a Task: its kind (Implement, Spec,
// Plan, Triage or Score), whether it is a Benchmark's run, and the Agents
// its agentRef, reviewerRef and verifierRef name, empty when unset.
type TaskWork struct {
	Kind      string
	Benchmark bool
	Agent     string
	Reviewer  string
	Verifier  string
}

// TaskSpots are the spots a Task names its Agents in. The agentRef reviews
// an Implement or Spec Task that names no reviewerRef, so it stands in the
// reviewer's spot too. A Plan, Triage or Score Task has no review.
func TaskSpots(task TaskWork) []NamedSpot {
	var first Spot
	reviewed := false
	switch task.Kind {
	case "Plan":
		first = SpotPlanner
	case "Triage":
		first = SpotTriager
	case taskKindScore:
		first = SpotJudge
	case "Spec":
		first, reviewed = SpotSpecWriter, true
	default:
		first, reviewed = SpotImplementer, true
		if task.Benchmark {
			first = SpotBenchmark
		}
	}
	spots := []NamedSpot{{Spot: first, Agent: task.Agent}}
	if reviewed {
		reviewer := task.Reviewer
		if reviewer == "" {
			reviewer = task.Agent
		}
		spots = append(spots, NamedSpot{Spot: SpotReviewer, Agent: reviewer})
	}
	if task.Verifier != "" {
		spots = append(spots, NamedSpot{Spot: SpotVerifier, Agent: task.Verifier})
	}
	return spots
}

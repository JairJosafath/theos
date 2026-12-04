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

package model

import (
	"slices"
	"strings"
	"testing"
)

// #305: an external Agent runs outside only in a spot it lists, which is one
// of implementer, specWriter and triager, on work with an issue; named
// anywhere else, it is refused, and an Agent that is not external never runs
// outside.
func TestExternalRun(t *testing.T) {
	every := ExternalAgent{Name: "laptop", External: true,
		Roles: []Spot{SpotImplementer, SpotSpecWriter, SpotTriager}}
	implementerOnly := ExternalAgent{Name: "laptop", External: true, Roles: []Spot{SpotImplementer}}
	inCluster := ExternalAgent{Name: "claude"}
	tests := []struct {
		name     string
		spot     Spot
		agent    ExternalAgent
		hasIssue bool
		outside  bool
		refused  string
	}{
		{"an implementer it lists", SpotImplementer, every, true, true, ""},
		{"a spec writer it lists", SpotSpecWriter, every, true, true, ""},
		{"a triager it lists", SpotTriager, every, true, true, ""},
		{"a reviewer", SpotReviewer, every, true, false, "a reviewer always runs in the cluster"},
		{"a verifier", SpotVerifier, every, true, false, "a verifier always runs in the cluster"},
		{"a planner", SpotPlanner, every, true, false, "a planner always runs in the cluster"},
		{"a Scorer's judge", SpotJudge, every, true, false, "a Scorer's judge always runs in the cluster"},
		{"a Benchmark's Agent", SpotBenchmark, every, false, false, "a Benchmark's Agent always runs in the cluster"},
		{"a spec writer it does not list", SpotSpecWriter, implementerOnly, true, false, "do not list specWriter"},
		{"a triager it does not list", SpotTriager, implementerOnly, true, false, "do not list triager"},
		{"an implementer on a goal", SpotImplementer, every, false, false, "needs a Task with an issue"},
		{"an in-cluster implementer", SpotImplementer, inCluster, true, false, ""},
		{"an in-cluster reviewer", SpotReviewer, inCluster, true, false, ""},
		{"an in-cluster planner", SpotPlanner, inCluster, false, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outside, refused := ExternalRun(tt.spot, tt.agent, tt.hasIssue)
			if outside != tt.outside {
				t.Errorf("outside = %v, want %v", outside, tt.outside)
			}
			if tt.refused == "" && refused != "" || !strings.Contains(refused, tt.refused) {
				t.Errorf("refused = %q, want %q", refused, tt.refused)
			}
			if refused != "" && !strings.Contains(refused, "Agent "+tt.agent.Name) {
				t.Errorf("refused = %q does not name the Agent", refused)
			}
		})
	}
}

// #305: the spots a Task names its Agents in. The agentRef of an Implement or
// Spec Task without a reviewerRef reviews its own work, so it stands in the
// reviewer's spot as well.
func TestTaskSpots(t *testing.T) {
	tests := []struct {
		name string
		task TaskWork
		want []NamedSpot
	}{
		{"an Implement Task reviewed by its own Agent", TaskWork{Kind: "Implement", Agent: "a"},
			[]NamedSpot{{SpotImplementer, "a"}, {SpotReviewer, "a"}}},
		{"an Implement Task with no kind", TaskWork{Agent: "a", Reviewer: "r"},
			[]NamedSpot{{SpotImplementer, "a"}, {SpotReviewer, "r"}}},
		{"an Implement Task verified", TaskWork{Kind: "Implement", Agent: "a", Reviewer: "r", Verifier: "v"},
			[]NamedSpot{{SpotImplementer, "a"}, {SpotReviewer, "r"}, {SpotVerifier, "v"}}},
		{"a Benchmark's Task", TaskWork{Kind: "Implement", Benchmark: true, Agent: "a", Reviewer: "r"},
			[]NamedSpot{{SpotBenchmark, "a"}, {SpotReviewer, "r"}}},
		{"a Spec Task", TaskWork{Kind: "Spec", Agent: "a"},
			[]NamedSpot{{SpotSpecWriter, "a"}, {SpotReviewer, "a"}}},
		{"a Plan Task", TaskWork{Kind: "Plan", Agent: "a"}, []NamedSpot{{SpotPlanner, "a"}}},
		{"a Triage Task", TaskWork{Kind: "Triage", Agent: "a"}, []NamedSpot{{SpotTriager, "a"}}},
		{"a Score Task", TaskWork{Kind: "Score", Agent: "a"}, []NamedSpot{{SpotJudge, "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TaskSpots(tt.task); !slices.Equal(got, tt.want) {
				t.Errorf("TaskSpots = %v, want %v", got, tt.want)
			}
		})
	}
}

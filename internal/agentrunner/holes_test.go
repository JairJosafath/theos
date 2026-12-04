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

package agentrunner

import (
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// The runner reports a last round's holes-only request for changes as the
// approval the operator merges, and leaves every other one as it is (#302).
func TestLastRoundHoles302(t *testing.T) {
	changes := Result{Verdict: model.VerdictChanges, Summary: "Unbounded.",
		Holes: []model.FollowUp{{Title: "Bound it", Criteria: []string{"At most 100"}}}}
	last := Job{Role: RoleReview, Round: 3, MaxRounds: 3}

	got := lastRoundHoles(last, changes)
	if got.Verdict != model.VerdictApprove || len(got.FollowUps) != 1 || !got.FollowUps[0].Hole || len(got.Holes) != 0 {
		t.Errorf("last round, holes only: %+v", got)
	}
	defect := changes
	defect.Introduced = []string{"Drops the trailer."}
	gated := last
	gated.AllowedPaths = []string{"Makefile"}
	spec := last
	spec.SpecPath = "docs/specs/3.md"
	early := last
	early.Round = 2
	for name, tc := range map[string]struct {
		job Job
		res Result
	}{"a defect": {last, defect}, "a Standard change": {gated, changes}, "a spec": {spec, changes},
		"an earlier round": {early, changes}} {
		if got := lastRoundHoles(tc.job, tc.res); got.Verdict != model.VerdictChanges || len(got.Holes) != 1 {
			t.Errorf("%s: %+v, want the request for changes as it is", name, got)
		}
	}

	prompt := ReviewPrompt(last, Workspace{})
	for _, want := range []string{`"introduced"`, `"holes"`, "neither opens", "merges the change and files each hole"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("last round's review prompt lacks %q", want)
		}
	}
	if p := ReviewPrompt(gated, Workspace{}); strings.Contains(p, `"holes"`) {
		t.Error("a Standard change's review prompt asks for holes")
	}
}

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
	"strings"
	"testing"
)

// #302: after the last round, a request for changes whose findings are all
// holes merges the change and files them ready; any defect the change adds
// or makes worse fails it to a person.
func TestLastRoundHoles302(t *testing.T) {
	done := func(r RunResult) RunState { return RunState{Started: true, Done: true, Result: &r} }
	hole := FollowUp{Title: "Bound the results", Body: "main has no bound either.", Criteria: []string{"At most 100"}}
	suggestion := FollowUp{Title: "Tidy the docs"}
	holesOnly := RunResult{Verdict: VerdictChanges, Summary: "Results are unbounded.",
		Holes: []FollowUp{hole}, FollowUps: []FollowUp{suggestion}}
	withDefect := holesOnly
	withDefect.Introduced = []string{"The new parser drops the trailer."}
	unfiled := holesOnly
	unfiled.HolesLeft = 1
	// A result built anywhere but ParseVerdict may carry more holes than
	// MaxHoles: the extra ones can't be filed, so it doesn't merge.
	tooMany := holesOnly
	tooMany.Holes = []FollowUp{hole, hole, hole, hole, hole}
	tests := []struct {
		name    string
		facts   TaskFacts
		want    TaskAction
		message string
	}{
		{name: "holes only in the last round merge the change (#302)", facts: TaskFacts{Phase: TaskReviewing,
			Round: 3, MaxRounds: 3, Run: done(holesOnly)}, want: ActionMerge},
		{name: "holes only in the last round go to the verifier first (#302)", facts: TaskFacts{
			Phase: TaskReviewing, Round: 3, MaxRounds: 3, Verify: true, Run: done(holesOnly)}, want: ActionVerify},
		{name: "a defect the change adds fails the last round (#302)", facts: TaskFacts{Phase: TaskReviewing,
			Round: 3, MaxRounds: 3, Run: done(withDefect)}, want: ActionFail,
			message: "the reviewer also found 1 defect this change adds or makes worse"},
		{name: "a hole that can't be filed fails the last round (#302)", facts: TaskFacts{Phase: TaskReviewing,
			Round: 3, MaxRounds: 3, Run: done(unfiled)}, want: ActionFail,
			message: "1 of the reviewer's holes can't be filed"},
		{name: "holes past MaxHoles fail the last round (#302)", facts: TaskFacts{Phase: TaskReviewing,
			Round: 3, MaxRounds: 3, Run: done(tooMany)}, want: ActionFail,
			message: "2 of the reviewer's holes can't be filed (more than 3"},
		{name: "changes naming neither kind fail the last round as before (#302)", facts: TaskFacts{
			Phase: TaskReviewing, Round: 3, MaxRounds: 3,
			Run: done(RunResult{Verdict: VerdictChanges, Summary: "Broken."})}, want: ActionFail},
		{name: "holes block a round before the last (#302)", facts: TaskFacts{Phase: TaskReviewing, Round: 2,
			MaxRounds: 3, Run: done(holesOnly)}, want: ActionRetry, message: "starting round 3"},
		{name: "a spec doesn't merge with holes (#302)", facts: TaskFacts{Phase: TaskReviewing, Round: 3,
			MaxRounds: 3, Spec: true, Run: done(holesOnly)}, want: ActionFail},
		{name: "nor does a Standard change (#302)", facts: TaskFacts{Phase: TaskReviewing, Round: 3, MaxRounds: 3,
			AllowedPaths: []string{"Makefile"}, Run: done(holesOnly)}, want: ActionFail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NextTaskStep(tt.facts)
			if got.Action != tt.want {
				t.Fatalf("NextTaskStep() = %s (%s), want %s", got.Action, got.Message, tt.want)
			}
			if !strings.Contains(got.Message, tt.message) {
				t.Errorf("message %q lacks %q", got.Message, tt.message)
			}
		})
	}

	merged := LastRoundHoles(&holesOnly, 3, 3, true)
	if merged.Verdict != VerdictApprove || !strings.HasPrefix(merged.Summary, HolesNote) ||
		len(merged.FollowUps) != 2 || !merged.FollowUps[0].Hole || merged.FollowUps[1].Hole ||
		FollowUpLabel(merged.FollowUps[0]) != LabelReady || FollowUpLabel(merged.FollowUps[1]) != LabelProposed ||
		len(merged.Holes) != 0 {
		t.Errorf("LastRoundHoles() = %+v", merged)
	}
	if holesOnly.Verdict != VerdictChanges || holesOnly.Holes[0].Hole {
		t.Error("LastRoundHoles changed the result it was given")
	}
	// #302: the merge files at most MaxHoles+MaxFollowUps, whatever the result holds.
	many := holesOnly
	many.Holes = []FollowUp{hole, hole, hole}
	many.FollowUps = []FollowUp{suggestion, suggestion, suggestion, suggestion, suggestion}
	if got := LastRoundHoles(&many, 3, 3, true); len(got.FollowUps) != MaxHoles+MaxFollowUps ||
		cap(got.FollowUps) != MaxHoles+MaxFollowUps {
		t.Errorf("LastRoundHoles() of %d holes and %d follow-ups kept %d (cap %d), want %d", len(many.Holes),
			len(many.FollowUps), len(got.FollowUps), cap(got.FollowUps), MaxHoles+MaxFollowUps)
	}
	if HolesOnly(&tooMany, 3, 3, true) {
		t.Error("HolesOnly() of more than MaxHoles holes = true (#302)")
	}
	if again := LastRoundHoles(merged, 3, 3, true); again != merged {
		t.Error("LastRoundHoles of an approval is not that approval")
	}
	// The findings kept for the merge are the holes and the suggestions.
	if f := KeepFindings(nil, RoleReviewer, merged); f == nil || len(f.FollowUps) != 2 || !f.FollowUps[0].Hole {
		t.Errorf("KeepFindings() = %+v", f)
	}
	body := FollowUpIssue(merged.FollowUps[0], "reviewer", "https://git/pr/7", 3, "photo-3")
	if !strings.Contains(body, "## Acceptance criteria") || !strings.Contains(body, "Labelled "+LabelReady) ||
		!strings.Contains(body, "https://git/pr/7") {
		t.Errorf("FollowUpIssue() of a hole = %q", body)
	}
	if note := FiledFollowUps([]string{"h"}, []string{"p"}); !strings.Contains(note, "filed as "+LabelReady+":\n- h") ||
		!strings.Contains(note, LabelProposed+":\n- p") {
		t.Errorf("FiledFollowUps() = %q", note)
	}
}

func TestParseVerdictHoles302(t *testing.T) {
	v, err := ParseVerdict(`{"verdict": "changes", "summary": "x", "introduced": [" a ", ""],`+
		` "holes": [{"title": " H1 ", "criteria": ["c"], "hole": true}, {"title": "no criteria"}, {"title": "H2",`+
		` "criteria": ["c"]}, {"title": "H3", "criteria": ["c"]}, {"title": "H4", "criteria": ["c"]}],`+
		` "followUps": [{"title": "F", "hole": true}]}`, "reviewer")
	if err != nil || len(v.Introduced) != 1 || v.Introduced[0] != "a" || len(v.Holes) != MaxHoles ||
		v.Holes[0].Title != "H1" || v.Holes[0].Hole || v.HolesLeft != 2 || v.FollowUps[0].Hole {
		t.Errorf("ParseVerdict() = %+v, %v", v, err)
	}
	if v, err := ParseVerdict(`{"verdict": "approve", "holes": [{"title": "H", "criteria": ["c"]}]}`,
		"reviewer"); err != nil || len(v.Holes) != 0 {
		t.Errorf("an approval keeps holes: %+v, %v", v, err)
	}
}

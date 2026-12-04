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
	"fmt"
	"strings"
)

// HolesNote heads the summary of a last round's request for changes that
// LastRoundHoles turned into the change's merge.
const HolesNote = "Merged after the last round: every blocking finding is a new hole in an area this change " +
	"improves, which it neither opens nor widens, so it is filed as a " + LabelReady + " issue instead of " +
	"holding the change back."

// LastRoundHoles is what the operator makes of a reviewer's request for
// changes in a Task's last round (#302). A blocking finding is one of two
// kinds: a defect the change adds or makes worse (Introduced), or a new hole
// in an area the change improves, which it neither opens nor widens (Holes).
// When every finding is a hole, the change still leaves main strictly
// better: res becomes an approval whose follow-ups are the holes first,
// each filed status/ready, then the reviewer's own, and the change merges
// as an approved one does (its verifier, its approval rules). A finding of
// the first kind, a hole that can't be filed (HolesLeft), or a request that
// names neither kind leaves res as it is: the Task fails and its issue goes
// back status/needs-human. Before the last round, holes block as any
// finding does: the next round may close them.
//
// Only the build of an issue merges this way: a spec has a person's review
// point, a Standard change a gated merge, and a plan its Brief. It returns
// a copy, and res itself when nothing changes.
func LastRoundHoles(res *RunResult, round, maxRounds int, build bool) *RunResult {
	if !HolesOnly(res, round, maxRounds, build) {
		return res
	}
	out := *res
	out.Verdict = VerdictApprove
	out.Summary = HolesNote + "\n\n" + strings.TrimSpace(res.Summary)
	// HolesOnly bounds the holes by MaxHoles, and a review files at most
	// MaxFollowUps of its own, so the capacity is a constant: sizing it from
	// the lengths of a result built anywhere but ParseVerdict could overflow.
	out.FollowUps = make([]FollowUp, 0, MaxHoles+MaxFollowUps)
	for _, h := range res.Holes {
		h.Hole = true
		out.FollowUps = append(out.FollowUps, h)
	}
	for _, f := range res.FollowUps[:min(len(res.FollowUps), MaxFollowUps)] {
		f.Hole = false
		out.FollowUps = append(out.FollowUps, f)
	}
	out.Holes, out.Introduced = nil, nil
	return &out
}

// HolesMerged is f's run with its review's result as LastRoundHoles makes it:
// in the Reviewing phase of the build of an issue.
func HolesMerged(f TaskFacts) RunState {
	run := f.Run
	if f.Phase == TaskReviewing && run.Done {
		run.Result = LastRoundHoles(run.Result, f.Round, f.MaxRounds, takesNothing(f))
	}
	return run
}

// ReviewFeedback is the feedback a reviewer's request for changes sends to
// the next round, or gives the Task's failure after the last: its summary,
// then the holes it named, which the next round may close.
func ReviewFeedback(res *RunResult, last bool) string {
	var b strings.Builder
	b.WriteString("The reviewer asked for changes:\n" + res.Summary)
	if len(res.Holes) > 0 {
		b.WriteString("\n\nNew holes in the area this change improves, which it doesn't open or widen; " +
			"close them in this round if you can, or after the last round they are filed as issues:")
		for _, h := range res.Holes {
			b.WriteString("\n- " + h.Title)
		}
	}
	if why := LastRoundFailure(res); last && why != "" {
		b.WriteString("\n\nAfter the last round " + why + ".")
	}
	return b.String()
}

// HolesOnly reports whether LastRoundHoles merges res: a request for changes
// in the last round of a build whose blocking findings are all holes, each
// one fileable: no more than MaxHoles.
func HolesOnly(res *RunResult, round, maxRounds int, build bool) bool {
	return build && res != nil && res.Error == "" && res.Verdict == VerdictChanges &&
		maxRounds > 0 && round >= maxRounds &&
		len(res.Introduced) == 0 && len(res.Holes) > 0 && holesLeft(res) == 0
}

// holesLeft is how many of res's holes can't be filed: those ParseVerdict
// set aside, and any past MaxHoles in a result it didn't build.
func holesLeft(res *RunResult) int {
	return res.HolesLeft + max(0, len(res.Holes)-MaxHoles)
}

// LastRoundFailure says, for the failure of a Task whose last round's review
// asked for changes, why the holes it named didn't merge it; empty when it
// named none.
func LastRoundFailure(res *RunResult) string {
	if res == nil || (len(res.Holes) == 0 && res.HolesLeft == 0) {
		return ""
	}
	switch {
	case len(res.Introduced) > 0:
		return fmt.Sprintf("the reviewer also found %d %s this change adds or makes worse, so it doesn't merge "+
			"with its holes filed", len(res.Introduced), plural(len(res.Introduced), "defect", "defects"))
	case holesLeft(res) > 0:
		return fmt.Sprintf("%d of the reviewer's holes can't be filed (more than %d, or without a title or "+
			"acceptance criteria), so the change doesn't merge with them open", holesLeft(res), MaxHoles)
	}
	return ""
}

// FollowUpLabel is the status label a follow-up is filed with: a hole is
// status/ready, for the Crew to build; a suggestion status/proposed, for a
// person to triage. FollowUpMilestoned says whether it goes in the Later
// milestone, which only suggestions do: a hole is work the Crew takes.
func FollowUpLabel(f FollowUp) string {
	if f.Hole {
		return LabelReady
	}
	return LabelProposed
}

// FollowUpMilestoned reports whether f is filed in the Later milestone.
func FollowUpMilestoned(f FollowUp) bool { return !f.Hole }

// FiledFollowUps is what a merge says on its issue of the follow-ups it
// filed: the holes it left open, then the reviewer's suggestions, each a
// list of the issues' addresses. Empty when it filed none.
func FiledFollowUps(holes, proposed []string) string {
	var parts []string
	if len(holes) > 0 {
		parts = append(parts, HolesFiled(holes))
	}
	if len(proposed) > 0 {
		parts = append(parts, "The reviewer suggested follow-ups, filed as "+LabelProposed+":\n- "+
			strings.Join(proposed, "\n- "))
	}
	return strings.Join(parts, "\n\n")
}

// HolesFiled is what the merge says, on the pull request and its issue, of
// the holes it left open: the issues they were filed as.
func HolesFiled(holes []string) string {
	return "The last round's review found new holes this change neither opens nor widens; it merged with them " +
		"open, and they are filed as " + LabelReady + ":\n- " + strings.Join(holes, "\n- ")
}

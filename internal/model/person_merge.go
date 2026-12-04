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
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// A person's merge in the lead runtime (docs/plans/lead-runtime.md,
// decision 8; docs/plans/no-cluster.md, decision 10): thopus merge merges an
// approved pull request from a person's terminal, and holds what no host
// is trusted to hold for it there: a counted approving verdict on the
// pull request's head from a session other than its author's, the checks
// main requires, and the protected paths. With merge: rules (#298) the
// host holds a review besides: an account of the person's that the rule
// binds merges once another account approved, so no person need be there.

// The merge settings of model/settings.yaml.
const (
	// MergePerson is the default: a person merges.
	MergePerson = "person"
	// MergeRules lets the host's rule merge with no person (#298): an
	// account the rule binds merges once another approved, on a host that
	// holds the protected paths at that merge.
	MergeRules = "rules"
)

// The reasons a person's merge is refused.
const (
	ReasonUnknownMerge     = "UnknownMergeSetting"
	ReasonOneIdentity      = "OneIdentity"
	ReasonHostHoldsNoPaths = "HostHoldsNoPaths"
	ReasonPullNotOpen      = "PullRequestNotOpen"
	ReasonNoVerdict        = "NoApprovingVerdict"
	ReasonAuthorsVerdict   = "AuthorsOwnVerdict"
	ReasonVerdictOlderHead = "VerdictOnAnOlderHead"
	ReasonChecksNotGreen   = "ChecksNotGreen"
	ReasonProtectedPaths   = "ProtectedPathsChanged"
)

// noRulesHosts are the hosts whose branch rule can't hold the protected
// paths at the merge of an account it lets merge: no branch ruleset on
// GitHub holds paths (#298), and GitLab's protected branches hold none
// either (#296; code owners' approvals are a paid tier's). Every other provider thopus knows holds them;
// a host's adapter refuses a rule it can't hold, ports.ErrRuleNotHeld,
// whatever this says.
var noRulesHosts = []string{hostGitHub, ProviderGitLab}

// hostGitHub is GitHub's GitProvider provider.
const hostGitHub = "github"

// MergeAccounts are the three accounts of the person's that merge: rules
// needs (#298): the person's own, which protected main and which no rule
// binds; one that opens and merges pull requests; and one that reviews
// them, for no host counts an approval by a pull request's author.
type MergeAccounts struct {
	// Person is the protecting account's login, "" where it is not known,
	// as when thopus merge runs as the merging account.
	Person, Merger, Reviewer string
}

// RulesMergeRefusal is why merge: rules can't hold on host (a
// GitProvider's provider) with accounts, with what it says; "" when it
// can.
func RulesMergeRefusal(host string, a MergeAccounts) (reason, says string) {
	if host == "" || slices.Contains(noRulesHosts, host) {
		return ReasonHostHoldsNoPaths, fmt.Sprintf("merge: rules needs a host whose rule holds the protected "+
			"paths at the merge of an account it binds, and %s's holds none: a person merges", cmp.Or(host,
			"no host"))
	}
	named := []string{a.Merger, a.Reviewer}
	if a.Person != "" {
		named = append(named, a.Person)
	}
	distinct := slices.Compact(slices.Sorted(slices.Values(named)))
	if slices.Contains(named, "") || len(distinct) < len(named) {
		return ReasonOneIdentity, fmt.Sprintf("merge: rules needs three accounts of the person's: their own "+
			"(%q), mergeAccount (%q) to open and merge pull requests and reviewAccount (%q) to approve them, "+
			"each its own; with fewer a person merges", a.Person, a.Merger, a.Reviewer)
	}
	return "", ""
}

// PersonMergeFacts are what a person's merge of a Task's pull request is
// decided on.
type PersonMergeFacts struct {
	// Setting is model/settings.yaml's merge, "" for person.
	Setting string
	// Host is the GitProvider's provider, and Accounts the accounts
	// merge: rules names; both are read only under rules.
	Host     string
	Accounts MergeAccounts
	// Open means the pull request is open and not merged.
	Open bool
	// Head is the pull request's head.
	Head string
	// Comments are its issue's comments, and Rules the rules the markers
	// count by.
	Comments []HostComment
	Rules    ClaimRules
	// Checks is the state of the checks main requires on Head (BaseState).
	Checks string
	// Files are the paths the pull request changes, and Protected the
	// paths main protects.
	Files, Protected []string
}

// PersonMergeDecision is whether the merge goes, and why not.
type PersonMergeDecision struct {
	Merge  bool
	Reason string
	Says   string
}

// DecidePersonMerge decides a person's merge: the settings take it, the
// pull request is open, a counted approving verdict of a review run that
// came after the implement run whose done named the head is there from a
// session that isn't that run's holder, the checks main requires passed
// on the head, and no protected path changed.
func DecidePersonMerge(f PersonMergeFacts) PersonMergeDecision {
	refuse := func(reason, says string) PersonMergeDecision {
		return PersonMergeDecision{Reason: reason, Says: says}
	}
	if f.Setting == MergeRules {
		if reason, says := RulesMergeRefusal(f.Host, f.Accounts); reason != "" {
			return refuse(reason, says)
		}
	}
	switch {
	case f.Setting != "" && f.Setting != MergePerson && f.Setting != MergeRules:
		return refuse(ReasonUnknownMerge, fmt.Sprintf("merge: %q in model/settings.yaml is neither %s nor %s",
			f.Setting, MergePerson, MergeRules))
	case !f.Open:
		return refuse(ReasonPullNotOpen, "the pull request is not open")
	}
	if d, ok := verdictRefusal(f); !ok {
		return d
	}
	switch {
	case f.Checks != checkSuccess:
		return refuse(ReasonChecksNotGreen, fmt.Sprintf("the checks main requires are %s on %s, not passed",
			cmp.Or(f.Checks, "not reported"), short(f.Head)))
	}
	if touched := ProtectedTouched(f.Files, f.Protected); len(touched) > 0 {
		return refuse(ReasonProtectedPaths, "it changes protected paths: "+strings.Join(touched, ", ")+
			"; a Standard change goes through its own review")
	}
	return PersonMergeDecision{Merge: true, Says: "approved on its head with green checks"}
}

// verdictRefusal is the refusal of f's verdict, ok when an approving one
// counts.
func verdictRefusal(f PersonMergeFacts) (PersonMergeDecision, bool) {
	runs := runsOf(f.Comments, f.Rules)
	author := -1
	var holder Claim
	for i, r := range runs {
		if r.claim.Offer.Attrs[markerKeyRole] == RoleImplementer && r.done != nil && f.Head != "" &&
			doneCounts(*r.done, f.Head) && r.done.Attrs[markerKeyCommit] != "" {
			author, holder = i, r.claim
		}
	}
	approved := func(r runReplay) bool {
		return r.claim.Offer.Attrs[markerKeyRole] == RoleReviewer && r.done != nil &&
			r.done.Attrs[markerKeyVerdict] == VerdictApprove
	}
	own := false
	for _, r := range runs[author+1:] {
		if !approved(r) {
			continue
		}
		if author >= 0 && r.claim.Names(holder.Account, holder.Session) {
			own = true
			continue
		}
		if author >= 0 {
			return PersonMergeDecision{}, true
		}
	}
	switch {
	case own:
		return PersonMergeDecision{Reason: ReasonAuthorsVerdict, Says: fmt.Sprintf("the only approval is of "+
			"session %s, which wrote %s: a verdict is another session's", holder.Session, short(f.Head))}, false
	case author < 0 && slices.ContainsFunc(runs, approved):
		return PersonMergeDecision{Reason: ReasonVerdictOlderHead, Says: fmt.Sprintf("the approval is of an "+
			"earlier round, not of the head %s", short(f.Head))}, false
	}
	return PersonMergeDecision{Reason: ReasonNoVerdict, Says: fmt.Sprintf("no counted approving verdict on %s",
		short(f.Head))}, false
}

// runsOf is each counted offer's run among comments, in the host's order:
// the replay of its offer up to the next counted one.
func runsOf(comments []HostComment, rules ClaimRules) []runReplay {
	ordered := slices.Clone(comments)
	slices.SortStableFunc(ordered, func(a, b HostComment) int {
		return cmp.Or(a.Created.Compare(b.Created), cmp.Compare(a.ID, b.ID))
	})
	var starts []int
	for i, c := range ordered {
		if m, ok := ParseMarker(c); ok && m.Kind == MarkerOffer && rules.engineCounts(c.Author) {
			starts = append(starts, i)
		}
	}
	runs := make([]runReplay, 0, len(starts))
	for j, s := range starts {
		end := len(ordered)
		if j+1 < len(starts) {
			end = starts[j+1]
		}
		runs = append(runs, replayMarkers(ordered[s:end], rules))
	}
	return runs
}

// ProtectedTouched are the files that protected names: a path itself, a
// folder's (ending in "/") files, or a glob's matches (*, any run of
// characters).
func ProtectedTouched(files, protected []string) []string {
	var out []string
	for _, f := range files {
		if slices.ContainsFunc(protected, func(p string) bool {
			return f == p || strings.HasSuffix(p, "/") && strings.HasPrefix(f, p) || matchGlob(p, f)
		}) {
			out = append(out, f)
		}
	}
	return out
}

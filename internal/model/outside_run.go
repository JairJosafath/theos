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
	"strings"
)

// The operator's outside path (#308; docs/plans/external-agents.md, step 4):
// a Crew spot an external Agent fills is offered on the Task's issue, its
// account given write access to the Container's repository while a Crew
// names it, and every run said to lose what the sandbox gives.

// The reason words of what an outside spot loses, each a row of
// docs/plans/external-agents.md's loss table; NoFence, OwnModelCredential,
// NoCheckpoint and CostUnreported are no-cluster's words (LossNoFence...).
const (
	LossOwnCredential   = "OwnCredential" //nolint:gosec // a reason word
	LossOfferIsAComment = "OfferIsAComment"
)

// OutsideLoss is one thing the sandbox gives that an outside spot loses: its
// reason word and what is in its place.
type OutsideLoss struct {
	Reason string
	Says   string
}

// OutsideLosses are an outside spot's losses, in the loss table's order.
func OutsideLosses() []OutsideLoss {
	return []OutsideLoss{
		{LossNoFence, "no NetworkPolicy, ServiceAccount or deadline holds the agent: only its own runtime"},
		{LossOwnModelCredential, "the agent brings its own model credential"},
		{LossNoCheckpoint, "a run that dies leaves its commits on the branch for the next claim; a pause offers " +
			"nothing new and stops no run under way"},
		{LossCostUnreported, "each run counts in runsWithoutCost; the Crew's budget does not see it"},
		{LossOwnCredential, "the account's own token, with the scopes and the life its holder gives it: the " +
			"factory takes the access away, and cannot narrow or end the token"},
		{LossOfferIsAComment, "the work order is a comment on the issue, told from a look-alike only by its author"},
	}
}

// OutsideLossWords are the losses' reason words, comma-separated.
func OutsideLossWords() string {
	words := make([]string, 0, 6)
	for _, l := range OutsideLosses() {
		words = append(words, l.Reason)
	}
	return strings.Join(words, ", ")
}

// OutsideLossLine is the last line of every work order offered outside and
// of every pull request an outside run opened.
func OutsideLossLine() string {
	return "Outside the cluster: " + OutsideLossWords() + "."
}

// HarnessExternal is the harness an outside run is recorded with.
const HarnessExternal = "external"

// Reasons of an outside run and its account (decisions 3 and 7).
const (
	// ReasonWaitingForAgent is an offer no agent has claimed: it waits at
	// no cost, and after one lease's length needs a person.
	ReasonWaitingForAgent = "WaitingForAgent"
	// ReasonRunningOutside is a claimed outside run.
	ReasonRunningOutside = "RunningOutside"
	// ReasonDoneNotHead is a done whose commit is not the branch's head.
	ReasonDoneNotHead = "DoneNotHead"
	// ReasonWaitingForAccess is an outside run whose account's access the
	// Container's reconciler has not recorded yet.
	ReasonWaitingForAccess = "WaitingForAccess"
	// ReasonAccountNotInvited is an account given access that has not
	// accepted its invitation (GitHub).
	ReasonAccountNotInvited = "AccountNotInvited"
	// ReasonAccountIsOperators, ReasonAccountInUse, ReasonAccountAlreadyWrites
	// and ReasonAccountAdministers refuse an account, and no work is offered.
	ReasonAccountIsOperators   = "AccountIsOperators"
	ReasonAccountInUse         = "AccountInUse"
	ReasonAccountAlreadyWrites = "AccountAlreadyWrites"
	ReasonAccountAdministers   = "AccountAdministers"
	// ReasonAccountNotFound refuses an account the host does not have.
	ReasonAccountNotFound = "AccountNotFound"
	// ReasonOutsideAgents is the Crew's OutsideAgents condition while one of
	// its spots is filled outside.
	ReasonOutsideAgents = "OutsideAgents"
)

// OutsideAccount is an external Agent's account as the Container's
// reconciler judges it.
type OutsideAccount struct {
	Agent   string
	Account string
}

// AccountClaimed says why account, named by agent's spec.external.account,
// is one the factory may not give: the operator's own (AccountIsOperators),
// or a Container's bot or another external Agent's (AccountInUse; others
// are the accounts other Agents of the namespace name, by Agent). Empty for
// none. project is the Container's namespace, whose bots are
// AgentUsername's.
func AccountClaimed(a OutsideAccount, operator, project string, others []OutsideAccount) (reason, message string) {
	switch {
	case strings.EqualFold(a.Account, operator):
		return ReasonAccountIsOperators, fmt.Sprintf("Agent %s names account %s, the operator's own: no rule "+
			"of the host would bind it; give the agent an account of its own", a.Agent, a.Account)
	case FactoryAccount(a.Account, "", project):
		return ReasonAccountInUse, fmt.Sprintf("Agent %s names account %s, a Container's bot", a.Agent, a.Account)
	}
	for _, o := range others {
		if o.Agent != a.Agent && strings.EqualFold(o.Account, a.Account) {
			return ReasonAccountInUse, fmt.Sprintf("Agent %s names account %s, which Agent %s names too; one "+
				"account per external Agent", a.Agent, a.Account, o.Agent)
		}
	}
	return "", ""
}

// AccessRefused says why account, whose access to the repository the host
// reads as access (none, read, write or admin; any other word reads as
// admin), is refused: it administers the repository (AccountAdministers),
// or writes it some way the factory did not give, as through a team
// (AccountAlreadyWrites: only what the operator gave is its to take). given
// is whether the operator gave it write access already. Empty for none.
func AccessRefused(a OutsideAccount, access string, given bool) (reason, message string) {
	switch access {
	case "none", "read":
		return "", ""
	case "write":
		if given {
			return "", ""
		}
		return ReasonAccountAlreadyWrites, fmt.Sprintf("Agent %s names account %s, which writes the repository "+
			"already, some way the factory did not give: it could not take that access away", a.Agent, a.Account)
	}
	return ReasonAccountAdministers, fmt.Sprintf("Agent %s names account %s, which administers the repository: "+
		"no rule of the host would bind it", a.Agent, a.Account)
}

// OutsideAccessLeftMessage is the Event of an account whose access the
// operator could not take away when its Container went.
func OutsideAccessLeftMessage(account, repo, why string) string {
	return fmt.Sprintf("Left account %s's write access to %s: %s. Remove it on the Git host by hand.",
		account, repo, why)
}

// OutsideAgentsMessage is the Crew's OutsideAgents condition: the spots
// filled outside, and what each loses.
func OutsideAgentsMessage(spots []NamedSpot) string {
	parts := make([]string, 0, len(spots))
	for _, s := range spots {
		parts = append(parts, fmt.Sprintf("%s %s", s.Spot, s.Agent))
	}
	return fmt.Sprintf("Filled outside the cluster: %s. %s", strings.Join(parts, ", "), OutsideLossLine())
}

// OutsidePullLine is the pull request description's line of an outside run:
// the Agent, its account and its harness.
func OutsidePullLine(agent, account string) string {
	return fmt.Sprintf("Implemented outside the cluster by Agent %s, as account %s (harness %s).", agent, account,
		HarnessExternal)
}

// OutsideWaitMessage is the wait of an outside run, from what its markers
// say: unclaimed, claimed, or done with a commit that is not the head yet.
func OutsideWaitMessage(agent, account string, run MarkerRun) (reason, message string) {
	switch {
	case run.DoneWaits != "":
		return ReasonDoneNotHead, fmt.Sprintf("Agent %s's done names commit %s, which is not the branch's head "+
			"yet; waiting for its push", agent, run.DoneWaits)
	case run.Unclaimed:
		return ReasonWaitingForAgent, fmt.Sprintf("Offered to Agent %s (account %s) on the issue; waiting for "+
			"its claim", agent, account)
	}
	return ReasonRunningOutside, fmt.Sprintf("Agent %s (account %s) claimed the run outside the cluster, "+
		"session %s", agent, account, run.Claim.Session)
}

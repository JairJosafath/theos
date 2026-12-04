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

package v1beta1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// BriefSpec is an app idea in plain words, the follow-up prompts that steer
// it, and the Agents that plan and build it.
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.prompts) || size(oldSelf.prompts) == 0 || has(self.prompts)",message="prompts are append-only: an earlier prompt can't change or go"
// +kubebuilder:validation:XValidation:rule="(has(self.promptsRetired) ? self.promptsRetired : 0) >= (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)",message="promptsRetired only grows"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.prompts) ? (has(self.promptsRetired) ? self.promptsRetired : 0) <= (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0) : (((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) < 0 || (((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) <= size(oldSelf.prompts) && (has(self.prompts) ? size(self.prompts) : 0) >= size(oldSelf.prompts) - ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) && oldSelf.prompts.all(i, p, i < ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0)) || self.prompts[i - ((has(self.promptsRetired) ? self.promptsRetired : 0) - (has(oldSelf.promptsRetired) ? oldSelf.promptsRetired : 0))] == p)))",message="prompts are append-only: only the oldest can go, each counted in promptsRetired, and an earlier prompt can't change"
// +kubebuilder:validation:XValidation:rule="!has(self.pauseRuns) || !self.pauseRuns || (has(self.paused) && self.paused)",message="pauseRuns needs paused: a Brief pauses its running Tasks only while its work is paused"
type BriefSpec struct {
	// idea says in plain words what the app is for and who uses it. It can't
	// change; steer with prompts.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=4000
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="idea is immutable; add a prompt"
	// +required
	Idea string `json:"idea"`

	// prompts are follow-ups in plain words, oldest first. A prompt is only
	// ever appended: an earlier one can't change. At most 50 are listed: the
	// write that appends to a full list retires the oldest planned ones in
	// the same write, dropping them and counting them in promptsRetired. The
	// UI does it for the person; the operator never writes the spec.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=51
	// +kubebuilder:validation:XValidation:rule="size(self) <= 50",message="a Brief lists at most 50 prompts: in the write that appends, drop the oldest prompts rounds have planned (status.promptsPlanned counts them) and raise promptsRetired by as many"
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=2000
	// +optional
	Prompts []string `json:"prompts,omitempty"`

	// promptsRetired is how many of the oldest prompts were taken out of
	// prompts once planned; it only grows. The status counts every prompt
	// ever written, retired ones included, so prompts[i] is prompt number
	// promptsRetired+i+1.
	// +kubebuilder:validation:Minimum=0
	// +optional
	PromptsRetired int32 `json:"promptsRetired,omitempty"`

	// agents names the Agents the Brief works with.
	// +kubebuilder:default={}
	// +optional
	Agents BriefAgents `json:"agents,omitzero"`

	// gitProviderRef names the GitProvider that hosts the Brief's repository
	// and the repositories of the Containers it plans.
	// +kubebuilder:default={name: gitea}
	// +optional
	GitProviderRef LocalRef `json:"gitProviderRef,omitzero"`

	// releases name the Containers whose releases the person asks for, and the
	// GitHub repository each one's releases are published to. An entry turns
	// releases on for its Container and sets the publishReleases of the Crew
	// the Brief made for it; removing it leaves that Crew as it is.
	// +listType=map
	// +listMapKey=container
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.requests) || !has(a.requests.mode) || a.requests.mode == 'Off' || self.exists_one(b, has(b.requests) && has(b.requests.mode) && b.requests.mode != 'Off' && b.github.repository.lowerAscii() == a.github.repository.lowerAscii()))",message="at most one releases entry per GitHub repository may take requests: an issue is read once"
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.source) || self.all(b, b.container == a.container || !has(b.source) || b.github.repository.lowerAscii() != a.github.repository.lowerAscii() || !(a.source.path == '.' || b.source.path == '.' || a.source.path == b.source.path || a.source.path.startsWith(b.source.path + '/') || b.source.path.startsWith(a.source.path + '/'))))",message="two releases entries of one GitHub repository need source folders apart, neither inside the other"
	// +optional
	Releases []BriefRelease `json:"releases,omitempty"`

	// requestSources are trackers the Brief takes requests from, besides the
	// GitHub issues of a releases repository (docs/plans/done/requests-and-chat.md,
	// decisions 12 to 15): a Linear team or a Jira project, where an open item
	// with the entry's label is a request. Nothing reads them yet (step 10).
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.linear) || self.exists_one(b, has(b.linear) && b.linear.team.lowerAscii() == a.linear.team.lowerAscii()))",message="at most one request source per Linear team: an item is read once"
	// +kubebuilder:validation:XValidation:rule="self.all(a, !has(a.jira) || self.exists_one(b, has(b.jira) && (b.jira.site.lowerAscii() == a.jira.site.lowerAscii() || b.jira.cloudID.lowerAscii() == a.jira.cloudID.lowerAscii()) && b.jira.project.lowerAscii() == a.jira.project.lowerAscii()))",message="at most one request source per Jira site and project: an item is read once"
	// +optional
	RequestSources []BriefRequestSource `json:"requestSources,omitempty"`

	// autopilot says whether the Brief tends its failed issues by itself, in
	// tending rounds with no new prompt (docs/plans/done/brief-autopilot.md):
	// Off tends nothing; Ask decides them and lists each answer under
	// status.needsYou for a prompt to confirm; On applies them. Unset is the
	// operator's default, Ask.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +optional
	Autopilot string `json:"autopilot,omitempty"`

	// parallel is how many issues each Crew the Brief made works on at once,
	// set on those Crews every reconcile, earlier rounds' included
	// (docs/plans/done/brief-parallel.md). Unset is the operator's default, 3.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// paused stops the Brief's work in one step (docs/plans/done/upgrade-in-place.md):
	// while true, the Brief pauses every Crew it made, marking each with
	// factory.thopus.io/paused-by: brief, starts no new round (a new prompt waits)
	// and tends no failed issue; a planner Task already started runs to its
	// end. Set back to false, it unpauses only the Crews it marked, so a Crew
	// paused by hand stays paused. The Paused condition says what still runs.
	// +optional
	Paused bool `json:"paused,omitempty"`

	// pauseRuns, with paused, also pauses running Tasks at their next tool
	// boundary (docs/plans/self-hosting.md, step 12): the Brief sets pauseRuns
	// on the Crews it paused, as it does paused, and pauses its planner Task's
	// run. Unset, each paused run resumes where it stopped.
	// +optional
	PauseRuns bool `json:"pauseRuns,omitempty"`

	// releaseCadence is how often the apps' releases go out
	// (docs/plans/done/release-cadence.md): the Brief writes it onto every Crew it
	// made, every reconcile (a Crew it didn't make keeps its own), and under
	// Day or Week its rounds file every issue and taken suggestion of a
	// released app into the release in progress, so a day's work is one
	// release. every: Release keeps a release per round: fixes in the patch
	// release after the release in progress, other work in the next minor.
	// Unset is every: Day at 18:00 UTC.
	// +kubebuilder:default={every: Day}
	// +optional
	ReleaseCadence *ReleaseCadence `json:"releaseCadence,omitempty"`
}

// BriefRelease is where a Container's releases are published: the fields of a
// Crew's publishReleases, for the Crew the Brief made for the Container.
type BriefRelease struct {
	// container names the Container, a DNS label.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="container must be a DNS label: lowercase letters, digits and '-'"
	// +required
	Container string `json:"container"`

	// The GitHub repository, its token Secret in the Brief's namespace, and
	// the tag prefix, as in a Crew's publishReleases.
	CrewPublishReleases `json:",inline"`

	// requests says whether the Brief takes requests from the repository's
	// GitHub issues, and whose (docs/plans/done/brief-requests.md). Unset takes
	// none.
	// +optional
	Requests *BriefRequests `json:"requests,omitempty"`
}

// BriefRequests turns on requests from a releases repository's GitHub issues:
// an open issue whose author is in authors, or a member of one of teams,
// becomes input to a planning round, at once (On) or once a person accepts
// it (Ask). Every other issue is left alone.
// +kubebuilder:validation:XValidation:rule="(has(self.mode) && self.mode == 'Off') || (has(self.authors) && size(self.authors) > 0) || (has(self.teams) && size(self.teams) > 0)",message="requests need authors or teams unless mode is Off"
// +kubebuilder:validation:XValidation:rule="!has(self.accepted) || !has(self.declined) || !self.accepted.exists(n, n in self.declined)",message="an issue number can't be both accepted and declined"
type BriefRequests struct {
	// mode is Off (the default), which reads no issue; Ask, where a request
	// waits in status.needsYou until its number is in accepted; or On, which
	// lets each request through when first seen.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +kubebuilder:default=Off
	// +optional
	Mode string `json:"mode,omitempty"`

	// authors are the GitHub logins whose issues are requests.
	// +listType=set
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=39
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9](-?[A-Za-z0-9])*$`
	// +optional
	Authors []string `json:"authors,omitempty"`

	// teams are GitHub teams, org/slug, whose members' issues are requests.
	// The token then needs Organization members read.
	// +listType=set
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=140
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9](-?[A-Za-z0-9])*/[A-Za-z0-9][A-Za-z0-9_-]*$`
	// +optional
	Teams []string `json:"teams,omitempty"`

	// accepted are the numbers of the issues a person let through, in Ask.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Accepted []int32 `json:"accepted,omitempty"`

	// declined are the numbers of the issues a person turned down; the Brief
	// says so on each and closes it.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Declined []int32 `json:"declined,omitempty"`
}

// BriefRequestSource is a tracker a Brief takes requests from: exactly one of
// a Linear team and a Jira project, and a label. An open item of the team or
// project that carries the label is a request: the label is the door, so no
// authors or teams are offered (decision 13). The item becomes input to a
// planning round once a person accepts it (Ask), or at once (On).
// +kubebuilder:validation:XValidation:rule="has(self.linear) != has(self.jira)",message="a request source names exactly one of linear and jira"
// +kubebuilder:validation:XValidation:rule="!has(self.accepted) || !has(self.declined) || !self.accepted.exists(n, n in self.declined)",message="an item number can't be both accepted and declined"
type BriefRequestSource struct {
	// name names the source, a DNS label. A request from it is named
	// <name>:<key> in status.needsYou and status.roundRequests, such as
	// product:ENG-412.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:XValidation:rule="self.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="name must be a DNS label: lowercase letters, digits and '-'"
	// +required
	Name string `json:"name"`

	// linear is a Linear team and the label that makes its items requests.
	// +optional
	Linear *BriefLinearSource `json:"linear,omitempty"`

	// jira is a Jira Cloud project and the label that makes its items
	// requests.
	// +optional
	Jira *BriefJiraSource `json:"jira,omitempty"`

	// credentialsSecretRef names a Secret in the Brief's namespace that only
	// the operator reads: for Linear the key token, an API key; for Jira the
	// keys email and token, an Atlassian account's address and an API token
	// with the scopes read:jira-work, write:jira-work and read:jira-user.
	// +required
	CredentialsSecretRef LocalRef `json:"credentialsSecretRef"`

	// mode is Off, which reads no item; Ask (the default), where a request
	// waits in status.needsYou until its number is in accepted; or On, which
	// lets each request through when first seen, so whoever may label an
	// item puts its text before the planner.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +kubebuilder:default=Ask
	// +optional
	Mode string `json:"mode,omitempty"`

	// accepted are the numbers of the items a person let through, in Ask:
	// 412 for ENG-412.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Accepted []int32 `json:"accepted,omitempty"`

	// declined are the numbers of the items a person turned down; the Brief
	// says so on each and closes it.
	// +listType=set
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:Minimum=1
	// +optional
	Declined []int32 `json:"declined,omitempty"`
}

// BriefLinearSource is a Linear team and a label.
type BriefLinearSource struct {
	// team is the team's key, the prefix of its items' keys (ENG in ENG-412).
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_]+$`
	// +required
	Team string `json:"team"`

	// label is the name of the label that makes an item a request.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^\S(.*\S)?$`
	// +required
	Label string `json:"label"`
}

// BriefJiraSource is a Jira Cloud project and a label. A scoped API token
// calls Atlassian's gateway with the site's cloud ID, never the site itself,
// so the entry names both.
type BriefJiraSource struct {
	// site is the https address people open, such as
	// https://acme.atlassian.net, with no path; the factory's links point to it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:XValidation:rule="self.matches('^https://[A-Za-z0-9]([-A-Za-z0-9.]*[A-Za-z0-9])?(:[0-9]{1,5})?$')",message="site must be an https address with no path, such as https://acme.atlassian.net"
	// +required
	Site string `json:"site"`

	// cloudID is the site's ID at Atlassian, which a scoped token's address
	// holds: https://api.atlassian.com/ex/jira/<cloudID>.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=64
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9-]*$`
	// +required
	CloudID string `json:"cloudID"`

	// project is the project's key, the prefix of its items' keys (SHOP in
	// SHOP-412).
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z][A-Za-z0-9_]*$`
	// +required
	Project string `json:"project"`

	// label is the label that makes an item a request; a Jira label is one
	// word.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^\S+$`
	// +required
	Label string `json:"label"`

	// close says how the Brief closes an item, when the site's workflow or
	// resolutions differ from Jira's defaults.
	// +optional
	Close *BriefJiraClosing `json:"close,omitempty"`
}

// BriefJiraClosing is how a Brief closes a Jira item: as completed once its
// work is released, and as not planned once it is declined or skipped.
type BriefJiraClosing struct {
	// completed is how an item is closed as completed. Unset takes the first
	// transition the item offers into a status of category Done, with the
	// resolution Done where the transition asks for one.
	// +optional
	Completed *BriefJiraOutcome `json:"completed,omitempty"`

	// notPlanned is how an item is closed as not planned. Unset takes the
	// first transition the item offers into a status of category Done, with
	// the resolution Won't Do where the transition asks for one.
	// +optional
	NotPlanned *BriefJiraOutcome `json:"notPlanned,omitempty"`
}

// BriefJiraOutcome names the status a Jira item is moved to and the
// resolution it is given, as the site names them.
type BriefJiraOutcome struct {
	// status is the name of a status of category Done the item is moved to.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Status string `json:"status,omitempty"`

	// resolution is the name of the resolution sent, where the transition's
	// screen takes one.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Resolution string `json:"resolution,omitempty"`
}

// BriefAgents names the Agent for each role: the planner turns the Brief into
// the model, and each new Container's Crew gets the other three.
type BriefAgents struct {
	// planner names the Agent that plans each round.
	// +kubebuilder:default={name: planner}
	// +optional
	Planner LocalRef `json:"planner,omitzero"`

	// implementer names the Agent that implements the Crews' issues.
	// +kubebuilder:default={name: implementer}
	// +optional
	Implementer LocalRef `json:"implementer,omitzero"`

	// reviewer names the Agent that reviews the Crews' work.
	// +kubebuilder:default={name: reviewer}
	// +optional
	Reviewer LocalRef `json:"reviewer,omitzero"`

	// designer names the Agent that designs for the Crews.
	// +kubebuilder:default={name: designer}
	// +optional
	Designer LocalRef `json:"designer,omitzero"`
}

// BriefPhase says what a Brief is doing.
// +kubebuilder:validation:Enum=Pending;Planning;Applying;Planned;NeedsInput;Failed
type BriefPhase string

// Brief phases.
const (
	// BriefPending means no round has started yet.
	BriefPending BriefPhase = "Pending"
	// BriefPlanning means the planner works on a round.
	BriefPlanning BriefPhase = "Planning"
	// BriefApplying means the operator applies a round's plan.
	BriefApplying BriefPhase = "Applying"
	// BriefPlanned means the last round is applied and no prompt waits.
	BriefPlanned BriefPhase = "Planned"
	// BriefNeedsInput means the Brief waits for the person; the NeedsInput
	// condition says what and why.
	BriefNeedsInput BriefPhase = "NeedsInput"
	// BriefFailed means a round failed; the Planned condition says why.
	BriefFailed BriefPhase = "Failed"
)

// Brief condition types.
const (
	// ConditionPlanned is True when the last round's plan is applied.
	ConditionPlanned = "Planned"
	// ConditionNeedsInput is True while the Brief waits for the person.
	ConditionNeedsInput = "NeedsInput"
	// ConditionIssuesFailed is True while issues of the Brief's Containers are
	// handed back to the person, waiting for a prompt to say whether to try
	// them again.
	ConditionIssuesFailed = "IssuesFailed"
	// ConditionNeedsYou is True while status.needsYou lists something only
	// the person can decide; it says the first and how many more.
	ConditionNeedsYou = "NeedsYou"
	// ConditionPaused is True while spec.paused is; it names the Tasks still
	// running in the Brief's Crews and its planner Task.
	ConditionPaused = "Paused"
	// ConditionRequests is True while the Brief reads the issues of each
	// spec.releases repository that takes requests, and False, with the
	// reason, while one of them can't be read or answered.
	ConditionRequests = "Requests"
)

// BriefObject names an object a Brief created.
type BriefObject struct {
	// kind of the object, such as Container or Crew.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Kind string `json:"kind"`

	// name of the object.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Name string `json:"name"`
}

// BriefIssue is an issue a Brief filed.
type BriefIssue struct {
	// repository is the Container's repository, owner/name.
	// +kubebuilder:validation:MaxLength=140
	// +required
	Repository string `json:"repository"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// url is the issue's address.
	// +optional
	URL string `json:"url,omitempty"`

	// title of the issue.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// round is the Brief round that filed the issue.
	// +optional
	Round int32 `json:"round,omitempty"`

	// n is the issue's number in its round's plan, as in its marker.
	// +optional
	N int32 `json:"n,omitempty"`
}

// BriefSuggestion is a reviewer's suggestion waiting in the repository of a
// Container the Brief made, for the person to answer in a prompt.
type BriefSuggestion struct {
	// container is the Container whose repository has the suggestion.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Container string `json:"container"`

	// number of the suggestion's issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// title of the suggestion.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// url is the suggestion's address.
	// +optional
	URL string `json:"url,omitempty"`

	// criteria says the suggestion has acceptance criteria, so a prompt can
	// take it as it stands.
	// +optional
	Criteria bool `json:"criteria,omitempty"`
}

// BriefFailedIssue is an issue handed back to a person (status/needs-human) in
// the repository of a Container the Brief made, and why.
type BriefFailedIssue struct {
	// container is the Container whose repository has the issue.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Container string `json:"container"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// title of the issue.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	Title string `json:"title,omitempty"`

	// url is the issue's address.
	// +optional
	URL string `json:"url,omitempty"`

	// kind says why it was handed back: unclear (no acceptance criteria),
	// merged (a Task merged it already), exhausted (agents tried it as often
	// as a Crew does), failed (its last Task failed), blocked (its last
	// Task's agent said it can't start the issue yet, and why), person (a
	// person handed it back) or byHand (a kind/by-hand issue: criteria only a
	// person can do, which a plan may close but never retry).
	// +kubebuilder:validation:Enum=unclear;merged;exhausted;failed;blocked;person;byHand
	// +required
	Kind string `json:"kind"`

	// reason says why in a sentence, such as the failed Task's message.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Reason string `json:"reason,omitempty"`

	// tries is how many Tasks the issue has had.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Tries int32 `json:"tries,omitempty"`
}

// BriefHealing is an item the Brief watches and leaves alone for now, as it
// may heal by itself, and when the Brief acts if it hasn't.
type BriefHealing struct {
	// kind of the item: Issue, Task, Crew, Container or Request. A Request
	// is answered in spec.releases[].requests or spec.requestSources, and a
	// Container whose Standard files an update left out on the Container,
	// not by a prompt.
	// +kubebuilder:validation:Enum=Issue;Task;Crew;Container;Request
	// +required
	Kind string `json:"kind"`

	// name of the item; container#number for an issue, owner/name#number for
	// a request, or source:key for a request source's item.
	// +kubebuilder:validation:MaxLength=320
	// +required
	Name string `json:"name"`

	// reason says why it is left alone, in a sentence.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Reason string `json:"reason,omitempty"`

	// actsAt is when the Brief acts if it hasn't healed; unset when it acts
	// only once the item changes.
	// +optional
	ActsAt *metav1.Time `json:"actsAt,omitempty"`
}

// BriefNeedsYou is an item only the person can decide: the question, what the
// Brief would do and why. A prompt answers it.
type BriefNeedsYou struct {
	// kind of the item: Issue, Task, Crew, Container or Request. A Request
	// is answered in spec.releases[].requests or spec.requestSources, and a
	// Container whose Standard files an update left out on the Container,
	// not by a prompt.
	// +kubebuilder:validation:Enum=Issue;Task;Crew;Container;Request
	// +required
	Kind string `json:"kind"`

	// name of the item; container#number for an issue, owner/name#number for
	// a request, or source:key for a request source's item.
	// +kubebuilder:validation:MaxLength=320
	// +required
	Name string `json:"name"`

	// question says in one sentence what needs the person.
	// +kubebuilder:validation:MaxLength=1000
	// +required
	Question string `json:"question"`

	// recommend is what the Brief would do.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Recommend string `json:"recommend,omitempty"`

	// why the Brief would do it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// since when the item needs the person.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// BriefRequest is a GitHub issue of a releases repository, or an item of a
// spec.requestSources entry, taken as a request: its text as it was when let
// through, and how far it got. A GitHub issue names its repository; an item
// names its source and its key, and no repository.
// +kubebuilder:validation:XValidation:rule="has(self.repository) != has(self.source) && has(self.source) == has(self.key)",message="a request names either its repository, or its source and key"
type BriefRequest struct {
	// repository is owner/name on github.com, for a GitHub issue.
	// +kubebuilder:validation:MaxLength=140
	// +optional
	Repository string `json:"repository,omitempty"`

	// source is the name of the spec.requestSources entry the item is from.
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Source string `json:"source,omitempty"`

	// key is the item's key on its tracker, such as ENG-412.
	// +kubebuilder:validation:MaxLength=120
	// +optional
	Key string `json:"key,omitempty"`

	// number is the issue's number, or the digits of the item's key.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// author is the issue's author's GitHub login, or the display name of
	// whoever made the item, on one line; unset when the tracker names nobody.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Author string `json:"author,omitempty"`

	// title is the issue's title.
	// +kubebuilder:validation:MaxLength=256
	// +required
	Title string `json:"title"`

	// body is the issue's body when it was let through, cut at 4000
	// characters on a whole sentence; empty while it waits in Ask.
	// +kubebuilder:validation:MaxLength=4000
	// +optional
	Body string `json:"body,omitempty"`

	// url is the issue's page.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	URL string `json:"url,omitempty"`

	// stage is Waiting (for a person, in Ask), Accepted (for a round),
	// Planning, Planned, Skipped, Declined or Released.
	// +kubebuilder:validation:Enum=Waiting;Accepted;Planning;Planned;Skipped;Declined;Released
	// +required
	Stage string `json:"stage"`

	// round is the round that took it; 0 before one did.
	// +optional
	Round int32 `json:"round,omitempty"`

	// issues are the issues it became, container#number.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=320
	// +optional
	Issues []string `json:"issues,omitempty"`

	// release is the release its issues are filed in, such as v0.3.0.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Release string `json:"release,omitempty"`

	// why is the round's reason for skipping it.
	// +kubebuilder:validation:MaxLength=500
	// +optional
	Why string `json:"why,omitempty"`

	// shipped is where it went out, once Released: the published releases
	// that hold its issues, and the pages of those done in a Container that
	// publishes nowhere.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +optional
	Shipped []BriefRequestShipped `json:"shipped,omitempty"`

	// since is when the Brief first saw it.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`
}

// BriefRecommendation is what a round would do with a failed issue it asks
// the person about.
type BriefRecommendation struct {
	// answer is retry, close or wait.
	// +kubebuilder:validation:Enum=retry;close;wait
	// +required
	Answer string `json:"answer"`

	// why the round would do it.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// clarify is the clarification a retry would append to the issue's body.
	// +kubebuilder:validation:MaxLength=4000
	// +optional
	Clarify string `json:"clarify,omitempty"`
}

// BriefTendedIssue is a failed issue a round answered, as the Brief remembers
// it: it is not raised again until its tries grow or a wait lapses.
type BriefTendedIssue struct {
	// container is the Container whose repository has the issue.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Container string `json:"container"`

	// number of the issue in its repository.
	// +kubebuilder:validation:Minimum=1
	// +required
	Number int32 `json:"number"`

	// answer is retry, close, wait or ask.
	// +kubebuilder:validation:Enum=retry;close;wait;ask
	// +required
	Answer string `json:"answer"`

	// why the round answered so.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Why string `json:"why,omitempty"`

	// recommend is what an ask recommends.
	// +optional
	Recommend *BriefRecommendation `json:"recommend,omitempty"`

	// tries is how many Tasks the issue had when it was answered.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Tries int32 `json:"tries,omitempty"`

	// at is when it was answered.
	// +required
	At metav1.Time `json:"at"`

	// round is the round that answered it.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`
}

// BriefRequestsSettled are the answered numbers of one repository that do
// nothing more.
type BriefRequestsSettled struct {
	// repository is the GitHub repository, owner/name, as spec.releases
	// names it.
	// +kubebuilder:validation:MaxLength=140
	// +required
	Repository string `json:"repository"`

	// numbers are the issue numbers in its entry's accepted or declined whose
	// issues are closed, as the last read of the repository saw them.
	// +listType=set
	// +kubebuilder:validation:MaxItems=400
	// +optional
	Numbers []int32 `json:"numbers,omitempty"`
}

// BriefRequestSourceSettled are the answered numbers of one request source
// that do nothing more.
type BriefRequestSourceSettled struct {
	// source is the name of the spec.requestSources entry.
	// +kubebuilder:validation:MaxLength=63
	// +required
	Source string `json:"source"`

	// numbers are the item numbers in its entry's accepted or declined whose
	// items are closed, as the last read of the source saw them.
	// +listType=set
	// +kubebuilder:validation:MaxItems=400
	// +optional
	Numbers []int32 `json:"numbers,omitempty"`
}

// BriefRequestShipped is where a request's issues went out.
type BriefRequestShipped struct {
	// tag is the published release's version; empty for an issue done in a
	// Container that publishes nowhere.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Tag string `json:"tag,omitempty"`

	// url is the published release's page, or the issue's.
	// +kubebuilder:validation:MaxLength=300
	// +optional
	URL string `json:"url,omitempty"`
}

// BriefApp is a Container the Brief made, or one spec.releases names, and how
// its releases go: copied from the Crew, which holds every fact.
type BriefApp struct {
	// container names the Container.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Container string `json:"container"`

	// crew names the Container's Crew; empty while it has none.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	Crew string `json:"crew,omitempty"`

	// releases is On when the Crew tags releases, else Off.
	// +kubebuilder:validation:Enum=On;Off
	// +required
	Releases string `json:"releases"`

	// parallel is how many issues the Crew works on at once; 0 while it has
	// no Crew.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// publishTo is the GitHub repository, owner/name, the Crew publishes its
	// releases to; empty when it publishes none.
	// +kubebuilder:validation:MaxLength=140
	// +optional
	PublishTo string `json:"publishTo,omitempty"`

	// lastRelease is the Crew's latest release.
	// +optional
	LastRelease *BriefAppRelease `json:"lastRelease,omitempty"`

	// nextRelease is the release the Crew's next cut ships, under a cadence
	// of Day or Week, from its status.nextCut; unset while no release holds
	// work, or with every: Release.
	// +optional
	NextRelease *BriefAppNextRelease `json:"nextRelease,omitempty"`

	// message says in one plain sentence how the app's releases go.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Message string `json:"message,omitempty"`
}

// BriefAppNextRelease is an app's next release under its Crew's cadence.
type BriefAppNextRelease struct {
	// tag is the release the cut ships.
	// +required
	Tag string `json:"tag"`

	// time is when the cut is.
	// +required
	Time metav1.Time `json:"time"`

	// timeZone is the cadence's time zone, to say the time as the person set
	// it.
	// +optional
	TimeZone string `json:"timeZone,omitempty"`

	// merged is how many of its issues a Task merged so far.
	// +kubebuilder:validation:Minimum=0
	// +optional
	Merged int32 `json:"merged,omitempty"`
}

// BriefAppRelease is an app's latest release, from its Crew's status.lastRelease.
type BriefAppRelease struct {
	// tag is the release's version.
	// +required
	Tag string `json:"tag"`

	// url is the release's page on the Git host.
	// +optional
	URL string `json:"url,omitempty"`

	// time is when the Crew tagged the release.
	// +optional
	Time *metav1.Time `json:"time,omitempty"`

	// run is how the tag's CI runs went: Waiting, Running, Succeeded or Failed.
	// +optional
	Run string `json:"run,omitempty"`

	// publishState is how publishing the release went: Pending, Publishing,
	// Published or Failed; empty when the Crew publishes none.
	// +optional
	PublishState string `json:"publishState,omitempty"`

	// publishedURL is the published release.
	// +optional
	PublishedURL string `json:"publishedURL,omitempty"`

	// moduleState is how publishing the release's Go module went, the Crew's
	// status.lastRelease.goModule.state; empty when the Crew reports none.
	// +kubebuilder:validation:Enum=Published;NotGo;Invalid;Failed;Waiting;NotFetchable
	// +optional
	ModuleState string `json:"moduleState,omitempty"`

	// modulePath is the module path go.mod declares.
	// +optional
	ModulePath string `json:"modulePath,omitempty"`

	// moduleMessage says why the module isn't published, from the Crew.
	// +optional
	ModuleMessage string `json:"moduleMessage,omitempty"`
}

// BriefRound is one round of planning: the idea, or a batch of new prompts.
type BriefRound struct {
	// round is the round's number, from 1.
	// +kubebuilder:validation:Minimum=1
	// +required
	Round int32 `json:"round"`

	// summary says in a few words what the round did.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Summary string `json:"summary,omitempty"`

	// choices are what the planner chose, in plain words.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Choices []string `json:"choices,omitempty"`

	// unanswered are the reviewers' suggestions a prompt named that the round
	// couldn't answer, as the plan said (answer missing), in the operator's
	// words with what it found.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Unanswered []string `json:"unanswered,omitempty"`

	// costMilliUSD is what the round's planning cost, in thousandths of a
	// US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts the round's planner runs whose agent didn't report
	// what they cost; costMilliUSD leaves them out.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what the round's planner runs used, and how large the largest
	// session got.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`

	// outcome is how the round ended: Applied, PlannerNeedsInput or
	// RoundFailed; Tended for a tending round that applied.
	// +kubebuilder:validation:Enum=Applied;PlannerNeedsInput;RoundFailed;Tended
	// +optional
	Outcome string `json:"outcome,omitempty"`

	// needsInput is the planner's question, when the round asked for input.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	NeedsInput string `json:"needsInput,omitempty"`
}

// BriefStatus is what the Brief planned and made so far.
type BriefStatus struct {
	// phase is Pending, Planning, Applying, Planned, NeedsInput or Failed.
	// +optional
	Phase BriefPhase `json:"phase,omitempty"`

	// autopilot is the mode the Brief runs in, set every reconcile:
	// spec.autopilot, or the operator's default, Ask, when that is unset.
	// +kubebuilder:validation:Enum=Off;Ask;On
	// +optional
	Autopilot string `json:"autopilot,omitempty"`

	// round is the number of the round running now or last run; 0 before the
	// first.
	// +optional
	Round int32 `json:"round,omitempty"`

	// roundPrompts is how many of spec.prompts the running or last round took.
	// +optional
	RoundPrompts int32 `json:"roundPrompts,omitempty"`

	// roundRequests are the requests the running or last round took, by
	// owner/name#number, or source:key for a request source's item, as
	// roundPrompts counts its prompts.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=200
	// +optional
	RoundRequests []string `json:"roundRequests,omitempty"`

	// promptsPlanned is how many of spec.prompts the last applied round took;
	// the prompts after them wait for the next round.
	// +optional
	PromptsPlanned int32 `json:"promptsPlanned,omitempty"`

	// parallel is how many issues each Crew the Brief made works on at once,
	// as a prompt asked: the planner relays it in plan/parallel.yaml and the
	// round that applies it records it here. spec.parallel wins over it
	// (docs/plans/done/brief-parallel.md).
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=5
	// +optional
	Parallel int32 `json:"parallel,omitempty"`

	// parallelRound is the round whose prompt gave parallel.
	// +optional
	ParallelRound int32 `json:"parallelRound,omitempty"`

	// choices are what the planner chose in the last round, in plain words.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Choices []string `json:"choices,omitempty"`

	// created lists the objects the Brief made, over all rounds.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=500
	// +optional
	Created []BriefObject `json:"created,omitempty"`

	// issues lists the issues the Brief filed, over all rounds.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=500
	// +optional
	Issues []BriefIssue `json:"issues,omitempty"`

	// suggestions are the reviewers' suggestions waiting in the repositories
	// of the Containers the Brief made, oldest first; at most 50. A prompt
	// answers them: the operator takes the ones it says to take, ready for
	// the Crew, and closes the ones it says to skip.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Suggestions []BriefSuggestion `json:"suggestions,omitempty"`

	// suggestionsWaiting is how many reviewers' suggestions wait for an
	// answer, those past the 50 listed too.
	// +optional
	SuggestionsWaiting int32 `json:"suggestionsWaiting,omitempty"`

	// failed are the issues handed back to a person in the repositories of
	// the Containers the Brief made, by Container and number; at most 50. A
	// prompt says whether to try them again.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Failed []BriefFailedIssue `json:"failed,omitempty"`

	// failedWaiting is how many failed issues wait for an answer, those past
	// the 50 listed too.
	// +optional
	FailedWaiting int32 `json:"failedWaiting,omitempty"`

	// attention lists what the Brief made that it leaves alone for now, as
	// it may heal by itself, and when it acts if it hasn't; at most 100.
	// Empty while autopilot is Off.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=100
	// +optional
	Attention []BriefHealing `json:"attention,omitempty"`

	// needsYou lists what only the person can decide, oldest first, each
	// with what the Brief would do; at most 50. A prompt answers it. Empty
	// while autopilot is Off.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	NeedsYou []BriefNeedsYou `json:"needsYou,omitempty"`

	// needsYouWaiting is how many items need the person, those past the 50
	// listed too.
	// +optional
	NeedsYouWaiting int32 `json:"needsYouWaiting,omitempty"`

	// requests are the GitHub issues of spec.releases repositories and the
	// items of spec.requestSources taken as requests and still open, oldest
	// first; at most 50. A request leaves the list once it is closed on its
	// tracker.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Requests []BriefRequest `json:"requests,omitempty"`

	// requestsWaiting is how many requests are open, those past the 50
	// listed too.
	// +optional
	RequestsWaiting int32 `json:"requestsWaiting,omitempty"`

	// requestsSettled are, per repository that takes requests, the numbers
	// in its entry's accepted and declined whose issues are closed on GitHub
	// and no request has: they do nothing more, and may be dropped from the
	// spec, which keeps the lists under their cap. The UI drops them when it
	// answers a request.
	// +listType=map
	// +listMapKey=repository
	// +kubebuilder:validation:MaxItems=10
	// +optional
	RequestsSettled []BriefRequestsSettled `json:"requestsSettled,omitempty"`

	// requestSourcesSettled are, per spec.requestSources entry, the numbers in
	// its accepted and declined whose items are closed and no request has, as
	// requestsSettled are for a releases repository.
	// +listType=map
	// +listMapKey=source
	// +kubebuilder:validation:MaxItems=10
	// +optional
	RequestSourcesSettled []BriefRequestSourceSettled `json:"requestSourcesSettled,omitempty"`

	// tended are the failed issues rounds answered and the Brief remembers,
	// so it raises one again only when its tries grow or a wait lapses; at
	// most 50.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=50
	// +optional
	Tended []BriefTendedIssue `json:"tended,omitempty"`

	// tendRound is the last tending round: a round with no new prompt that
	// decides the failed issues.
	// +optional
	TendRound int32 `json:"tendRound,omitempty"`

	// lastTendTime is when the last tending round started.
	// +optional
	LastTendTime *metav1.Time `json:"lastTendTime,omitempty"`

	// apps has a line per Container the Brief made, then one per spec.releases
	// entry naming no Container it made: whether its releases are on, where
	// they are published, the latest one, and a sentence on how they go.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=100
	// +optional
	Apps []BriefApp `json:"apps,omitempty"`

	// history has an entry per round, oldest first; the newest 20 are kept.
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=20
	// +optional
	History []BriefRound `json:"history,omitempty"`

	// repositoryURL is the Brief's own repository, where every round's plan
	// is kept.
	// +optional
	RepositoryURL string `json:"repositoryURL,omitempty"`

	// costMilliUSD is what the Brief's planning cost over all rounds, in
	// thousandths of a US dollar.
	// +optional
	CostMilliUSD int64 `json:"costMilliUSD,omitempty"`

	// runsWithoutCost counts the planner runs, over all rounds, whose agent
	// didn't report what they cost; costMilliUSD leaves them out.
	// +optional
	RunsWithoutCost int32 `json:"runsWithoutCost,omitempty"`

	// tokens is what the planner runs used over all rounds, and how large the
	// largest session got.
	// +optional
	Tokens *TokenUsage `json:"tokens,omitempty"`

	// observedGeneration is the spec generation the status reflects.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions: Planned says whether the last round's plan is applied, and
	// why not. NeedsInput, while True, says in one sentence what the Brief
	// waits for from the person. NeedsYou, while True, says the first of
	// needsYou and how many more. Requests says whether the issues of the
	// repositories that take requests can be read.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=thopus
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=".status.phase"
// +kubebuilder:printcolumn:name="Round",type=integer,JSONPath=".status.round"
// +kubebuilder:printcolumn:name="Suggestions",type=integer,JSONPath=".status.suggestionsWaiting"
// +kubebuilder:printcolumn:name="Failed",type=integer,JSONPath=".status.failedWaiting"
// +kubebuilder:printcolumn:name="Needs you",type=integer,JSONPath=".status.needsYouWaiting"
// +kubebuilder:printcolumn:name="Releases",type=string,JSONPath=".status.apps[*].lastRelease.tag"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"
// A write that raises spec.promptsRetired may retire only prompts a round
// has planned: a prompt no round took would be lost (#859). The rule reads
// the stored status, so it holds on updates only; status writes leave the
// spec as it was and pass.
// +kubebuilder:validation:XValidation:rule="(has(self.spec.promptsRetired) ? self.spec.promptsRetired : 0) <= (has(oldSelf.spec.promptsRetired) ? oldSelf.spec.promptsRetired : 0) || (has(self.spec.promptsRetired) ? self.spec.promptsRetired : 0) <= (has(self.status) && has(self.status.promptsPlanned) ? self.status.promptsPlanned : 0)",message="promptsRetired can't pass status.promptsPlanned: retire only prompts a round has planned"

// Brief is an app idea in plain words and its follow-up prompts. A planner
// Agent turns each round (the idea, then each batch of new prompts) into the
// model, a Crew per new Container and the first issues, and says in plain
// words what it chose. Deleting a Brief keeps what it made.
type Brief struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec holds the idea, the prompts and the Agents
	// +required
	Spec BriefSpec `json:"spec"`

	// status defines the observed state of Brief
	// +optional
	Status BriefStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// BriefList contains a list of Brief
type BriefList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Brief `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Brief{}, &BriefList{})
		return nil
	})
}

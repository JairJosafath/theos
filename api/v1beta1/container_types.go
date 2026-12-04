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

// ContainerSpec defines the desired state of Container.
// +kubebuilder:validation:XValidation:rule="has(self.bundleRef) || has(self.frameworkRef) || (has(self.adopt) && self.adopt)",message="name a bundleRef or a frameworkRef; only a Container that adopts its repository needs neither"
// +kubebuilder:validation:XValidation:rule="!has(self.bundleRef) || !(has(self.frameworkRef) || has(self.standardRef) || has(self.computeRef) || has(self.deploymentRef))",message="bundleRef replaces frameworkRef, standardRef, computeRef and deploymentRef"
// +kubebuilder:validation:XValidation:rule="has(self.bundleRef) == has(oldSelf.bundleRef) && (!has(self.bundleRef) || self.bundleRef == oldSelf.bundleRef)",message="bundleRef is immutable"
// +kubebuilder:validation:XValidation:rule="(has(self.adopt) && self.adopt) == (has(oldSelf.adopt) && oldSelf.adopt)",message="adopt is immutable"
// +kubebuilder:validation:XValidation:rule="!(has(self.checkCommand) || has(self.checkContexts)) || (has(self.adopt) && self.adopt && !has(self.standardRef) && !has(self.bundleRef))",message="checkCommand and checkContexts are for a Container that adopts its repository with no Standard: a Standard brings its own check"
type ContainerSpec struct {
	// softwareSystemRef names the SoftwareSystem this Container belongs to. It can't change.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="softwareSystemRef is immutable"
	// +required
	SoftwareSystemRef LocalRef `json:"softwareSystemRef"`

	// displayName is a human-friendly name, such as "Orders API".
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description says what the application does.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// type is the shape of the application. Every catalog entry used must support it.
	// +required
	Type ContainerType `json:"type"`

	// gitProviderRef names the GitProvider that hosts the repository.
	// +required
	GitProviderRef LocalRef `json:"gitProviderRef"`

	// bundleRef names the Bundle catalog entry that picks the Framework,
	// Standard, Compute and Deployment together. It replaces the four refs
	// below: a Container names a bundle or its sides, never both. The operator
	// expands it until the scaffold and records the expansion in
	// status.bundle; from the scaffold on it reads status.bundle and never the
	// Bundle again. It can't change.
	// +optional
	BundleRef *LocalRef `json:"bundleRef,omitempty"`

	// frameworkRef names the Framework catalog entry: language, framework and
	// tooling. Set it, or bundleRef. A Container that adopts its repository
	// may name neither: nothing of a Framework is rendered into it.
	// +optional
	FrameworkRef LocalRef `json:"frameworkRef,omitzero"`

	// standardRef names the Standard catalog entry: coding rules, checks and CI. It
	// must list the Framework.
	// +optional
	StandardRef *LocalRef `json:"standardRef,omitempty"`

	// computeRef names the Compute catalog entry: resource sizing.
	// +optional
	ComputeRef *LocalRef `json:"computeRef,omitempty"`

	// deploymentRef names the Deployment catalog entry: how the application ships.
	// +optional
	DeploymentRef *LocalRef `json:"deploymentRef,omitempty"`

	// checks is when CI runs the application's full check: EveryChange runs it on
	// every pull request and push to main; BeforeRelease runs a light check on each
	// change and the full one on the commit a release will be tagged at. It takes
	// effect only when the Standard says it can (checksBeforeRelease); the
	// condition ChecksApplied says when it doesn't.
	// +kubebuilder:default=EveryChange
	// +optional
	Checks ChecksMode `json:"checks,omitempty"`

	// adopt says the Container takes over a repository that already has
	// commits instead of scaffolding a new one. The operator writes nothing:
	// it checks that main's .thopus.yaml names this project and Container
	// and that every file of the Container's Standard is there with the
	// content the Standard renders at its ref, then protects main and goes
	// Ready. An adopted Container is never scaffolded; an empty repository
	// fails NothingToAdopt. Set at creation and immutable.
	// +optional
	Adopt bool `json:"adopt,omitempty"`

	// checkCommand is the command that checks the repository of a Container
	// that adopts it with no Standard: the agent's workspace runs it after
	// the agent, and the agent is told to run it. Its words are split on
	// spaces and run as they are, with no shell. Unset, it is make check.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:XValidation:rule="!self.startsWith(' ') && !self.endsWith(' ')",message="checkCommand starts and ends with a word"
	// +optional
	CheckCommand string `json:"checkCommand,omitempty"`

	// checkContexts are the status checks the default branch of a Container
	// that adopts its repository with no Standard requires, as patterns in
	// which * stands for any run of characters: "ci / test*" is the job test
	// of the workflow ci on every event. The operator protects main with
	// them once main's head reports a check for each (the condition
	// Protected says when it doesn't), and agents work on the repository
	// only then. Unset, they are the CI system's own: check*.
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=255
	// +optional
	CheckContexts []string `json:"checkContexts,omitempty"`

	// operations is what the application promises whatever tier runs it: how
	// long its backups are kept and where they are copied, its recovery
	// objectives and who its alarms tell. The tier itself is the deploy
	// target's, never the Container's. A field left out takes the factory's
	// default. A change after the scaffold reaches the repository's
	// infra/operations.ts through a pull request the operator opens and
	// merges, as a Standard bump does; the condition OperationsApplied says
	// where it stands.
	// +optional
	Operations *OperationsSpec `json:"operations,omitempty"`

	// license is the SPDX id of the license the repository is scaffolded
	// with, over the Project's spec.license: the operator writes its text as
	// LICENSE. It is read at scaffold only: changing it later rewrites
	// nothing, and a Container already scaffolded gets its license by a
	// commit. With neither set, the repository gets no LICENSE.
	// +optional
	License License `json:"license,omitempty"`

	// deploy names the DeployTargets each release of the Container's Crew
	// ships to, in order. The operator ships the newest release whose runs
	// succeeded, or an entry's pinned version, through the target's tool, and
	// reports it in status.deploys and the condition Deployed. The list may
	// change at any time and never scaffolds again; removing an entry stops
	// shipping there and leaves what runs there alone.
	// +kubebuilder:validation:MaxItems=5
	// +kubebuilder:validation:XValidation:rule="[0, 1, 2, 3, 4].all(i, i >= self.size() || !has(self[i].after) || [0, 1, 2, 3, 4].exists(j, j < i && self[j].target == self[i].after))",message="after must name an entry earlier in deploy"
	// +listType=map
	// +listMapKey=target
	// +optional
	Deploy []ContainerDeploy `json:"deploy,omitempty"`
}

// ContainerDeploy is one place a Container's releases ship to.
type ContainerDeploy struct {
	// target names the DeployTarget, in the Container's namespace.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +required
	Target string `json:"target"`

	// after names an earlier entry's target: a version ships here only once
	// that entry runs it, healthy where its target reads health.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	// +optional
	After string `json:"after,omitempty"`

	// version pins a release tag; empty follows the newest release whose runs
	// succeeded. Pinning an older tag rolls back.
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._+-]*$`
	// +optional
	Version string `json:"version,omitempty"`

	// approved is the version a person let in. Where the target needs
	// approval, a version ships only when approved names it.
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._+-]*$`
	// +optional
	Approved string `json:"approved,omitempty"`
}

// ContainerImageStatus is a release's image in the owner's container registry.
type ContainerImageStatus struct {
	// tag is the release's tag, the image's tag.
	// +required
	Tag string `json:"tag"`

	// repository is the image's repository, <host>/<owner>/<repository>.
	// +optional
	Repository string `json:"repository,omitempty"`

	// digest is the image index's digest; "" when there is no archive or it is
	// invalid.
	// +optional
	Digest string `json:"digest,omitempty"`

	// platforms are the platforms the image runs on, attestations left out.
	// +listType=atomic
	// +optional
	Platforms []string `json:"platforms,omitempty"`

	// state is Pushing while the operator pushes the archive, Published once
	// the registry has the image under the tag, NoImage when the release has
	// no image archive, Invalid when its archive can't be pushed, TagTaken
	// when the tag names another digest, and Failed while the Git host can't
	// be reached, tried again each poll.
	// +kubebuilder:validation:Enum=Pushing;Published;NoImage;Invalid;TagTaken;Failed
	// +required
	State string `json:"state"`

	// message says the state for a person.
	// +optional
	Message string `json:"message,omitempty"`

	// publishedTime is when the operator found the image pushed.
	// +optional
	PublishedTime *metav1.Time `json:"publishedTime,omitempty"`
}

// ContainerDeployStatus is what runs at one of a Container's targets.
type ContainerDeployStatus struct {
	// target is the entry's DeployTarget.
	// +required
	Target string `json:"target"`

	// version is the version running there, as its tool last reported.
	// +optional
	Version string `json:"version,omitempty"`

	// wantedVersion is the version the entry should run: its pin, else the
	// newest release.
	// +optional
	WantedVersion string `json:"wantedVersion,omitempty"`

	// phase is Waiting while the wanted version is held, Deploying while the
	// target's tool ships it, Deployed once it runs, and Failed when the tool
	// or the call failed.
	// +kubebuilder:validation:Enum=Waiting;Deploying;Deployed;Failed
	// +required
	Phase string `json:"phase"`

	// health is what the target's tool reports of what runs there.
	// +kubebuilder:validation:Enum=Healthy;Progressing;Degraded;Unknown
	// +optional
	Health string `json:"health,omitempty"`

	// url is where the app, or its release, answers, when the tool knows it.
	// +optional
	URL string `json:"url,omitempty"`

	// image is the app's image as the target holds it, host/repository@digest,
	// when the target copies the release's image: a github target with a
	// packagesToken copies it to GHCR.
	// +optional
	Image string `json:"image,omitempty"`

	// reason says why the entry is in its phase, in CamelCase.
	// +optional
	Reason string `json:"reason,omitempty"`

	// message says it for a person.
	// +optional
	Message string `json:"message,omitempty"`

	// since is when the phase, reason or wanted version last changed.
	// +optional
	Since *metav1.Time `json:"since,omitempty"`

	// issue is the last bug the operator filed in the Container's repository
	// for this entry: a Degraded health or a failed deploy of a version. It
	// stays through a recovery, so the same state of the same version files
	// once.
	// +optional
	Issue *ContainerDeployIssue `json:"issue,omitempty"`
}

// ContainerDeployIssue is a bug the operator filed for a deploy entry.
type ContainerDeployIssue struct {
	// number is the issue's number in the Container's repository.
	// +required
	Number int32 `json:"number"`

	// version is the version the bug is about.
	// +required
	Version string `json:"version"`

	// state is Degraded or Failed.
	// +kubebuilder:validation:Enum=Degraded;Failed
	// +required
	State string `json:"state"`

	// url is the issue's address on the Git host.
	// +optional
	URL string `json:"url,omitempty"`
}

// OperationsSpec is what a Container promises in any tier. Every field is
// optional: the factory fills in the defaults when it renders the block, and
// never writes them back here.
type OperationsSpec struct {
	// backups says how long backups are kept and where they are copied.
	// +optional
	Backups *OperationsBackups `json:"backups,omitempty"`

	// recovery states the recovery objectives the runbook, the alarms and the
	// checks are written to.
	// +optional
	Recovery *OperationsRecovery `json:"recovery,omitempty"`

	// alerts says who the alarms tell by default.
	// +optional
	Alerts *OperationsAlerts `json:"alerts,omitempty"`
}

// OperationsBackups is a Container's backup choices.
type OperationsBackups struct {
	// retentionDays is how many days daily backups are kept in production; 0
	// means point-in-time recovery only. Left out, 35.
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=3650
	// +optional
	RetentionDays *int32 `json:"retentionDays,omitempty"`

	// copyToRegion is a second AWS region the backups are copied to, such as
	// eu-west-1; empty means none.
	// +kubebuilder:validation:MaxLength=32
	// +kubebuilder:validation:Pattern=`^([a-z]{2}(-[a-z]+)+-[0-9]+)?$`
	// +optional
	CopyToRegion string `json:"copyToRegion,omitempty"`
}

// OperationsRecovery is a Container's recovery objectives, each a number of
// minutes (m), hours (h) or days (d).
type OperationsRecovery struct {
	// rpo is the recovery point objective: how much data a recovery may lose.
	// Left out, 1h.
	// +kubebuilder:validation:MaxLength=16
	// +kubebuilder:validation:Pattern=`^[0-9]+(m|h|d)$`
	// +optional
	RPO string `json:"rpo,omitempty"`

	// rto is the recovery time objective: how long a recovery may take. Left
	// out, 4h.
	// +kubebuilder:validation:MaxLength=16
	// +kubebuilder:validation:Pattern=`^[0-9]+(m|h|d)$`
	// +optional
	RTO string `json:"rto,omitempty"`
}

// OperationsAlerts is who a Container's alarms tell.
type OperationsAlerts struct {
	// email is the address the alarms tell by default; a deploy target
	// overrides it per environment. Empty means nobody is told.
	// +kubebuilder:validation:MaxLength=254
	// +kubebuilder:validation:Pattern=`^([^@\s]+@[^@\s]+)?$`
	// +optional
	Email string `json:"email,omitempty"`
}

// ChecksMode is when a Container's CI runs its full check.
// +kubebuilder:validation:Enum=EveryChange;BeforeRelease
type ChecksMode string

// Checks modes.
const (
	ChecksEveryChange   ChecksMode = "EveryChange"
	ChecksBeforeRelease ChecksMode = "BeforeRelease"
)

// ContainerPhase is a one-word summary of where the Container is in scaffolding.
// +kubebuilder:validation:Enum=Pending;Scaffolding;Ready;Failed
type ContainerPhase string

// Container phases.
const (
	ContainerPending     ContainerPhase = "Pending"
	ContainerScaffolding ContainerPhase = "Scaffolding"
	ContainerReady       ContainerPhase = "Ready"
	ContainerFailed      ContainerPhase = "Failed"
)

// AppliedConnector is what one Relationship added to a scaffold.
type AppliedConnector struct {
	// relationship is the Relationship's name.
	// +required
	Relationship string `json:"relationship"`

	// dataStore is the DataStore the Relationship pointed at.
	// +required
	DataStore string `json:"dataStore"`

	// connector is the DataStore's Connector that was applied.
	// +required
	Connector string `json:"connector"`
}

// ContainerStandardStatus says which ref of its Standard the Container's
// Standard files are at, and the update in flight.
type ContainerStandardStatus struct {
	// name is the Standard's name.
	// +required
	Name string `json:"name"`

	// ref is the Standard's template ref the repository's Standard files are at:
	// the scaffold's, then each merged update's.
	// +required
	Ref string `json:"ref"`

	// checks is when the repository's CI runs the full check, as its Standard
	// files were last rendered: the scaffold's, then each merged update's. Empty
	// reads as EveryChange.
	// +optional
	Checks ChecksMode `json:"checks,omitempty"`

	// ciImages are the toolchain images the repository's GitHub check falls
	// back to, as its Standard files were last rendered: the scaffold's, then
	// each merged update's. A Standard update renders the files they are at
	// with them and the files it brings with the operator's own, so only a
	// change of the Standard's ref or of the checks moves them, never an
	// operator release alone. Unset, in a status written before they were
	// kept, reads as the images of release 0.32.0 on ghcr.io/jairjosafath/thopus.
	// +optional
	CIImages *CIImages `json:"ciImages,omitempty"`

	// leftOut are the paths of behind, kept for what reads them.
	// +listType=atomic
	// +optional
	LeftOut []string `json:"leftOut,omitempty"`

	// behind are the Standard's files an update left out, because the
	// repository had changed them in lines the Standard changed too, each with
	// the ref its repository copy was last brought to. Each later update merges
	// them against that ref; they stay until it brings them up to date or a
	// person settles them.
	// +listType=map
	// +listMapKey=path
	// +optional
	Behind []StandardFile `json:"behind,omitempty"`

	// kept are the Standard's files a person chose to keep as the repository
	// has them, each with the ref it was kept at.
	// +listType=map
	// +listMapKey=path
	// +optional
	Kept []StandardFile `json:"kept,omitempty"`

	// update is the Standard update in flight, or the last one, stopped.
	// +optional
	Update *StandardUpdateStatus `json:"update,omitempty"`

	// failureIssue is the issue the operator filed for the Crew when an
	// update's CI failed, once per target ref: a newer ref files its own.
	// +optional
	FailureIssue *StandardFailureIssue `json:"failureIssue,omitempty"`
}

// StandardAdoptionStatus is the pull request that brings a Standard's files
// into a repository a Container adopted without them. A person merges or
// closes it; the operator never merges it.
type StandardAdoptionStatus struct {
	// name is the Standard the pull request brings. The Container may name
	// another one since: the adoption of a Standard it no longer names is
	// closed. Empty, in a status written before the name was kept, reads as
	// the Standard the Container names.
	// +optional
	Name string `json:"name,omitempty"`

	// ref is the Standard's template ref the pull request brings the files at.
	// +required
	Ref string `json:"ref"`

	// checks is when CI runs the full check as the pull request renders the
	// files. Empty reads as EveryChange.
	// +optional
	Checks ChecksMode `json:"checks,omitempty"`

	// ciImages are the toolchain images the pull request renders the files'
	// GitHub check with; main is compared with that render once it merges, and
	// status.standard records them. Unset, in a status written before they
	// were kept, reads as status.standard.ciImages's unset.
	// +optional
	CIImages *CIImages `json:"ciImages,omitempty"`

	// branch is the pull request's branch.
	// +optional
	Branch string `json:"branch,omitempty"`

	// commit is the commit the operator pushed to the branch.
	// +optional
	Commit string `json:"commit,omitempty"`

	// base is the head of main the pull request was planned from; once the
	// adoption stopped, the head main's files were last compared at.
	// +optional
	Base string `json:"base,omitempty"`

	// pullRequest is the pull request's number.
	// +optional
	PullRequest int32 `json:"pullRequest,omitempty"`

	// pullRequestURL is the pull request's address.
	// +optional
	PullRequestURL string `json:"pullRequestURL,omitempty"`

	// paths are the Standard's files the pull request writes: the ones main
	// didn't hold as the Standard renders them.
	// +listType=atomic
	// +optional
	Paths []string `json:"paths,omitempty"`

	// stopped is why the adoption stopped, or empty while the pull request is
	// open: UpdateClosed when a person closed it, StandardFilesDiffer when it
	// merged and main holds a file the Standard protects with other content.
	// +optional
	Stopped string `json:"stopped,omitempty"`
}

// StandardFailureIssue is the issue filed in the Container's repository when
// the update to a ref of its Standard failed CI.
type StandardFailureIssue struct {
	// ref is the Standard's template ref the failed update targets.
	// +required
	Ref string `json:"ref"`

	// number is the issue's number in the Container's repository.
	// +required
	Number int32 `json:"number"`

	// url is the issue's address.
	// +optional
	URL string `json:"url,omitempty"`
}

// StandardFile is one of a Standard's files in the repository, at a ref of the
// Standard.
type StandardFile struct {
	// path is the file's path in the repository.
	// +required
	Path string `json:"path"`

	// ref is the Standard's template ref the file was last brought to, or
	// kept at.
	// +required
	Ref string `json:"ref"`

	// pullRequestURL is the address of the update's pull request that last
	// left the file out, when one did.
	// +optional
	PullRequestURL string `json:"pullRequestURL,omitempty"`

	// ciImages are, for a file behind, the toolchain images its copy was last
	// rendered with at ref: status.standard.ciImages when an update first left
	// it out. Each later update merges it against ref rendered with them.
	// Unset, in a status written before they were kept, reads as
	// status.standard.ciImages's unset. For a kept file, they are the images
	// of the copy kept, which later updates merge it against at ref (#287);
	// unset, it is merged against status.standard's ref and images.
	// +optional
	CIImages *CIImages `json:"ciImages,omitempty"`

	// change is, for a file behind, what the Standard changed in it from ref
	// to the Standard's ref the files are at, as a unified diff, and the
	// repository's lines taking the Standard's version would drop, as they
	// were when the update that left it out was planned. It is cut at 4 KiB,
	// and only the first 16 files behind carry it; the rest say so.
	// +kubebuilder:validation:MaxLength=4096
	// +optional
	Change string `json:"change,omitempty"`
}

// CIImages are the toolchain images a Standard's GitHub check falls back to
// when the repository's Actions variable (THOPUS_CI_IMAGE_GO or
// THOPUS_CI_IMAGE_BASE) names none, as the operator rendered them (#284).
type CIImages struct {
	// go is the image of the Standards on the go toolchain.
	// +optional
	Go string `json:"go,omitempty"`

	// base is the image of the Standards on the base toolchain.
	// +optional
	Base string `json:"base,omitempty"`
}

// StandardUpdateStatus is one Standard update: a pull request the operator
// opened to bring the Standard's files to another ref, or, when take is set, to
// take the Standard's version at its ref of the files behind.
type StandardUpdateStatus struct {
	// ref is the Standard's template ref the update brings the files to.
	// +required
	Ref string `json:"ref"`

	// take says the pull request takes the Standard's version at ref of the
	// files behind, as a person answered with the standard-take annotation.
	// +optional
	Take bool `json:"take,omitempty"`

	// checks is when CI runs the full check once the update merges. Empty reads
	// as EveryChange.
	// +optional
	Checks ChecksMode `json:"checks,omitempty"`

	// ciImages are the toolchain images the update renders the files it brings
	// with: the operator's when it was planned, or, for a take,
	// status.standard.ciImages. status.standard records them once it merges.
	// Unset, in a status written before they were kept, reads as
	// status.standard.ciImages's unset.
	// +optional
	CIImages *CIImages `json:"ciImages,omitempty"`

	// branch is the update's branch, and commit the one commit on it.
	// +optional
	Branch string `json:"branch,omitempty"`

	// +optional
	Commit string `json:"commit,omitempty"`

	// base is main's head the update was planned from. An update whose CI
	// failed is planned again once main is no longer at it.
	// +optional
	Base string `json:"base,omitempty"`

	// pullRequest is the number of the update's pull request, and pullRequestURL
	// its address.
	// +optional
	PullRequest int32 `json:"pullRequest,omitempty"`

	// +optional
	PullRequestURL string `json:"pullRequestURL,omitempty"`

	// paths are the files the update writes or removes.
	// +listType=atomic
	// +optional
	Paths []string `json:"paths,omitempty"`

	// merged are the paths the update writes that the repository changed too
	// since the Standard's files were last rendered, in other lines: the update
	// writes the two changes merged.
	// +listType=atomic
	// +optional
	Merged []string `json:"merged,omitempty"`

	// leftOut are the files the update leaves out, because the repository
	// changed them since the Standard's files were last rendered in ways that
	// don't merge with the Standard's changes.
	// +listType=atomic
	// +optional
	LeftOut []string `json:"leftOut,omitempty"`

	// behind are the files behind once the update merges, each with the ref
	// its copy is at and the Standard's change to it; status.standard.behind
	// takes them when it merges.
	// +listType=map
	// +listMapKey=path
	// +optional
	Behind []StandardFile `json:"behind,omitempty"`

	// stopped is why the update stopped without merging, such as UpdateClosed;
	// a stopped update waits for the Standard's ref or the Container's effective
	// checks to change, except NoLightCheck, which is planned again every pass.
	// +optional
	Stopped string `json:"stopped,omitempty"`
	// dropping is why the operator closes the update's pull request to plan it
	// again, such as main moving after its CI failed. It is recorded before the
	// pull request is closed, so a pass cut short after the close finishes the
	// drop and plans the update again, instead of reading the operator's own
	// close as a person's.
	// +optional
	Dropping string `json:"dropping,omitempty"`
}

// OperationsUpdateStatus is one operations update: a pull request the operator
// opened that renders infra/operations.ts again from spec.operations, and
// nothing else.
type OperationsUpdateStatus struct {
	// operations is the block the pull request renders, every field set as
	// status.operations records it.
	// +required
	Operations *OperationsSpec `json:"operations"`

	// branch is the update's branch, and commit the one commit on it.
	// +optional
	Branch string `json:"branch,omitempty"`

	// +optional
	Commit string `json:"commit,omitempty"`

	// pullRequest is the number of the update's pull request, and pullRequestURL
	// its address. Both are empty when main already held the file as the block
	// renders it.
	// +optional
	PullRequest int32 `json:"pullRequest,omitempty"`

	// +optional
	PullRequestURL string `json:"pullRequestURL,omitempty"`

	// stopped is why the update stopped without merging, such as UpdateClosed,
	// UpdateRefused or Failed; a stopped update waits for spec.operations to
	// change again.
	// +optional
	Stopped string `json:"stopped,omitempty"`

	// mergeCommit is the commit on main that holds the block: the one the
	// pull request's merge made, or main's head when main already held it.
	// It is set once the update merged.
	// +optional
	MergeCommit string `json:"mergeCommit,omitempty"`
}

// ContainerBundleStatus names the Bundle a Container named and the catalog
// entries it expanded to. The pinned refs are in scaffoldedFrom.
type ContainerBundleStatus struct {
	// name is the Bundle's name.
	// +required
	Name string `json:"name"`

	// framework names the Framework the bundle picked.
	// +required
	Framework string `json:"framework"`

	// standard names the Standard the bundle picked, if any.
	// +optional
	Standard string `json:"standard,omitempty"`

	// compute names the Compute the bundle picked, if any.
	// +optional
	Compute string `json:"compute,omitempty"`

	// deployment names the Deployment the bundle picked, if any.
	// +optional
	Deployment string `json:"deployment,omitempty"`
}

// ContainerStatus defines the observed state of Container.
type ContainerStatus struct {
	// phase is Pending, Scaffolding, then Ready or Failed.
	// +optional
	Phase ContainerPhase `json:"phase,omitempty"`

	// repositoryURL is the web address of the scaffolded repository.
	// +optional
	RepositoryURL string `json:"repositoryURL,omitempty"`

	// bundle is what spec.bundleRef expanded to, by entry name: afresh at each
	// reconcile until the scaffold, then kept as the scaffold used it. Only a
	// Container that names a bundle has it.
	// +optional
	Bundle *ContainerBundleStatus `json:"bundle,omitempty"`

	// scaffoldedFrom lists the templates used, as name@ref, in layer order.
	// +listType=atomic
	// +optional
	ScaffoldedFrom []string `json:"scaffoldedFrom,omitempty"`

	// scaffoldedDomains names the Domains the scaffold wrote under
	// docs/agents/domain/, sorted; DomainsApplied compares the system's Domains
	// with them, and a Standard update renders with them. An adopted Container
	// has none.
	// +listType=set
	// +optional
	ScaffoldedDomains []string `json:"scaffoldedDomains,omitempty"`

	// appliedRelationships lists the Relationships whose Connectors were part of the scaffold.
	// +listType=set
	// +optional
	AppliedRelationships []string `json:"appliedRelationships,omitempty"`

	// appliedConnectors records, for each applied Relationship, the DataStore it
	// pointed at and the Connector that went into the scaffold. A Container
	// scaffolded before this was kept has only appliedRelationships.
	// +listType=map
	// +listMapKey=relationship
	// +optional
	AppliedConnectors []AppliedConnector `json:"appliedConnectors,omitempty"`

	// checks is the latest CI result on the default branch. Only Containers with a
	// Standard have checks.
	// +optional
	Checks *CheckStatus `json:"checks,omitempty"`

	// standard says which ref of its Standard the repository's Standard files are
	// at, and the update in flight. Only a Ready Container with a Standard that
	// was part of its scaffold has it.
	// +optional
	Standard *ContainerStandardStatus `json:"standard,omitempty"`

	// standardAdoption is the pull request that brings the Standard's files
	// into a repository the Container adopted without them, open or stopped.
	// Only a Container that adopts its repository has it, until main holds
	// the files and standard records them.
	// +optional
	StandardAdoption *StandardAdoptionStatus `json:"standardAdoption,omitempty"`

	// operations is the operations block the repository's
	// infra/operations.ts was last rendered with, its defaults filled in: at
	// the scaffold, then by each operations update that merged.
	// OperationsApplied compares spec.operations to it. A Container scaffolded
	// before this was kept has none.
	// +optional
	Operations *OperationsSpec `json:"operations,omitempty"`

	// operationsUpdate is the pull request the operator opened to render
	// infra/operations.ts again from a changed spec.operations: in flight,
	// stopped, or merged. A merged one stays, naming the commit it made, until
	// the next change replaces it.
	// +optional
	OperationsUpdate *OperationsUpdateStatus `json:"operationsUpdate,omitempty"`

	// newestRelease is the newest release of the Container's Crews whose runs
	// succeeded, kept while a newer release's runs haven't: the version an
	// unpinned spec.deploy entry follows.
	// +optional
	NewestRelease string `json:"newestRelease,omitempty"`

	// image is newestRelease's image in the owner's container registry on the
	// Git host. Only a Container whose Deployment builds an image has it, once
	// a release has succeeded its runs.
	// +optional
	Image *ContainerImageStatus `json:"image,omitempty"`

	// deploys is what runs at each of spec.deploy's targets, in its order.
	// +listType=map
	// +listMapKey=target
	// +optional
	Deploys []ContainerDeployStatus `json:"deploys,omitempty"`

	// outsideAccounts are the Git accounts of the external Agents its Crews
	// name, each with the write access the operator gave it on the
	// repository, waits for, or refused (docs/plans/external-agents.md,
	// decisions 7 and 13). The Container's reconciler alone writes it: an
	// account is listed before its access is given and dropped after it is
	// taken away, and the Container holds a finalizer while one it gave is
	// listed.
	// +listType=map
	// +listMapKey=agent
	// +kubebuilder:validation:MaxItems=64
	// +optional
	OutsideAccounts []ContainerOutsideAccount `json:"outsideAccounts,omitempty"`

	// activeSessions is the number of Active Sessions on this Container.
	// +optional
	ActiveSessions int32 `json:"activeSessions"`

	// observedGeneration is the spec generation the status reflects.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// conditions: ReferencesResolved, ChoicesValid, RepositoryCreated, Scaffolded
	// and, for a Container with a Standard, StandardUpdated and ChecksApplied;
	// once scaffolded, OperationsApplied; with spec.deploy, Deployed; with
	// status.image, ImagePublished.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,categories=thopus
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Type",type=string,JSONPath=".spec.type"
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=".status.phase"
// +kubebuilder:printcolumn:name="Checks",type=string,JSONPath=".status.checks.state"
// +kubebuilder:printcolumn:name="Sessions",type=integer,JSONPath=".status.activeSessions"
// +kubebuilder:printcolumn:name="Repository",type=string,JSONPath=".status.repositoryURL",priority=1
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// Container is an application with its own repository. It is owned by its
// SoftwareSystem and scaffolded exactly once.
type Container struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of Container
	// +required
	Spec ContainerSpec `json:"spec"`

	// status defines the observed state of Container
	// +optional
	Status ContainerStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ContainerList contains a list of Container
type ContainerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Container `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Container{}, &ContainerList{})
		return nil
	})
}

// ContainerChoices are the catalog entries a Container picked, by name, ""
// for a side it picks none of. Bundle names the Bundle they came from, if any.
type ContainerChoices struct {
	Bundle     string
	Framework  string
	Standard   string
	Compute    string
	Deployment string
}

// Choices gives the Container's effective catalog choices: its spec's refs,
// or, when it names a Bundle, what status.bundle says the bundle expanded to.
// Before the operator first expands the bundle only Bundle is set.
func (c *Container) Choices() ContainerChoices {
	if c.Spec.BundleRef == nil {
		return ContainerChoices{
			Framework:  c.Spec.FrameworkRef.Name,
			Standard:   refName(c.Spec.StandardRef),
			Compute:    refName(c.Spec.ComputeRef),
			Deployment: refName(c.Spec.DeploymentRef),
		}
	}
	out := ContainerChoices{Bundle: c.Spec.BundleRef.Name}
	if b := c.Status.Bundle; b != nil {
		out.Framework, out.Standard, out.Compute, out.Deployment = b.Framework, b.Standard, b.Compute, b.Deployment
	}
	return out
}

func refName(ref *LocalRef) string {
	if ref == nil {
		return ""
	}
	return ref.Name
}

// OutsideAccessState is where an external Agent's account stands on a
// Container's repository.
// +kubebuilder:validation:Enum=Given;NotInvited;Refused
type OutsideAccessState string

const (
	// OutsideAccessGiven: the operator gave the account write access, and
	// takes it away once no Crew of the Container leads to the Agent.
	OutsideAccessGiven OutsideAccessState = "Given"
	// OutsideAccessNotInvited: the operator gave it, and the host reads none
	// until the account accepts its invitation (GitHub).
	OutsideAccessNotInvited OutsideAccessState = "NotInvited"
	// OutsideAccessRefused: the operator gave nothing, and offers the Agent
	// no work; reason says why (decision 7).
	OutsideAccessRefused OutsideAccessState = "Refused"
)

// ContainerOutsideAccount is an external Agent's account on the Container's
// repository.
type ContainerOutsideAccount struct {
	// agent names the external Agent.
	// +kubebuilder:validation:MaxLength=253
	// +required
	Agent string `json:"agent"`

	// account is its spec.external.account.
	// +kubebuilder:validation:MaxLength=40
	// +required
	Account string `json:"account"`

	// state is Given, NotInvited or Refused.
	// +required
	State OutsideAccessState `json:"state"`

	// reason is why it was refused, or waits: AccountIsOperators,
	// AccountInUse, AccountAlreadyWrites, AccountAdministers or
	// AccountNotInvited.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Reason string `json:"reason,omitempty"`

	// message says it in words.
	// +kubebuilder:validation:MaxLength=1024
	// +optional
	Message string `json:"message,omitempty"`
}

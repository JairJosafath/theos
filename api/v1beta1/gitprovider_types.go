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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// GitProviderKind is the kind of Git hosting; gitlab: gitlab.com or a
// self-managed GitLab (#299), whose jobs run on GitLab's runners, so a
// gitlab provider registers none of spec.ci's and its Project says so;
// github: github.com or a GitHub Enterprise Server (#81), whose jobs run on
// GitHub's hosted runners, likewise.
// +kubebuilder:validation:Enum=gitea;gitlab;github
type GitProviderKind string

// Git provider kinds.
const (
	GitProviderGitea  GitProviderKind = "gitea"
	GitProviderGitLab GitProviderKind = "gitlab"
	GitProviderGitHub GitProviderKind = "github"
	// GitProviderDefault is the kind a GitProvider without spec.provider is:
	// the chart's in-cluster host.
	GitProviderDefault = GitProviderGitea
)

// GitProviderSpec defines where Container repositories are created.
// +kubebuilder:validation:XValidation:rule="has(self.url) || (has(self.provider) && self.provider == 'github')",message="url is required: only a github provider has a default, https://github.com"
// +kubebuilder:validation:XValidation:rule="!has(self.ci) || !has(self.ci.githubActions) || (has(self.provider) && self.provider == 'github')",message="ci.githubActions is for a github provider"
type GitProviderSpec struct {
	// provider is the kind of Git hosting.
	// +kubebuilder:default=gitea
	// +optional
	Provider GitProviderKind `json:"provider,omitempty"`

	// url is the base address of the Git host, such as
	// http://gitea.gitea.svc.cluster.local:3000, or https://gitlab.com or a
	// self-managed GitLab's address, a path under it included, for gitlab,
	// or https://github.com or a GitHub Enterprise Server's address for
	// github. Only a github provider may leave it out, for https://github.com.
	// +kubebuilder:validation:Pattern=`^https?://`
	// +optional
	URL string `json:"url,omitempty"`

	// owner is the organization that holds Container repositories: on
	// GitLab, a group (group/subgroup) or the token's user; on GitHub, an
	// organization or the token's user.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	// +required
	Owner string `json:"owner"`

	// credentialsSecretRef names a Secret with keys "username" and "token".
	// On GitLab the token is of a maintainer of the owner's projects, with
	// the api scope (and write_registry for images). On GitHub the token is
	// the operator's, of an account that administers the owner's
	// repositories, and the keys "appId" and "privateKey" (and, where it is
	// known, "installationId") name the GitHub App installed on the owner
	// that mints the agents' credentials: without them the provider
	// scaffolds and reads issues, its AgentAccess condition is False with
	// reason NeedsGitHubApp, and no Task starts.
	// +required
	CredentialsSecretRef LocalRef `json:"credentialsSecretRef"`

	// ci picks the CI system and how its runners are kept. Without it, the
	// Git host's own CI serves the project's repositories, but no runner takes
	// their jobs: the install's shared runners serve the templates organization
	// only, so a project's checks wait until a ci block gives it a pool
	// (#1698).
	// +optional
	CI *CISpec `json:"ci,omitempty"`

	// packages names the npm and PyPI registries the owner's packages are
	// published to and installed from. Without it, and for each registry
	// left out, the Git host's own registries under the owner, with the
	// scope @thopus: the operator publishes with the GitProvider's
	// credentials and the agents install with the agent bot's.
	// +optional
	Packages *PackagesSpec `json:"packages,omitempty"`
}

// PackagesSpec names the owner's package registries, one per ecosystem.
type PackagesSpec struct {
	// npm is the registry the owner's npm packages go to.
	// +optional
	NPM *NpmPackagesSpec `json:"npm,omitempty"`

	// pypi is the index the owner's Python packages go to.
	// +optional
	PyPI *PyPIPackagesSpec `json:"pypi,omitempty"`
}

// NpmPackagesSpec is the owner's npm registry.
type NpmPackagesSpec struct {
	// scope is the scope the owner's packages are named under, such as
	// @thopus; the registry serves it.
	// +kubebuilder:validation:Pattern=`^@[a-z0-9][a-z0-9._-]*$`
	// +kubebuilder:validation:MaxLength=214
	// +optional
	Scope string `json:"scope,omitempty"`

	// registry is the registry's URL, such as https://registry.example.com/npm/.
	// +kubebuilder:validation:Pattern=`^https?://`
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Registry string `json:"registry,omitempty"`

	// credentialsSecretRef names a Secret with the key "token", which
	// publishes (only the operator reads it), and may have "readToken",
	// which the agents and the owner's CI install with. Without it,
	// installs from another host send no credential.
	// +optional
	CredentialsSecretRef *LocalRef `json:"credentialsSecretRef,omitempty"`
}

// PyPIPackagesSpec is the owner's Python package index.
type PyPIPackagesSpec struct {
	// index is the simple index's URL, where packages are installed from,
	// such as https://pypi.example.com/simple.
	// +kubebuilder:validation:Pattern=`^https?://`
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Index string `json:"index,omitempty"`

	// upload is the URL packages are published to, such as
	// https://pypi.example.com/legacy/.
	// +kubebuilder:validation:Pattern=`^https?://`
	// +kubebuilder:validation:MaxLength=2048
	// +optional
	Upload string `json:"upload,omitempty"`

	// credentialsSecretRef names a Secret with the key "token", which
	// publishes (only the operator reads it), and may have "readToken",
	// which the agents and the owner's CI install with. Without it,
	// installs from another host send no credential.
	// +optional
	CredentialsSecretRef *LocalRef `json:"credentialsSecretRef,omitempty"`
}

// CISpec picks the CI system, one member at a time: giteaActions for a gitea
// provider, githubActions for a github one.
// +kubebuilder:validation:XValidation:rule="!(has(self.giteaActions) && has(self.githubActions))",message="ci names one CI system: giteaActions or githubActions"
type CISpec struct {
	// giteaActions is Gitea Actions on a pool of single-job runner pods the
	// operator keeps in the project's namespace, registered to the GitProvider's
	// owner organization.
	// +optional
	GiteaActions *GiteaActionsSpec `json:"giteaActions,omitempty"`

	// githubActions is GitHub Actions on GitHub's hosted runners, or on the
	// organization's own that runsOn names: what the operator sets in the
	// organization's Actions variables, which every scaffolded workflow
	// reads (#418). Without it the operator leaves those variables as they
	// are, and a job runs on ubuntu-latest in the image its workflow was
	// rendered with.
	// +optional
	GitHubActions *GitHubActionsSpec `json:"githubActions,omitempty"`
}

// GitHubActionsSpec is what the operator sets in a GitHub organization's
// Actions variables for its scaffolded workflows: THOPUS_CI_RUNS_ON,
// THOPUS_CI_IMAGE_GO and THOPUS_CI_IMAGE_BASE. A field left empty deletes
// its variable, so the workflow's own default applies. A personal account
// has no such variables; the operator leaves it alone.
type GitHubActionsSpec struct {
	// runsOn is the runner label a job runs on (THOPUS_CI_RUNS_ON), such as
	// a label of the organization's own runners; empty for ubuntu-latest.
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9._-]*$`
	// +optional
	RunsOn string `json:"runsOn,omitempty"`

	// images are the toolchain images the jobs run in, which must be ones the
	// organization's jobs can pull, each pinned to a tag or a digest. Empty,
	// a job runs in the image the operator's ciImages named when its
	// workflow was rendered.
	// +optional
	Images *GitHubActionsImages `json:"images,omitempty"`
}

// GitHubActionsImages are the toolchain images a GitHub organization's jobs
// run in.
type GitHubActionsImages struct {
	// go is the image of the Standards whose checks need the Go toolchain
	// (THOPUS_CI_IMAGE_GO).
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Go string `json:"go,omitempty"`

	// base is the image of the other Standards (THOPUS_CI_IMAGE_BASE).
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Base string `json:"base,omitempty"`
}

// GiteaActionsSpec is the per-project pool of Gitea Actions runners.
type GiteaActionsSpec struct {
	// runners has one entry per job label. Each keeps size idle pods waiting
	// for a job; a pod takes one job and is replaced.
	// +listType=map
	// +listMapKey=label
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	// +required
	Runners []CIRunnerSpec `json:"runners"`

	// publicURL is the Git host's address from outside the cluster, such as
	// https://git.example.com: a remote TestEnvironment's machines, which run
	// the jobs labelled env-<name> (docs/plans/done/test-environments.md, step 8),
	// register their runners there, so it is https:// on port 443, the one
	// port their fence lets out, at a public host. The jobs clone from the
	// address the host gives them, its root URL, which must reach it from
	// there too. Unset, it is url when url is such an address; the chart's
	// in-cluster host is none, so no remote environment runs a job until it
	// is set.
	// +kubebuilder:validation:MaxLength=2048
	// +kubebuilder:validation:XValidation:rule="self.matches('^https://[^/:?#@]+(:443)?([/?#].*)?$')",message="publicURL must be https:// on port 443, the one port a remote test environment's machine reaches"
	// +optional
	PublicURL string `json:"publicURL,omitempty"`
}

// RunnerPoolSpec is a pool of the project's own CI runners, whichever
// member of spec.ci keeps it: the controllers name it so, not by its member.
type RunnerPoolSpec = GiteaActionsSpec

// RunnerPoolCI is the ci block that keeps pool, in the member that keeps
// a pool of runners.
func RunnerPoolCI(pool RunnerPoolSpec) *CISpec {
	return &CISpec{GiteaActions: &pool}
}

// RunnerPool is the pool of runners spec.ci keeps, its one member's; nil
// when it keeps none.
func (s *GitProviderSpec) RunnerPool() *RunnerPoolSpec {
	if s.CI == nil {
		return nil
	}
	return s.CI.GiteaActions
}

// CIRunnerSpec is one label's runners in a project's pool.
// +kubebuilder:validation:XValidation:rule="!(has(self.goCache) && self.goCache && has(self.freshGoCache) && self.freshGoCache)",message="goCache and freshGoCache exclude each other: a label's pods mount the project's Go cache or start from a fresh one"
type CIRunnerSpec struct {
	// label is the job label the runners take, as the workflows' runs-on names it.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=32
	// +required
	Label string `json:"label"`

	// image is the runner image, such as thopus/gitea-runner-go:dev; it
	// registers in an init container and runs the jobs.
	// +kubebuilder:validation:MinLength=1
	// +required
	Image string `json:"image"`

	// size is how many idle pods wait for a job.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=8
	// +kubebuilder:default=1
	// +optional
	Size int32 `json:"size,omitempty"`

	// resources for the runner container, where the jobs run.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// goCache mounts the project's Go build cache from the node, under the
	// operator's --ci-go-cache, so a job compiles only what changed. Only for
	// an image with the Go toolchain.
	// +optional
	GoCache bool `json:"goCache,omitempty"`

	// freshGoCache gives each pod a Go build cache of its own: an emptyDir
	// seeded from the image's warm cache, which nothing shares and the pod
	// takes with it. For the label releases run on (go-release): a release
	// builds signed artifacts, so it must not link a build result a pull
	// request's job left in the project's cache. Excludes goCache. Only for
	// an image with the Go toolchain.
	// +optional
	FreshGoCache bool `json:"freshGoCache,omitempty"`
}

// ConditionGitProviderEvents on a GitProvider says whether the Git host's
// deliveries reach the operator (docs/plans/done/git-events.md, decision 8). Its
// reasons are Disabled (the operator has no --git-events-url), Unsupported
// (the host's adapter has no events), RegisterFailed (the hook could not be
// registered; the message says why, in the host's words when it refused),
// Registered (the hook was made or its URL changed, and no verified delivery
// came since), Receiving (True: a verified delivery came after it was
// registered) and DeliveryRefused (a delivery failed its signature after the
// last verified one).
const ConditionGitProviderEvents = "Events"

// The reasons of the Events condition.
const (
	ReasonEventsDisabled       = "Disabled"
	ReasonEventsUnsupported    = "Unsupported"
	ReasonEventsRegisterFailed = "RegisterFailed"
	ReasonEventsRegistered     = "Registered"
	ReasonEventsReceiving      = "Receiving"
	ReasonEventsRefused        = "DeliveryRefused"
)

// ConditionGitProviderAgentAccess on a GitProvider says whether the host
// mints the agents' credentials, as ports.AgentAccessState reads its
// adapter: True with reason Available, else False with the adapter's
// reason, such as NeedsGitHubApp for a GitHub provider whose Secret holds a
// token alone. No Task of a Container on a provider without it starts.
const ConditionGitProviderAgentAccess = "AgentAccess"

// ConditionGitProviderCapabilities on a GitProvider names the optional
// capabilities its host lacks: a pool of the project's own CI runners, a
// Python package index. True with reason Complete when it lacks none, else
// False with reason Missing and each named in the message, with what to do.
const ConditionGitProviderCapabilities = "Capabilities"

// The reasons of the Capabilities condition.
const (
	ReasonCapabilitiesComplete = "Complete"
	ReasonCapabilitiesMissing  = "Missing"
)

// GitProviderStatus is what the operator last found of the Git host.
type GitProviderStatus struct {
	// operatorLogin is the login of the account the operator acts as on the
	// host, the one its credential is of: the author of the comments it
	// posts, such as the offers an Agent outside the cluster answers, which
	// that agent's client tells from a look-alike by it
	// (docs/plans/external-agents.md, decision 7). Empty until the host has
	// been asked; a failed read leaves the last one.
	// +kubebuilder:validation:MaxLength=255
	// +optional
	OperatorLogin string `json:"operatorLogin,omitempty"`

	// conditions: Events, whether the host's deliveries reach the operator;
	// AgentAccess, whether agents get credentials there; Capabilities, what
	// optional capabilities the host lacks.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,categories=thopus
// +kubebuilder:subresource:status
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Provider",type=string,JSONPath=".spec.provider"
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=".spec.url"
// +kubebuilder:printcolumn:name="Owner",type=string,JSONPath=".spec.owner"
// +kubebuilder:printcolumn:name="Events",type=string,JSONPath=".status.conditions[?(@.type==\"Events\")].reason"
// +kubebuilder:printcolumn:name="Agents",type=string,JSONPath=".status.conditions[?(@.type==\"AgentAccess\")].reason"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// GitProvider is where repositories are created, with credentials. Owned by the Project.
type GitProvider struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of GitProvider
	// +required
	Spec GitProviderSpec `json:"spec"`

	// status defines the observed state of GitProvider
	// +optional
	Status GitProviderStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// GitProviderList contains a list of GitProvider
type GitProviderList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []GitProvider `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &GitProvider{}, &GitProviderList{})
		return nil
	})
}

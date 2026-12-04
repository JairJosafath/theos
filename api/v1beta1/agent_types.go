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

// AgentSpec is who does a Task's work, and the image it runs in, or, for an
// external Agent, the Git host account it works as.
// +kubebuilder:validation:XValidation:rule="has(self.external) == (has(self.harness) && self.harness == 'external')",message="set external exactly when harness is external"
// +kubebuilder:validation:XValidation:rule="has(self.image) || (has(self.harness) && self.harness == 'external')",message="image is required unless harness is external"
// +kubebuilder:validation:XValidation:rule="!has(self.harness) || self.harness != 'external' || (!has(self.image) && !has(self.model) && !has(self.credentialsSecretRef) && !has(self.env) && (!has(self.resources) || (!has(self.resources.limits) && !has(self.resources.requests) && !has(self.resources.claims))))",message="an external Agent has no image, model, credentialsSecretRef, resources or env: the factory runs nothing for it"
// +kubebuilder:validation:XValidation:rule="!has(self.upstream) || !has(self.harness) || (self.harness != 'stand-in' && self.harness != 'external')",message="upstream names the model proxy's upstream a harness calls; the stand-in and an external Agent call none"
// +kubebuilder:validation:XValidation:rule="(has(self.harness) && self.harness == 'external') == (has(oldSelf.harness) && oldSelf.harness == 'external')",message="harness can't change to or from external; create a new Agent"
type AgentSpec struct {
	// displayName is a human-friendly name.
	// +kubebuilder:validation:MaxLength=100
	// +optional
	DisplayName string `json:"displayName,omitempty"`

	// description says what this Agent is good at.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Description string `json:"description,omitempty"`

	// image runs thopus-agent, the agent CLI and the toolchain of the Containers it
	// works on. Every Agent but an external one has an image.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +optional
	Image string `json:"image,omitempty"`

	// harness is the agent program thopus-agent runs: claude-code (Claude Code, headless),
	// codex (OpenAI's Codex CLI, headless; experimental: built from its documentation,
	// no recorded run yet) or stand-in (a scripted change, review and plan from the
	// catalog, for tests and demos). external is an agent the factory does not run, which works as
	// its own account on the Git host (docs/plans/external-agents.md); spec.external
	// says which. It can't change to or from external.
	// +kubebuilder:validation:Enum=claude-code;stand-in;codex;external
	// +kubebuilder:default=claude-code
	// +optional
	Harness AgentHarness `json:"harness,omitempty"`

	// model is the model the harness uses, such as claude-sonnet-5-5; empty means
	// the harness's default. Pick it for the role: a strong model reviews.
	// +kubebuilder:validation:MaxLength=100
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._:/\[\]-]*$`
	// +optional
	Model string `json:"model,omitempty"`

	// upstream names the model proxy's upstream the harness calls when the
	// Agent is on the factory's shared key: one of the chart's
	// agents.modelProxy.upstreams, such as local for a model served in the
	// cluster. Empty is the harness's own: Anthropic's for claude-code, openai
	// for codex. The operator doesn't know the proxy's upstreams; a name the
	// proxy lacks fails the run with the proxy's 404. An Agent on a Secret of
	// its own calls its vendor directly, and upstream does nothing for it.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`
	// +optional
	Upstream string `json:"upstream,omitempty"`

	// credentialsSecretRef names the Secret with the agent's model credentials, such
	// as CLAUDE_CODE_OAUTH_TOKEN. Every key becomes an environment variable.
	// +optional
	CredentialsSecretRef *LocalRef `json:"credentialsSecretRef,omitempty"`

	// maxRounds is how many implement rounds a Task gets before it fails.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10
	// +kubebuilder:default=3
	// +optional
	MaxRounds int32 `json:"maxRounds,omitempty"`

	// sessionTokenLimit is how large, in tokens, one agent session may grow:
	// past it, the session writes where it stands and hands off to a fresh one,
	// at most three times per agent call. Pick it for the model and the role.
	// +kubebuilder:validation:Minimum=20000
	// +kubebuilder:validation:Maximum=1000000
	// +kubebuilder:default=130000
	// +optional
	SessionTokenLimit int32 `json:"sessionTokenLimit,omitempty"`

	// timeoutMinutes bounds one sandbox run.
	// +kubebuilder:validation:Minimum=5
	// +kubebuilder:validation:Maximum=240
	// +kubebuilder:default=45
	// +optional
	TimeoutMinutes int32 `json:"timeoutMinutes,omitempty"`

	// resources for the sandbox's container.
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// env adds plain settings to the sandbox, such as THOPUS_AGENT_FAKE=1 for the stand-in agent.
	// +listType=map
	// +listMapKey=name
	// +optional
	Env []corev1.EnvVar `json:"env,omitempty"`

	// external is an Agent the factory does not run: the account it works as on
	// the Git host, the roles it may fill outside the cluster, and its lease. It
	// is set exactly when harness is external. timeoutMinutes and
	// sessionTokenLimit mean nothing for it.
	// +optional
	External *AgentExternal `json:"external,omitempty"`
}

// AgentExternal is how an agent outside the cluster fills a Crew's spot
// (docs/plans/external-agents.md, decisions 5, 7, 9 and 10).
type AgentExternal struct {
	// account is the agent's own login on the Container's Git host, one that does
	// not administer the repository. The factory gives it write access to the
	// repository while a Crew names the Agent, and takes it away after; its token
	// is its holder's and never enters the cluster.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=40
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._-]*$`
	// +required
	Account string `json:"account"`

	// roles are the spots the Agent may fill outside the cluster: implementer,
	// specWriter and triager. A reviewer, verifier, planner, a Scorer's judge
	// and a Benchmark's Agent always run in the cluster: an external Agent named
	// there, or in a role it does not list, stops the Crew or the Task with
	// ExternalNotAllowed.
	// +listType=set
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=3
	// +required
	Roles []ExternalRole `json:"roles"`

	// delegateOf is the person, as the API server names them, whose delegate the
	// agent is: the one who registered it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	// +required
	DelegateOf string `json:"delegateOf"`

	// leaseMinutes is how long a claim or a renewal of the agent's holds its run.
	// +kubebuilder:validation:Minimum=10
	// +kubebuilder:validation:Maximum=1440
	// +kubebuilder:default=60
	// +optional
	LeaseMinutes int32 `json:"leaseMinutes,omitempty"`

	// graceMinutes is how long past its lease a silent run is given before the
	// operator ends it.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=60
	// +kubebuilder:default=5
	// +optional
	GraceMinutes int32 `json:"graceMinutes,omitempty"`
}

// ExternalRole is a spot an external Agent may fill.
// +kubebuilder:validation:Enum=implementer;specWriter;triager
type ExternalRole string

// External roles.
const (
	ExternalImplementer ExternalRole = "implementer"
	ExternalSpecWriter  ExternalRole = "specWriter"
	ExternalTriager     ExternalRole = "triager"
)

// AgentHarness is the agent program an Agent runs.
type AgentHarness string

// Agent harnesses.
const (
	HarnessClaudeCode AgentHarness = "claude-code"
	HarnessStandIn    AgentHarness = "stand-in"
	// HarnessCodex is OpenAI's Codex CLI, experimental.
	HarnessCodex AgentHarness = "codex"
	// HarnessExternal is an agent the factory does not run: the operator
	// starts nothing and reads the run from the Git host.
	HarnessExternal AgentHarness = "external"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced,categories=thopus;c4catalog
// +kubebuilder:storageversion
// +kubebuilder:printcolumn:name="Display Name",type=string,JSONPath=".spec.displayName"
// +kubebuilder:printcolumn:name="Harness",type=string,JSONPath=".spec.harness"
// +kubebuilder:printcolumn:name="Model",type=string,JSONPath=".spec.model"
// +kubebuilder:printcolumn:name="Image",type=string,JSONPath=".spec.image"
// +kubebuilder:printcolumn:name="Rounds",type=integer,JSONPath=".spec.maxRounds"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"

// Agent is a catalog entry: an agent that does Tasks in a sandbox. It is owned by
// the Project.
type Agent struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the agent's image, credentials and limits
	// +required
	Spec AgentSpec `json:"spec"`
}

// +kubebuilder:object:root=true

// AgentList contains a list of Agent
type AgentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []Agent `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &Agent{}, &AgentList{})
		return nil
	})
}

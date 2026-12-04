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

package controller

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// SandboxGVK is Agent Sandbox's Sandbox, used as unstructured to keep the
// dependency to its CRD.
var SandboxGVK = schema.GroupVersionKind{Group: "agents.x-k8s.io", Version: "v1beta1", Kind: "Sandbox"}

// Labels on agent sandboxes and their pods.
const (
	// LabelTask names the Task a sandbox works for.
	LabelTask = "factory.thopus.io/task"
	// LabelAgentSandbox marks agent pods; the project's NetworkPolicy selects it.
	LabelAgentSandbox = "factory.thopus.io/agent-sandbox"
	// agentSandboxValue is the value of LabelAgentSandbox.
	agentSandboxValue = "true"
)

// agentContainer is the sandbox pod's container that runs thopus-agent.
const agentContainer = "agent"

// sandboxGrace is how long a sandbox object outlives its pod's deadline.
const sandboxGrace = 10 * time.Minute

func newSandbox() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(SandboxGVK)
	return u
}

// sandboxRun is everything one sandbox run needs.
type sandboxRun struct {
	task *c4v1beta1.Task
	// status is the Task's status as this step leaves it, not as it was read.
	status *c4v1beta1.TaskStatus
	// container is the Container an implement or review run works on; nil for
	// a plan run.
	container *c4v1beta1.Container
	agent     *c4v1beta1.Agent
	name      string
	role      string
	repoURL   string
	gitSecret string
	// readSecret is the Secret of the credential that reads the project's
	// other repositories (#418), "" for none.
	readSecret string
	context    string
	// goal is the written goal, or the issue's title and body as read now.
	goal string
	// maxRounds is the Task's round limit, from its implementing Agent.
	maxRounds int32
	// related are the related Containers' repositories, by Container name.
	related map[string]string
	// protectedPaths are the paths the agent must not change.
	protectedPaths []string
	// allowedPaths are the protected paths a Standard change lets this Task
	// change, and nothing else; from spec.allowedProtectedPaths, for both roles.
	allowedPaths []string
	// resumed means the implementer resumes after the Task's Standard change merged.
	resumed bool
	// workspaceMemory, when set, puts the workspace in memory, up to this size.
	workspaceMemory *resource.Quantity
	// checkpointClass is the checkpoint volume's StorageClass: empty is the
	// cluster's default, NoCheckpointClass no volume.
	checkpointClass string
	// goCache mounts the project's sandbox Go build cache, the claim
	// SandboxGoCacheClaim the Project reconciler keeps (--go-cache-storage-class).
	goCache bool
	// checkCommand, when set, is the check of a repository the Container
	// adopted with no Standard (its spec.checkCommand, #95); thopus-agent runs
	// make check without it.
	checkCommand string
	// goProxy, when set, is the Git host's Go module proxy for the owner's
	// released modules, the only one thopus-agent asks for the factory's modules.
	// goPrivate, on a host without one, is the prefix of the owner's module
	// paths, which the host serves from their repositories.
	goProxy, goPrivate string
	// npmScope, npmRegistry and pypiIndex, when set, are the owner's npm
	// scope, the registry that serves it and the simple index of the
	// owner's Python packages. npmSecret and pypiSecret name the Secrets
	// whose readToken installs from a registry on another host than the
	// Git host; "" for the host's own, which the agent's Git token serves.
	npmScope, npmRegistry, pypiIndex string
	npmSecret, pypiSecret            string
	// brief is the Brief a plan run plans, and briefRound the Brief's round it
	// plans: THOPUS_ROUND, while the Task's own round counts the planner's tries.
	brief      string
	briefRound int
	// pullSecrets are the shared pull Secrets the pod lists in imagePullSecrets.
	pullSecrets []string
	// modelProxyURL, when set, means the Agent is on the factory's shared token
	// (onSharedToken): the pod gets no credentials Secret, and reaches Claude
	// through the model proxy at this URL.
	modelProxyURL string
	// environments are the Ready leases of the test environments the run
	// needs (docs/plans/done/test-environments.md, T4).
	environments []runEnvironment
}

// What a sandbox on the shared token gets instead of the token: Claude Code
// sends every request to the proxy, with a placeholder it needs to start and
// the proxy drops (docs/plans/done/model-proxy.md, decision 4).
const (
	envAnthropicBaseURL   = "ANTHROPIC_BASE_URL"
	envAnthropicAuthToken = "ANTHROPIC_AUTH_TOKEN" //nolint:gosec // an environment variable's name
	modelProxyToken       = "c4-model-proxy"       //nolint:gosec // a placeholder the proxy drops, not a credential
)

// modelProxyEnv is what a sandbox on the shared token gets instead of the
// token. Claude Code reads its own variables; every other harness turns the
// harness-neutral URL into its CLI's setting, on the Agent's upstream when
// it names one (docs/plans/harnesses.md, decision 4).
func modelProxyEnv(proxyURL, upstream string) []corev1.EnvVar {
	env := []corev1.EnvVar{
		{Name: envAnthropicBaseURL, Value: proxyURL},
		{Name: envAnthropicAuthToken, Value: modelProxyToken},
		{Name: agentrunner.EnvModelBaseURL, Value: proxyURL},
	}
	if upstream != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvModelUpstream, Value: upstream})
	}
	return env
}

// onSharedToken reports whether the Agent is on the factory's shared token:
// its credentialsSecretRef names one of the --shared-secret Secrets and the
// operator runs with --model-proxy-url. A stand-in Agent has no ref; an Agent
// on a Secret of its own is the project's business.
func onSharedToken(agent *c4v1beta1.Agent, sharedSecrets []string, modelProxyURL string) bool {
	ref := agent.Spec.CredentialsSecretRef
	return ref != nil && modelProxyURL != "" && slices.Contains(sharedSecrets, ref.Name)
}

// sandboxModelProxy returns the proxy URL a sandbox of the Agent gets, or
// none for an Agent not on the shared token.
func (r *TaskReconciler) sandboxModelProxy(agent *c4v1beta1.Agent) string {
	if onSharedToken(agent, r.SharedSecrets, r.ModelProxyURL) {
		return r.ModelProxyURL
	}
	return ""
}

// Where a sandbox mounts the project's Go build cache, and the variables pointing
// Go and golangci-lint at it. c4-go-cache (hack/toolchain-go) lays it out.
const (
	goCacheMount     = "/cache/go"
	goCacheVolume    = "go-cache"
	goCachePrepShell = "command -v c4-go-cache >/dev/null || exit 0; exec c4-go-cache " + goCacheMount
)

// buildSandbox returns the Sandbox for one run, owned by the Task. Its pod has no
// ServiceAccount token: it reports through its termination message.
func buildSandbox(run sandboxRun, scheme *runtime.Scheme, now time.Time) (*unstructured.Unstructured, error) {
	task, agent := run.task, run.agent
	timeout := runTimeout(agent)
	env := runEnv(run)
	if agent.Spec.Model != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvModel, Value: agent.Spec.Model})
	}
	if agent.Spec.SessionTokenLimit > 0 {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvSessionTokenLimit,
			Value: strconv.Itoa(int(agent.Spec.SessionTokenLimit))})
	}
	if task.Spec.Issue > 0 {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvIssue, Value: strconv.Itoa(int(task.Spec.Issue))})
	}
	if isSpec(task) {
		// The implement run writes the spec there and nothing else; the review
		// run reviews it.
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvSpecPath, Value: model.SpecPath(int(task.Spec.Issue))})
	}
	if run.role == model.RoleImplementer && run.status.PullRequest > 0 {
		// A round that changes only the pull request then needs no commit.
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvPullRequest, Value: strconv.Itoa(int(run.status.PullRequest))})
	}
	if len(run.allowedPaths) > 0 {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvAllowedPaths, Value: strings.Join(run.allowedPaths, ",")})
	}
	if run.resumed {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvResumed, Value: "true"})
	}
	checkpoint := run.checkpointClass != NoCheckpointClass
	if checkpoint {
		// thopus-agent saves an interrupted run on the sandbox's checkpoint volume,
		// and goes on from it in the sandbox's next pod.
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvCheckpointDir, Value: checkpointMount})
	}
	if related := relatedEnv(run.related); related != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvRelated, Value: related})
	}
	// The reviewer gets the feedback too, to check it was addressed.
	if run.status.Feedback != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvFeedback, Value: run.status.Feedback})
	}
	if run.checkCommand != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvCheckCommand, Value: run.checkCommand})
	}
	if run.goCache {
		env = append(env,
			corev1.EnvVar{Name: "GOCACHE", Value: goCacheMount + "/build"},
			corev1.EnvVar{Name: "GOLANGCI_LINT_CACHE", Value: goCacheMount + "/golangci-lint"})
	}
	if run.goProxy != "" {
		// thopus-agent's loopback proxy sends the factory's module paths to the Git
		// host's registry and nowhere else, and the rest to the public proxy.
		// Not a list of the two: the go command asks the next proxy after a 404,
		// so a module the registry lacks would be asked of the public one. Not
		// GOPRIVATE: it would fetch those paths directly, from a host that
		// doesn't exist.
		env = append(env,
			corev1.EnvVar{Name: agentrunner.EnvGoRegistry, Value: run.goProxy},
			corev1.EnvVar{Name: "GOPROXY", Value: agentrunner.GoProxyURL},
			corev1.EnvVar{Name: "GONOSUMDB", Value: agentrunner.FactoryModules})
	} else if run.goPrivate != "" {
		// A host with no module proxy serves the owner's modules from their
		// repositories. The go command fetches those paths directly, with the
		// Git credential thopus-agent writes to ~/.netrc, and asks no proxy and
		// no checksum database about them; every other path goes where Go
		// sends it.
		env = append(env, corev1.EnvVar{Name: "GOPRIVATE", Value: run.goPrivate})
	}
	// npm sends the scope, and uv each package, to its own registry, so no
	// proxy: thopus-agent writes ~/.npmrc and ~/.netrc from these. A Secret
	// without readToken gives no credential: a public registry.
	if run.npmRegistry != "" {
		env = append(env,
			corev1.EnvVar{Name: agentrunner.EnvNpmScope, Value: run.npmScope},
			corev1.EnvVar{Name: agentrunner.EnvNpmRegistry, Value: run.npmRegistry})
		if run.npmSecret != "" {
			env = append(env, readTokenEnv(agentrunner.EnvNpmToken, run.npmSecret))
		}
	}
	if run.pypiIndex != "" {
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvPyPIIndex, Value: run.pypiIndex})
		if run.pypiSecret != "" {
			env = append(env, readTokenEnv(agentrunner.EnvPyPIToken, run.pypiSecret))
		}
	}
	env = append(env, environmentEnv(run.environments)...)
	env = append(env, agent.Spec.Env...)
	var envFrom []corev1.EnvFromSource
	switch ref := agent.Spec.CredentialsSecretRef; {
	case run.modelProxyURL != "":
		// The token stays in the release namespace: the proxy adds it.
		env = append(env, modelProxyEnv(run.modelProxyURL, agent.Spec.Upstream)...)
	case ref != nil:
		envFrom = append(envFrom, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: ref.Name}},
		})
	}
	deadline := int64(timeout.Seconds())
	no := false
	labels := map[string]string{
		LabelTask:              task.Name,
		c4v1beta1.LabelProject: task.Namespace,
		LabelAgentSandbox:      "true",
	}
	if run.brief != "" {
		labels[c4v1beta1.LabelBrief] = run.brief
	} else {
		labels[c4v1beta1.LabelContainer] = run.container.Name
	}
	workspace := &corev1.EmptyDirVolumeSource{}
	if run.workspaceMemory != nil {
		// Checks write a lot; on a small cluster, the disk they share with etcd stalls
		// the API server. The size counts against the agent's memory limit.
		workspace.Medium, workspace.SizeLimit = corev1.StorageMediumMemory, run.workspaceMemory
	}
	// Agent Sandbox makes the checkpoint volume from the claim template and
	// mounts it where the container names it, as a StatefulSet does.
	mounts := []corev1.VolumeMount{{Name: "workspace", MountPath: "/workspace"}}
	if checkpoint {
		mounts = append(mounts, corev1.VolumeMount{Name: checkpointVolume, MountPath: checkpointMount})
	}
	volumes := []corev1.Volume{{Name: "workspace", VolumeSource: corev1.VolumeSource{EmptyDir: workspace}}}
	// The pod's own annotations, which the kubelet keeps up to date: thopus-agent's
	// pause guard reads the pause the operator asks for there.
	mounts = append(mounts, corev1.VolumeMount{Name: podInfoVolume, MountPath: agentrunner.PodInfoDir, ReadOnly: true})
	volumes = append(volumes, podInfo())
	credMounts, credVolumes, credEnv := credentialVolumes(run)
	mounts, volumes = append(mounts, credMounts...), append(volumes, credVolumes...)
	env = append(env, credEnv...)
	var initContainers []corev1.Container
	if run.goCache {
		// Compiled packages outlive the pod, so the next round, reviewer and Task
		// don't compile them again, whichever node they land on: the claim is the
		// project's own, so a deleted project takes it along (#120). CI keeps its
		// own claim that no sandbox mounts: Go trusts what it reads from a cache,
		// and agents run untrusted code.
		mount := corev1.VolumeMount{Name: goCacheVolume, MountPath: goCacheMount}
		mounts = append(mounts, mount)
		volumes = append(volumes, corev1.Volume{Name: goCacheVolume, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: SandboxGoCacheClaim},
		}})
		// Seeds the cache from the image's warm one and bounds its size; an image
		// without Go has no c4-go-cache, and skips it.
		initContainers = append(initContainers, corev1.Container{
			Name:            goCacheVolume,
			Image:           agent.Spec.Image,
			ImagePullPolicy: corev1.PullIfNotPresent,
			Command:         []string{"sh", "-c", goCachePrepShell},
			Resources:       agent.Spec.Resources,
			VolumeMounts:    []corev1.VolumeMount{mount},
		})
	}
	// A namespace that hasn't opted in to shared Secrets lacks the copies; the
	// kubelet skips a pull Secret it can't find. A pod that lists pull Secrets
	// doesn't get its ServiceAccount's, so a v0.5.0 namespace's hand-made ghcr
	// keeps working only under the shared name, which the chart gives it.
	pullSecrets := make([]corev1.LocalObjectReference, 0, len(run.pullSecrets))
	for _, name := range run.pullSecrets {
		pullSecrets = append(pullSecrets, corev1.LocalObjectReference{Name: name})
	}
	grace := checkpointGrace
	pod := corev1.PodSpec{
		RestartPolicy:                 corev1.RestartPolicyNever,
		TerminationGracePeriodSeconds: &grace,
		AutomountServiceAccountToken:  &no,
		EnableServiceLinks:            &no,
		ActiveDeadlineSeconds:         &deadline,
		ImagePullSecrets:              pullSecrets,
		InitContainers:                initContainers,
		Containers: []corev1.Container{{
			Name:                     agentContainer,
			Image:                    agent.Spec.Image,
			ImagePullPolicy:          corev1.PullIfNotPresent,
			Env:                      env,
			EnvFrom:                  envFrom,
			Resources:                agent.Spec.Resources,
			TerminationMessagePolicy: corev1.TerminationMessageReadFile,
			VolumeMounts:             mounts,
		}},
		Volumes: volumes,
	}
	podMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&pod)
	if err != nil {
		return nil, err
	}

	sandbox := newSandbox()
	sandbox.SetNamespace(task.Namespace)
	sandbox.SetName(run.name)
	sandbox.SetLabels(labels)
	sandbox.SetAnnotations(runConfigAnnotations(agent))
	shutdown := metav1.NewTime(now.Add(timeout + sandboxGrace)).UTC().Format(time.RFC3339)
	sandbox.Object["spec"] = map[string]any{
		"podTemplate": map[string]any{
			"metadata": map[string]any{"labels": toAnyMap(labels)},
			"spec":     podMap,
		},
		"shutdownTime":   shutdown,
		"shutdownPolicy": "Retain",
	}
	if checkpoint {
		sandbox.Object["spec"].(map[string]any)["volumeClaimTemplates"] = checkpointClaims(run.checkpointClass)
	}
	if err := controllerutil.SetControllerReference(task, sandbox, scheme); err != nil {
		return nil, err
	}
	return sandbox, nil
}

// runTimeout is how long one run of the Agent may take: its timeoutMinutes,
// 45 when unset.
func runTimeout(agent *c4v1beta1.Agent) time.Duration {
	if agent.Spec.TimeoutMinutes <= 0 {
		return 45 * time.Minute
	}
	return time.Duration(agent.Spec.TimeoutMinutes) * time.Minute
}

// runEnv is the start of a run's environment: what thopus-agent needs to know of
// the job. A plan run has a Brief in place of a Container, its goal and
// context; its round is the Brief's.
func runEnv(run sandboxRun) []corev1.EnvVar {
	task := run.task
	if run.brief != "" {
		env := []corev1.EnvVar{
			{Name: agentrunner.EnvRole, Value: run.role},
			{Name: agentrunner.EnvRepoURL, Value: run.repoURL},
			{Name: agentrunner.EnvBranch, Value: run.status.Branch},
			{Name: agentrunner.EnvBase, Value: "main"},
			{Name: agentrunner.EnvBrief, Value: run.brief},
		}
		if run.goal != "" {
			env = append(env, corev1.EnvVar{Name: agentrunner.EnvGoal, Value: run.goal})
		}
		return append(env,
			corev1.EnvVar{Name: agentrunner.EnvProject, Value: task.Namespace},
			corev1.EnvVar{Name: agentrunner.EnvTask, Value: task.Name},
			corev1.EnvVar{Name: agentrunner.EnvRound, Value: strconv.Itoa(run.briefRound)},
			corev1.EnvVar{Name: agentrunner.EnvMaxRounds, Value: strconv.Itoa(int(run.maxRounds))},
			corev1.EnvVar{Name: agentrunner.EnvHarness, Value: harness(run.agent)},
			secretEnv(agentrunner.EnvGitUsername, run.gitSecret, "username"),
			secretEnv(agentrunner.EnvGitToken, run.gitSecret, "token"),
			corev1.EnvVar{Name: agentrunner.EnvGitCredentialsDir, Value: agentrunner.GitCredentialsDir},
		)
	}
	env := []corev1.EnvVar{
		{Name: agentrunner.EnvRole, Value: run.role},
		{Name: agentrunner.EnvRepoURL, Value: run.repoURL},
		{Name: agentrunner.EnvBranch, Value: run.status.Branch},
		{Name: agentrunner.EnvBase, Value: "main"},
		{Name: agentrunner.EnvGoal, Value: run.goal},
		{Name: agentrunner.EnvContext, Value: run.context},
		{Name: agentrunner.EnvProject, Value: task.Namespace},
		{Name: agentrunner.EnvContainer, Value: run.container.Name},
		{Name: agentrunner.EnvTask, Value: task.Name},
		{Name: agentrunner.EnvRound, Value: strconv.Itoa(int(run.status.Round))},
		{Name: agentrunner.EnvMaxRounds, Value: strconv.Itoa(int(run.maxRounds))},
		{Name: agentrunner.EnvHarness, Value: harness(run.agent)},
		{Name: agentrunner.EnvProtectedPaths, Value: strings.Join(run.protectedPaths, ",")},
		secretEnv(agentrunner.EnvGitUsername, run.gitSecret, "username"),
		secretEnv(agentrunner.EnvGitToken, run.gitSecret, "token"),
		{Name: agentrunner.EnvGitCredentialsDir, Value: agentrunner.GitCredentialsDir},
	}
	if score := task.Spec.Score; score != nil {
		// A judge's criteria go apart from the evidence in its goal.
		criteria, _ := json.Marshal(score.Criteria)
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvCriteria, Value: string(criteria)})
	}
	return env
}

func secretEnv(name, secret, key string) corev1.EnvVar {
	return corev1.EnvVar{Name: name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: key,
	}}}
}

// packagesReadTokenKey is the key of a package registry's Secret that
// installs; the Secret's token publishes, and only the operator reads it.
const packagesReadTokenKey = "readToken"

// readTokenEnv is secretEnv for a package registry Secret's readToken, which
// the Secret may lack: the env is then unset.
func readTokenEnv(name, secret string) corev1.EnvVar {
	env := secretEnv(name, secret, packagesReadTokenKey)
	env.ValueFrom.SecretKeyRef.Optional = new(true)
	return env
}

func toAnyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// runState reads what a sandbox's pod has done. The pod has the sandbox's name.
// startedOn is the UID of the pod the run started on, if the operator saw it:
// Agent Sandbox replaces a pod that went away without thopus-agent ending it, and
// the replacement would run the round again without the Task knowing.
func runState(ctx context.Context, c client.Client, ns, name, startedOn string) (model.RunState, error) {
	var state model.RunState
	sandbox := newSandbox()
	err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, sandbox)
	if apierrors.IsNotFound(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	state.Started = true
	state.Config = runConfigOf(sandbox)
	expired, missed := sandboxExpiry(sandbox)
	state.Checkpoint = resumable(sandbox, expired)
	if sandboxSuspended(sandbox) {
		return suspendedState(ctx, c, sandbox, state)
	}

	var pod corev1.Pod
	err = c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &pod)
	if apierrors.IsNotFound(err) {
		switch {
		case missed:
			state.Done, state.Interrupted = true, true
			state.Failure = "the cluster was down at the sandbox's shutdown time"
		case expired:
			state.Done, state.Failure = true, "the sandbox reached its shutdown time"
		case startedOn != "":
			state.Done, state.Interrupted = true, true
			state.Failure = "the sandbox's pod was deleted before it finished"
		}
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if !metav1.IsControlledBy(&pod, sandbox) {
		// A pod of an earlier sandbox with this name, not yet collected: not this
		// run's. Creation times can't tell: they count whole seconds.
		return state, nil
	}
	state.Pod = string(pod.UID)
	if startedOn != "" && state.Pod != startedOn {
		state.Done, state.Interrupted = true, true
		state.Failure = "the sandbox's pod was deleted before it finished, and replaced"
		return state, nil
	}
	if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
		return state, nil
	}
	state.Done = true
	state.Failure = pod.Status.Reason
	state.Interrupted = podDisrupted(&pod)
	// Its own deadline or its sandbox's shutdown time ends a run that took too
	// long: the run's failure, though thopus-agent sees the same SIGTERM. A deadline
	// or shutdown time the node or the cluster was down at is not the run's limit.
	ownLimit := expired && !missed
	if pod.Status.Reason == "DeadlineExceeded" {
		ownLimit = endedAtDeadline(&pod)
		state.Interrupted = state.Interrupted || !ownLimit
	}
	for _, cs := range pod.Status.ContainerStatuses {
		term := cs.State.Terminated
		if cs.Name != agentContainer || term == nil {
			continue
		}
		var result agentrunner.Result
		if term.Message != "" && json.Unmarshal([]byte(term.Message), &result) == nil {
			state.Result = &model.RunResult{
				Commit: result.Commit, Summary: result.Summary, Verdict: result.Verdict, Error: result.Error,
				CheckFailsOnBase: result.CheckFailsOnBase,
				Proposal:         result.Proposal, Extra: result.Extra, Empty: result.Empty, Blocked: result.Blocked,
				FollowUps: result.FollowUps, Open: result.Open, Unavailable: result.Unavailable, Triage: result.Triage,
				Score: result.Score, Risk: result.Risk, Nothing: result.Nothing,
				Introduced: result.Introduced, Holes: result.Holes, HolesLeft: result.HolesLeft,
			}
			// A result thopus-agent wrote before an outage stands.
			state.Interrupted = (podDisrupted(&pod) || result.Interrupted) && !ownLimit
			if result.RetryAt != nil {
				state.Result.RetryAt = *result.RetryAt
			}
			if result.CostMilliUSD != nil {
				state.Result.CostMilliUSD, state.Result.CostReported = *result.CostMilliUSD, true
			}
			state.Result.Tokens, state.Result.SessionHandoffs = result.Tokens, result.SessionHandoffs
			state.Result.Role = result.Role
			state.Result.Paused, state.Result.PauseReason = result.Paused, result.PauseReason
			state.Result.Checkpoint = result.Checkpoint != ""
			return state, nil
		}
		state.Failure = term.Reason
		state.Interrupted = state.Interrupted || containerLost(term)
		if term.Reason == "OOMKilled" || ownLimit {
			state.Interrupted = false
		}
		if term.ExitCode != 0 {
			state.Failure += " (exit code " + strconv.Itoa(int(term.ExitCode)) + ")"
		}
	}
	return state, nil
}

// podDisrupted reports whether the infrastructure ended the pod: a node
// shutdown, an eviction or a preemption, which Kubernetes marks with the
// DisruptionTarget condition or the pod's reason.
func podDisrupted(pod *corev1.Pod) bool {
	switch pod.Status.Reason {
	case "Evicted", "Preempting", "Terminated", "NodeShutdown", "Shutdown", "NodeLost":
		return true
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

// endedAtDeadline reports whether the kubelet ended a DeadlineExceeded pod at
// its deadline (model.EndedAtDeadline), going by when the agent container
// finished. A lost container wasn't ended by the kubelet, and its finish time is
// when the node came back.
func endedAtDeadline(pod *corev1.Pod) bool {
	var deadline time.Time
	if pod.Status.StartTime != nil && pod.Spec.ActiveDeadlineSeconds != nil {
		deadline = pod.Status.StartTime.Add(time.Duration(*pod.Spec.ActiveDeadlineSeconds) * time.Second)
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if term := cs.State.Terminated; cs.Name == agentContainer && term != nil {
			if containerLost(term) {
				return false
			}
			return model.EndedAtDeadline(deadline, term.FinishedAt.Time)
		}
	}
	return true
}

// containerLost reports whether the agent container died with its node: the
// kubelet lost it (ContainerStatusUnknown), or containerd found its exit gone
// when the node restarted (Unknown, exit code 255, finished when containerd
// noticed).
func containerLost(term *corev1.ContainerStateTerminated) bool {
	return term.Reason == "ContainerStatusUnknown" || term.Reason == "Unknown"
}

// sandboxExpiry reports whether Agent Sandbox found the sandbox past its
// shutdown time, and whether it found that so late that the cluster was down at
// that time (model.MissedShutdown): the Ready condition turns to SandboxExpired
// when Agent Sandbox notices.
func sandboxExpiry(sandbox *unstructured.Unstructured) (expired, missed bool) {
	conds, _, _ := unstructured.NestedSlice(sandbox.Object, "status", "conditions")
	for _, c := range conds {
		cond, ok := c.(map[string]any)
		if !ok || cond["type"] != "Ready" || cond["reason"] != "SandboxExpired" {
			continue
		}
		shutdown, _, _ := unstructured.NestedString(sandbox.Object, "spec", "shutdownTime")
		noticed, _ := cond["lastTransitionTime"].(string)
		return true, model.MissedShutdown(parseTime(shutdown), parseTime(noticed))
	}
	return false, false
}

// parseTime reads an RFC 3339 time; the zero time when it can't.
func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// harness is the Agent's harness, claude-code when unset.
func harness(agent *c4v1beta1.Agent) string {
	if agent.Spec.Harness == "" {
		return string(c4v1beta1.HarnessClaudeCode)
	}
	return string(agent.Spec.Harness)
}

// relatedEnv lists repositories as name=url pairs, sorted by name.
func relatedEnv(repos map[string]string) string {
	pairs := make([]string, 0, len(repos))
	for _, name := range slices.Sorted(maps.Keys(repos)) {
		pairs = append(pairs, name+"="+repos[name])
	}
	return strings.Join(pairs, ",")
}

// gitCredentialsVolume is the volume of the agent Git Secret's credentials.
const gitCredentialsVolume = "git-credentials"

// gitReadVolume is the volume of the credential that reads the project's
// other repositories.
const gitReadVolume = "git-read"

// The keys of a Git credential Secret: its user name and its token.
const (
	gitSecretUsernameKey = "username"
	gitSecretTokenKey    = "token"
)

// credentialVolumes are the run's credential Secrets as files, which the
// kubelet keeps up to date: the agent Git Secret's username and token,
// which thopus-agent takes up when the operator mints the token again
// during the run, where the environment keeps the one it started with; and
// the credential that reads the project's other repositories, with the
// variable that names its folder (#418).
func credentialVolumes(run sandboxRun) ([]corev1.VolumeMount, []corev1.Volume, []corev1.EnvVar) {
	var mounts []corev1.VolumeMount
	var volumes []corev1.Volume
	var env []corev1.EnvVar
	if run.gitSecret != "" {
		mounts = append(mounts, corev1.VolumeMount{Name: gitCredentialsVolume, MountPath: agentrunner.GitCredentialsDir,
			ReadOnly: true})
		volumes = append(volumes, gitCredentials(run.gitSecret))
	}
	if run.readSecret != "" {
		mounts = append(mounts, corev1.VolumeMount{Name: gitReadVolume, MountPath: agentrunner.GitReadDir, ReadOnly: true})
		volumes = append(volumes, secretFiles(gitReadVolume, run.readSecret))
		env = append(env, corev1.EnvVar{Name: agentrunner.EnvGitReadDir, Value: agentrunner.GitReadDir})
	}
	return mounts, volumes, env
}

// gitCredentials is the volume of Secret secret's username and token, and no
// other key of it.
func gitCredentials(secret string) corev1.Volume {
	return secretFiles(gitCredentialsVolume, secret)
}

// secretFiles is the volume name of Secret secret's username and token, and
// no other key of it.
func secretFiles(name, secret string) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
		SecretName: secret,
		Items: []corev1.KeyToPath{{Key: gitSecretUsernameKey, Path: gitSecretUsernameKey},
			{Key: gitSecretTokenKey, Path: gitSecretTokenKey}},
	}}}
}

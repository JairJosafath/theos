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
	"cmp"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The per-project CI runner pool (docs/plans/done/ci-runner-isolation.md, step 3).
const (
	// LabelCIRunner marks the pool's pods; the project's CI NetworkPolicy selects it.
	LabelCIRunner = "factory.thopus.io/ci-runner"
	// LabelCIGitProvider names the GitProvider a pool pod registers to, and
	// LabelCILabel the job label it takes.
	LabelCIGitProvider = "factory.thopus.io/git-provider"
	LabelCILabel       = "factory.thopus.io/ci-label"
	// ciRunnerValue is the value of LabelCIRunner.
	ciRunnerValue = "true"
	// CIRunnerRecordFinalizer keeps an ended pod, with its final status, until
	// the pool has read how it ended: a pod deleted mid-job stays readable by
	// the Task that asks who cancelled its job (model.Canceller). Only the
	// pool drops it, at the record's expiry or with the Project (#1697).
	CIRunnerRecordFinalizer = "factory.thopus.io/ci-runner-record"
	// AnnotationRunnerFate is the pool's verdict on an ended pod: RunnerFateEnded
	// or RunnerFateLost.
	AnnotationRunnerFate = "factory.thopus.io/runner-fate"
	// AnnotationRunnerSpec names the spec a pool pod was built from
	// (runnerSpecHash); a pod of another spec than its pool's is replaced
	// once idle (#1700).
	AnnotationRunnerSpec = "factory.thopus.io/runner-spec"
	// RunnerFateEnded is a pod whose runner ran its one job and exited on its
	// own; RunnerFateLost one deleted, evicted or killed before its job ended.
	// The Task reads them as model.CIJob.PodFate.
	RunnerFateEnded = model.PodFateEnded
	RunnerFateLost  = model.PodFateLost
	// AnnotationRunnerFailure is on a lost pod that failed on its own, nobody
	// deleting it: the container that ended non-zero (register, runner) or
	// the pod's status reason. The pool backs off from such failures (#1699).
	AnnotationRunnerFailure = "factory.thopus.io/runner-failure"
	// AnnotationRunnerFateAt is when the pool recorded the fate, RFC3339Nano:
	// a deletionTimestamp has only seconds, too coarse for the backoff.
	AnnotationRunnerFateAt = "factory.thopus.io/runner-fate-at"
	// CINetworkPolicyName is the NetworkPolicy that fences the pool's pods.
	CINetworkPolicyName = "c4-ci-runner"
	// CIJobEnvConfigMap holds the variables the runner gives every job
	// (env_file in hack/runner/config.yaml): the Go caches' paths.
	CIJobEnvConfigMap = "c4-ci-runner-env"
	// ciRunnerContainer runs the runner daemon and its jobs.
	ciRunnerContainer = "runner"
	// ciGoCacheMount is where a pool pod mounts the project's Go cache.
	ciGoCacheMount = "/cache/go"
	// ciRunnerTokenKey is the key of the registration token in its Secret.
	ciRunnerTokenKey = "token"
)

// CIJobEnv is the job.env of CIJobEnvConfigMap: the caches under ciGoCacheMount.
const CIJobEnv = "GOCACHE=" + ciGoCacheMount + "/build\nGOLANGCI_LINT_CACHE=" + ciGoCacheMount + "/golangci-lint\n"

// runnerPodInput is what buildRunnerPod needs: the project's namespace, the
// GitProvider's name and URL, the Secret holding its runner registration token,
// the label's spec, whether the project keeps a CI Go cache (the claim
// CIGoCacheClaim, under the operator's --go-cache-storage-class), and the shared pull
// Secrets the Project reconciler copies into the namespace
// (--shared-pull-secret), listed as the sandbox pods list them (#2032).
type runnerPodInput struct {
	namespace, provider, gitURL, tokenSecret string
	runner                                   c4v1beta1.CIRunnerSpec
	goCache                                  bool
	pullSecrets                              []string
	// env, when set, makes the pod one of a test environment's pool
	// (buildEnvRunnerPod): runner.Image registers it, and the jobs run on
	// the environment's image.
	env *envRunnerInput
}

// ciRunnerTokenSecret names the Secret with a GitProvider's runner registration token.
func ciRunnerTokenSecret(provider string) string { return "c4-ci-runner-" + provider }

// buildRunnerPod is the pod of one single-job runner, a pure function of its
// input. The init container registers it, ephemeral, named after the pod, and
// alone holds the registration token; the runner container, where the job runs,
// has no ServiceAccount token and never restarts: it exits when its job ends and
// the pool replaces the pod. Checkouts and /tmp are in memory; the Go cache,
// when the label has one, is the project's own claim CIGoCacheClaim, or,
// with freshGoCache, the pod's own emptyDir seeded from the image, so a
// release links nothing an earlier job wrote (#1141).
func buildRunnerPod(in runnerPodInput) *corev1.Pod {
	if in.env != nil {
		return buildEnvRunnerPod(in)
	}
	goCache := in.runner.GoCache && in.goCache
	registerEnv := []corev1.EnvVar{
		{Name: model.RunnerInstanceEnv, Value: in.gitURL},
		{Name: "RUNNER_TOKEN", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: in.tokenSecret}, Key: "token"}}},
		{Name: "RUNNER_LABELS", Value: in.runner.Label + ":host"},
		{Name: "RUNNER_EPHEMERAL", Value: "1"},
		{Name: "RUNNER_NAME", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{
			FieldPath: "metadata.name"}}},
	}
	small := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m"), corev1.ResourceMemory: resource.MustParse("128Mi")},
	}
	data := corev1.VolumeMount{Name: "data", MountPath: "/data"}
	inits := []corev1.Container{{
		Name: "register", Image: in.runner.Image, Command: []string{"c4-runner-register"},
		Env: registerEnv, Resources: small, VolumeMounts: []corev1.VolumeMount{data},
	}}
	mounts := []corev1.VolumeMount{data,
		{Name: "work", MountPath: "/data/work"},
		{Name: "tmp", MountPath: "/tmp"},
	}
	volumes := []corev1.Volume{
		{Name: "data", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{Name: "work", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
			Medium: corev1.StorageMediumMemory, SizeLimit: new(resource.MustParse("2Gi"))}}},
		{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
			Medium: corev1.StorageMediumMemory, SizeLimit: new(resource.MustParse("1Gi"))}}},
	}
	fresh := in.runner.FreshGoCache && !goCache
	if goCache || fresh {
		cache := corev1.VolumeMount{Name: goCacheVolume, MountPath: ciGoCacheMount}
		// c4-go-cache copies the image's warm cache, about 3 GB, and the
		// pages it writes count against its memory limit until written back:
		// under small's 128Mi it was OOMKilled (#466). It takes the label's
		// resources, as the runner does; an init container's resources don't
		// add to the runner's, so the pod asks for no more.
		inits = append(inits, corev1.Container{
			Name: goCacheVolume, Image: in.runner.Image, Command: []string{"c4-go-cache", ciGoCacheMount},
			Resources: in.runner.Resources, VolumeMounts: []corev1.VolumeMount{cache},
		})
		mounts = append(mounts, cache,
			corev1.VolumeMount{Name: "job-env", MountPath: model.RunnerJobEnvPath, SubPath: "job.env"})
		// The project's CI claim, which no sandbox mounts, or, for a release label, an
		// emptyDir on the node's disk that c4-go-cache seeds from the image's
		// warm cache (about 3 GB) and the pod takes with it (#1141).
		source := corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
			SizeLimit: new(resource.MustParse("16Gi"))}}
		if goCache {
			source = corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: CIGoCacheClaim}}
		}
		volumes = append(volumes,
			corev1.Volume{Name: goCacheVolume, VolumeSource: source},
			corev1.Volume{Name: "job-env", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: CIJobEnvConfigMap}}}})
	}
	// The pod runs as the namespace's default ServiceAccount, which names no
	// pull Secret, and a kubelet won't hand a pod without credentials an
	// image pulled with them, so the pod lists the shared ones (#2032).
	pullSecrets := make([]corev1.LocalObjectReference, 0, len(in.pullSecrets))
	for _, name := range in.pullSecrets {
		pullSecrets = append(pullSecrets, corev1.LocalObjectReference{Name: name})
	}
	labels := projectLabels(in.namespace)
	labels[LabelCIRunner] = ciRunnerValue
	labels[LabelCIGitProvider] = in.provider
	labels[LabelCILabel] = in.runner.Label
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "ci-" + in.provider + "-" + in.runner.Label + "-",
			Namespace:    in.namespace,
			Labels:       labels,
			Finalizers:   []string{CIRunnerRecordFinalizer},
		},
		Spec: corev1.PodSpec{
			RestartPolicy:                corev1.RestartPolicyNever,
			AutomountServiceAccountToken: new(false),
			ImagePullSecrets:             pullSecrets,
			InitContainers:               inits,
			Containers: []corev1.Container{{
				Name: ciRunnerContainer, Image: in.runner.Image, Resources: in.runner.Resources, VolumeMounts: mounts,
			}},
			Volumes: volumes,
		},
	}
}

// DefaultRunnerBackoff is how long a pool waits to start a pod after one
// failed on its own, doubled per failure since the pool's last ended job up
// to MaxRunnerBackoff, so a broken registration (a bad token, a Git host
// down) costs a pod and a token call every few minutes, not every few
// seconds (#1699).
const (
	DefaultRunnerBackoff = 10 * time.Second
	MaxRunnerBackoff     = 5 * time.Minute
)

// runnerBackoff is the wait after the n-th failure in a row: base doubled
// n-1 times, at most MaxRunnerBackoff; zero for no failure.
func runnerBackoff(base time.Duration, n int) time.Duration {
	if n <= 0 {
		return 0
	}
	wait := base
	for i := 1; i < n && wait < MaxRunnerBackoff; i++ {
		wait *= 2
	}
	return min(wait, MaxRunnerBackoff)
}

// runnerPodFailure tells how a pool pod failed on its own: the init container
// that registers it or the runner container ended non-zero, by name, or the
// pod is Failed or disrupted, by its status reason. Empty for a pod still
// running, one that ended its job, and one somebody is deleting, which is no
// failure of the pool's.
func runnerPodFailure(pod *corev1.Pod) string {
	if pod.DeletionTimestamp != nil {
		return ""
	}
	for _, cs := range slices.Concat(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses) {
		if term := cs.State.Terminated; term != nil && term.ExitCode != 0 {
			return cs.Name
		}
	}
	if pod.Status.Phase == corev1.PodFailed || podDisrupted(pod) {
		return cmp.Or(pod.Status.Reason, string(corev1.PodFailed))
	}
	return ""
}

// runnerPodFate tells how a pool pod ended: RunnerFateEnded when its runner ran
// its job and exited on its own (phase Succeeded, nobody deleting it);
// RunnerFateLost when someone deleted it, the node disrupted it, or its runner
// container ended non-zero; empty while it still runs. The pool asks once, the
// first time it sees the pod ended or being deleted, and writes the answer as
// AnnotationRunnerFate before it deletes the pod itself.
func runnerPodFate(pod *corev1.Pod) string {
	if pod.DeletionTimestamp != nil || podDisrupted(pod) || pod.Status.Phase == corev1.PodFailed {
		return RunnerFateLost
	}
	for _, cs := range pod.Status.ContainerStatuses {
		if term := cs.State.Terminated; cs.Name == ciRunnerContainer && term != nil && term.ExitCode != 0 {
			return RunnerFateLost
		}
	}
	if pod.Status.Phase == corev1.PodSucceeded {
		return RunnerFateEnded
	}
	return ""
}

// fenceEgress is what a fenced pod may reach: cluster DNS (the peers of
// --cluster-dns, ClusterDNSPeers; none means DefaultClusterDNS, never every
// address), the in-cluster Git hosts in gitNamespaces, and HTTPS to public
// addresses (the model API, package registries). The Kubernetes API and every
// other in-cluster service stay out of reach. The agent sandboxes' and the CI
// runners' policies share it. The DNS peers are copied, so a policy edited in
// place never changes the reconciler's configuration.
func fenceEgress(dns []networkingv1.NetworkPolicyPeer, gitNamespaces []string) []networkingv1.NetworkPolicyEgressRule {
	if len(dns) == 0 {
		dns, _ = ClusterDNSPeers(nil) // the default parses
	}
	peers := make([]networkingv1.NetworkPolicyPeer, len(dns))
	for i := range dns {
		peers[i] = *dns[i].DeepCopy()
	}
	tcp, udp := corev1.ProtocolTCP, corev1.ProtocolUDP
	port53, https := intstr.FromInt32(53), intstr.FromInt32(443)
	egress := make([]networkingv1.NetworkPolicyEgressRule, 0, 2+len(gitNamespaces))
	egress = append(egress,
		networkingv1.NetworkPolicyEgressRule{
			To:    peers,
			Ports: []networkingv1.NetworkPolicyPort{{Protocol: &udp, Port: &port53}, {Protocol: &tcp, Port: &port53}},
		},
		networkingv1.NetworkPolicyEgressRule{
			To: []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{
				CIDR: "0.0.0.0/0", Except: model.PrivateRanges()}}},
			Ports: []networkingv1.NetworkPolicyPort{{Protocol: &tcp, Port: &https}},
		})
	for _, ns := range gitNamespaces {
		egress = append(egress, networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: ns}},
		}}})
	}
	return egress
}

// fencePolicySpec is the spec of a policy that fences the pods with label
// selector: no ingress, fenceEgress out.
func fencePolicySpec(selector map[string]string, egress []networkingv1.NetworkPolicyEgressRule) networkingv1.NetworkPolicySpec {
	return networkingv1.NetworkPolicySpec{
		PodSelector: metav1.LabelSelector{MatchLabels: selector},
		PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
		Egress:      egress,
	}
}

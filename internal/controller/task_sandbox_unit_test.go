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
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/gitea"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

func TestBuildSandboxWorkspace(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	size := resource.MustParse("3Gi")
	for _, tt := range []struct {
		name       string
		memory     *resource.Quantity
		wantMedium corev1.StorageMedium
	}{
		{name: "on disk by default", wantMedium: corev1.StorageMediumDefault},
		{name: "in memory when asked, capped", memory: &size, wantMedium: corev1.StorageMediumMemory},
	} {
		t.Run(tt.name, func(t *testing.T) {
			run := sandboxRun{
				task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status:    &c4v1beta1.TaskStatus{Round: 1},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
				name:      "add-crop-r1-implement", role: "implement",
				workspaceMemory: tt.memory,
			}
			sandbox, err := buildSandbox(run, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var pod corev1.PodSpec
			spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
				t.Fatal(err)
			}
			dir := pod.Volumes[0].EmptyDir
			if dir == nil || dir.Medium != tt.wantMedium {
				t.Fatalf("workspace volume %+v, want medium %q", pod.Volumes[0], tt.wantMedium)
			}
			if tt.memory != nil && (dir.SizeLimit == nil || !dir.SizeLimit.Equal(*tt.memory)) {
				t.Errorf("size limit %v, want %v", dir.SizeLimit, tt.memory)
			}
		})
	}
}

func TestBuildSandboxGoCache(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		cache bool
	}{
		{name: "none by default"},
		{name: "the project's sandbox claim when set (#120)", cache: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			agent := &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")}
			agent.Spec.Image = "thopus/agent-go:dev"
			agent.Spec.Env = []corev1.EnvVar{{Name: "GOCACHE", Value: "/agent/own"}}
			run := sandboxRun{
				task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status:    &c4v1beta1.TaskStatus{Round: 1},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     agent,
				name:      "add-crop-r1-implement", role: "implement",
				goCache: tt.cache,
			}
			sandbox, err := buildSandbox(run, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var pod corev1.PodSpec
			spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
				t.Fatal(err)
			}
			var claims []string
			for _, v := range pod.Volumes {
				if v.HostPath != nil {
					t.Errorf("volume %s mounts %s from the node (#120)", v.Name, v.HostPath.Path)
				}
				if v.PersistentVolumeClaim != nil {
					claims = append(claims, v.PersistentVolumeClaim.ClaimName)
				}
			}
			env := map[string][]string{}
			for _, e := range pod.Containers[0].Env {
				env[e.Name] = append(env[e.Name], e.Value)
			}
			if !tt.cache {
				if len(claims) != 0 || len(pod.InitContainers) != 0 || len(pod.Containers[0].VolumeMounts) != 3 {
					t.Fatalf("claims %v, init containers %d, mounts %v; want none", claims,
						len(pod.InitContainers), pod.Containers[0].VolumeMounts)
				}
				if _, ok := env["GOCACHE"]; ok && len(env["GOCACHE"]) != 1 {
					t.Errorf("GOCACHE %v without a cache, want only the Agent's own", env["GOCACHE"])
				}
				return
			}
			// Never CI's claim: Go trusts its cache, and agents run untrusted code.
			if !reflect.DeepEqual(claims, []string{SandboxGoCacheClaim}) {
				t.Errorf("claims %v, want only %q", claims, SandboxGoCacheClaim)
			}
			want := corev1.VolumeMount{Name: goCacheVolume, MountPath: goCacheMount}
			if mounts := pod.Containers[0].VolumeMounts; len(mounts) != 4 || !reflect.DeepEqual(mounts[3], want) {
				t.Errorf("agent mounts %v, want the workspace, the checkpoint, the pod's annotations and %v", mounts, want)
			}
			// The Agent's own setting comes last, so it wins.
			if got := env["GOCACHE"]; !reflect.DeepEqual(got, []string{"/cache/go/build", "/agent/own"}) {
				t.Errorf("GOCACHE %v, want the shared cache, then the Agent's own", got)
			}
			if got := env["GOLANGCI_LINT_CACHE"]; !reflect.DeepEqual(got, []string{"/cache/go/golangci-lint"}) {
				t.Errorf("GOLANGCI_LINT_CACHE %v", got)
			}
			if len(pod.InitContainers) != 1 {
				t.Fatalf("init containers %v, want the cache's", pod.InitContainers)
			}
			init := pod.InitContainers[0]
			if init.Image != agent.Spec.Image || !reflect.DeepEqual(init.VolumeMounts, []corev1.VolumeMount{want}) ||
				!reflect.DeepEqual(init.Command, []string{"sh", "-c", goCachePrepShell}) {
				t.Errorf("init container %+v, want c4-go-cache in the agent's image with only the cache", init)
			}
		})
	}
}

func TestRunStateReadsOnlyItsSandboxsPod(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(SandboxGVK.GroupVersion().WithKind("SandboxList"), &unstructured.UnstructuredList{})
	created := metav1.NewTime(time.Now().Truncate(time.Second))
	for _, tt := range []struct {
		name     string
		podOwner types.UID
		wantDone bool
	}{
		{name: "the pod this sandbox started", podOwner: "sandbox-2", wantDone: true},
		// A conflict round starts a sandbox with the name of an earlier one, maybe
		// in the same second; its pod is not collected yet.
		{name: "the pod of an earlier sandbox with this name", podOwner: "sandbox-1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox := newSandbox()
			sandbox.SetNamespace("apps")
			sandbox.SetName("add-crop-r1-implement")
			sandbox.SetUID("sandbox-2")
			sandbox.SetCreationTimestamp(created)
			owner := *metav1.NewControllerRef(sandbox, SandboxGVK)
			owner.UID = tt.podOwner
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-implement",
					CreationTimestamp: created, OwnerReferences: []metav1.OwnerReference{owner}},
				Status: corev1.PodStatus{Phase: corev1.PodSucceeded, ContainerStatuses: []corev1.ContainerStatus{{
					Name: "agent", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
						Reason: "Completed", Message: `{"role":"implement","commit":"sha-2"}`}},
				}}},
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sandbox, pod).Build()
			state, err := runState(context.Background(), c, "apps", "add-crop-r1-implement", "")
			if err != nil {
				t.Fatal(err)
			}
			if !state.Started || state.Done != tt.wantDone {
				t.Fatalf("started %v, done %v; want started, done %v", state.Started, state.Done, tt.wantDone)
			}
		})
	}
}

func TestRunStateTellsAReplacedPod(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	for _, tt := range []struct {
		name        string
		pod         types.UID // the pod under the sandbox now; empty for none
		startedOn   string
		interrupted bool
	}{
		{name: "the first pod the operator sees", pod: "pod-1"},
		{name: "the pod the run started on", pod: "pod-1", startedOn: "pod-1"},
		// A forced delete: Agent Sandbox starts the round over in a new pod.
		{name: "a replacement pod", pod: "pod-2", startedOn: "pod-1", interrupted: true},
		{name: "the pod gone, not yet replaced", startedOn: "pod-1", interrupted: true},
		{name: "no pod yet"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox := newSandbox()
			sandbox.SetNamespace("apps")
			sandbox.SetName("add-crop-r1-implement")
			sandbox.SetUID("sandbox-1")
			objs := []client.Object{sandbox}
			if tt.pod != "" {
				objs = append(objs, &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-implement", UID: tt.pod,
						OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sandbox, SandboxGVK)}},
					Status: corev1.PodStatus{Phase: corev1.PodRunning},
				})
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
			state, err := runState(context.Background(), c, "apps", "add-crop-r1-implement", tt.startedOn)
			if err != nil {
				t.Fatal(err)
			}
			if state.Pod != string(tt.pod) {
				t.Errorf("pod %q; want %q", state.Pod, tt.pod)
			}
			if state.Done != tt.interrupted || state.Interrupted != tt.interrupted || state.Result != nil {
				t.Errorf("runState() = %+v; want done and interrupted %v, no result", state, tt.interrupted)
			}
		})
	}
}

func TestRunStateTellsAnInterruptedRun(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(SandboxGVK.GroupVersion().WithKind("SandboxList"), &unstructured.UnstructuredList{})
	disrupted := []corev1.PodCondition{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue,
		Reason: "TerminationByKubelet"}}
	for _, tt := range []struct {
		name        string
		reason      string
		conditions  []corev1.PodCondition
		term        corev1.ContainerStateTerminated
		interrupted bool
	}{
		{name: "thopus-agent told to stop", term: corev1.ContainerStateTerminated{Reason: "Completed",
			Message: `{"role":"implement","error":"claude failed: signal: killed","interrupted":true}`},
			interrupted: true},
		{name: "the agent killed on its own", term: corev1.ContainerStateTerminated{Reason: "Completed",
			Message: `{"role":"implement","error":"claude failed: signal: killed"}`}},
		{name: "an evicted pod", reason: "Evicted", term: corev1.ContainerStateTerminated{Reason: "Error",
			ExitCode: 137}, interrupted: true},
		{name: "a pod ended by a node shutdown", conditions: disrupted,
			term: corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 143}, interrupted: true},
		{name: "a container lost across a node restart",
			term: corev1.ContainerStateTerminated{Reason: "ContainerStatusUnknown", ExitCode: 137}, interrupted: true},
		{name: "a container containerd lost across a node restart",
			term: corev1.ContainerStateTerminated{Reason: "Unknown", ExitCode: 255}, interrupted: true},
		{name: "thopus-agent stopped at the pod's deadline", reason: "DeadlineExceeded",
			term: corev1.ContainerStateTerminated{Reason: "Completed",
				Message: `{"role":"implement","error":"claude failed: signal: killed","interrupted":true}`}},
		{name: "an out-of-memory kill", term: corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137}},
		{name: "an out-of-memory kill, then evicted", reason: "Evicted",
			term: corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox := newSandbox()
			sandbox.SetNamespace("apps")
			sandbox.SetName("add-crop-r1-implement")
			sandbox.SetUID("sandbox-1")
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-implement",
					OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sandbox, SandboxGVK)}},
				Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: tt.reason, Conditions: tt.conditions,
					ContainerStatuses: []corev1.ContainerStatus{{
						Name: "agent", State: corev1.ContainerState{Terminated: &tt.term},
					}}},
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sandbox, pod).Build()
			state, err := runState(context.Background(), c, "apps", "add-crop-r1-implement", "")
			if err != nil {
				t.Fatal(err)
			}
			if !state.Done || state.Interrupted != tt.interrupted {
				t.Errorf("runState() = %+v, want done, interrupted %v", state, tt.interrupted)
			}
		})
	}
}

func TestRunStateTellsAClusterOutage(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(SandboxGVK.GroupVersion().WithKind("SandboxList"), &unstructured.UnstructuredList{})
	shutdown := time.Date(2026, 10, 3, 9, 58, 49, 0, time.UTC)
	onTime, late := shutdown.Add(2*time.Second), shutdown.Add(7*time.Hour)
	lost := &corev1.ContainerStateTerminated{Reason: "ContainerStatusUnknown", ExitCode: 137}
	for _, tt := range []struct {
		name        string
		expired     time.Time
		reason      string
		term        *corev1.ContainerStateTerminated // nil: the pod is gone
		interrupted bool
		failure     string
	}{
		{name: "the pod gone at the shutdown time", expired: onTime,
			failure: "the sandbox reached its shutdown time"},
		// The cluster was down at the shutdown time; Agent Sandbox noticed it, and
		// deleted the pod, once the cluster was back.
		{name: "the pod gone in an outage past the shutdown time", expired: late, interrupted: true,
			failure: "the cluster was down at the sandbox's shutdown time"},
		{name: "a container lost at the shutdown time", expired: onTime, term: lost,
			failure: "ContainerStatusUnknown (exit code 137)"},
		{name: "a container lost in an outage past the shutdown time", expired: late, term: lost, interrupted: true,
			failure: "ContainerStatusUnknown (exit code 137)"},
		{name: "thopus-agent stopped by Agent Sandbox after an outage", expired: late,
			term: &corev1.ContainerStateTerminated{Reason: "Completed",
				Message: `{"role":"review","error":"claude failed: signal: terminated","interrupted":true}`},
			interrupted: true},
		{name: "the pod's deadline before an outage", expired: late, reason: "DeadlineExceeded",
			term:    &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 143},
			failure: "Error (exit code 143)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox := newSandbox()
			sandbox.SetNamespace("apps")
			sandbox.SetName("add-crop-r1-review-a1")
			sandbox.SetUID("sandbox-1")
			sandbox.Object["spec"] = map[string]any{"shutdownTime": shutdown.Format(time.RFC3339)}
			sandbox.Object["status"] = map[string]any{"conditions": []any{map[string]any{
				"type": "Ready", "status": "False", "reason": "SandboxExpired",
				"lastTransitionTime": tt.expired.Format(time.RFC3339)}}}
			objects := []client.Object{sandbox}
			if tt.term != nil {
				objects = append(objects, &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-review-a1",
						OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sandbox, SandboxGVK)}},
					Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: tt.reason,
						ContainerStatuses: []corev1.ContainerStatus{{
							Name: "agent", State: corev1.ContainerState{Terminated: tt.term},
						}}},
				})
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
			state, err := runState(context.Background(), c, "apps", "add-crop-r1-review-a1", "")
			if err != nil {
				t.Fatal(err)
			}
			if !state.Done || state.Interrupted != tt.interrupted || tt.failure != "" && state.Failure != tt.failure {
				t.Errorf("runState() = %+v, want done, interrupted %v, failure %q", state, tt.interrupted, tt.failure)
			}
		})
	}
}

func TestRunStateTellsADeadlineAcrossAnOutage(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(SandboxGVK.GroupVersion().WithKind("SandboxList"), &unstructured.UnstructuredList{})
	started := time.Date(2026, 10, 3, 8, 48, 49, 0, time.UTC)
	deadline := started.Add(time.Hour)
	stopped := `{"role":"implement","error":"claude failed: signal: terminated","interrupted":true}`
	for _, tt := range []struct {
		name        string
		term        corev1.ContainerStateTerminated
		interrupted bool
	}{
		{name: "thopus-agent stopped at the deadline", interrupted: false,
			term: corev1.ContainerStateTerminated{Reason: "Completed", Message: stopped,
				FinishedAt: metav1.NewTime(deadline.Add(3 * time.Second))}},
		{name: "killed after its grace period", interrupted: false,
			term: corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 137,
				FinishedAt: metav1.NewTime(deadline.Add(31 * time.Second))}},
		{name: "thopus-agent stopped when the node came back", interrupted: true,
			term: corev1.ContainerStateTerminated{Reason: "Completed", Message: stopped,
				FinishedAt: metav1.NewTime(deadline.Add(5 * time.Minute))}},
		{name: "died with the node before the deadline", interrupted: true,
			term: corev1.ContainerStateTerminated{Reason: "Unknown", ExitCode: 255,
				FinishedAt: metav1.NewTime(deadline.Add(-20 * time.Minute))}},
		{name: "lost by containerd, finished when the node came back", interrupted: true,
			term: corev1.ContainerStateTerminated{Reason: "Unknown", ExitCode: 255, Message: stopped,
				FinishedAt: metav1.NewTime(deadline.Add(76 * time.Second))}},
		{name: "lost by containerd without a result", interrupted: true,
			term: corev1.ContainerStateTerminated{Reason: "Unknown", ExitCode: 255,
				FinishedAt: metav1.NewTime(deadline.Add(76 * time.Second))}},
		{name: "a container lost across the node restart", interrupted: true,
			term: corev1.ContainerStateTerminated{Reason: "ContainerStatusUnknown", ExitCode: 137}},
		{name: "a result written before the outage stands", interrupted: false,
			term: corev1.ContainerStateTerminated{Reason: "Completed",
				Message:    `{"role":"implement","commit":"abc123","summary":"done"}`,
				FinishedAt: metav1.NewTime(deadline.Add(-20 * time.Minute))}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox := newSandbox()
			sandbox.SetNamespace("apps")
			sandbox.SetName("add-crop-r1-implement")
			sandbox.SetUID("sandbox-1")
			seconds := int64(time.Hour / time.Second)
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-implement",
					OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sandbox, SandboxGVK)}},
				Spec: corev1.PodSpec{ActiveDeadlineSeconds: &seconds},
				Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "DeadlineExceeded",
					StartTime: &metav1.Time{Time: started},
					ContainerStatuses: []corev1.ContainerStatus{{
						Name: "agent", State: corev1.ContainerState{Terminated: &tt.term},
					}}},
			}
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sandbox, pod).Build()
			state, err := runState(context.Background(), c, "apps", "add-crop-r1-implement", "")
			if err != nil {
				t.Fatal(err)
			}
			if !state.Done || state.Interrupted != tt.interrupted {
				t.Errorf("runState() = %+v, want done, interrupted %v", state, tt.interrupted)
			}
		})
	}
}

func TestBuildSandboxStandardChangeEnv(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	gated := []string{"Makefile", ".gitea/"}
	for _, tt := range []struct {
		name    string
		role    string
		allowed []string
		resumed bool
		want    map[string]string // name to value; "" means absent
	}{
		{name: "a gated implementer", role: "implement", allowed: gated,
			want: map[string]string{agentrunner.EnvAllowedPaths: "Makefile,.gitea/", agentrunner.EnvResumed: ""}},
		{name: "a gated reviewer", role: "review", allowed: gated,
			want: map[string]string{agentrunner.EnvAllowedPaths: "Makefile,.gitea/", agentrunner.EnvResumed: ""}},
		{name: "a resumed implementer", role: "implement", resumed: true,
			want: map[string]string{agentrunner.EnvAllowedPaths: "", agentrunner.EnvResumed: "true"}},
		{name: "neither", role: "implement",
			want: map[string]string{agentrunner.EnvAllowedPaths: "", agentrunner.EnvResumed: ""}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			task := &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")}
			task.Spec.Issue, task.Spec.AllowedProtectedPaths = 2, tt.allowed
			run := sandboxRun{
				task:      task,
				status:    &c4v1beta1.TaskStatus{Round: 1},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
				name:      "add-crop-r1-" + tt.role, role: tt.role,
				allowedPaths: task.Spec.AllowedProtectedPaths, resumed: tt.resumed,
			}
			sandbox, err := buildSandbox(run, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var pod corev1.PodSpec
			spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{}
			for _, e := range pod.Containers[0].Env {
				env[e.Name] = e.Value
			}
			for name, want := range tt.want {
				got, ok := env[name]
				if want == "" && ok {
					t.Errorf("%s = %q, want it unset", name, got)
				}
				if want != "" && got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestRunStateReadsTheProposal(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(SandboxGVK, &unstructured.Unstructured{})
	sandbox := newSandbox()
	sandbox.SetNamespace("apps")
	sandbox.SetName("add-crop-r1-implement")
	sandbox.SetUID("sandbox-1")
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "apps", Name: "add-crop-r1-implement",
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sandbox, SandboxGVK)}},
		Status: corev1.PodStatus{Phase: corev1.PodSucceeded, ContainerStatuses: []corev1.ContainerStatus{{
			Name: "agent", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				Reason: "Completed", Message: `{"role":"implement","commit":"sha-1","empty":true,` +
					`"proposal":{"branch":"standard/add-crop","paths":["Makefile"],"reason":"make dist"}}`}},
		}}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(sandbox, pod).Build()
	state, err := runState(context.Background(), c, "apps", "add-crop-r1-implement", "")
	if err != nil {
		t.Fatal(err)
	}
	want := &model.Proposal{Branch: "standard/add-crop", Paths: []string{"Makefile"}, Reason: "make dist"}
	if state.Result == nil || !reflect.DeepEqual(state.Result.Proposal, want) || !state.Result.Empty {
		t.Fatalf("result %+v; want proposal %+v and empty", state.Result, want)
	}
}

// podOf reads the pod spec of a built Sandbox.
func podOf(t *testing.T, sandbox *unstructured.Unstructured) corev1.PodSpec {
	t.Helper()
	var pod corev1.PodSpec
	spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
		t.Fatal(err)
	}
	return pod
}

func envNames(env []corev1.EnvVar) []string {
	names := make([]string, 0, len(env))
	for _, e := range env {
		names = append(names, e.Name)
	}
	return names
}

func TestBuildSandboxImplementEnv(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	sandbox, err := buildSandbox(sandboxRun{
		task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
		status:    &c4v1beta1.TaskStatus{Round: 2, Branch: "task/add-crop"},
		container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
		agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
		name:      "add-crop-r2-implement", role: model.RoleImplementer, gitSecret: "image-shrink-agent-git",
	}, scheme, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"THOPUS_ROLE", "THOPUS_REPO_URL", "THOPUS_BRANCH", "THOPUS_BASE", "THOPUS_GOAL", "THOPUS_CONTEXT", "THOPUS_PROJECT",
		"THOPUS_CONTAINER", "THOPUS_TASK", "THOPUS_ROUND", "THOPUS_MAX_ROUNDS", "THOPUS_HARNESS", "THOPUS_PROTECTED_PATHS",
		"THOPUS_GIT_USERNAME", "THOPUS_GIT_TOKEN", "THOPUS_GIT_CREDENTIALS_DIR", "THOPUS_CHECKPOINT_DIR"}
	if got := envNames(podOf(t, sandbox).Containers[0].Env); !reflect.DeepEqual(got, want) {
		t.Errorf("env %v, want %v", got, want)
	}
	if got := sandbox.GetLabels(); got[c4v1beta1.LabelContainer] != "image-shrink" || got[c4v1beta1.LabelBrief] != "" {
		t.Errorf("labels %v, want the Container's and no Brief's", got)
	}
}

// The Go package registry comes from the GitProvider's URL and owner, in
// cluster or not, and goes to thopus-agent; the go command asks only thopus-agent's
// loopback proxy, never a list with the public proxy after the registry, which
// it would ask for a factory module the registry lacks. The Agent's own setting
// comes last, so it wins.
func TestBuildSandboxGoProxy(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, url string
		own       []corev1.EnvVar
		want      []corev1.EnvVar
	}{
		{name: "an in-cluster Gitea", url: "http://gitea.gitea.svc.cluster.local:3000", want: []corev1.EnvVar{
			{Name: "THOPUS_GO_REGISTRY", Value: "http://gitea.gitea.svc.cluster.local:3000/api/packages/apps/go"},
			{Name: "GOPROXY", Value: "http://127.0.0.1:3127,direct"},
			{Name: "GONOSUMDB", Value: "thopus.local"},
		}},
		{name: "an external Gitea", url: "https://git.example.com/", want: []corev1.EnvVar{
			{Name: "THOPUS_GO_REGISTRY", Value: "https://git.example.com/api/packages/apps/go"},
			{Name: "GOPROXY", Value: "http://127.0.0.1:3127,direct"},
			{Name: "GONOSUMDB", Value: "thopus.local"},
		}},
		{name: "the Agent's own", url: "https://git.example.com", own: []corev1.EnvVar{{Name: "GOPROXY", Value: "off"}},
			want: []corev1.EnvVar{
				{Name: "THOPUS_GO_REGISTRY", Value: "https://git.example.com/api/packages/apps/go"},
				{Name: "GOPROXY", Value: "http://127.0.0.1:3127,direct"},
				{Name: "GONOSUMDB", Value: "thopus.local"},
				{Name: "GOPROXY", Value: "off"},
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := gitea.Client{}.Provider(ports.Config{URL: tt.url, Owner: "apps",
				Credentials: ports.Credentials{Token: "t"}})
			if err != nil {
				t.Fatal(err)
			}
			repo := provider.Repository("image-shrink")
			agent := &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")}
			agent.Spec.Env = tt.own
			sandbox, err := buildSandbox(sandboxRun{
				task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status:    &c4v1beta1.TaskStatus{Round: 1, Branch: "task/add-crop"},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     agent, name: "add-crop-r1-implement", role: model.RoleImplementer,
				repoURL: repo.CloneURL, gitSecret: "image-shrink-agent-git", goProxy: repo.GoProxy,
			}, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var got []corev1.EnvVar
			for _, e := range podOf(t, sandbox).Containers[0].Env {
				if strings.HasPrefix(e.Name, "GO") || e.Name == "THOPUS_GO_REGISTRY" {
					got = append(got, e)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Go env %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBuildSandboxGoModules covers #80: the environment a run gets for the
// owner's Go modules, by where the host keeps them. A host with a module
// proxy has the loopback proxy and no GOPRIVATE, which would fetch the
// factory's paths from a host that doesn't exist. A host that serves a
// module from its repository has GOPRIVATE for the owner's paths and no
// proxy of ours, so go fetches them with the Git credential in ~/.netrc. A
// host with neither gets nothing.
func TestBuildSandboxGoModules(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const registry, owners = "https://git.example.com/api/packages/apps/go", "github.com/apps"
	loopback := []corev1.EnvVar{
		{Name: "THOPUS_GO_REGISTRY", Value: registry},
		{Name: "GOPROXY", Value: "http://127.0.0.1:3127,direct"},
		{Name: "GONOSUMDB", Value: "thopus.local"},
	}
	for _, tt := range []struct {
		name               string
		goProxy, goPrivate string
		want               []corev1.EnvVar
	}{
		{name: "a module proxy of the host's", goProxy: registry, want: loopback},
		{name: "modules served from their repositories", goPrivate: owners,
			want: []corev1.EnvVar{{Name: "GOPRIVATE", Value: owners}}},
		{name: "a host that names both has its proxy asked", goProxy: registry, goPrivate: owners, want: loopback},
		{name: "a host with neither"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox, err := buildSandbox(sandboxRun{
				task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status:    &c4v1beta1.TaskStatus{Round: 1, Branch: "task/add-crop"},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
				name:      "add-crop-r1-implement", role: model.RoleImplementer,
				repoURL: "https://github.com/apps/image-shrink.git", gitSecret: "image-shrink-agent-git",
				goProxy: tt.goProxy, goPrivate: tt.goPrivate,
			}, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var got []corev1.EnvVar
			for _, e := range podOf(t, sandbox).Containers[0].Env {
				if strings.HasPrefix(e.Name, "GO") || e.Name == "THOPUS_GO_REGISTRY" {
					got = append(got, e)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Go env %v, want %v", got, tt.want)
			}
		})
	}
}

// The npm scope and registry and the PyPI index come from the GitProvider's
// URL and owner by default, in cluster or not, with no token env: the pod
// installs with the agent bot's Git token. A spec.packages of its own sends
// its scope and URLs, and its Secrets' readToken as the token envs, optional
// so a Secret without one still runs the pod.
func TestBuildSandboxPackages(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, url           string
		packages            ports.Packages
		npmSecret, pySecret string
		want                []corev1.EnvVar
	}{
		{name: "an in-cluster Gitea", url: "http://gitea.gitea.svc.cluster.local:3000", want: []corev1.EnvVar{
			{Name: "THOPUS_NPM_SCOPE", Value: "@thopus"},
			{Name: "THOPUS_NPM_REGISTRY", Value: "http://gitea.gitea.svc.cluster.local:3000/api/packages/apps/npm/"},
			{Name: "THOPUS_PYPI_INDEX", Value: "http://gitea.gitea.svc.cluster.local:3000/api/packages/apps/pypi/simple"},
		}},
		{name: "an external Gitea", url: "https://git.example.com/", want: []corev1.EnvVar{
			{Name: "THOPUS_NPM_SCOPE", Value: "@thopus"},
			{Name: "THOPUS_NPM_REGISTRY", Value: "https://git.example.com/api/packages/apps/npm/"},
			{Name: "THOPUS_PYPI_INDEX", Value: "https://git.example.com/api/packages/apps/pypi/simple"},
		}},
		{name: "a spec.packages of its own", url: "https://git.example.com",
			packages: ports.Packages{NpmScope: "@acme", NpmRegistry: "https://npm.example.com/registry",
				PyPIIndex: "https://pypi.example.com/simple", PyPIUpload: "https://pypi.example.com/upload"},
			npmSecret: "acme-npm", pySecret: "acme-pypi",
			want: []corev1.EnvVar{
				{Name: "THOPUS_NPM_SCOPE", Value: "@acme"},
				{Name: "THOPUS_NPM_REGISTRY", Value: "https://npm.example.com/registry/"},
				readTokenEnv("THOPUS_NPM_TOKEN", "acme-npm"),
				{Name: "THOPUS_PYPI_INDEX", Value: "https://pypi.example.com/simple"},
				readTokenEnv("THOPUS_PYPI_TOKEN", "acme-pypi"),
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			provider, err := gitea.Client{}.Provider(ports.Config{URL: tt.url, Owner: "apps",
				Credentials: ports.Credentials{Token: "t"}, Packages: tt.packages})
			if err != nil {
				t.Fatal(err)
			}
			repo := provider.Repository("image-shrink")
			for _, role := range []string{model.RoleImplementer, model.RoleReviewer} {
				sandbox, err := buildSandbox(sandboxRun{
					task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
					status:    &c4v1beta1.TaskStatus{Round: 1, Branch: "task/add-crop"},
					container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
					agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
					name:      "add-crop-r1-" + role, role: role,
					repoURL: repo.CloneURL, gitSecret: "image-shrink-agent-git",
					npmScope: repo.NpmScope, npmRegistry: repo.NpmRegistry, pypiIndex: repo.PyPIIndex,
					npmSecret: tt.npmSecret, pypiSecret: tt.pySecret,
				}, scheme, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				var got []corev1.EnvVar
				for _, e := range podOf(t, sandbox).Containers[0].Env {
					if strings.HasPrefix(e.Name, "THOPUS_NPM_") || strings.HasPrefix(e.Name, "THOPUS_PYPI_") {
						got = append(got, e)
					}
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("%s: package env %v, want %v", role, got, tt.want)
				}
			}
		})
	}
	// The planner's pod gets none, as with Go: task_plan.go passes no
	// package field (TestBuildSandboxPlanEnv has its whole env).
	t.Run("the planner", func(t *testing.T) {
		sandbox, err := buildSandbox(sandboxRun{
			task:   &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "cel-lens-plan-4")},
			status: &c4v1beta1.TaskStatus{Round: 1, Branch: "plan/4"},
			agent:  &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")},
			name:   "cel-lens-plan-4-r1-plan", role: model.RolePlanner,
			repoURL: "http://gitea/apps/brief-cel-lens.git", gitSecret: "brief-cel-lens-git",
			brief: "cel-lens", briefRound: 4,
		}, scheme, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range podOf(t, sandbox).Containers[0].Env {
			if strings.HasPrefix(e.Name, "THOPUS_NPM_") || strings.HasPrefix(e.Name, "THOPUS_PYPI_") {
				t.Errorf("planner pod has %s=%q, want no package env", e.Name, e.Value)
			}
		}
	})
}

func TestBuildSandboxPlanEnv(t *testing.T) {
	if model.RolePlanner != agentrunner.RolePlan {
		t.Fatalf("model.RolePlanner = %q, but thopus-agent plans as %q", model.RolePlanner, agentrunner.RolePlan)
	}
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, goal, feedback string
		want                 []corev1.EnvVar
	}{
		{name: "a first try", want: []corev1.EnvVar{
			{Name: "THOPUS_ROLE", Value: "plan"},
			{Name: "THOPUS_REPO_URL", Value: "http://gitea/apps/brief-cel-lens.git"},
			{Name: "THOPUS_BRANCH", Value: "plan/4"},
			{Name: "THOPUS_BASE", Value: "main"},
			{Name: "THOPUS_BRIEF", Value: "cel-lens"},
			{Name: "THOPUS_PROJECT", Value: "apps"},
			{Name: "THOPUS_TASK", Value: "cel-lens-plan-4"},
			{Name: "THOPUS_ROUND", Value: "4"},
			{Name: "THOPUS_MAX_ROUNDS", Value: "3"},
			{Name: "THOPUS_HARNESS", Value: "stand-in"},
			secretEnv("THOPUS_GIT_USERNAME", "brief-cel-lens-git", "username"),
			secretEnv("THOPUS_GIT_TOKEN", "brief-cel-lens-git", "token"),
			{Name: "THOPUS_GIT_CREDENTIALS_DIR", Value: "/etc/thopus-agent/git"},
			{Name: "THOPUS_MODEL", Value: "opus"},
			{Name: "THOPUS_AGENT_SESSION_TOKEN_LIMIT", Value: "130000"},
			{Name: "THOPUS_CHECKPOINT_DIR", Value: "/checkpoint"},
		}},
		{name: "a try after a refusal, with a goal", goal: "Keep it small.", feedback: "The Brief refused the plan:\nx",
			want: []corev1.EnvVar{
				{Name: "THOPUS_ROLE", Value: "plan"},
				{Name: "THOPUS_REPO_URL", Value: "http://gitea/apps/brief-cel-lens.git"},
				{Name: "THOPUS_BRANCH", Value: "plan/4"},
				{Name: "THOPUS_BASE", Value: "main"},
				{Name: "THOPUS_BRIEF", Value: "cel-lens"},
				{Name: "THOPUS_GOAL", Value: "Keep it small."},
				{Name: "THOPUS_PROJECT", Value: "apps"},
				{Name: "THOPUS_TASK", Value: "cel-lens-plan-4"},
				{Name: "THOPUS_ROUND", Value: "4"},
				{Name: "THOPUS_MAX_ROUNDS", Value: "3"},
				{Name: "THOPUS_HARNESS", Value: "stand-in"},
				secretEnv("THOPUS_GIT_USERNAME", "brief-cel-lens-git", "username"),
				secretEnv("THOPUS_GIT_TOKEN", "brief-cel-lens-git", "token"),
				{Name: "THOPUS_GIT_CREDENTIALS_DIR", Value: "/etc/thopus-agent/git"},
				{Name: "THOPUS_MODEL", Value: "opus"},
				{Name: "THOPUS_AGENT_SESSION_TOKEN_LIMIT", Value: "130000"},
				{Name: "THOPUS_CHECKPOINT_DIR", Value: "/checkpoint"},
				{Name: "THOPUS_FEEDBACK", Value: "The Brief refused the plan:\nx"},
			}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			task := &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "cel-lens-plan-4")}
			task.Spec.Goal = tt.goal
			agent := &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")}
			agent.Spec.Harness, agent.Spec.Model = "stand-in", "opus"
			agent.Spec.SessionTokenLimit = 130000
			sandbox, err := buildSandbox(sandboxRun{
				task:   task,
				status: &c4v1beta1.TaskStatus{Round: 2, Branch: "plan/4", Feedback: tt.feedback},
				agent:  agent, name: "cel-lens-plan-4-r2-plan", role: model.RolePlanner,
				repoURL: "http://gitea/apps/brief-cel-lens.git", gitSecret: "brief-cel-lens-git", goal: tt.goal,
				maxRounds: 3, brief: "cel-lens", briefRound: 4,
			}, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if got := podOf(t, sandbox).Containers[0].Env; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("env\n%v\nwant\n%v", got, tt.want)
			}
			want := map[string]string{LabelTask: "cel-lens-plan-4", c4v1beta1.LabelProject: "apps",
				LabelAgentSandbox: "true", c4v1beta1.LabelBrief: "cel-lens"}
			if got := sandbox.GetLabels(); !reflect.DeepEqual(got, want) {
				t.Errorf("labels %v, want %v", got, want)
			}
		})
	}
}

func TestBuildSandboxSharedPullSecrets(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	implement := sandboxRun{
		task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
		status:    &c4v1beta1.TaskStatus{Round: 1},
		container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
		agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
		name:      "add-crop-r1-implement", role: model.RoleImplementer,
	}
	plan := sandboxRun{
		task:   &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "plan-shop")},
		status: &c4v1beta1.TaskStatus{Round: 1},
		agent:  &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "planner")},
		name:   "plan-shop-r1-plan", role: model.RolePlanner, brief: "shop", briefRound: 1,
	}
	for _, tt := range []struct {
		name    string
		run     sandboxRun
		secrets []string
		want    []corev1.LocalObjectReference
	}{
		{name: "none without --shared-pull-secret", run: implement},
		{name: "an implement run lists them", run: implement, secrets: []string{"ghcr", "quay"},
			want: []corev1.LocalObjectReference{{Name: "ghcr"}, {Name: "quay"}}},
		{name: "a plan run lists them", run: plan, secrets: []string{"ghcr"},
			want: []corev1.LocalObjectReference{{Name: "ghcr"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			run := tt.run
			run.pullSecrets = tt.secrets
			sandbox, err := buildSandbox(run, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if got := podOf(t, sandbox).ImagePullSecrets; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("imagePullSecrets %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBuildSandboxModelProxy checks what a sandbox gets of its Agent's
// credentials: on the shared token, no Secret at all, only the model proxy's
// address and the placeholder; on a Secret of its own, the Secret as env; a
// stand-in, nothing (#1136).
func TestBuildSandboxModelProxy(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	const proxy = "http://c4-model-proxy.thopus-system.svc:8080"
	withSecret := func(name string) *c4v1beta1.Agent {
		return &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude"), Spec: c4v1beta1.AgentSpec{
			CredentialsSecretRef: &c4v1beta1.LocalRef{Name: name}}}
	}
	r := &TaskReconciler{SharedSecrets: []string{"claude-credentials"}, SourceNamespace: "thopus-system",
		ModelProxyURL: proxy}
	for _, tt := range []struct {
		name      string
		agent     *c4v1beta1.Agent
		r         *TaskReconciler
		wantProxy bool
		wantFrom  string
	}{
		{name: "the shared token goes through the proxy", agent: withSecret("claude-credentials"), r: r,
			wantProxy: true},
		{name: "another Secret comes in as env", agent: withSecret("my-token"), r: r, wantFrom: "my-token"},
		{name: "a stand-in has neither", agent: &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "stand-in")}, r: r},
		{name: "the shared token without a proxy comes in as env", agent: withSecret("claude-credentials"),
			r:        &TaskReconciler{SharedSecrets: []string{"claude-credentials"}, SourceNamespace: "thopus-system"},
			wantFrom: "claude-credentials"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sandbox, err := buildSandbox(sandboxRun{
				task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status:    &c4v1beta1.TaskStatus{Round: 1},
				container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:     tt.agent, name: "add-crop-r1-implement", role: model.RoleImplementer,
				gitSecret: "image-shrink-agent-git", modelProxyURL: tt.r.sandboxModelProxy(tt.agent),
			}, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			pod := podOf(t, sandbox)
			env := map[string]string{}
			for _, e := range pod.Containers[0].Env {
				env[e.Name] = e.Value
				// The Git credentials come from the Container's Git Secret, and only they.
				if ref := e.ValueFrom; ref != nil && ref.SecretKeyRef != nil && ref.SecretKeyRef.Name != "image-shrink-agent-git" {
					t.Errorf("env %s reads a key of Secret %s", e.Name, ref.SecretKeyRef.Name)
				}
			}
			for _, v := range pod.Volumes {
				// #418: the Container's Git Secret is mounted, its username and
				// token and no other key, so a token minted again reaches the run.
				if v.Secret != nil && (v.Secret.SecretName != "image-shrink-agent-git" ||
					!reflect.DeepEqual(v.Secret.Items, []corev1.KeyToPath{{Key: "username", Path: "username"},
						{Key: "token", Path: "token"}})) {
					t.Errorf("volume %s mounts Secret %s, keys %v", v.Name, v.Secret.SecretName, v.Secret.Items)
				}
			}
			if env[agentrunner.EnvGitCredentialsDir] != agentrunner.GitCredentialsDir {
				t.Errorf("%s = %q, want the mounted Git Secret's folder", agentrunner.EnvGitCredentialsDir,
					env[agentrunner.EnvGitCredentialsDir])
			}
			var from []string
			for _, f := range pod.Containers[0].EnvFrom {
				if f.SecretRef != nil {
					from = append(from, f.SecretRef.Name)
				}
			}
			if tt.wantFrom == "" && len(from) > 0 || tt.wantFrom != "" && !reflect.DeepEqual(from, []string{tt.wantFrom}) {
				t.Errorf("envFrom Secrets %v, want %q", from, tt.wantFrom)
			}
			wantURL, wantToken := "", ""
			if tt.wantProxy {
				wantURL, wantToken = proxy, "c4-model-proxy"
			}
			if env["ANTHROPIC_BASE_URL"] != wantURL || env["ANTHROPIC_AUTH_TOKEN"] != wantToken {
				t.Errorf("proxy env %q %q, want %q %q", env["ANTHROPIC_BASE_URL"], env["ANTHROPIC_AUTH_TOKEN"],
					wantURL, wantToken)
			}
		})
	}
}

// A run's leases reach its sandbox as THOPUS_ENV_<NAME>_URL, the token by a
// key of the Task's token Secret, the pinned certificate when the lease has
// one, and their names and descriptions for the prompt
// (docs/plans/done/test-environments.md, T4 and T13); a run with none gets none.
func TestBuildSandboxTestEnvironments(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	run := sandboxRun{
		task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
		status:    &c4v1beta1.TaskStatus{Round: 1, Branch: "task/add-crop"},
		container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
		agent:     &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")},
		name:      "add-crop-r1-implement", role: model.RoleImplementer, gitSecret: "image-shrink-agent-git",
	}
	envOf := func(t *testing.T, run sandboxRun) []corev1.EnvVar {
		t.Helper()
		sandbox, err := buildSandbox(run, scheme, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return podOf(t, sandbox).Containers[0].Env
	}
	for _, e := range envOf(t, run) {
		if strings.HasPrefix(e.Name, "THOPUS_ENV") {
			t.Errorf("a run without leases has %s", e.Name)
		}
	}

	run.environments = []runEnvironment{
		{name: "browser", description: "Chromium with Playwright", tokenSecret: "add-crop-test-environments",
			lease: ports.Lease{ID: "browser-0123456789", Endpoint: "http://10.244.0.7:7070"}},
		{name: "android-34", tokenSecret: "add-crop-test-environments",
			lease: ports.Lease{ID: "android-34-0123456789", Endpoint: "https://203.0.113.7:7070", CA: "PEM"}},
	}
	got := map[string]corev1.EnvVar{}
	for _, e := range envOf(t, run) {
		got[e.Name] = e
	}
	if got["THOPUS_ENV_BROWSER_URL"].Value != "http://10.244.0.7:7070" ||
		got["THOPUS_ENV_ANDROID_34_URL"].Value != "https://203.0.113.7:7070" {
		t.Errorf("endpoints %v and %v, want the leases'", got["THOPUS_ENV_BROWSER_URL"], got["THOPUS_ENV_ANDROID_34_URL"])
	}
	token := got["THOPUS_ENV_BROWSER_TOKEN"]
	if token.Value != "" || token.ValueFrom == nil || token.ValueFrom.SecretKeyRef.Name != "add-crop-test-environments" ||
		token.ValueFrom.SecretKeyRef.Key != "browser-0123456789" {
		t.Errorf("token %+v, want its lease's key of the Task's token Secret, never a value", token)
	}
	if _, ok := got["THOPUS_ENV_BROWSER_CA"]; ok || got["THOPUS_ENV_ANDROID_34_CA"].Value != "PEM" {
		t.Errorf("certificates %v and %v, want only the remote lease's", got["THOPUS_ENV_BROWSER_CA"],
			got["THOPUS_ENV_ANDROID_34_CA"])
	}
	want := `[{"name":"browser","description":"Chromium with Playwright"},{"name":"android-34"}]`
	if listed := got[agentrunner.EnvEnvironments].Value; listed != want {
		t.Errorf("%s = %s, want %s", agentrunner.EnvEnvironments, listed, want)
	}
}

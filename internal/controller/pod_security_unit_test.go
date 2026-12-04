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
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	psaapi "k8s.io/pod-security-admission/api"
	psapolicy "k8s.io/pod-security-admission/policy"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// podSecurityRefusals is what Pod Security admission at level refuses in spec,
// as the API server's own checks see it: empty when the pod is admitted.
func podSecurityRefusals(t *testing.T, level psaapi.Level, spec *corev1.PodSpec) []string {
	t.Helper()
	evaluator, err := psapolicy.NewEvaluator(psapolicy.DefaultChecks(), nil)
	if err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{Spec: *spec}
	var refusals []string
	for _, r := range evaluator.EvaluatePod(psaapi.LevelVersion{Level: level, Version: psaapi.LatestVersion()},
		&pod.ObjectMeta, &pod.Spec) {
		if !r.Allowed {
			refusals = append(refusals, fmt.Sprintf("%s: %s", r.ForbiddenReason, r.ForbiddenDetail))
		}
	}
	return refusals
}

// plainSandboxPodSpec is the pod spec of a plain sandbox run, with or without the
// project's Go cache.
func plainSandboxPodSpec(t *testing.T, goCache bool) *corev1.PodSpec {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := c4v1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	agent := &c4v1beta1.Agent{ObjectMeta: objectMeta("apps", "claude")}
	agent.Spec.Image = "thopus/agent-go:dev"
	sandbox, err := buildSandbox(sandboxRun{
		task:      &c4v1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
		status:    &c4v1beta1.TaskStatus{Round: 1},
		container: &c4v1beta1.Container{ObjectMeta: objectMeta("apps", "image-shrink")},
		agent:     agent,
		name:      "add-crop-r1-implement", role: "implement",
		goCache: goCache,
	}, scheme, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var pod corev1.PodSpec
	spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
		t.Fatal(err)
	}
	return &pod
}

// The pods the operator starts in a project namespace are admitted where Pod
// Security enforces baseline, with the Go caches and without (#120): a
// hostPath volume, which the caches were, is the first thing baseline refuses.
// The check is the API server's own, k8s.io/pod-security-admission.
func TestProjectPodsPassPodSecurityBaseline(t *testing.T) {
	runner := func(label string, goCache, fresh bool) *corev1.PodSpec {
		return &buildRunnerPod(runnerPodInput{namespace: "shop", provider: "gitea", tokenSecret: ciRunnerTokenSecret("gitea"),
			runner:  c4v1beta1.CIRunnerSpec{Label: label, Image: "thopus/gitea-runner-go:dev", GoCache: !fresh, FreshGoCache: fresh},
			goCache: goCache}).Spec
	}
	for name, spec := range map[string]*corev1.PodSpec{
		"a sandbox, by default":                  plainSandboxPodSpec(t, false),
		"a sandbox with the project's Go cache":  plainSandboxPodSpec(t, true),
		"a go pool pod, by default":              runner("go", false, false),
		"a go pool pod with the project's cache": runner("go", true, false),
		"a go-release pool pod, its fresh cache": runner("go-release", true, true),
	} {
		t.Run(name, func(t *testing.T) {
			if refused := podSecurityRefusals(t, psaapi.LevelBaseline, spec); len(refused) != 0 {
				t.Errorf("Pod Security baseline refuses it: %v", refused)
			}
			// restricted also wants a non-root user, no capabilities and a
			// seccomp profile, which the agent and runner images don't run
			// with yet; its volume rule, the caches' part, already passes.
			for _, refused := range podSecurityRefusals(t, psaapi.LevelRestricted, spec) {
				if strings.Contains(refused, "volume") {
					t.Errorf("Pod Security restricted refuses a volume: %s", refused)
				}
			}
		})
	}
}

// The check above sees what #120 was about: the sandbox cache as it was, a
// directory on the node, is refused at baseline.
func TestPodSecurityBaselineRefusesTheOldNodeCache(t *testing.T) {
	spec := plainSandboxPodSpec(t, false)
	dirOrCreate := corev1.HostPathDirectoryOrCreate
	spec.Volumes = append(spec.Volumes, corev1.Volume{Name: goCacheVolume, VolumeSource: corev1.VolumeSource{
		HostPath: &corev1.HostPathVolumeSource{Path: "/var/cache/thopus/go/sandbox", Type: &dirOrCreate}}})
	if refused := podSecurityRefusals(t, psaapi.LevelBaseline, spec); len(refused) == 0 {
		t.Error("baseline admits a hostPath cache; the check sees nothing")
	}
}

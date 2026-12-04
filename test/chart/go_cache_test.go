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

package chart

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

const runnersTemplate = "templates/gitea/runners.yaml"

var (
	// goCacheFlag finds the operator's --go-cache-* flags.
	goCacheFlag = regexp.MustCompile(`(?m)^\s*- --(go-cache-[a-z-]+)=(\S+)$`)
	// nodeDirectory finds a hostPath volume or a retired cache flag.
	nodeDirectory = regexp.MustCompile(`(?m)^\s*hostPath:|--(sandbox|ci)-go-cache=`)
)

// renderChart renders the whole chart with the values sets.
func renderChart(t *testing.T, sets ...string) (string, error) {
	t.Helper()
	args := make([]string, 0, 5+2*len(sets))
	args = append(args, "template", release, chartDir, "--namespace", releaseNS)
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	out, err := exec.Command(helmBinary(t), args...).CombinedOutput()
	return string(out), err
}

// goRunner is the shared go runner's Deployment and, when it has one, its
// cache's claim, from a rendering of runners.yaml.
func goRunner(t *testing.T, out string) (*appsv1.Deployment, *corev1.PersistentVolumeClaim) {
	t.Helper()
	var deploy *appsv1.Deployment
	var claim *corev1.PersistentVolumeClaim
	for doc := range strings.SplitSeq(out, "\n---\n") {
		var meta struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if err := yaml.Unmarshal([]byte(doc), &meta); err != nil {
			t.Fatalf("a document: %v\n%s", err, doc)
		}
		switch {
		case meta.Kind == "Deployment" && meta.Metadata.Name == "gitea-runner-go":
			deploy = &appsv1.Deployment{}
			if err := yaml.Unmarshal([]byte(doc), deploy); err != nil {
				t.Fatal(err)
			}
		case meta.Kind == "PersistentVolumeClaim" && meta.Metadata.Name == "gitea-runner-go-go-cache":
			claim = &corev1.PersistentVolumeClaim{}
			if err := yaml.Unmarshal([]byte(doc), claim); err != nil {
				t.Fatal(err)
			}
		}
	}
	if deploy == nil {
		t.Fatalf("no gitea-runner-go Deployment in\n%s", out)
	}
	return deploy, claim
}

// goCacheVolume is the go runner's go-cache volume.
func goCacheVolume(t *testing.T, deploy *appsv1.Deployment) corev1.Volume {
	t.Helper()
	for _, v := range deploy.Spec.Template.Spec.Volumes {
		if v.Name == "go-cache" {
			return v
		}
	}
	t.Fatal("the go runner has no go-cache volume")
	return corev1.Volume{}
}

// TestChartGoCaches covers #120: the default chart mounts no node directory,
// which a namespace enforcing Pod Security baseline refuses, and gives the
// operator no cache claims, so pods build on their image's warm cache and the
// shared go runner keeps its cache in an emptyDir; goCache.storageClass gives
// the operator's claims and the runner a claim of its own in that class.
func TestChartGoCaches(t *testing.T) {
	out, err := renderChart(t)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	if m := nodeDirectory.FindAllString(out, -1); len(m) != 0 {
		t.Errorf("the default chart mounts the node's disk or sets a retired flag: %q", m)
	}
	if m := goCacheFlag.FindAllString(out, -1); len(m) != 0 {
		t.Errorf("the default chart sets %q; want no claims", m)
	}
	runners, err := renderOne(t, runnersTemplate)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, runners)
	}
	deploy, claim := goRunner(t, runners)
	if v := goCacheVolume(t, deploy); v.EmptyDir == nil || claim != nil {
		t.Errorf("the go runner's cache is %+v, claim %v; want an emptyDir and no claim", v.VolumeSource, claim)
	}

	sets := []string{"goCache.storageClass=nfs", "goCache.size=20Gi"}
	out, err = renderChart(t, sets...)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, out)
	}
	flags := map[string]string{}
	for _, m := range goCacheFlag.FindAllStringSubmatch(out, -1) {
		flags[m[1]] = m[2]
	}
	want := map[string]string{"go-cache-storage-class": "nfs", "go-cache-size": "20Gi",
		"go-cache-access-mode": "ReadWriteMany"}
	for k, v := range want {
		if flags[k] != v {
			t.Errorf("--%s is %q; want %q (all: %v)", k, flags[k], v, flags)
		}
	}
	if m := nodeDirectory.FindAllString(out, -1); len(m) != 0 {
		t.Errorf("with a class the chart mounts the node's disk: %q", m)
	}
	runners, err = renderOne(t, runnersTemplate, sets...)
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, runners)
	}
	deploy, claim = goRunner(t, runners)
	v := goCacheVolume(t, deploy)
	if v.PersistentVolumeClaim == nil || v.PersistentVolumeClaim.ClaimName != "gitea-runner-go-go-cache" || claim == nil {
		t.Fatalf("the go runner's cache is %+v, claim %v; want claim gitea-runner-go-go-cache", v.VolumeSource, claim)
	}
	if claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName != "nfs" ||
		claim.Spec.Resources.Requests.Storage().String() != "20Gi" ||
		len(claim.Spec.AccessModes) != 1 || claim.Spec.AccessModes[0] != corev1.ReadWriteMany {
		t.Errorf("claim %+v; want nfs, 20Gi, ReadWriteMany", claim.Spec)
	}

	// Without the runner's goCache, no cache, claimed or not.
	runners, err = renderOne(t, runnersTemplate, "goCache.storageClass=nfs", "runners.go.goCache=false")
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, runners)
	}
	if strings.Contains(runners, "go-cache") {
		t.Errorf("runners.go.goCache=false still renders a cache:\n%s", runners)
	}

	// A node directory, as values before #120 gave it, is refused by name.
	if out, err := renderOne(t, runnersTemplate, "runners.go.goCache=/var/cache/thopus/go/ci"); err == nil ||
		!strings.Contains(out, "runners.go.goCache is true or false since #120") {
		t.Errorf("a node directory as runners.go.goCache renders, or fails unclearly: %v\n%s", err, out)
	}
}

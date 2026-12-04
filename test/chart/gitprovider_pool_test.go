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
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"
)

const runnersSource = "templates/gitea/runners.yaml"

// TestGitProvidersCarryRunnerPool (#1698): since the chart's shared runners
// register for the templates organization only, a project's checks run on
// the per-project pool its GitProvider's spec.ci.giteaActions.runners names.
// Every GitProvider the chart renders, the Gitea projects' in ConfigMap
// thopus-catalog and the user's in thopus-gitproviders, carries a pool
// with a runner for each runs-on label of the templates' check workflows, on
// the image the shared runner of that label runs, and the go one with the
// Go cache.
func TestGitProvidersCarryRunnerPool(t *testing.T) {
	helm := helmBinary(t)
	labels := checkLabels(t)
	if len(labels) == 0 {
		t.Fatal("no check workflow under templates/ names a runs-on label")
	}

	args := []string{"template", release, chartDir, "--namespace", releaseNS,
		"--show-only", catalogSource, "--show-only", gitProvidersSource, "--show-only", runnersSource,
		"--set", "gitea.projects={" + project + "}",
		"--set", "gitProviders[0].namespace=" + project, "--set", "gitProviders[0].url=http://git.example:3000",
		"--set", "gitProviders[0].owner=" + project, "--set", "gitProviders[0].existingSecret=git-credentials"}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(helm, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("helm %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}

	// The shared runner Deployments' images by label, and both ConfigMaps' objects.
	images := map[string]string{}
	objects := map[string]string{}
	reader := utilyaml.NewYAMLReader(bufio.NewReader(&stdout))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(doc)) == 0 {
			continue
		}
		obj, _, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
		if err != nil {
			t.Fatalf("decode: %v\n%s", err, doc)
		}
		switch o := obj.(type) {
		case *corev1.ConfigMap:
			objects[o.Name] = o.Data["objects.yaml"]
		case *appsv1.Deployment:
			if label, ok := strings.CutPrefix(o.Name, "gitea-runner-"); ok {
				for _, c := range o.Spec.Template.Spec.Containers {
					if c.Name == "runner" {
						images[label] = c.Image
					}
				}
			}
		}
	}
	for _, label := range labels {
		if images[label] == "" {
			t.Errorf("the chart renders no shared runner Deployment gitea-runner-%s with a runner container", label)
		}
	}

	var gitProviders []*unstructured.Unstructured
	for _, cm := range []string{catalogConfigMap, gitProvidersConfigMap} {
		n := 0
		for _, o := range decodeObjects(t, objects[cm]) {
			if o.GetKind() == "GitProvider" {
				gitProviders = append(gitProviders, o)
				n++
			}
		}
		if n == 0 {
			t.Errorf("ConfigMap %s holds no GitProvider", cm)
		}
	}
	for _, gp := range gitProviders {
		runners, _, _ := unstructured.NestedSlice(gp.Object, "spec", "ci", "giteaActions", "runners")
		pool := map[string]map[string]any{}
		for _, r := range runners {
			if m, ok := r.(map[string]any); ok {
				label, _ := m["label"].(string)
				pool[label] = m
			}
		}
		for _, label := range labels {
			r, ok := pool[label]
			if !ok {
				t.Errorf("GitProvider %s/%s has no %s runner in spec.ci.giteaActions.runners; the templates' checks run on it",
					gp.GetNamespace(), gp.GetName(), label)
				continue
			}
			if size, _ := r["size"].(int64); size < 1 {
				t.Errorf("GitProvider %s/%s's %s runner has size %d, want at least 1", gp.GetNamespace(), gp.GetName(), label, size)
			}
			if image, _ := r["image"].(string); image != images[label] {
				t.Errorf("GitProvider %s/%s's %s runner has image %q, want the shared runner's %q",
					gp.GetNamespace(), gp.GetName(), label, image, images[label])
			}
			if goCache, _ := r["goCache"].(bool); label == "go" && !goCache {
				t.Errorf("GitProvider %s/%s's go runner has no goCache", gp.GetNamespace(), gp.GetName())
			}
		}
		checkReleaseRunner(t, gp, pool["go-release"], images["go"])
	}
	if _, ok := images["go-release"]; ok {
		t.Error("the chart renders a shared gitea-runner-go-release; go-release is a pool label only")
	}
}

// checkReleaseRunner (#1141): gitea-release's release job runs on go-release,
// a pool label with no shared runner, on the go image, with a fresh Go cache
// and never the project's.
func checkReleaseRunner(t *testing.T, gp *unstructured.Unstructured, r map[string]any, goImage string) {
	t.Helper()
	if r == nil {
		t.Errorf("GitProvider %s/%s has no go-release runner; gitea-release's release job runs on it",
			gp.GetNamespace(), gp.GetName())
		return
	}
	goCache, _ := r["goCache"].(bool)
	fresh, _ := r["freshGoCache"].(bool)
	if image, _ := r["image"].(string); image != goImage || goCache || !fresh {
		t.Errorf("GitProvider %s/%s's go-release runner = %v, want the go image %q, freshGoCache and no goCache",
			gp.GetNamespace(), gp.GetName(), r, goImage)
	}
}

// checkLabels returns the runs-on labels of the templates' check workflows
// (templates/*/.thopus/ci/giteaActions/.gitea/workflows/check.yaml*), sorted
// and unique.
func checkLabels(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "templates", "*", ".thopus", "ci", "giteaActions",
		".gitea", "workflows", "check.yaml*"))
	if err != nil {
		t.Fatal(err)
	}
	runsOn := regexp.MustCompile(`(?m)^\s*runs-on:\s*(\S+)`)
	seen := map[string]bool{}
	var labels []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range runsOn.FindAllStringSubmatch(string(b), -1) {
			if !seen[m[1]] {
				seen[m[1]] = true
				labels = append(labels, m[1])
			}
		}
	}
	return labels
}

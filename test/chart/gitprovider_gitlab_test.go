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
	"os/exec"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"
)

// TestGitLabProviderHasNoRunnerPool299: a gitProviders entry of provider
// gitlab renders a GitProvider of that provider, with its url and owner,
// and no pool of the chart's runners, which GitLab's jobs never reach: they
// run on GitLab's runners. The default entry beside it keeps its pool.
func TestGitLabProviderHasNoRunnerPool299(t *testing.T) {
	helm := helmBinary(t)
	args := []string{"template", release, chartDir, "--namespace", releaseNS, "--show-only", gitProvidersSource,
		"--set", "gitProviders[0].namespace=" + project, "--set", "gitProviders[0].name=gitlab",
		"--set", "gitProviders[0].provider=gitlab", "--set", "gitProviders[0].url=https://gitlab.example.com/gitlab",
		"--set", "gitProviders[0].owner=acme/web", "--set", "gitProviders[0].existingSecret=gitlab-credentials",
		"--set", "gitProviders[1].namespace=" + project, "--set", "gitProviders[1].url=http://git.example:3000",
		"--set", "gitProviders[1].owner=" + project, "--set", "gitProviders[1].existingSecret=git-credentials"}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(helm, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("helm %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	var objects string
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
		if cm, ok := obj.(*corev1.ConfigMap); ok && cm.Name == gitProvidersConfigMap {
			objects = cm.Data["objects.yaml"]
		}
	}
	byName := map[string]*unstructured.Unstructured{}
	for _, o := range decodeObjects(t, objects) {
		byName[o.GetName()] = o
	}
	gl, other := byName["gitlab"], byName["git"]
	if gl == nil || other == nil {
		t.Fatalf("ConfigMap %s holds %v, want GitProviders gitlab and git", gitProvidersConfigMap, byName)
	}
	for field, want := range map[string]string{"provider": "gitlab", "url": "https://gitlab.example.com/gitlab",
		"owner": "acme/web"} {
		if got, _, _ := unstructured.NestedString(gl.Object, "spec", field); got != want {
			t.Errorf("GitProvider gitlab's spec.%s = %q, want %q", field, got, want)
		}
	}
	if _, has, _ := unstructured.NestedMap(gl.Object, "spec", "ci"); has {
		t.Error("GitProvider gitlab has spec.ci: a pool of the chart's runners, which GitLab's jobs never reach")
	}
	if _, has, _ := unstructured.NestedMap(other.Object, "spec", "ci"); !has {
		t.Error("GitProvider git lost its pool of the chart's runners")
	}
}

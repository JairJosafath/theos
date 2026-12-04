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
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/JairJosafath/thopus/internal/modelproxy"
)

// The model proxy (docs/plans/done/model-proxy.md, decisions 2 and 7, #1135) is the
// one place the Claude token is used. The token enters its pod as a Secret
// volume, never as env or through a subPath, so the kubelet refreshes it, and
// only agent sandboxes in the namespaces labelled for the shared token reach
// it.
const (
	modelProxyName        = "c4-model-proxy"
	modelProxyCredentials = "claude-credentials"
	sandboxPodLabel       = "factory.thopus.io/agent-sandbox"
	sharedSecretsNSLabel  = "factory.thopus.io/shared-secrets"
)

// modelProxyObjects is what a render holds of the model proxy.
type modelProxyObjects struct {
	deployment *appsv1.Deployment
	policy     *networkingv1.NetworkPolicy
	service    bool
}

// TestModelProxyChart checks the chart's model proxy: the Deployment, Service
// and NetworkPolicy render with agents.enabled, and nothing of it without.
func TestModelProxyChart(t *testing.T) {
	helm := helmBinary(t)
	out, err := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	checkModelProxy(t, "the chart", out, modelProxyName, modelProxyCredentials)

	out, err = exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS,
		"--set", "agents.enabled=false").Output()
	if err != nil {
		t.Fatalf("helm template agents.enabled=false: %v", err)
	}
	got := decodeModelProxy(t, "the chart without agents", out, modelProxyName)
	if got.deployment != nil || got.policy != nil || got.service {
		t.Errorf("the chart renders the model proxy with agents.enabled=false")
	}
}

// TestModelProxyKustomize checks config/model-proxy's files the same way.
func TestModelProxyKustomize(t *testing.T) {
	var manifests []byte
	for _, f := range []string{"deployment.yaml", "service.yaml", "networkpolicy.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "config", "model-proxy", f))
		if err != nil {
			t.Fatal(err)
		}
		manifests = append(manifests, "\n---\n"...)
		manifests = append(manifests, b...)
	}
	checkModelProxy(t, "config/model-proxy", manifests, "model-proxy", modelProxyCredentials)
}

// checkModelProxy requires the proxy's three objects in manifests, the Secret
// mounted as a whole volume and in no env, and an ingress only from sandboxes.
func checkModelProxy(t *testing.T, where string, manifests []byte, name, secret string) {
	t.Helper()
	got := decodeModelProxy(t, where, manifests, name)
	if !got.service {
		t.Errorf("%s renders no Service %s", where, name)
	}

	if got.deployment == nil {
		t.Errorf("%s renders no Deployment %s", where, name)
	} else {
		checkModelProxyPod(t, where, got.deployment.Spec.Template.Spec, secret)
	}

	if got.policy == nil {
		t.Errorf("%s renders no NetworkPolicy %s", where, name)
	} else {
		checkModelProxyIngress(t, where, got.policy)
	}
}

// checkModelProxyPod requires the Secret as an optional volume with no
// subPath and no Secret in any container's env or envFrom.
func checkModelProxyPod(t *testing.T, where string, pod corev1.PodSpec, secret string) {
	t.Helper()
	var volume string
	for _, v := range pod.Volumes {
		if v.Secret != nil && v.Secret.SecretName == secret {
			volume = v.Name
			// The guide makes the Secret after `helm install --wait`; a required
			// volume keeps the pod ContainerCreating and the install times out (#1627).
			if v.Secret.Optional == nil || !*v.Secret.Optional {
				t.Errorf("%s: volume %s of Secret %s is not optional, so the pod waits for the Secret (#1627)",
					where, v.Name, secret)
			}
		}
	}
	if volume == "" {
		t.Errorf("%s: the Deployment has no volume of Secret %s", where, secret)
		return
	}
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken {
		t.Errorf("%s: the Deployment mounts a ServiceAccount token", where)
	}
	mounted := false
	for _, c := range append(pod.Containers, pod.InitContainers...) {
		for _, m := range c.VolumeMounts {
			if m.Name != volume {
				continue
			}
			mounted = true
			if m.SubPath != "" || m.SubPathExpr != "" {
				t.Errorf("%s: container %s mounts the Secret with a subPath, which the kubelet never refreshes", where, c.Name)
			}
		}
		for _, e := range c.Env {
			if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
				t.Errorf("%s: container %s puts Secret %s in env %s", where, c.Name, e.ValueFrom.SecretKeyRef.Name, e.Name)
			}
		}
		for _, e := range c.EnvFrom {
			if e.SecretRef != nil {
				t.Errorf("%s: container %s puts Secret %s in envFrom", where, c.Name, e.SecretRef.Name)
			}
		}
	}
	if !mounted {
		t.Errorf("%s: no container mounts volume %s", where, volume)
	}
}

// checkModelProxyIngress requires one ingress rule with one peer, from pods
// labelled as sandboxes in namespaces labelled for the shared token.
func checkModelProxyIngress(t *testing.T, where string, p *networkingv1.NetworkPolicy) {
	t.Helper()
	if len(p.Spec.PolicyTypes) != 1 || p.Spec.PolicyTypes[0] != networkingv1.PolicyTypeIngress {
		t.Errorf("%s: NetworkPolicy policyTypes are %v, want [Ingress]", where, p.Spec.PolicyTypes)
	}
	if len(p.Spec.Ingress) != 1 || len(p.Spec.Ingress[0].From) != 1 {
		t.Errorf("%s: NetworkPolicy has %d ingress rules, want one with one from", where, len(p.Spec.Ingress))
		return
	}
	peer := p.Spec.Ingress[0].From[0]
	if peer.NamespaceSelector == nil || peer.NamespaceSelector.MatchLabels[sharedSecretsNSLabel] != "true" ||
		len(peer.NamespaceSelector.MatchExpressions) != 0 {
		t.Errorf("%s: NetworkPolicy ingress namespaceSelector is %v, want only %s=true",
			where, peer.NamespaceSelector, sharedSecretsNSLabel)
	}
	if peer.PodSelector == nil || peer.PodSelector.MatchLabels[sandboxPodLabel] != "true" ||
		len(peer.PodSelector.MatchExpressions) != 0 {
		t.Errorf("%s: NetworkPolicy ingress podSelector is %v, want only %s=true", where, peer.PodSelector, sandboxPodLabel)
	}
	if peer.IPBlock != nil {
		t.Errorf("%s: NetworkPolicy ingress admits an ipBlock", where)
	}
}

// decodeModelProxy picks the proxy's objects named name out of manifests.
func decodeModelProxy(t *testing.T, where string, manifests []byte, name string) modelProxyObjects {
	t.Helper()
	var got modelProxyObjects
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(manifests)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(doc)) == 0 || !strings.Contains(string(doc), "name: "+name+"\n") {
			continue
		}
		obj, _, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
		if err != nil {
			t.Fatalf("%s: decode: %v\n%s", where, err, doc)
		}
		switch o := obj.(type) {
		case *appsv1.Deployment:
			if o.Name == name {
				got.deployment = o
			}
		case *networkingv1.NetworkPolicy:
			if o.Name == name {
				got.policy = o
			}
		case *corev1.Service:
			if o.Name == name {
				got.service = true
			}
		}
	}
	return got
}

// managerModelProxyArg is the flag the manager gets so sandboxes on the shared
// token reach the proxy (docs/plans/done/model-proxy.md decision 5, #1136).
const managerModelProxyArg = "--model-proxy-url="

// TestModelProxyManagerFlag checks that the manager is told where the proxy
// is: the chart passes --model-proxy-url with agents.enabled and not without,
// and config/manager passes it too.
func TestModelProxyManagerFlag(t *testing.T) {
	helm := helmBinary(t)
	out, err := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	want := managerModelProxyArg + "http://" + modelProxyName + "." + releaseNS + ".svc:8080"
	if got := managerArg(t, "the chart", out, managerModelProxyArg); got != want {
		t.Errorf("the chart's manager has %q, want %q", got, want)
	}

	out, err = exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS,
		"--set", "agents.enabled=false").Output()
	if err != nil {
		t.Fatalf("helm template agents.enabled=false: %v", err)
	}
	if got := managerArg(t, "the chart without agents", out, managerModelProxyArg); got != "" {
		t.Errorf("the chart's manager has %q with agents.enabled=false", got)
	}

	manifest, err := os.ReadFile(filepath.Join("..", "..", "config", "manager", "manager.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want = managerModelProxyArg + "http://thopus-model-proxy.thopus-system.svc:8080"
	if got := managerArg(t, "config/manager", manifest, managerModelProxyArg); got != want {
		t.Errorf("config/manager's manager has %q, want %q", got, want)
	}
}

// managerArg returns the manager container's argument starting with prefix,
// or "" when it has none. It fails the test when manifests hold no manager.
func managerArg(t *testing.T, where string, manifests []byte, prefix string) string {
	t.Helper()
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(manifests)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(bytes.TrimSpace(doc)) == 0 || !strings.Contains(string(doc), "kind: Deployment\n") {
			continue
		}
		obj, _, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
		if err != nil {
			t.Fatalf("%s: decode: %v\n%s", where, err, doc)
		}
		d, ok := obj.(*appsv1.Deployment)
		if !ok {
			continue
		}
		for _, c := range d.Spec.Template.Spec.Containers {
			if c.Name != "manager" {
				continue
			}
			for _, a := range c.Args {
				if strings.HasPrefix(a, prefix) {
					return a
				}
			}
			return ""
		}
	}
	t.Fatalf("%s: no Deployment with a manager container", where)
	return ""
}

// namedUpstreamArg is the flag a named upstream of the proxy comes in
// (docs/plans/harnesses.md, decision 3, #58).
const namedUpstreamArg = "--named-upstream="

// modelProxyNamedUpstreams returns the proxy container's --named-upstream
// values in manifests, each checked to parse as the proxy parses it.
func modelProxyNamedUpstreams(t *testing.T, where string, manifests []byte, name string) []string {
	t.Helper()
	got := decodeModelProxy(t, where, manifests, name)
	if got.deployment == nil {
		t.Fatalf("%s renders no Deployment %s", where, name)
	}
	var specs []string
	for _, c := range got.deployment.Spec.Template.Spec.Containers {
		for _, a := range c.Args {
			spec, ok := strings.CutPrefix(a, namedUpstreamArg)
			if !ok {
				continue
			}
			if _, err := modelproxy.ParseUpstream(spec); err != nil {
				t.Errorf("%s: %s%s: the proxy would refuse it: %v", where, namedUpstreamArg, spec, err)
			}
			specs = append(specs, spec)
		}
	}
	return specs
}

// TestModelProxyNamedUpstreams checks agents.modelProxy.upstreams (#58): by
// default the proxy gets openai and gemini, each with its own key in the one
// Secret; config/model-proxy passes the same; a model the user hosts renders
// with no key; and a name or URL the proxy would refuse fails the render
// instead of a pod that never starts.
func TestModelProxyNamedUpstreams(t *testing.T) {
	helm := helmBinary(t)
	out, err := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	want := []string{
		"openai=https://api.openai.com/v1,auth=bearer,key=OPENAI_API_KEY",
		"gemini=https://generativelanguage.googleapis.com,auth=header:x-goog-api-key,key=GEMINI_API_KEY",
	}
	if got := modelProxyNamedUpstreams(t, "the chart", out, modelProxyName); !slices.Equal(got, want) {
		t.Errorf("the chart's proxy has named upstreams %q, want %q", got, want)
	}

	var manifest []byte
	if manifest, err = os.ReadFile(filepath.Join("..", "..", "config", "model-proxy", "deployment.yaml")); err != nil {
		t.Fatal(err)
	}
	if got := modelProxyNamedUpstreams(t, "config/model-proxy", manifest, "model-proxy"); !slices.Equal(got, want) {
		t.Errorf("config/model-proxy's proxy has named upstreams %q, want the chart's %q", got, want)
	}

	values := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(values, []byte(`agents:
  modelProxy:
    upstreams:
    - {name: local, url: "http://ollama.models.svc:11434/v1", auth: none}
    - {name: vllm, url: "https://vllm.example.com/v1", key: VLLM_KEY}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS, "-f", values).Output()
	if err != nil {
		t.Fatalf("helm template with a hosted model: %v", err)
	}
	want = []string{"local=http://ollama.models.svc:11434/v1,auth=none", "vllm=https://vllm.example.com/v1,key=VLLM_KEY"}
	if got := modelProxyNamedUpstreams(t, "the chart with a hosted model", out, modelProxyName); !slices.Equal(got, want) {
		t.Errorf("the chart's proxy has named upstreams %q, want %q", got, want)
	}

	// --set on a list item replaces the list, so each case is a values file.
	for _, bad := range []struct{ upstream, says string }{
		{`{name: Open_AI, url: "https://api.openai.com/v1", key: OPENAI_API_KEY}`, "is not a name"},
		{`{name: openai, url: "ftp://example.com", key: OPENAI_API_KEY}`, "is not an http or https URL"},
	} {
		doc := "agents:\n  modelProxy:\n    upstreams:\n    - " + bad.upstream + "\n"
		if err := os.WriteFile(values, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS, "-f", values)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil || !strings.Contains(stderr.String(), bad.says) {
			t.Errorf("helm template with upstream %s: err %v, stderr %q, want a failure saying %q",
				bad.upstream, err, stderr.String(), bad.says)
		}
	}
}

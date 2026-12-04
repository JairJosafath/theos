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
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// Gitea's address outside the cluster (#121): gitea.externalURL is Gitea's
// ROOT_URL and DOMAIN, the host of gitea.ingress, the UI's link target and,
// https on 443, the chart's GitProviders' ci.giteaActions.publicURL;
// gitea.service.type serves it without an Ingress. Unset, everything is the
// in-cluster address it was before.
const (
	giteaInCluster  = "http://gitea.gitea.svc.cluster.local:3000"
	giteaEnvKey     = "ConfigMap/gitea/gitea-env"
	giteaServiceKey = "Service/gitea/gitea"
	giteaIngressKey = "Ingress/gitea/gitea"
	gitPublicURLs   = "GIT_PUBLIC_URLS"
)

// giteaAddress is what one render says about Gitea's address.
type giteaAddress struct {
	domain, rootURL string
	service         *corev1.Service
	ingress         *networkingv1.Ingress
	uiLinks         string
	publicURL       string
}

func renderGiteaAddress(t *testing.T, sets ...string) giteaAddress {
	t.Helper()
	helm := helmBinary(t)
	out := mustRender(t, helm, append([]string{"gitea.projects={" + project + "}"}, sets...)...)
	objs := objects(t, out)
	var a giteaAddress
	env, ok := objs[giteaEnvKey].(*corev1.ConfigMap)
	if !ok {
		t.Fatalf("the chart renders no %s", giteaEnvKey)
	}
	a.domain, a.rootURL = env.Data["GITEA__server__DOMAIN"], env.Data["GITEA__server__ROOT_URL"]
	if a.service, ok = objs[giteaServiceKey].(*corev1.Service); !ok {
		t.Fatalf("the chart renders no %s", giteaServiceKey)
	}
	a.ingress, _ = objs[giteaIngressKey].(*networkingv1.Ingress)
	a.uiLinks = uiEnv(t, objs, gitPublicURLs)
	a.publicURL = chartGiteaPublicURL(t, objs)
	return a
}

// uiEnv is the UI container's variable name, or "".
func uiEnv(t *testing.T, objs map[string]runtime.Object, name string) string {
	t.Helper()
	d, ok := objs["Deployment/"+releaseNS+"/"+uiName].(*appsv1.Deployment)
	if !ok {
		t.Fatalf("the chart renders no Deployment %s", uiName)
	}
	for _, c := range d.Spec.Template.Spec.Containers {
		for _, e := range c.Env {
			if e.Name == name {
				return e.Value
			}
		}
	}
	return ""
}

// chartGiteaPublicURL is project's GitProvider gitea's
// spec.ci.giteaActions.publicURL, from ConfigMap thopus-catalog.
func chartGiteaPublicURL(t *testing.T, objs map[string]runtime.Object) string {
	t.Helper()
	cm, ok := objs["ConfigMap/gitea/"+catalogConfigMap].(*corev1.ConfigMap)
	if !ok {
		t.Fatalf("the chart renders no ConfigMap %s", catalogConfigMap)
	}
	for _, o := range decodeObjects(t, cm.Data["objects.yaml"]) {
		if o.GetKind() == "GitProvider" && o.GetNamespace() == project {
			url, _, _ := unstructured.NestedString(o.Object, "spec", "ci", "giteaActions", "publicURL")
			return url
		}
	}
	t.Fatalf("ConfigMap %s holds no GitProvider in %s", catalogConfigMap, project)
	return ""
}

func TestGiteaAddressDefaultsToInCluster(t *testing.T) {
	a := renderGiteaAddress(t)
	if a.domain != "gitea.gitea.svc.cluster.local" || a.rootURL != giteaInCluster+"/" {
		t.Errorf("Gitea's DOMAIN, ROOT_URL = %q, %q; want the in-cluster name and URL", a.domain, a.rootURL)
	}
	if a.service.Spec.Type != "" && a.service.Spec.Type != corev1.ServiceTypeClusterIP {
		t.Errorf("Service gitea is type %s, want ClusterIP", a.service.Spec.Type)
	}
	if a.ingress != nil {
		t.Error("the chart renders an Ingress for Gitea without gitea.ingress.enabled")
	}
	if a.uiLinks != "" {
		t.Errorf("the UI has %s=%q without gitea.externalURL", gitPublicURLs, a.uiLinks)
	}
	if a.publicURL != "" {
		t.Errorf("GitProvider gitea has publicURL %q without gitea.externalURL", a.publicURL)
	}
}

func TestGiteaExternalAddress(t *testing.T) {
	a := renderGiteaAddress(t, "gitea.externalURL=https://git.example.com/", "gitea.ingress.enabled=true",
		"gitea.ingress.className=nginx", "gitea.ingress.tlsSecretName=git-tls")
	if a.domain != "git.example.com" || a.rootURL != "https://git.example.com/" {
		t.Errorf("Gitea's DOMAIN, ROOT_URL = %q, %q; want git.example.com, https://git.example.com/", a.domain, a.rootURL)
	}
	if a.ingress == nil {
		t.Fatal("the chart renders no Ingress for Gitea with gitea.ingress.enabled")
	}
	spec := a.ingress.Spec
	if spec.IngressClassName == nil || *spec.IngressClassName != "nginx" {
		t.Errorf("Ingress gitea's class is %v, want nginx", spec.IngressClassName)
	}
	if len(spec.TLS) != 1 || spec.TLS[0].SecretName != "git-tls" || len(spec.TLS[0].Hosts) != 1 ||
		spec.TLS[0].Hosts[0] != "git.example.com" {
		t.Errorf("Ingress gitea's TLS is %+v, want git.example.com with Secret git-tls", spec.TLS)
	}
	if len(spec.Rules) != 1 || spec.Rules[0].Host != "git.example.com" || spec.Rules[0].HTTP == nil ||
		len(spec.Rules[0].HTTP.Paths) != 1 || spec.Rules[0].HTTP.Paths[0].Path != "/" ||
		spec.Rules[0].HTTP.Paths[0].Backend.Service == nil || spec.Rules[0].HTTP.Paths[0].Backend.Service.Name != "gitea" {
		t.Errorf("Ingress gitea's rules are %+v, want git.example.com / to Service gitea", spec.Rules)
	}
	if want := giteaInCluster + "=https://git.example.com"; a.uiLinks != want {
		t.Errorf("the UI has %s=%q, want %q", gitPublicURLs, a.uiLinks, want)
	}
	if a.publicURL != "https://git.example.com" {
		t.Errorf("GitProvider gitea has publicURL %q, want https://git.example.com", a.publicURL)
	}
}

// An http address, or one on another port than 443, is no publicURL: a
// remote test environment's machine reaches https on 443 only. Its port
// stays out of DOMAIN, and the Ingress has no TLS.
func TestGiteaExternalAddressOverHTTP(t *testing.T) {
	for _, url := range []string{"http://git.lab.example:8080", "https://git.lab.example:8443"} {
		a := renderGiteaAddress(t, "gitea.externalURL="+url, "gitea.ingress.enabled=true",
			"gitea.service.type=NodePort", "gitea.service.nodePort=30300")
		if a.domain != "git.lab.example" || a.rootURL != url+"/" {
			t.Errorf("%s: Gitea's DOMAIN, ROOT_URL = %q, %q; want git.lab.example, %s/", url, a.domain, a.rootURL, url)
		}
		if a.publicURL != "" {
			t.Errorf("%s: GitProvider gitea has publicURL %q, want none", url, a.publicURL)
		}
		if a.ingress == nil || a.ingress.Spec.Rules[0].Host != "git.lab.example" {
			t.Fatalf("%s: Ingress gitea is %v, want one for git.lab.example", url, a.ingress)
		}
		if tls := len(a.ingress.Spec.TLS) > 0; tls != strings.HasPrefix(url, "https://") {
			t.Errorf("%s: Ingress gitea has TLS %v", url, a.ingress.Spec.TLS)
		}
		if a.service.Spec.Type != corev1.ServiceTypeNodePort || a.service.Spec.Ports[0].NodePort != 30300 {
			t.Errorf("%s: Service gitea is %s on node port %d, want NodePort 30300", url,
				a.service.Spec.Type, a.service.Spec.Ports[0].NodePort)
		}
	}
}

func TestGiteaAddressRefusesWhatCannotWork(t *testing.T) {
	helm := helmBinary(t)
	for _, c := range []struct{ set, want string }{
		{"gitea.externalURL=https://git.example.com/gitea", "gitea.externalURL"},
		{"gitea.externalURL=git.example.com", "gitea.externalURL"},
		{"gitea.externalURL=https://user@git.example.com", "gitea.externalURL"},
		{"gitea.ingress.enabled=true", "gitea.ingress.enabled needs gitea.externalURL"},
		{"gitea.service.type=ExternalName", "gitea.service.type"},
	} {
		out, err := renderChat(helm, "gitea.projects={"+project+"}", c.set)
		if err == nil {
			t.Errorf("helm template --set %s renders; the chart must refuse it", c.set)
			continue
		}
		if !strings.Contains(string(out), c.want) {
			t.Errorf("helm template --set %s fails with %q, want it to name %s", c.set, out, c.want)
		}
	}
}

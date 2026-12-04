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
	"bytes"
	"context"
	"net/url"
	"testing/fstest"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/gitlab"
	"github.com/JairJosafath/thopus/internal/nocluster"
	"github.com/JairJosafath/thopus/internal/ports"
)

// GitLab as a cluster's Git host (#299): a GitProvider of provider gitlab
// names a GitLab group, here the suite's fake GitLab, which the real GitLab
// adapter talks to as cmd/main.go builds it.

// gitlabProvider makes, in ns, the GitLab group ns, the GitProvider gitlab
// of provider gitlab on it, and its Secret, and returns the GitProvider.
func gitlabProvider(ns string) *c4v1beta1.GitProvider {
	GinkgoHelper()
	if gitlabHostFake == nil {
		Skip("git has no git-http-backend: the fake GitLab can't serve Git")
	}
	gitlabHostFake.AddGroup(ns)
	mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "gitlab-credentials"),
		StringData: map[string]string{"username": gitlabHostLogin, "token": gitlabHostToken}})
	return &c4v1beta1.GitProvider{ObjectMeta: objectMeta(ns, "gitlab"),
		Spec: c4v1beta1.GitProviderSpec{Provider: c4v1beta1.GitProviderGitLab, URL: gitlabHostFake.URL(), Owner: ns,
			CredentialsSecretRef: c4v1beta1.LocalRef{Name: "gitlab-credentials"}}}
}

// gitlabHostOf is the GitLab adapter's GitHost of ns's group.
func gitlabHostOf(ns string) gitlab.Host {
	GinkgoHelper()
	h, err := gitlab.Client{}.Host(ports.Config{Kind: "gitlab", URL: gitlabHostFake.URL(), Owner: ns,
		Credentials: ports.Credentials{Token: gitlabHostToken}})
	Expect(err).NotTo(HaveOccurred())
	return h
}

var _ = Describe("A GitProvider of provider gitlab (#299)", func() {
	It("scaffolds a Container as a project of the group, its pipeline file and a protected main", func() {
		ns := newProjectNamespace()
		provider := gitlabProvider(ns)
		service := c4v1beta1.ContainerTypeService
		container := newContainer(ns, "orders-api", "webshop-core", service)
		container.Spec.GitProviderRef = c4v1beta1.LocalRef{Name: "gitlab"}
		container.Spec.StandardRef = &c4v1beta1.LocalRef{Name: "python-strict"}
		mustCreate(provider, newStandard(ns, "python-strict", "python-fastapi"),
			&c4v1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.7.0", service)},
			&c4v1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
				Spec: newCatalogSpec(templatesURL+"small", "v1.2.0", service)},
			&c4v1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
				Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.12.0", service)},
			newSystem(ns, "webshop-core"), container)

		ready := eventuallyOrdersAPI(ns, c4v1beta1.ContainerReady)
		Expect(ready.Status.RepositoryURL).To(Equal(gitlabHostFake.URL() + "/" + ns + "/orders-api"))
		h := gitlabHostOf(ns)
		repo := h.Repository("orders-api")
		files, _, err := h.ReadFiles(ctx, repo, ports.DefaultBranch, []string{".gitlab-ci.yml", ".gitlab/"})
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(HaveKey(".gitlab-ci.yml"), "GitLab CI's entry, which the scaffold writes")
		Expect(files).To(HaveKey(".gitlab/workflows/image.yaml"), "k8s-manifests' image workflow, for GitLab CI")
		Eventually(func() []string {
			return gitlabHostFake.ProtectedBranches(ns + "/orders-api")
		}).Should(ContainElement(ports.DefaultBranch))
	})

	It("adopts in place a project thopus scaffolded on GitLab without a cluster, pushing nothing", func() {
		ns := newProjectNamespace()
		provider := gitlabProvider(ns)
		service := c4v1beta1.ContainerTypeService
		container := newContainer(ns, "orders-api", "webshop-core", service)
		container.Spec.GitProviderRef = c4v1beta1.LocalRef{Name: "gitlab"}
		container.Spec.DisplayName = "Orders API"
		container.Spec.StandardRef = &c4v1beta1.LocalRef{Name: "python-strict"}
		story := modelFile(
			&c4v1beta1.Project{ObjectMeta: objectMeta(ns, ns), Spec: c4v1beta1.ProjectSpec{DisplayName: "Test story"}},
			newSystem(ns, "webshop-core"), container)
		setup := modelFile(provider,
			&c4v1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.7.0", service)},
			&c4v1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
				Spec: newCatalogSpec(templatesURL+"small", "v1.2.0", service)},
			&c4v1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
				Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.12.0", service)},
			newStandard(ns, "python-strict", "python-fastapi"))
		m, err := nocluster.Decode(story, setup, nil)
		Expect(err).NotTo(HaveOccurred())
		at, err := url.Parse(gitlabHostFake.URL())
		Expect(err).NotTo(HaveOccurred())

		var out bytes.Buffer
		env := nocluster.Env{Hosts: suiteHosts{}, Templates: gitFake, Out: &out, Now: time.Now,
			CredentialHost: func(context.Context) (nocluster.Bound, error) {
				return nocluster.Bound{Host: at.Host, HTTP: true, From: "the spec"}, nil
			},
			Credential: func(context.Context, nocluster.Bound, string) (ports.Credentials, error) {
				return ports.Credentials{Username: gitlabHostLogin, Token: gitlabHostToken}, nil
			}}
		Expect(nocluster.Scaffold(ctx, env, m)).To(Succeed(), out.String())
		h := gitlabHostOf(ns)
		repo := h.Repository("orders-api")
		history, err := h.History(ctx, repo, 10)
		Expect(err).NotTo(HaveOccurred())
		Expect(history).To(HaveLen(1))

		var stream bytes.Buffer
		Expect(nocluster.Export(ctx, env, fstest.MapFS{nocluster.ModelFile: {Data: story},
			nocluster.SetupFile: {Data: setup}}, &stream)).To(Succeed())
		exported := applyStream(stream.Bytes())
		Expect(exported).To(HaveKey("orders-api"))
		adopt, _, _ := unstructured.NestedBool(exported["orders-api"].Object, "spec", "adopt")
		Expect(adopt).To(BeTrue(), "export sets adopt on a Container whose project has commits")

		ready := eventuallyOrdersAPI(ns, c4v1beta1.ContainerReady)
		cond := condition(ready.Status.Conditions, c4v1beta1.ConditionScaffolded)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		Expect(cond.Message).To(Equal("Adopted repository " + ready.Status.RepositoryURL))
		Expect(ready.Status.Standard).NotTo(BeNil(), "main holds the Standard's files as it renders them")
		Expect(ready.Status.Standard.Name).To(Equal("python-strict"))
		Consistently(func(g Gomega) {
			history, err := h.History(ctx, repo, 10)
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(history).To(HaveLen(1), "nothing pushed")
			g.Expect(gitlabHostFake.MergeRequests(ns+"/orders-api")).To(BeZero(), "no merge request opened")
		}, 3*time.Second, 200*time.Millisecond).Should(Succeed())
	})

	It("is a kind the CRD takes, and bitbucket is not", func() {
		ns := newProjectNamespace()
		provider := &c4v1beta1.GitProvider{ObjectMeta: objectMeta(ns, "gitlab"),
			Spec: c4v1beta1.GitProviderSpec{Provider: c4v1beta1.GitProviderGitLab, URL: "https://gitlab.com",
				Owner: "acme/web", CredentialsSecretRef: c4v1beta1.LocalRef{Name: "gitlab-credentials"}}}
		Expect(k8sClient.Create(ctx, provider)).To(Succeed())
		other := provider.DeepCopy()
		other.ObjectMeta = objectMeta(ns, "other")
		other.Spec.Provider = "bitbucket"
		err := k8sClient.Create(ctx, other)
		Expect(err).To(HaveOccurred(), "a kind the factory has no adapter for")
		Expect(err.Error()).To(ContainSubstring(`"gitlab"`))
	})
})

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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// orgVariable is the fake GitHub organization's Actions variable, "" for none.
func orgVariable(org, name string) string {
	value, _, _ := githubHostFake.OrgVariable(org, name)
	return value
}

var _ = Describe("A GitHub organization's Actions (#418)", func() {
	It("sets the THOPUS_CI_* variables from spec.ci.githubActions and the package registries' from spec.packages", func() {
		ns := newProjectNamespace()
		provider := githubProvider(ns, false)
		const goImage = "registry.example.com/toolchain/go:v1.2.3"
		provider.Spec.CI = &c4v1beta1.CISpec{GitHubActions: &c4v1beta1.GitHubActionsSpec{RunsOn: "big-runner",
			Images: &c4v1beta1.GitHubActionsImages{Go: goImage, Base: "registry.example.com/toolchain/base:latest"}}}
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "acme-npm"),
			StringData: map[string]string{"token": "npm-publish", "readToken": "npm-read"}})
		provider.Spec.Packages = &c4v1beta1.PackagesSpec{NPM: &c4v1beta1.NpmPackagesSpec{
			Registry: "https://npm.example.com/", CredentialsSecretRef: &c4v1beta1.LocalRef{Name: "acme-npm"}}}
		githubHostFake.SetOrgVariable(ns, ActionsVarCIImageBase, "set-by-a-person")
		mustCreate(provider)

		By("setting the runner and the pinned image, and deleting the variable of an image that moves")
		Eventually(func() string { return orgVariable(ns, ActionsVarCIRunsOn) }).Should(Equal("big-runner"))
		Expect(orgVariable(ns, ActionsVarCIImageGo)).To(Equal(goImage))
		_, _, base := githubHostFake.OrgVariable(ns, ActionsVarCIImageBase)
		Expect(base).To(BeFalse(), "an image tagged latest is no pinned image")

		By("carrying the GitProvider's own npm registry to every job, its readToken sealed as a secret")
		Expect(orgVariable(ns, ActionsVarNpmRegistry)).To(Equal("https://npm.example.com/"))
		token, visibility, _ := githubHostFake.OrgSecret(ns, ActionsSecretNpmToken)
		Expect(token).To(Equal("npm-read"))
		Expect(visibility).To(Equal("all"))

		By("deleting the variable of a field left empty, and leaving them all once the block goes")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(provider), provider)).To(Succeed())
		Expect(patch(provider, func() { provider.Spec.CI.GitHubActions.RunsOn = "" })).To(Succeed())
		Eventually(func() bool {
			_, _, ok := githubHostFake.OrgVariable(ns, ActionsVarCIRunsOn)
			return ok
		}).Should(BeFalse())
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(provider), provider)).To(Succeed())
		Expect(patch(provider, func() { provider.Spec.CI = nil; provider.Spec.Packages = nil })).To(Succeed())
		Eventually(func() string { return orgVariable(ns, ActionsVarNpmRegistry) }).Should(BeEmpty())
		Expect(orgVariable(ns, ActionsVarCIImageGo)).To(Equal(goImage),
			"without spec.ci.githubActions the THOPUS_CI_* variables are the organization's own")
	})

	It("refuses ci.githubActions on a provider that is no github one", func() {
		ns := newProjectNamespace()
		gp := &c4v1beta1.GitProvider{ObjectMeta: objectMeta(ns, "gitea"), Spec: c4v1beta1.GitProviderSpec{
			URL: "http://gitea.example.com", Owner: ns, CredentialsSecretRef: c4v1beta1.LocalRef{Name: "x"},
			CI: &c4v1beta1.CISpec{GitHubActions: &c4v1beta1.GitHubActionsSpec{RunsOn: "x"}}}}
		Expect(k8sClient.Create(ctx, gp)).To(MatchError(ContainSubstring("ci.githubActions is for a github provider")))
	})
})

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
	"k8s.io/apimachinery/pkg/runtime"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/ports"
)

var _ = Describe("Reading a project's other repositories on GitHub (#418)", func() {
	It("gives a run and the CI jobs a credential that reads the project's repositories and writes none", func() {
		ns := newProjectNamespace()
		githubOrdersAPI(ns, githubProvider(ns, true))
		eventuallyOrdersAPI(ns, c4v1beta1.ContainerReady)
		repo := githubHostOf(ns).Repository("orders-api")

		By("keeping the repository's own THOPUS_READ_TOKEN for its jobs, a token that reads it")
		var jobs string
		Eventually(func() bool {
			var ok bool
			jobs, ok = githubHostFake.RepoSecret(ns, "orders-api", ActionsSecretReadToken)
			return ok
		}).Should(BeTrue())
		reader := ports.Credentials{Username: "x-access-token", Token: jobs}
		_, err := git.History(ctx, repo.CloneURL, &reader, 1)
		Expect(err).NotTo(HaveOccurred())

		By("mounting a run's read credential beside its own, for the repositories it names")
		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
		var pod corev1.PodSpec
		Eventually(func(g Gomega) {
			sandbox := sandboxExists(g, ns, "add-crop-r1-implement")
			spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod)).To(Succeed())
		}).Should(Succeed())
		var mounted bool
		for _, v := range pod.Volumes {
			mounted = mounted || v.Secret != nil && v.Secret.SecretName == agentReadSecret("orders-api")
		}
		Expect(mounted).To(BeTrue(), "volumes %v", pod.Volumes)
		env := map[string]string{}
		for _, e := range pod.Containers[0].Env {
			env[e.Name] = e.Value
		}
		Expect(env[agentrunner.EnvGitReadDir]).To(Equal(agentrunner.GitReadDir))
		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, key(ns, agentReadSecret("orders-api")), &secret)).To(Succeed())
		Expect(string(secret.Data[readSecretKeyRepositories])).To(Equal("orders-api"))
		run := ports.Credentials{Username: string(secret.Data["username"]), Token: string(secret.Data["token"])}
		_, err = git.History(ctx, repo.CloneURL, &run, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(run.Token).NotTo(Equal(jobs), "a run's credential is its own")
	})
})

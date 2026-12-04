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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

var _ = Describe("A running sandbox's token on GitHub (#418)", func() {
	It("is minted again while the run holds it, in the Secret the sandbox mounts", func() {
		ns := newProjectNamespace()
		githubOrdersAPI(ns, githubProvider(ns, true))
		eventuallyOrdersAPI(ns, c4v1beta1.ContainerReady)
		mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
		var sandbox *unstructured.Unstructured
		Eventually(func(g Gomega) { sandbox = sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())

		By("mounting the agent Git Secret's username and token, which the kubelet keeps up to date")
		var pod corev1.PodSpec
		spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
		Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod)).To(Succeed())
		var mounted bool
		for _, v := range pod.Volumes {
			mounted = mounted || v.Secret != nil && v.Secret.SecretName == agentGitSecret("orders-api")
		}
		Expect(mounted).To(BeTrue(), "volumes %v", pod.Volumes)
		var dir string
		for _, e := range pod.Containers[0].Env {
			if e.Name == agentrunner.EnvGitCredentialsDir {
				dir = e.Value
			}
		}
		Expect(dir).To(Equal(agentrunner.GitCredentialsDir))

		By("minting the token again once the run's is near its end, the sandbox running on")
		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &secret)).To(Succeed())
		first := string(secret.Data["token"])
		Expect(patch(&secret, func() {
			secret.Data[agentTokenExpires] = []byte(time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339))
		})).To(Succeed())
		task := getTask(Default, ns, "add-crop")
		Expect(patch(task, func() {
			task.Annotations = map[string]string{"test.thopus.io/poke": "token"}
		})).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, agentGitSecret("orders-api")), &secret)).To(Succeed())
			g.Expect(string(secret.Data["token"])).NotTo(Equal(first))
			expires, err := time.Parse(time.RFC3339, string(secret.Data[agentTokenExpires]))
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(expires).To(BeTemporally(">", time.Now().Add(model.TokenRenewBefore)))
		}).Should(Succeed())
		Expect(getTask(Default, ns, "add-crop").Status.Sandbox).To(Equal("add-crop-r1-implement"),
			"the run goes on in its sandbox")
	})
})

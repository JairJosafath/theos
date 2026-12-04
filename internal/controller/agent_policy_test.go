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
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The writers of these specs, each granted every verb on Agents.
const (
	agentPerson  = "ada@example.com"
	otherPerson  = "grace@example.com"
	agentGitOps  = "system:serviceaccount:argocd:argocd-application-controller"
	agentKubelet = "system:node:worker-1"
	k3sAdmin     = "system:admin"
)

// The policy's two refusals, as config/policy/external_agent_policy.yaml
// words them.
const (
	refusedMachine  = "may not set or change spec.external: a person registers an external Agent, as themselves"
	refusedDelegate = "spec.external.delegateOf must name the writer"
)

// writerGroups are the groups the API server gives each writer.
var writerGroups = map[string][]string{
	agentGitOps:  {"system:serviceaccounts", "system:serviceaccounts:argocd", "system:authenticated"},
	agentKubelet: {"system:nodes", "system:authenticated"},
	k3sAdmin:     {"system:authenticated"},
	agentPerson:  {"system:authenticated"},
	otherPerson:  {"system:authenticated"},
}

// agentWriter is a client as user, who may write Agents.
func agentWriter(user string) client.Client {
	GinkgoHelper()
	grant(user, roleAgentWrite)
	return asUser(user, writerGroups[user]...)
}

// externalAgentBy is an external Agent whose delegateOf is delegate.
func externalAgentBy(ns, name, delegate string) *c4v1beta1.Agent {
	agent := externalAgentNamed(ns, name, c4v1beta1.ExternalImplementer)
	agent.Spec.External.DelegateOf = delegate
	return agent
}

// writeAs patches obj as writer with mutate.
func writeAs(writer client.Client, obj client.Object, mutate func()) error {
	orig, _ := obj.DeepCopyObject().(client.Object)
	mutate()
	return writer.Patch(ctx, obj, client.MergeFrom(orig))
}

// #309: config/policy/external_agent_policy.yaml, decision 9 of
// docs/plans/external-agents.md. A person registers an external Agent, as
// themselves; a write that leaves spec.external as it was is anyone's.
var _ = Describe("Who registers an external Agent", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("takes a person's registration of their own delegate, and the operator's adoption of it", func() {
		agent := externalAgentBy(ns, "ada-laptop", agentPerson)
		Expect(agentWriter(agentPerson).Create(ctx, agent)).To(Succeed())

		By("the Project's reconciler, as the operator's ServiceAccount, writing its ownerReference")
		project := &c4v1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, agent.Name), agent)).To(Succeed())
			g.Expect(controlledBy(agent, project)).To(BeTrue())
		}).Should(Succeed())

		By("the operator's ServiceAccount writing it again, spec.external as it was")
		operator := asUser(managerUser)
		Expect(writeAs(operator, agent, func() {
			if agent.Labels == nil {
				agent.Labels = map[string]string{}
			}
			agent.Labels["factory.thopus.io/test"] = "kept"
		})).To(Succeed())
	})

	It("takes system:admin, k3s's administrator, as a person", func() {
		Expect(agentWriter(k3sAdmin).Create(ctx, externalAgentBy(ns, "admin-laptop", k3sAdmin))).To(Succeed())
	})

	DescribeTable("refuses a ServiceAccount or a node that registers one, even as its own delegate",
		func(user string) {
			err := agentWriter(user).Create(ctx, externalAgentBy(ns, "machine", user))
			Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
			Expect(err).To(MatchError(ContainSubstring(user + " " + refusedMachine)))
		},
		Entry("a GitOps controller's ServiceAccount", agentGitOps),
		Entry("a kubelet", agentKubelet),
	)

	It("refuses a delegateOf that names someone other than the writer", func() {
		err := agentWriter(agentPerson).Create(ctx, externalAgentBy(ns, "for-grace", otherPerson))
		Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
		Expect(err).To(MatchError(ContainSubstring(refusedDelegate + ", " + agentPerson)))
		Expect(err).To(MatchError(ContainSubstring("not " + otherPerson + "'s")))
	})

	It("refuses a change to spec.external from a machine or from another person, and takes its delegate's", func() {
		agent := externalAgentBy(ns, "ada-laptop", agentPerson)
		ada := agentWriter(agentPerson)
		Expect(ada.Create(ctx, agent)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, agent.Name), agent)).To(Succeed())
		roles := []c4v1beta1.ExternalRole{c4v1beta1.ExternalTriager}

		By("a GitOps controller changing its roles, and the operator, which may patch Agents, its account")
		changed := agent.DeepCopy()
		Expect(writeAs(agentWriter(agentGitOps), changed, func() { changed.Spec.External.Roles = roles })).
			To(MatchError(ContainSubstring(refusedMachine)))
		changed = agent.DeepCopy()
		Expect(writeAs(asUser(managerUser), changed, func() { changed.Spec.External.Account = "ops-bot" })).
			To(MatchError(ContainSubstring(refusedMachine)))

		By("another person changing its account while it stays ada's delegate")
		changed = agent.DeepCopy()
		Expect(writeAs(agentWriter(otherPerson), changed, func() { changed.Spec.External.Account = "grace-agent" })).
			To(MatchError(ContainSubstring(refusedDelegate + ", " + otherPerson)))

		By("another person taking it over as their own delegate")
		changed = agent.DeepCopy()
		Expect(writeAs(agentWriter(otherPerson), changed, func() {
			changed.Spec.External.DelegateOf = otherPerson
		})).To(Succeed())

		By("ada, no longer its delegate, changing its roles")
		Expect(k8sClient.Get(ctx, key(ns, agent.Name), agent)).To(Succeed())
		changed = agent.DeepCopy()
		Expect(writeAs(ada, changed, func() { changed.Spec.External.Roles = roles })).
			To(MatchError(ContainSubstring(refusedDelegate + ", " + agentPerson)))
	})

	It("leaves an Agent the factory runs to whoever RBAC lets", func() {
		agent := newAgent(ns, 1)
		gitops := agentWriter(agentGitOps)
		Expect(gitops.Create(ctx, agent)).To(Succeed())
		Expect(writeAs(gitops, agent, func() { agent.Spec.Harness = c4v1beta1.HarnessStandIn })).To(Succeed())
	})
})

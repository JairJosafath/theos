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
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

var (
	envtestAdminOnce sync.Once
	envtestAdminName string
)

// envtestAdmin is the user k8sClient authenticates as, which the API server
// says: envtest's admin, in system:masters. A person, to
// config/policy/external_agent_policy.yaml, so an external Agent k8sClient
// writes names it as delegateOf (#309).
func envtestAdmin() string {
	GinkgoHelper()
	envtestAdminOnce.Do(func() {
		review := &authenticationv1.SelfSubjectReview{}
		Expect(k8sClient.Create(ctx, review)).To(Succeed())
		envtestAdminName = review.Status.UserInfo.Username
	})
	Expect(envtestAdminName).NotTo(BeEmpty())
	Expect(envtestAdminName).NotTo(HavePrefix("system:"))
	return envtestAdminName
}

// externalAgentNamed is an external Agent that works as account laptop and
// may fill roles, registered by envtest's admin as its own delegate.
func externalAgentNamed(ns, name string, roles ...c4v1beta1.ExternalRole) *c4v1beta1.Agent {
	return &c4v1beta1.Agent{ObjectMeta: objectMeta(ns, name), Spec: c4v1beta1.AgentSpec{
		Harness: c4v1beta1.HarnessExternal,
		External: &c4v1beta1.AgentExternal{Account: "laptop", Roles: roles,
			DelegateOf: envtestAdmin()},
	}}
}

// #305: Agent's CEL rules for the external harness, each one's failing case.
var _ = Describe("An external Agent's rules", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("is taken with an account, roles and nothing of a sandbox, and gets the lease's defaults", func() {
		agent := externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer, c4v1beta1.ExternalSpecWriter)
		mustCreate(agent)
		Expect(k8sClient.Get(ctx, key(ns, "laptop"), agent)).To(Succeed())
		Expect(agent.Spec.External.LeaseMinutes).To(Equal(int32(60)))
		Expect(agent.Spec.External.GraceMinutes).To(Equal(int32(5)))
		Expect(agent.Spec.Image).To(BeEmpty())
	})

	DescribeTable("refuses a bad Agent",
		func(mutate func(*c4v1beta1.Agent), message string) {
			agent := externalAgentNamed(ns, "bad", c4v1beta1.ExternalImplementer)
			mutate(agent)
			Expect(k8sClient.Create(ctx, agent)).To(MatchError(ContainSubstring(message)))
		},
		Entry("a role outside the enum", func(a *c4v1beta1.Agent) {
			a.Spec.External.Roles = []c4v1beta1.ExternalRole{"reviewer"}
		}, `Unsupported value: "reviewer"`),
		Entry("an empty roles", func(a *c4v1beta1.Agent) {
			a.Spec.External.Roles = []c4v1beta1.ExternalRole{}
		}, "spec.external.roles"),
		Entry("external without the harness", func(a *c4v1beta1.Agent) {
			a.Spec.Harness = c4v1beta1.HarnessClaudeCode
			a.Spec.Image = "thopus/agent-go:dev"
		}, "set external exactly when harness is external"),
		Entry("the harness without external", func(a *c4v1beta1.Agent) {
			a.Spec.External = nil
		}, "set external exactly when harness is external"),
		Entry("an image beside it", func(a *c4v1beta1.Agent) {
			a.Spec.Image = "thopus/agent-go:dev"
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a model beside it", func(a *c4v1beta1.Agent) {
			a.Spec.Model = "claude-sonnet-5-5"
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a credentialsSecretRef beside it", func(a *c4v1beta1.Agent) {
			a.Spec.CredentialsSecretRef = &c4v1beta1.LocalRef{Name: "claude-credentials"}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("resources beside it", func(a *c4v1beta1.Agent) {
			a.Spec.Resources = corev1.ResourceRequirements{Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("1Gi")}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("resource requests beside it", func(a *c4v1beta1.Agent) {
			a.Spec.Resources = corev1.ResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("1")}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("env beside it", func(a *c4v1beta1.Agent) {
			a.Spec.Env = []corev1.EnvVar{{Name: "THOPUS_AGENT_FAKE", Value: "1"}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a sandbox Agent without an image", func(a *c4v1beta1.Agent) {
			a.Spec.Harness = c4v1beta1.HarnessClaudeCode
			a.Spec.External = nil
		}, "image is required unless harness is external"),
		Entry("a lease under its bound", func(a *c4v1beta1.Agent) {
			a.Spec.External.LeaseMinutes = 9
		}, "spec.external.leaseMinutes"),
		Entry("a lease over its bound", func(a *c4v1beta1.Agent) {
			a.Spec.External.LeaseMinutes = 1441
		}, "spec.external.leaseMinutes"),
		Entry("a grace under its bound", func(a *c4v1beta1.Agent) {
			a.Spec.External.GraceMinutes = -1
		}, "spec.external.graceMinutes"),
		Entry("a grace over its bound", func(a *c4v1beta1.Agent) {
			a.Spec.External.GraceMinutes = 61
		}, "spec.external.graceMinutes"),
		Entry("an account that is no login", func(a *c4v1beta1.Agent) {
			a.Spec.External.Account = "jane doe"
		}, "spec.external.account"),
	)

	It("keeps its harness on either side of external", func() {
		outside := externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer)
		inside := newAgent(ns, 2)
		mustCreate(outside, inside)
		Expect(patch(outside, func() {
			outside.Spec.Harness = c4v1beta1.HarnessClaudeCode
			outside.Spec.External = nil
			outside.Spec.Image = "thopus/agent-go:dev"
		})).To(MatchError(ContainSubstring("harness can't change to or from external")))
		Expect(patch(inside, func() {
			inside.Spec.Harness = c4v1beta1.HarnessExternal
			inside.Spec.Image = ""
			inside.Spec.External = &c4v1beta1.AgentExternal{Account: "laptop",
				Roles: []c4v1beta1.ExternalRole{c4v1beta1.ExternalImplementer}, DelegateOf: envtestAdmin()}
		})).To(MatchError(ContainSubstring("harness can't change to or from external")))

		By("changing between the harnesses the factory runs, and an external Agent's roles")
		Expect(k8sClient.Get(ctx, key(ns, inside.Name), inside)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, outside.Name), outside)).To(Succeed())
		Expect(patch(inside, func() { inside.Spec.Harness = c4v1beta1.HarnessStandIn })).To(Succeed())
		Expect(patch(outside, func() {
			outside.Spec.External.Roles = []c4v1beta1.ExternalRole{c4v1beta1.ExternalTriager}
		})).To(Succeed())
	})
})

// #305: an external Agent stands only where decision 5 lets it; anywhere
// else the Crew or the Task stops with ExternalNotAllowed and nothing runs.
// A hand-made Task runs outside only while a Crew names its Agent (#308).
var _ = Describe("Where an external Agent may stand", func() {
	It("stops a Crew whose reviewer is external, and starts no Task", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		mustCreate(newAgent(ns, 2), externalAgentNamed(ns, "reviewer", c4v1beta1.ExternalImplementer))
		gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newCrew(ns))

		Eventually(func(g Gomega) {
			crew := getCrew(g, ns)
			g.Expect(crew.Status.Phase).To(Equal(c4v1beta1.CrewWaiting))
			cond := condition(crew.Status.Conditions, ConditionReady)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(Equal("Agent reviewer is external, and a reviewer always runs in the cluster"))
		}).Should(Succeed())
		Consistently(func() []c4v1beta1.Task {
			var tasks c4v1beta1.TaskList
			Expect(k8sClient.List(ctx, &tasks)).To(Succeed())
			var mine []c4v1beta1.Task
			for _, t := range tasks.Items {
				if t.Namespace == ns {
					mine = append(mine, t)
				}
			}
			return mine
		}, 3*time.Second).Should(BeEmpty())
	})

	It("stops a Crew whose external implementer does not list the role", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		mustCreate(externalAgentNamed(ns, "claude", c4v1beta1.ExternalTriager), &c4v1beta1.Agent{
			ObjectMeta: objectMeta(ns, "reviewer"), Spec: c4v1beta1.AgentSpec{Image: "thopus/agent-go:dev"}})
		mustCreate(newCrew(ns))
		Eventually(func(g Gomega) {
			cond := condition(getCrew(g, ns).Status.Conditions, ConditionReady)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(ContainSubstring("do not list implementer"))
		}).Should(Succeed())

		By("going on once the Agent lists it")
		agent := &c4v1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, "claude"), agent)).To(Succeed())
		Expect(patch(agent, func() {
			agent.Spec.External.Roles = append(agent.Spec.External.Roles, c4v1beta1.ExternalImplementer)
		})).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, ns).Status.Phase).To(Equal(c4v1beta1.CrewIdle))
		}).Should(Succeed())
	})

	DescribeTable("stops a hand-made Task and runs nothing",
		func(build func(ns string) *c4v1beta1.Task, reason, message string) {
			ns := newProjectNamespace()
			readyContainer(ns)
			mustCreate(externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer),
				newAgent(ns, 2))
			task := build(ns)
			mustCreate(task)
			Eventually(func(g Gomega) {
				cond := condition(getTask(g, ns, task.Name).Status.Conditions, ConditionProgressing)
				g.Expect(cond).NotTo(BeNil())
				g.Expect(cond.Reason).To(Equal(reason))
				g.Expect(cond.Message).To(ContainSubstring(message))
			}).Should(Succeed())
			Consistently(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, task.Name+"-r1-implement"), newSandbox()))
			}, 2*time.Second).Should(BeTrue())
			Expect(getTask(Default, ns, task.Name).Status.Phase).To(Equal(c4v1beta1.TaskPending))
		},
		Entry("its reviewer external", func(ns string) *c4v1beta1.Task {
			task := newTask(ns, "reviewed-outside", "")
			task.Spec.Issue = 2
			task.Spec.ReviewerRef = &c4v1beta1.LocalRef{Name: "laptop"}
			return task
		}, model.ReasonExternalNotAllowed, "Agent laptop is external, and a reviewer always runs in the cluster"),
		Entry("its external implementer with no reviewer, reviewing its own work", func(ns string) *c4v1beta1.Task {
			task := newTask(ns, "self-reviewed", "")
			task.Spec.Issue = 2
			task.Spec.AgentRef = c4v1beta1.LocalRef{Name: "laptop"}
			return task
		}, model.ReasonExternalNotAllowed, "Agent laptop is external, and a reviewer always runs in the cluster"),
		Entry("its external implementer on a goal", func(ns string) *c4v1beta1.Task {
			task := newTask(ns, "goal", "Validate orders.")
			task.Spec.AgentRef = c4v1beta1.LocalRef{Name: "laptop"}
			task.Spec.ReviewerRef = &c4v1beta1.LocalRef{Name: "claude"}
			return task
		}, model.ReasonExternalNotAllowed, "needs a Task with an issue"),
		Entry("#308 its external implementer on an issue, which no Crew of its Container names",
			func(ns string) *c4v1beta1.Task {
				task := newTask(ns, "outside", "")
				task.Spec.Issue = 2
				task.Spec.AgentRef = c4v1beta1.LocalRef{Name: "laptop"}
				task.Spec.ReviewerRef = &c4v1beta1.LocalRef{Name: "claude"}
				return task
			}, model.ReasonExternalNotAllowed, "no Crew of Container orders-api names it as its implementer"),
	)

	It("stops a Triage Task whose external triager does not list the role", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		mustCreate(externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer))
		task := newTask(ns, "triage", "")
		task.Spec.Kind = c4v1beta1.TaskTriage
		task.Spec.Issue = 2
		task.Spec.AgentRef = c4v1beta1.LocalRef{Name: "laptop"}
		mustCreate(task)
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, "triage").Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(ContainSubstring("do not list triager"))
		}).Should(Succeed())
	})
})

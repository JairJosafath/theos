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
	"errors"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The operator's outside path (#308; docs/plans/external-agents.md, step 4),
// on the fake host, with the test posting the outside agent's markers.

// outsideAccount is the external Agent laptop's account on the fake host.
const outsideAccount = "outside-dev"

// outsideCrew makes orders-api Ready, the external Agent laptop (account
// outside-dev, maxRounds rounds), the in-cluster reviewer, and the Crew of
// orders-api with laptop as its implementer and spec writer, and returns the
// Crew for the test to create.
func outsideCrew(ns string, rounds int32) *c4v1beta1.Crew {
	GinkgoHelper()
	readyContainer(ns)
	gitFake.AddAccount(outsideAccount)
	laptop := externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer, c4v1beta1.ExternalSpecWriter)
	laptop.Spec.External.Account = outsideAccount
	laptop.Spec.MaxRounds = rounds
	mustCreate(laptop, &c4v1beta1.Agent{ObjectMeta: objectMeta(ns, "reviewer"),
		Spec: c4v1beta1.AgentSpec{Image: "thopus/agent-go:dev", MaxRounds: rounds}})
	crew := newCrew(ns)
	crew.Spec.Implementer = c4v1beta1.LocalRef{Name: "laptop"}
	crew.Spec.SpecWriter = &c4v1beta1.LocalRef{Name: "laptop"}
	return crew
}

// agentSays posts body on issue n of orders-api as the outside agent's
// account.
func agentSays(ns string, n int, body string) {
	gitFake.CommentAs(ns, "orders-api", n, outsideAccount, body)
}

// operatorMarkers are the bodies of issue n's comments the operator posted
// that begin with a marker of kind.
func operatorMarkers(g Gomega, ns string, n int, kind string) []string {
	comments, err := gitFake.ListIssueComments(ctx, ports.Repository{Owner: ns, Name: "orders-api"}, n)
	g.Expect(err).NotTo(HaveOccurred())
	var out []string
	for _, c := range comments {
		if c.Author == "c4admin" && strings.HasPrefix(c.Body, "<!-- thopus:"+kind+" ") {
			out = append(out, c.Body)
		}
	}
	return out
}

// outsideEntry is orders-api's record of Agent agent's account, nil without
// one.
func outsideEntry(g Gomega, ns, agent string) *c4v1beta1.ContainerOutsideAccount {
	container := &c4v1beta1.Container{}
	g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
	for _, a := range container.Status.OutsideAccounts {
		if a.Agent == agent {
			return &a
		}
	}
	return nil
}

// expectAccessGiven waits for orders-api to give account write access, as
// Agent laptop's, holding its finalizer.
func expectAccessGiven(ns, account string) {
	const agent = "laptop"
	GinkgoHelper()
	Eventually(func(g Gomega) {
		entry := outsideEntry(g, ns, agent)
		g.Expect(entry).NotTo(BeNil())
		g.Expect(entry.Account).To(Equal(account))
		g.Expect(entry.State).To(Equal(c4v1beta1.OutsideAccessGiven))
		g.Expect(gitFake.Granted(ns, "orders-api", account)).To(BeTrue())
		container := &c4v1beta1.Container{}
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
		g.Expect(controllerutil.ContainsFinalizer(container, outsideAccessFinalizer)).To(BeTrue())
	}).Should(Succeed())
}

// expectAccessGone waits for orders-api to take account's access away and
// drop its record; with none listed, its finalizer goes too.
func expectAccessGone(ns, agent, account string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		g.Expect(gitFake.Granted(ns, "orders-api", account)).To(BeFalse())
		container := &c4v1beta1.Container{}
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
		for _, a := range container.Status.OutsideAccounts {
			g.Expect(a.Agent).NotTo(Equal(agent))
		}
		if len(container.Status.OutsideAccounts) == 0 {
			g.Expect(controllerutil.ContainsFinalizer(container, outsideAccessFinalizer)).To(BeFalse())
		}
	}).Should(Succeed())
}

// progressOfTask is task name's Progressing condition.
func progressOfTask(g Gomega, ns, name string) *metav1.Condition {
	cond := condition(getTask(g, ns, name).Status.Conditions, ConditionProgressing)
	g.Expect(cond).NotTo(BeNil())
	return cond
}

// skewOutsideClocks moves the Task's clock and the host's stamps d ahead,
// until the spec ends: an outside run's lease is minutes long.
func skewOutsideClocks(d time.Duration) {
	taskSkew.Store(int64(d))
	alertSkew.Store(int64(d))
	DeferCleanup(func() {
		taskSkew.Store(0)
		alertSkew.Store(0)
	})
}

var _ = Describe("A Task outside the cluster", func() {
	It("offers the implementer's turn on the issue, and goes from the agent's done to the merge with no Sandbox", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(crew)
		name := fmt.Sprintf("orders-api-%d", n)

		By("giving the account write access, and saying on the Crew what the spot loses")
		expectAccessGiven(ns, outsideAccount)
		Eventually(func(g Gomega) {
			cond := condition(getCrew(g, ns).Status.Conditions, ConditionOutsideAgents)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonOutsideAgents))
			g.Expect(cond.Message).To(ContainSubstring("implementer laptop"))
			g.Expect(cond.Message).To(HaveSuffix(model.OutsideLossLine()))
		}).Should(Succeed())

		By("making the branch, posting the offer that mentions the account, and waiting for its claim")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.Phase).To(Equal(c4v1beta1.TaskImplementing))
			g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonWaitingForAgent))
			offers := operatorMarkers(g, ns, n, model.MarkerOffer)
			g.Expect(offers).To(HaveLen(1))
			g.Expect(offers[0]).To(ContainSubstring("account=" + outsideAccount))
			g.Expect(offers[0]).To(ContainSubstring("@" + outsideAccount))
			g.Expect(offers[0]).To(ContainSubstring("THOPUS_OPERATOR=c4admin"))
			g.Expect(offers[0]).To(HaveSuffix(model.OutsideLossLine() + "\n"))
			g.Expect(gitFake.BranchExists(ns, "orders-api", "task/"+name)).To(BeTrue())
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, name+"-r1-implement"), newSandbox()))).To(BeTrue(),
			"an outside run has no Sandbox")

		By("reading the agent's claim")
		agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s1")))
		Eventually(func(g Gomega) {
			g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonRunningOutside))
		}).Should(Succeed())

		By("waiting while its done names a commit that is not the branch's head")
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", "abcdef1234", "", "Validated orders.")))
		Eventually(func(g Gomega) {
			cond := progressOfTask(g, ns, name)
			g.Expect(cond.Reason).To(Equal(model.ReasonDoneNotHead))
			g.Expect(cond.Message).To(ContainSubstring("abcdef1234"))
		}).Should(Succeed())
		Consistently(func() []ports.PullRequest { return gitFake.PullRequests(ns, "orders-api") }, "2s").
			Should(BeEmpty())

		By("opening the pull request as the Container's bot once the commit is the head")
		gitFake.PushBranchHead(ns, "orders-api", "task/"+name, "abcdef1234567890")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.Phase).To(Equal(c4v1beta1.TaskChecking))
			g.Expect(task.Status.Commit).To(Equal("abcdef1234567890"))
			g.Expect(task.Status.PullRequest).NotTo(BeZero())
		}).Should(Succeed())
		pr := gitFake.PullRequests(ns, "orders-api")[0]
		Expect(gitFake.PullAuthor(ns, "orders-api", pr.Number)).To(Equal(ns+"-orders-api-agent"),
			"the first Task of the Container made its bot, which opens the pull request")
		_, body := gitFake.PullText(ns, "orders-api", pr.Number)
		Expect(body).To(ContainSubstring(model.OutsidePullLine("laptop", outsideAccount)))
		Expect(body).To(HaveSuffix(model.OutsideLossLine() + "\n"))

		By("reviewing and merging it as any Task, the outside run recorded with no cost")
		gitFake.SetChecks(ns, "orders-api", "abcdef1234567890", "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
		finishSandbox(ns, name+"-r1-review-a1", name,
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "Good."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskMerged))
		}).Should(Succeed())
		task := getTask(Default, ns, name)
		Expect(task.Status.Runs).To(ContainElement(And(HaveField("Harness", model.HarnessExternal),
			HaveField("Agent", "laptop"), HaveField("Role", model.RoleImplementer), HaveField("CostMilliUSD", BeNil()))))
		Expect(task.Status.RunsWithoutCost).To(BeNumerically(">=", 1))
		Expect(task.Status.CostMilliUSD).To(BeZero())

		By("taking the access away once the Crew is deleted")
		Expect(k8sClient.Delete(ctx, crew)).To(Succeed())
		expectAccessGone(ns, "laptop", outsideAccount)
	})

	It("ends a silent run, offers it twice more, then fails the round", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 1)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(crew)
		name := fmt.Sprintf("orders-api-%d", n)

		// The lease is the Agent's 60 minutes and the grace its 5: each claim
		// goes silent once both clocks pass them.
		for offer := 1; offer <= 3; offer++ {
			By(fmt.Sprintf("claiming offer %d and going silent", offer))
			Eventually(func(g Gomega) {
				g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(HaveLen(offer))
				g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonWaitingForAgent))
			}).Should(Succeed())
			agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, fmt.Sprintf("s%d", offer))))
			Eventually(func(g Gomega) {
				g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonRunningOutside))
			}).Should(Succeed())
			skewOutsideClocks(time.Duration(offer) * 66 * time.Minute)
			Eventually(func(g Gomega) {
				g.Expect(operatorMarkers(g, ns, n, model.MarkerEnded)).To(HaveLen(offer))
			}).Should(Succeed())
		}
		By("failing the round, its last, with no fourth offer")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskFailed))
		}).Should(Succeed())
		Expect(operatorMarkers(Default, ns, n, model.MarkerOffer)).To(HaveLen(3))
		Expect(getTask(Default, ns, name).Status.Runs).To(HaveLen(3))
	})

	It("counts an outside account's approval of a spec as no person's", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 3)
		n := gitFake.AddIssue(ns, "orders-api", "Export orders", "Orders as CSV.", []string{model.LabelNeedsSpec})
		mustCreate(crew)
		name := fmt.Sprintf("orders-api-%d-spec", n)

		By("offering the spec writer's turn outside, and opening its pull request on the agent's done")
		Eventually(func(g Gomega) {
			g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(HaveLen(1))
		}).Should(Succeed())
		agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s1")))
		head, err := gitFake.PushBranch(ctx, ports.Repository{Owner: ns, Name: "orders-api"},
			gitFake.MainHead(ns, "orders-api").Hash, "task/"+name,
			scaffold.Tree{model.SpecPath(n): {Data: []byte(testSpec)}}, nil, "", ports.Signature{})
		Expect(err).NotTo(HaveOccurred())
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", head, "", "Wrote the spec.")))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskChecking))
		}).Should(Succeed())
		gitFake.SetChecks(ns, "orders-api", head, "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
		finishSandbox(ns, name+"-r1-review-a1", name,
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "A clear plan."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskAwaitingApproval))
		}).Should(Succeed())

		By("waiting for a person still after the outside account approved it")
		pr := gitFake.PullRequests(ns, "orders-api")[0]
		gitFake.AddReview(ns, "orders-api", pr.Number, fake.Review{User: outsideAccount,
			Event: ports.ReviewApprove, Commit: head})
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskAwaitingApproval))
			g.Expect(gitFake.PullRequests(ns, "orders-api")[0].Merged).To(BeFalse())
		}, "3s").Should(Succeed())

		By("merging once a person approved it")
		gitFake.AddReview(ns, "orders-api", pr.Number, fake.Review{User: "ada", Event: ports.ReviewApprove,
			Commit: head})
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(c4v1beta1.TaskMerged))
		}).Should(Succeed())
	})

	It("takes the access away when the Crew names another Agent, the account changes, the Agent goes and "+
		"the Container goes", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		mustCreate(newAgent(ns, 2), crew)
		expectAccessGiven(ns, outsideAccount)

		By("moving to the Agent's new account")
		gitFake.AddAccount("outside-dev-2")
		laptop := &c4v1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, "laptop"), laptop)).To(Succeed())
		Expect(patch(laptop, func() { laptop.Spec.External.Account = "outside-dev-2" })).To(Succeed())
		expectAccessGiven(ns, "outside-dev-2")
		Expect(gitFake.Granted(ns, "orders-api", outsideAccount)).To(BeFalse())

		By("taking it away when the Crew names other Agents in its spots")
		Expect(patch(crew, func() {
			crew.Spec.Implementer = c4v1beta1.LocalRef{Name: "claude"}
			crew.Spec.SpecWriter = nil
		})).To(Succeed())
		expectAccessGone(ns, "laptop", "outside-dev-2")

		By("giving it again when the Crew names the Agent, and taking it away when the Agent is deleted")
		Expect(patch(crew, func() { crew.Spec.Implementer = c4v1beta1.LocalRef{Name: "laptop"} })).To(Succeed())
		expectAccessGiven(ns, "outside-dev-2")
		Expect(k8sClient.Delete(ctx, laptop)).To(Succeed())
		expectAccessGone(ns, "laptop", "outside-dev-2")

		By("taking it away before the deleted Container goes")
		again := externalAgentNamed(ns, "laptop", c4v1beta1.ExternalImplementer)
		again.Spec.External.Account = outsideAccount
		mustCreate(again)
		expectAccessGiven(ns, outsideAccount)
		Expect(k8sClient.Delete(ctx, &c4v1beta1.Container{ObjectMeta: objectMeta(ns, "orders-api")})).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &c4v1beta1.Container{}))
		}).Should(BeTrue())
		Expect(gitFake.Granted(ns, "orders-api", outsideAccount)).To(BeFalse())
	})

	It("holds a deleted Container while the host fails the removal, then leaves the access and lets it go", func() {
		ns := newProjectNamespace()
		mustCreate(outsideCrew(ns, 2))
		expectAccessGiven(ns, outsideAccount)
		gitFake.FailAccessRemoval(errors.New("the host is down"))
		DeferCleanup(func() { gitFake.FailAccessRemoval(nil) })

		Expect(k8sClient.Delete(ctx, &c4v1beta1.Container{ObjectMeta: objectMeta(ns, "orders-api")})).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(containerEvents(g, ns, eventOutsideAccessNotRemoved)).NotTo(BeEmpty())
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &c4v1beta1.Container{})).To(Succeed(),
				"held while the host fails")
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &c4v1beta1.Container{}))).
				To(BeTrue())
			left := containerEvents(g, ns, eventOutsideAccessLeft)
			g.Expect(left).To(HaveLen(1))
			g.Expect(left[0].Note).To(ContainSubstring("account " + outsideAccount))
			g.Expect(left[0].Note).To(ContainSubstring("has waited"))
		}, 3*testBotDeleteTimeout).Should(Succeed())
		Expect(gitFake.Granted(ns, "orders-api", outsideAccount)).To(BeTrue(), "the access is left on the host")
	})

	It("lets a deleted Container whose GitProvider is gone go at once, leaving the access", func() {
		ns := newProjectNamespace()
		mustCreate(outsideCrew(ns, 2))
		expectAccessGiven(ns, outsideAccount)
		container := &c4v1beta1.Container{}
		Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
		Expect(k8sClient.Delete(ctx, &c4v1beta1.GitProvider{
			ObjectMeta: objectMeta(ns, container.Spec.GitProviderRef.Name)})).To(Succeed())
		Expect(k8sClient.Delete(ctx, container)).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &c4v1beta1.Container{}))).
				To(BeTrue())
			left := containerEvents(g, ns, eventOutsideAccessLeft)
			g.Expect(left).To(HaveLen(1))
			g.Expect(left[0].Note).To(ContainSubstring("account " + outsideAccount))
			g.Expect(left[0].Note).To(ContainSubstring("is gone"))
		}, 2*testBotDeleteTimeout).Should(Succeed())
	})

	DescribeTable("refuses an account decision 7 refuses, offering no work",
		func(setUp func(ns string, laptop *c4v1beta1.Agent), reason string) {
			ns := newProjectNamespace()
			crew := outsideCrew(ns, 2)
			laptop := &c4v1beta1.Agent{}
			Expect(k8sClient.Get(ctx, key(ns, "laptop"), laptop)).To(Succeed())
			setUp(ns, laptop)
			n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
			mustCreate(crew)
			name := fmt.Sprintf("orders-api-%d", n)
			Eventually(func(g Gomega) {
				entry := outsideEntry(g, ns, "laptop")
				g.Expect(entry).NotTo(BeNil())
				g.Expect(entry.State).To(Equal(c4v1beta1.OutsideAccessRefused))
				g.Expect(entry.Reason).To(Equal(reason))
				g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(reason))
			}).Should(Succeed())
			Consistently(func(g Gomega) {
				g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(BeEmpty())
				container := &c4v1beta1.Container{}
				g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
				g.Expect(controllerutil.ContainsFinalizer(container, outsideAccessFinalizer)).To(BeFalse(),
					"a refused account holds nothing")
			}, "2s").Should(Succeed())
		},
		Entry("#308 one that already writes the repository, as through a team", func(ns string, _ *c4v1beta1.Agent) {
			gitFake.SetAccess(ns, "orders-api", outsideAccount, "write")
		}, model.ReasonAccountAlreadyWrites),
		Entry("#308 one that administers it", func(ns string, _ *c4v1beta1.Agent) {
			gitFake.SetAccess(ns, "orders-api", outsideAccount, "admin")
		}, model.ReasonAccountAdministers),
		Entry("#308 the operator's own", func(_ string, laptop *c4v1beta1.Agent) {
			Expect(patch(laptop, func() { laptop.Spec.External.Account = "c4admin" })).To(Succeed())
		}, model.ReasonAccountIsOperators),
		Entry("#308 a Container's bot", func(ns string, laptop *c4v1beta1.Agent) {
			Expect(patch(laptop, func() { laptop.Spec.External.Account = ns + "-orders-api-agent" })).To(Succeed())
		}, model.ReasonAccountInUse),
		Entry("#308 another external Agent's", func(ns string, _ *c4v1beta1.Agent) {
			cloud := externalAgentNamed(ns, "cloud", c4v1beta1.ExternalImplementer)
			cloud.Spec.External.Account = outsideAccount
			mustCreate(cloud)
		}, model.ReasonAccountInUse),
		Entry("#308 one the host does not have", func(_ string, laptop *c4v1beta1.Agent) {
			Expect(patch(laptop, func() { laptop.Spec.External.Account = "nobody-here" })).To(Succeed())
		}, model.ReasonAccountNotFound),
	)
})

// mustMarker is a marker comment, or the spec fails.
func mustMarker(body string, err error) string {
	GinkgoHelper()
	Expect(err).NotTo(HaveOccurred())
	return body
}

// #311: a triager outside the cluster (docs/plans/external-agents.md, step
// 7). Its done carries the decision, which the operator reads with the
// runner's parser (model.ParseTriage) and applies as any triage's; a done
// with no decision fails the Triage Task as a sandbox triage's does.
var _ = Describe("A triager outside the cluster", func() {
	It("#311 offers the triage on the issue, refuses a malformed decision as today, and applies a good one", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 2)
		gitFake.AddAccount(outsideAccount)
		laptop := externalAgentNamed(ns, "laptop", c4v1beta1.ExternalTriager)
		laptop.Spec.External.Account = outsideAccount
		mustCreate(laptop)
		crew := newCrew(ns)
		crew.Spec.Triager = &c4v1beta1.LocalRef{Name: "laptop"}
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", "Reject orders that have no lines.",
			[]string{model.LabelProposed})
		mustCreate(crew)
		name := fmt.Sprintf("orders-api-%d-triage", n)
		expectAccessGiven(ns, outsideAccount)

		By("offering the triager's turn on main, with no Sandbox and no branch")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Spec.Kind).To(Equal(c4v1beta1.TaskTriage))
			g.Expect(task.Status.Phase).To(Equal(c4v1beta1.TaskImplementing))
			g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonWaitingForAgent))
			offers := operatorMarkers(g, ns, n, model.MarkerOffer)
			g.Expect(offers).To(HaveLen(1))
			g.Expect(offers[0]).To(ContainSubstring("role=" + model.RoleTriager))
			g.Expect(offers[0]).To(ContainSubstring("account=" + outsideAccount))
			g.Expect(offers[0]).To(ContainSubstring("the triager's turn for issue #" + fmt.Sprint(n)))
			g.Expect(offers[0]).To(ContainSubstring("on branch `main`"))
			g.Expect(offers[0]).To(HaveSuffix(model.OutsideLossLine() + "\n"))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, name+"-r1-triage"), newSandbox()))).To(BeTrue(),
			"an outside triage has no Sandbox")
		Expect(gitFake.BranchExists(ns, "orders-api", "task/"+name)).To(BeFalse(), "a triage pushes nothing")

		By("failing the Triage Task, as today, when the done carries no decision")
		agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s1")))
		Eventually(func(g Gomega) {
			g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonRunningOutside))
		}).Should(Succeed())
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", "", "", "It looks small, but I did not decide.")))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.Phase).To(Equal(c4v1beta1.TaskFailed))
			g.Expect(task.Status.Triage).To(BeNil())
			g.Expect(condition(task.Status.Conditions, ConditionSucceeded)).To(HaveField("Message",
				"The triage failed: the triager gave no JSON decision"))
			issue := gitFake.Issue(ns, "orders-api", n)
			g.Expect(issue.Labels).To(Equal([]string{model.LabelProposed}))
			g.Expect(issue.Comments).To(ContainElement(
				ContainSubstring("Triage by Task " + name + " failed: the triager gave no JSON decision")))
		}, 20*time.Second).Should(Succeed())
		Expect(getTask(Default, ns, name).Status.Runs).To(ContainElement(And(
			HaveField("Harness", model.HarnessExternal), HaveField("Agent", "laptop"),
			HaveField("Role", model.RoleTriager), HaveField("CostMilliUSD", BeNil()))))

		By("offering the Crew's next try, and applying the decision its done carries")
		again := name + "-2"
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, again).Status.Phase).To(Equal(c4v1beta1.TaskImplementing))
			g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(HaveLen(2))
		}).Should(Succeed())
		agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s2")))
		agentSays(ns, n, mustMarker(model.DoneMarker("s2", "", "", "Small and clear.\n"+
			`{"decision": "ready", "reason": "Small and clear.", "criteria": ["An order without lines is rejected"]}`)))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, again)
			g.Expect(task.Status.Phase).To(Equal(c4v1beta1.TaskMerged))
			g.Expect(task.Status.Triage).NotTo(BeNil())
			g.Expect(task.Status.Triage.Decision).To(Equal(model.TriageReady))
			g.Expect(condition(task.Status.Conditions, ConditionSucceeded)).To(HaveField("Reason", reasonTriaged))
			issue := gitFake.Issue(ns, "orders-api", n)
			g.Expect(issue.Labels).NotTo(ContainElement(model.LabelProposed))
			g.Expect(issue.Body).To(Equal("Reject orders that have no lines.\n\n## Acceptance criteria\n\n" +
				"- [ ] An order without lines is rejected\n"))
			g.Expect(issue.Comments).To(ContainElement(
				ContainSubstring("Triaged by Task " + again + ": ready to build. Small and clear.")))
		}).Should(Succeed())
		Expect(getTask(Default, ns, again).Status.RunsWithoutCost).To(BeNumerically(">=", 1))
	})
})

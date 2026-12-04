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
	. "github.com/onsi/gomega/gstruct"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// makefileBehind gives orders-api a Makefile of its own in the lines v1.2.0
// changes, and brings it to v1.2.0: the Makefile is left out, behind at v1.0.0.
func makefileBehind(ns string) {
	GinkgoHelper()
	updatableContainer(ns)
	gitFake.CommitToMain(ns, "orders-api", scaffold.Tree{makefile: {Data: []byte("# Ours.\ncheck:\n\tpytest\n")}})
	bumpStandard(ns, "v1.2.0")
	update := openedUpdate(ns, "v1.2.0")
	gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
	eventuallyAt(ns, "v1.2.0", makefile)
}

// answer sets the annotation key on orders-api to value.
func answer(ns, key, value string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		container := getContainer(g, ns)
		g.Expect(patch(container, func() {
			if container.Annotations == nil {
				container.Annotations = map[string]string{}
			}
			container.Annotations[key] = value
		})).To(Succeed())
	}).Should(Succeed())
}

// eventuallyAnswered waits until the operator removed the answers from orders-api.
func eventuallyAnswered(ns string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		annotations := getContainer(g, ns).Annotations
		g.Expect(annotations).NotTo(HaveKey(c4v1beta1.AnnotationStandardTake))
		g.Expect(annotations).NotTo(HaveKey(c4v1beta1.AnnotationStandardKeep))
	}).Should(Succeed())
}

// openedTake waits for a take in flight, and returns it.
func openedTake(ns string) c4v1beta1.StandardUpdateStatus {
	GinkgoHelper()
	var take c4v1beta1.StandardUpdateStatus
	Eventually(func(g Gomega) {
		container := getContainer(g, ns)
		g.Expect(container.Status.Standard.Update).To(PointTo(MatchFields(IgnoreExtras, Fields{
			"Take": BeTrue(), "Stopped": BeEmpty(), "PullRequest": Not(BeZero())})))
		take = *container.Status.Standard.Update
		cond := standardCondition(g, container)
		g.Expect(cond.Reason).To(Equal(c4v1beta1.ReasonUpdating))
		g.Expect(cond.Message).To(Equal("Pull request " + take.PullRequestURL +
			" takes the version of python-strict at v1.2.0 of Makefile; it merges once CI passes"))
	}).Should(Succeed())
	return take
}

var _ = Describe("Container Standard files behind", func() {
	It("takes the Standard's version from one annotation, through a pull request merged once CI passes", func() {
		ns := newProjectNamespace()
		makefileBehind(ns)

		answer(ns, c4v1beta1.AnnotationStandardTake, "v1.2.0")
		take := openedTake(ns)
		Expect(take.Ref).To(Equal("v1.2.0"))
		Expect(take.Branch).To(Equal("standard-take/python-strict-v1.2.0"))
		Expect(take.Paths).To(Equal([]string{makefile}))
		eventuallyAnswered(ns)
		title, body := gitFake.PullText(ns, "orders-api", int(take.PullRequest))
		Expect(title).To(Equal("Bring Makefile up to date with python-strict v1.2.0"))
		Expect(body).To(ContainSubstring("## `Makefile`\n\nThe repository's lines it drops:\n\n```diff\n-\tpytest\n```\n"))

		By("waiting while CI runs")
		Consistently(func(g Gomega) {
			g.Expect(gitFake.ForcedMerges(ns, "orders-api")).To(HaveLen(1), "only the update's")
		}).WithTimeout(2 * time.Second).Should(Succeed())

		By("merging it as admin once CI passes, the repository's other lines kept")
		gitFake.SetChecks(ns, "orders-api", take.Commit, "success")
		eventuallyAt(ns, "v1.2.0")
		Expect(mainFile(ns, makefile)).To(Equal("# Ours.\ncheck:\n\tmake lint test\n"))
		head := gitFake.MainHead(ns, "orders-api")
		Expect(head.Message).To(HavePrefix("Bring Makefile up to date with python-strict v1.2.0\n\n"))
		Expect(head.Message).To(ContainSubstring("Standard-Take: python-strict@v1.2.0"))
		Expect(gitFake.BranchExists(ns, "orders-api", take.Branch)).To(BeFalse())
	})

	It("leaves the files behind when a person closes the take, ignores a stale answer and records a keep", func() {
		ns := newProjectNamespace()
		makefileBehind(ns)

		answer(ns, c4v1beta1.AnnotationStandardTake, "v1.2.0")
		take := openedTake(ns)
		gitFake.ClosePull(ns, "orders-api", int(take.PullRequest))
		eventuallyAt(ns, "v1.2.0", makefile)
		Expect(gitFake.BranchExists(ns, "orders-api", take.Branch)).To(BeFalse())
		Consistently(func(g Gomega) {
			g.Expect(gitFake.PullRequests(ns, "orders-api")).To(HaveLen(2), "the update's and the take's")
		}).WithTimeout(2 * time.Second).Should(Succeed())

		By("ignoring an answer for another ref")
		answer(ns, c4v1beta1.AnnotationStandardKeep, "v1.0.0")
		eventuallyAnswered(ns)
		eventuallyAt(ns, "v1.2.0", makefile)

		By("keeping the repository's version")
		answer(ns, c4v1beta1.AnnotationStandardKeep, "v1.2.0")
		eventuallyAnswered(ns)
		Eventually(func(g Gomega) {
			container := getContainer(g, ns)
			g.Expect(container.Status.Standard.Behind).To(BeEmpty())
			g.Expect(container.Status.Standard.LeftOut).To(BeEmpty())
			// #287: the kept file records the images of the copy it keeps.
			g.Expect(container.Status.Standard.Kept).To(Equal([]c4v1beta1.StandardFile{{Path: makefile, Ref: "v1.2.0",
				CIImages: releaseCIImages()}}))
			cond := standardCondition(g, container)
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
			g.Expect(cond.Reason).To(Equal(c4v1beta1.ReasonUpToDate))
		}).Should(Succeed())
		Expect(mainFile(ns, makefile)).To(Equal("# Ours.\ncheck:\n\tpytest\n"))

		By("planning a kept file again once a ref changes it")
		bumpStandard(ns, "v1.4.0")
		update := openedUpdate(ns, "v1.4.0")
		Expect(update.LeftOut).To(Equal([]string{makefile}))
		gitFake.SetChecks(ns, "orders-api", update.Commit, "success")
		eventuallyAt(ns, "v1.4.0", makefile)
		Expect(getContainer(Default, ns).Status.Standard.Behind).To(Equal([]c4v1beta1.StandardFile{
			{Path: makefile, Ref: "v1.2.0", PullRequestURL: update.PullRequestURL, CIImages: releaseCIImages(),
				Change: "--- Makefile (v1.2.0)\n+++ Makefile (v1.4.0)\n@@ -1,2 +1,5 @@\n+lint:\n+\truff check\n+\n" +
					" check:\n-\tmake lint test\n+\ttrue\n\nThe repository's lines taking it drops:\n-# Ours.\n@@\n-\tpytest"}}),
			"a kept file planned again carries the Standard's change from the ref it was kept at")
	})
})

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
	"crypto/rand"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// crewSkew moves the Crew's clock ahead of the real one, so a test sees
// model.ReleaseRunBound pass.
var crewSkew atomic.Int64

// crewNow is the CrewReconciler's clock in the suite.
func crewNow() time.Time { return time.Now().Add(time.Duration(crewSkew.Load())) }

// skewCrewClock moves the Crew's clock d ahead until the spec ends.
func skewCrewClock(d time.Duration) {
	crewSkew.Store(int64(d))
	DeferCleanup(func() { crewSkew.Store(0) })
}

// releaseRun sets the run orders-api's v0.1.0 tag started to status and
// conclusion.
func releaseRun(ns, status, conclusion string) {
	gitFake.SetRuns(ns, "orders-api", "v0.1.0", "5a-merge", ports.WorkflowRun{ID: 5, Workflow: "release.yaml",
		Status: status, Conclusion: conclusion, URL: "http://gitea/" + ns + "/orders-api/actions/runs/5"})
}

// bundlerContainer creates a Container named name in orders-api's system and
// waits until it is Ready.
func bundlerContainer(ns, name string) {
	GinkgoHelper()
	container := newContainer(ns, name, "webshop-core", c4v1beta1.ContainerTypeService)
	mustCreate(container)
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, name), container)).To(Succeed())
		g.Expect(container.Status.Phase).To(Equal(c4v1beta1.ContainerReady))
	}).Should(Succeed())
}

// bundles links source to orders-api, bundling it when bundling is true.
func bundles(ns, source string, bundling bool) *c4v1beta1.Relationship {
	rel := newRelationship(ns, source+"-to-orders-api", element(c4v1beta1.ElementContainer, source),
		element(c4v1beta1.ElementContainer, "orders-api"))
	rel.Spec.Bundles = bundling
	rel.Spec.Description = "Ships the orders API"
	return rel
}

// bumpIssues are the open issues of name labelled kind/bump.
func bumpIssues(ns, name string) []fake.Issue {
	var out []fake.Issue
	for _, issue := range gitFake.OpenIssues(ns, name) {
		for _, l := range issue.Labels {
			if l == model.LabelBump {
				out = append(out, issue)
			}
		}
	}
	return out
}

var _ = Describe("Crew release bumps", func() {
	It("files a bump issue in each Container that bundles the release, once", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		bundlerContainer(ns, "client")
		// web's next release is v0.5.0; Later is no release.
		n := gitFake.AddIssue(ns, "web", "Later work", clearIssue, nil)
		gitFake.PutInMilestone(ns, "web", n, model.FollowUpMilestone)
		n = gitFake.AddIssue(ns, "web", "Next work", clearIssue, nil)
		gitFake.SetIssueRelease(ns, "web", n, "v0.5.0", releaseDue)
		broken := newContainer(ns, "broken", "webshop-core", c4v1beta1.ContainerTypeService)
		broken.Spec.FrameworkRef = c4v1beta1.LocalRef{Name: "missing"}
		mustCreate(broken, bundles(ns, "web", true), bundles(ns, "client", false), bundles(ns, "broken", true))
		mergedIssue(ns)
		releaseRun(ns, "completed", "success")
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)

		Eventually(func(g Gomega) {
			issues := bumpIssues(ns, "web")
			g.Expect(issues).To(HaveLen(1))
			g.Expect(issues[0].Title).To(Equal("Bump orders-api to v0.1.0"))
			g.Expect(issues[0].FiledLabels).To(ContainElement(model.LabelReady))
			g.Expect(issues[0].InMilestone).To(Equal("v0.5.0"))
			g.Expect(issues[0].Body).To(ContainSubstring("orders-api released v0.1.0 at `5a-merge`"))
			release := getCrew(g, ns).Status.LastRelease
			g.Expect(release).NotTo(BeNil())
			g.Expect(release.Bumps).To(ConsistOf(c4v1beta1.CrewReleaseBump{Container: "web", IssueURL: issues[0].URL}))
			g.Expect(crewEvents(g, ns)).To(ContainElement(And(HaveField("Type", "Normal"),
				HaveField("Reason", "BumpFiled"))))
		}).Should(Succeed())
		// The Crew polls each second.
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(HaveLen(1))
			g.Expect(bumpIssues(ns, "client")).To(BeEmpty(), "a link that doesn't bundle files nothing")
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(HaveLen(1), "a bundler not Ready waits")
		}, 3*time.Second).Should(Succeed())
	})

	It("takes the open bump issue it filed before, without a milestone when there is no release", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		// The status write that recorded it was lost.
		_, body := model.BumpIssue(model.Bump{Bundled: "orders-api", Tag: "v0.1.0", Commit: "5a-merge",
			Bundler: model.Bundler{Container: "web", Relationship: "web-to-orders-api"}})
		filed := gitFake.AddIssue(ns, "web", "Bump orders-api to v0.1.0", body,
			[]string{model.LabelBump, model.LabelReady})
		mustCreate(bundles(ns, "web", true))
		mergedIssue(ns)
		releaseRun(ns, "completed", "success")
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)

		Eventually(func(g Gomega) {
			release := getCrew(g, ns).Status.LastRelease
			g.Expect(release).NotTo(BeNil())
			g.Expect(release.Bumps).To(ConsistOf(c4v1beta1.CrewReleaseBump{Container: "web",
				IssueURL: gitFake.Issue(ns, "web", filed).URL}))
		}).Should(Succeed())
		Expect(bumpIssues(ns, "web")).To(HaveLen(1))
		Expect(crewEvents(Default, ns)).NotTo(ContainElement(HaveField("Reason", "BumpFiled")))
	})

	It("files the bump in the first release whose prepare issue isn't filed (#834)", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		// web's v0.5.0 is being prepared: its prepare issue merged, its tag not yet made.
		prepare := gitFake.AddIssue(ns, "web", "Prepare v0.5.0", clearIssue, []string{model.LabelRelease})
		gitFake.SetIssueRelease(ns, "web", prepare, "v0.5.0", releaseDue)
		Expect(gitFake.CloseIssueByHand(ns, "web", prepare)).To(Succeed())
		n := gitFake.AddIssue(ns, "web", "Later work", clearIssue, nil)
		gitFake.SetIssueRelease(ns, "web", n, "v0.6.0", releaseDue.AddDate(0, 0, 7))
		mustCreate(bundles(ns, "web", true))
		mergedIssue(ns)
		releaseRun(ns, "completed", "success")
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)

		Eventually(func(g Gomega) {
			issues := bumpIssues(ns, "web")
			g.Expect(issues).To(HaveLen(1))
			g.Expect(issues[0].InMilestone).To(Equal("v0.6.0"))
		}).Should(Succeed())
	})

	It("files no bump for a link created after the release", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		mergedIssue(ns)
		releaseRun(ns, "completed", "success")
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, ns).Status.LastRelease).NotTo(BeNil())
		}).Should(Succeed())
		// Creation times are in seconds; the link must be created a second later.
		time.Sleep(1100 * time.Millisecond)
		mustCreate(bundles(ns, "web", true))

		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(BeEmpty())
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(BeEmpty())
		}, 3*time.Second).Should(Succeed())
	})

	It("files the bumps only once the release's runs have built its files", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		mustCreate(bundles(ns, "web", true))
		mergedIssue(ns)
		releaseRun(ns, "queued", "")
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)

		// The Crew polls each second; each state of the run files nothing.
		for _, run := range []struct{ status, conclusion, want string }{
			{"queued", "", "Running"},
			{"in_progress", "", "Running"},
			{"completed", "failure", "Failed"},
		} {
			releaseRun(ns, run.status, run.conclusion)
			Eventually(func(g Gomega) {
				release := getCrew(g, ns).Status.LastRelease
				g.Expect(release).NotTo(BeNil())
				g.Expect(release.Run).To(Equal(run.want))
			}).Should(Succeed())
			Consistently(func(g Gomega) {
				g.Expect(bumpIssues(ns, "web")).To(BeEmpty(), "a bump waits while the run is "+run.want)
				g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(BeEmpty())
			}, 2*time.Second).Should(Succeed())
		}

		// A person runs it again and it ends well.
		releaseRun(ns, "completed", "success")
		Eventually(func(g Gomega) {
			issues := bumpIssues(ns, "web")
			g.Expect(issues).To(HaveLen(1))
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(ConsistOf(
				c4v1beta1.CrewReleaseBump{Container: "web", IssueURL: issues[0].URL}))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(HaveLen(1))
		}, 2*time.Second).Should(Succeed())
	})

	It("files the bumps of a release whose tag starts no run once the run bound has passed", func() {
		ns := newProjectNamespace()
		readyContainer(ns)
		crewAgents(ns, 1)
		bundlerContainer(ns, "web")
		mustCreate(bundles(ns, "web", true))
		mergedIssue(ns)
		crew := newCrew(ns)
		crew.Spec.TagReleases = true
		mustCreate(crew)

		Eventually(func(g Gomega) {
			release := getCrew(g, ns).Status.LastRelease
			g.Expect(release).NotTo(BeNil())
			g.Expect(release.Run).To(Equal("Waiting"))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(BeEmpty(), "a bump waits for a run within the bound")
		}, 2*time.Second).Should(Succeed())

		skewCrewClock(model.ReleaseRunBound + time.Minute)
		Eventually(func(g Gomega) {
			issues := bumpIssues(ns, "web")
			g.Expect(issues).To(HaveLen(1))
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(ConsistOf(
				c4v1beta1.CrewReleaseBump{Container: "web", IssueURL: issues[0].URL}))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(HaveLen(1))
		}, 2*time.Second).Should(Succeed())
	})

	It("files the bumps of a release its Crew publishes only once it is published (#864)", func() {
		ns := newProjectNamespace()
		repository := "acme/" + ns
		token := rand.Text()
		githubFake.addRepository(repository, token)
		// The bundler and its link come before the Crew tags the release.
		files := publishingCrew(ns, repository, func(*c4v1beta1.Crew) {
			bundlerContainer(ns, "web")
			mustCreate(bundles(ns, "web", true))
		})

		// The runs succeeded, but without its Secret the release isn't published.
		publishFailedWith(ns, "SecretMissing", "Secret orders-api-github with the key token (or a GitHub App's appId, installationId, privateKey) is missing")
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(BeEmpty(), "a bump waits for the release to be published")
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(BeEmpty())
		}, 2*time.Second).Should(Succeed())

		mustCreate(publishSecret(ns, token))
		publishedTo(ns, repository, files)
		Eventually(func(g Gomega) {
			issues := bumpIssues(ns, "web")
			g.Expect(issues).To(HaveLen(1))
			g.Expect(issues[0].Title).To(Equal("Bump orders-api to v0.1.0"))
			g.Expect(getCrew(g, ns).Status.LastRelease.Bumps).To(ConsistOf(
				c4v1beta1.CrewReleaseBump{Container: "web", IssueURL: issues[0].URL}))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(bumpIssues(ns, "web")).To(HaveLen(1))
		}, 2*time.Second).Should(Succeed())
	})

	It("refuses bundles on a link that isn't Container to Container", func() {
		ns := newProjectNamespace()
		rel := newRelationship(ns, "orders-api-to-db", element(c4v1beta1.ElementContainer, "orders-api"),
			element(c4v1beta1.ElementDataStore, "orders-db"))
		rel.Spec.Bundles = true
		Expect(k8sClient.Create(ctx, rel)).To(MatchError(ContainSubstring("only a Container to Container link can bundle")))
	})
})

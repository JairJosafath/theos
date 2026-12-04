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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

var _ = Describe("Session", func() {
	It("is owned by its Container, counts while Active and turns Stale without heartbeats", func() {
		ns := newProjectNamespace()
		container := newContainer(ns, "orders-api", "webshop-core", c4v1beta1.ContainerTypeService)
		session := newSession(ns, "orders-api-k7f3q", "orders-api")
		mustCreate(newSystem(ns, "webshop-core"), container, session)

		By("the client reporting in")
		// The client keeps reporting in until the Container counts it, as
		// sessionclient does: one heartbeat ages past testStaleAfter if the
		// reconcilers first look at it late, as when this spec runs first and
		// the manager's workers start seconds after it (PR #358, shard 2/8).
		Eventually(func(g Gomega) {
			heartbeat := &c4v1beta1.Session{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: session.Name}}
			g.Expect(k8sClient.Status().Patch(ctx, heartbeat, client.RawPatch(types.MergePatchType,
				[]byte(`{"status":{"phase":"`+string(c4v1beta1.SessionActive)+`","lastHeartbeat":"`+
					time.Now().UTC().Format(time.RFC3339)+`"}}`)))).To(Succeed())
			g.Expect(k8sClient.Get(ctx, key(ns, session.Name), session)).To(Succeed())
			g.Expect(controlledBy(session, container)).To(BeTrue())
			g.Expect(session.Labels).To(HaveKeyWithValue(c4v1beta1.LabelContainer, "orders-api"))
			g.Expect(session.Labels).To(HaveKeyWithValue(c4v1beta1.LabelSoftwareSystem, "webshop-core"))
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
			g.Expect(container.Status.ActiveSessions).To(BeEquivalentTo(1))
		}).Should(Succeed())

		By("the heartbeats stopping")
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, session.Name), session)).To(Succeed())
			g.Expect(session.Status.Phase).To(Equal(c4v1beta1.SessionStale))
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), container)).To(Succeed())
			g.Expect(container.Status.ActiveSessions).To(BeZero())
		}).Should(Succeed())
	})

	It("keeps its Container for life", func() {
		ns := newProjectNamespace()
		session := newSession(ns, "s", "orders-api")
		mustCreate(session)
		Expect(patch(session, func() { session.Spec.ContainerRef.Name = "other" })).
			To(MatchError(ContainSubstring("containerRef is immutable")))
	})
})

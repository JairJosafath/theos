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
	"k8s.io/apimachinery/pkg/api/resource"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The suite's operator has --go-cache-storage-class (testGoCacheClass): each
// project gets its two claims, made under the generated RBAC role, owned by
// the Project so that deleting it deletes them (#120). envtest runs no garbage
// collector: the controller reference is what a cluster's follows.
var _ = Describe("Project Go cache claims", func() {
	It("keeps a sandbox claim and a CI claim per project, owned by the Project (#120)", func() {
		ns := newProjectNamespace()
		var project c4v1beta1.Project
		Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		for _, name := range []string{SandboxGoCacheClaim, CIGoCacheClaim} {
			var claim corev1.PersistentVolumeClaim
			Eventually(func() error { return k8sClient.Get(ctx, key(ns, name), &claim) }).Should(Succeed())
			Expect(controlledBy(&claim, &project)).To(BeTrue(), "claim %s", name)
			Expect(claim.Labels).To(HaveKeyWithValue(c4v1beta1.LabelProject, ns))
			Expect(claim.Spec.StorageClassName).To(HaveValue(Equal(testGoCacheClass)))
			Expect(claim.Spec.AccessModes).To(Equal([]corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany}))
			Expect(claim.Spec.Resources.Requests[corev1.ResourceStorage]).To(
				Equal(resource.MustParse(DefaultGoCacheSize)))
		}
	})
})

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
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// ensureGoCaches (#120): with a class, both claims, as the flags say, made
// once; without one, the claims the Project owns go, and a claim of the same
// name someone else made stays.
func TestEnsureGoCaches(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, c4v1beta1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	project := &c4v1beta1.Project{ObjectMeta: metav1.ObjectMeta{Name: "shop", Namespace: "shop", UID: "shop-uid"}}
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(project).Build()
	r := &ProjectReconciler{Client: c, APIReader: c, Scheme: scheme, GoCache: GoCacheClaims{
		StorageClass: "nfs", Size: resource.MustParse("20Gi"), AccessMode: corev1.ReadWriteOnce}}
	get := func(name string) (*corev1.PersistentVolumeClaim, error) {
		var claim corev1.PersistentVolumeClaim
		err := c.Get(ctx, client.ObjectKey{Namespace: "shop", Name: name}, &claim)
		return &claim, err
	}

	if err := r.ensureGoCaches(ctx, project); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{SandboxGoCacheClaim, CIGoCacheClaim} {
		claim, err := get(name)
		if err != nil {
			t.Fatalf("claim %s: %v", name, err)
		}
		if !metav1.IsControlledBy(claim, project) {
			t.Errorf("claim %s isn't the Project's, so deleting the project would leave it", name)
		}
		size := claim.Spec.Resources.Requests[corev1.ResourceStorage]
		if claim.Spec.StorageClassName == nil || *claim.Spec.StorageClassName != "nfs" || size.String() != "20Gi" ||
			len(claim.Spec.AccessModes) != 1 || claim.Spec.AccessModes[0] != corev1.ReadWriteOnce {
			t.Errorf("claim %s: class %v, size %s, modes %v; want nfs, 20Gi, ReadWriteOnce", name,
				claim.Spec.StorageClassName, size.String(), claim.Spec.AccessModes)
		}
	}

	// A claim is made once: new settings reach only a claim made after them.
	r.GoCache.Size = resource.MustParse("30Gi")
	if err := r.ensureGoCaches(ctx, project); err != nil {
		t.Fatal(err)
	}
	if claim, _ := get(CIGoCacheClaim); claim.Spec.Resources.Requests.Storage().String() != "20Gi" {
		t.Errorf("the claim was changed to %s; a made claim stays", claim.Spec.Resources.Requests.Storage())
	}

	// Without a class: the Project's claims go, another's stays.
	other := goCacheClaim("shop", CIGoCacheClaim, GoCacheClaims{StorageClass: "nfs"})
	if err := c.Delete(ctx, &corev1.PersistentVolumeClaim{ObjectMeta: other.ObjectMeta}); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	r.GoCache = GoCacheClaims{}
	if err := r.ensureGoCaches(ctx, project); err != nil {
		t.Fatal(err)
	}
	if _, err := get(SandboxGoCacheClaim); !apierrors.IsNotFound(err) {
		t.Errorf("the Project's sandbox claim: %v, want it deleted", err)
	}
	if _, err := get(CIGoCacheClaim); err != nil {
		t.Errorf("a claim the Project doesn't own: %v, want it kept", err)
	}
}

func TestParseGoCacheAccessMode(t *testing.T) {
	for in, ok := range map[string]bool{"ReadWriteMany": true, "ReadWriteOnce": true,
		"ReadWriteOncePod": false, "ReadOnlyMany": false, "": false, "rwx": false} {
		if _, err := ParseGoCacheAccessMode(in); (err == nil) != ok {
			t.Errorf("ParseGoCacheAccessMode(%q): %v, want ok %v", in, err, ok)
		}
	}
}

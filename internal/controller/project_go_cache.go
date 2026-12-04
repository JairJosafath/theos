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
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The claims of a project's two Go build caches (#120). The sandboxes' and
// CI's are apart: Go trusts what it reads from a cache, and agents run
// untrusted code, so no sandbox mounts the claim CI, the gate, builds with.
const (
	SandboxGoCacheClaim = "c4-go-cache-sandbox"
	CIGoCacheClaim      = "c4-go-cache-ci"
	// DefaultGoCacheSize is a claim's size: c4-go-cache keeps a cache under
	// 8 GB, and the rest is headroom for a build running while it trims.
	DefaultGoCacheSize = "10Gi"
)

// GoCacheClaims is how the operator provisions the projects' Go build caches
// (--go-cache-storage-class, --go-cache-size, --go-cache-access-mode). With
// no StorageClass there are none: sandboxes and CI pods build on their
// image's warm cache, which works on any cluster, Pod Security enforced or
// not, and compiles the project's own packages cold every time.
type GoCacheClaims struct {
	// StorageClass provisions the claims; empty, no claims.
	StorageClass string
	// Size is each claim's request; DefaultGoCacheSize when zero.
	Size resource.Quantity
	// AccessMode is ReadWriteMany, so pods on every node share one cache, or
	// ReadWriteOnce, for a cluster of one node; ReadWriteMany when empty.
	AccessMode corev1.PersistentVolumeAccessMode
}

// Enabled reports whether projects get Go cache claims.
func (g GoCacheClaims) Enabled() bool { return g.StorageClass != "" }

// ParseGoCacheAccessMode reads --go-cache-access-mode. ReadWriteOncePod is no
// choice: a sandbox and its CI job's pods share a cache with the next ones.
func ParseGoCacheAccessMode(s string) (corev1.PersistentVolumeAccessMode, error) {
	switch mode := corev1.PersistentVolumeAccessMode(s); mode {
	case corev1.ReadWriteMany, corev1.ReadWriteOnce:
		return mode, nil
	}
	return "", fmt.Errorf("go cache access mode %q: want %s, or %s for a cluster of one node",
		s, corev1.ReadWriteMany, corev1.ReadWriteOnce)
}

// goCacheClaim is the claim name of project namespace ns, as g provisions it.
func goCacheClaim(ns, name string, g GoCacheClaims) *corev1.PersistentVolumeClaim {
	size := g.Size
	if size.IsZero() {
		size = resource.MustParse(DefaultGoCacheSize)
	}
	mode := g.AccessMode
	if mode == "" {
		mode = corev1.ReadWriteMany
	}
	class := g.StorageClass
	return &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: projectLabels(ns)},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes:      []corev1.PersistentVolumeAccessMode{mode},
			StorageClassName: &class,
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
		},
	}
}

// ensureGoCaches keeps the project's two Go cache claims, owned by the
// Project so that deleting it deletes them, and with them, under a class that
// deletes its volumes, the caches (#120). A claim is made once: a later change
// of class, size or mode reaches a claim made after it, so deleting a claim
// takes the new settings. Without a StorageClass the operator deletes the
// claims it made; a pod still mounting one keeps it until the pod ends.
func (r *ProjectReconciler) ensureGoCaches(ctx context.Context, project *c4v1beta1.Project) error {
	for _, name := range []string{SandboxGoCacheClaim, CIGoCacheClaim} {
		var claim corev1.PersistentVolumeClaim
		err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: project.Namespace, Name: name}, &claim)
		found := err == nil
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		switch {
		case !r.GoCache.Enabled() && found && metav1.IsControlledBy(&claim, project):
			if err := r.Delete(ctx, &claim); client.IgnoreNotFound(err) != nil {
				return err
			}
		case r.GoCache.Enabled() && !found:
			want := goCacheClaim(project.Namespace, name, r.GoCache)
			if err := controllerutil.SetControllerReference(project, want, r.Scheme); err != nil {
				return err
			}
			if err := r.Create(ctx, want); client.IgnoreAlreadyExists(err) != nil {
				return err
			}
		}
	}
	return nil
}

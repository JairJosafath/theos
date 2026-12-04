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
	"errors"
	"fmt"
	"maps"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The owner's Actions variables and secrets that name its package
// registries, which the workflows of #1231 read; by default, when
// spec.packages leaves everything to the host's own registries, none is set
// (docs/plans/done/app-packages.md, decision 5).
const (
	ActionsVarNpmScope     = "THOPUS_NPM_SCOPE"
	ActionsVarNpmRegistry  = "THOPUS_NPM_REGISTRY"
	ActionsVarPyPIIndex    = "THOPUS_PYPI_INDEX"
	ActionsSecretNpmToken  = "THOPUS_NPM_TOKEN"  //nolint:gosec // the name of an Actions secret
	ActionsSecretPyPIToken = "THOPUS_PYPI_TOKEN" //nolint:gosec // the name of an Actions secret
)

// The owner's Actions variables a scaffolded GitHub workflow runs by: the
// runner label and the two toolchain images, which the GitProvider's
// spec.ci.githubActions names (#418).
const (
	ActionsVarCIRunsOn    = "THOPUS_CI_RUNS_ON"
	ActionsVarCIImageGo   = "THOPUS_CI_IMAGE_GO"
	ActionsVarCIImageBase = "THOPUS_CI_IMAGE_BASE"
)

// packagesActions is what the owner's Actions hold for its package
// registries, and for its CI when ci is set: the variables and the secrets,
// each empty for none.
type packagesActions struct {
	variables map[string]string
	secrets   map[string]string
	// ci is whether the operator keeps the THOPUS_CI_* variables: only for
	// a GitProvider with spec.ci.githubActions; without it they are the
	// owner's own.
	ci bool
}

func (a packagesActions) equal(b packagesActions) bool {
	return a.ci == b.ci && maps.Equal(a.variables, b.variables) && maps.Equal(a.secrets, b.secrets)
}

// ensurePackagesActions keeps, for every GitProvider of the project's
// namespace whose host has owner Actions, the owner's Actions variables
// (THOPUS_NPM_SCOPE, THOPUS_NPM_REGISTRY, THOPUS_PYPI_INDEX) and secrets (THOPUS_NPM_TOKEN
// and THOPUS_PYPI_TOKEN, from the registry Secrets' readToken): set when
// spec.packages departs from the host's own registries, with the defaults
// filled in for what it leaves out, and deleted, all five, when it is the
// default. A Secret or readToken that is missing deletes its Actions secret.
// What was last applied is kept in memory per GitProvider, so an unchanged
// spec sends the host nothing; a restart sends it once more. A changed
// spec.packages reconciles the Project through its GitProvider watch; a
// changed readToken is applied on the Project's next reconcile.
func (r *ProjectReconciler) ensurePackagesActions(ctx context.Context, project *c4v1beta1.Project,
	providers []c4v1beta1.GitProvider) error {
	log := logf.FromContext(ctx)
	for i := range providers {
		gp := &providers[i]
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, project.Namespace, gp.Name)
		if err != nil {
			if !apierrors.IsNotFound(err) {
				log.Info("Skipped the package registries of a GitProvider the operator cannot reach",
					"gitProvider", gp.Name, "reason", err.Error())
			}
			continue
		}
		actions, ok := provider.(ports.OwnerActions)
		if !ok {
			continue
		}
		want, err := r.packagesActionsOf(ctx, gp, provider)
		if err != nil {
			return err
		}
		memoKey := project.Namespace + "/" + gp.Name
		if last, ok := r.packagesApplied.Load(memoKey); ok && last.(packagesActions).equal(want) {
			continue
		}
		if err := applyPackagesActions(ctx, actions, want); errors.Is(err, ports.ErrNoOwnerActions) {
			// A personal account: its repositories' workflows read their
			// defaults, and nothing is sent again until the spec changes.
			r.packagesApplied.Store(memoKey, want)
			log.Info("Left the owner's Actions variables and secrets alone: the owner has none of its own",
				"gitProvider", gp.Name, "reason", err.Error())
			continue
		} else if err != nil {
			return fmt.Errorf("package registries of GitProvider %s: %w", gp.Name, err)
		}
		r.packagesApplied.Store(memoKey, want)
		log.Info("Applied the owner's package registry Actions variables and secrets",
			"gitProvider", gp.Name, "variables", len(want.variables), "secrets", len(want.secrets))
	}
	return nil
}

// packagesActionsOf is what gp's owner Actions should hold: nothing for the
// default spec.packages, else the three variables from the provider's
// addresses and each token secret whose Secret has a readToken; and, with
// spec.ci.githubActions, the THOPUS_CI_* variables it names (ciActionsOf).
func (r *ProjectReconciler) packagesActionsOf(ctx context.Context, gp *c4v1beta1.GitProvider,
	provider ports.GitHost) (packagesActions, error) {
	want := packagesActions{variables: map[string]string{}, secrets: map[string]string{}}
	want.ci = ciActionsOf(ctx, gp, want.variables)
	npmSecret, pypiSecret := packagesSecrets(gp)
	if packagesOf(gp) == (ports.Packages{}) && npmSecret == "" && pypiSecret == "" {
		return want, nil
	}
	repo := provider.Repository("")
	want.variables[ActionsVarNpmScope] = repo.NpmScope
	want.variables[ActionsVarNpmRegistry] = repo.NpmRegistry
	want.variables[ActionsVarPyPIIndex] = repo.PyPIIndex
	for name, secret := range map[string]string{ActionsSecretNpmToken: npmSecret, ActionsSecretPyPIToken: pypiSecret} {
		token, err := r.readToken(ctx, gp.Namespace, secret)
		if err != nil {
			return want, err
		}
		if token != "" {
			want.secrets[name] = token
		}
	}
	return want, nil
}

// readToken is the readToken of the named Secret in ns, "" for no name, no
// Secret or no key.
func (r *ProjectReconciler) readToken(ctx context.Context, ns, name string) (string, error) {
	return secretKey(ctx, r.APIReader, ns, name, packagesReadTokenKey)
}

// ciActionsOf puts into variables the THOPUS_CI_* variables gp's
// spec.ci.githubActions names, and says whether it has one: without it the
// operator keeps none of them. An image that isn't pinned is left out, so
// its variable is deleted and the workflow's own pinned image applies, and
// the log says why.
func ciActionsOf(ctx context.Context, gp *c4v1beta1.GitProvider, variables map[string]string) bool {
	if gp.Spec.CI == nil || gp.Spec.CI.GitHubActions == nil {
		return false
	}
	spec := gp.Spec.CI.GitHubActions
	if spec.RunsOn != "" {
		variables[ActionsVarCIRunsOn] = spec.RunsOn
	}
	if spec.Images == nil {
		return true
	}
	for name, image := range map[string]string{ActionsVarCIImageGo: spec.Images.Go,
		ActionsVarCIImageBase: spec.Images.Base} {
		if image == "" {
			continue
		}
		if problem := model.PinnedImageProblem(image); problem != "" {
			logf.FromContext(ctx).Info("Left a CI image of the GitProvider out of the owner's Actions variables",
				"gitProvider", gp.Name, "variable", name, "reason", problem)
			continue
		}
		variables[name] = image
	}
	return true
}

// applyPackagesActions sets want's variables and secrets on the owner and
// deletes the rest of the five, and of the three CI variables when want
// keeps them.
func applyPackagesActions(ctx context.Context, actions ports.OwnerActions, want packagesActions) error {
	names := []string{ActionsVarNpmScope, ActionsVarNpmRegistry, ActionsVarPyPIIndex}
	if want.ci {
		names = append(names, ActionsVarCIRunsOn, ActionsVarCIImageGo, ActionsVarCIImageBase)
	}
	for _, name := range names {
		var err error
		if value, ok := want.variables[name]; ok {
			err = actions.SetActionsVariable(ctx, name, value)
		} else {
			err = actions.DeleteActionsVariable(ctx, name)
		}
		if err != nil {
			return err
		}
	}
	for _, name := range []string{ActionsSecretNpmToken, ActionsSecretPyPIToken} {
		var err error
		if value, ok := want.secrets[name]; ok {
			err = actions.SetActionsSecret(ctx, name, value)
		} else {
			err = actions.DeleteActionsSecret(ctx, name)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

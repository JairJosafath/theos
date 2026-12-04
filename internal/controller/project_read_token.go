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
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// ActionsSecretReadToken is each repository's own Actions secret that holds
// the credential its CI jobs read the project's other repositories with, a
// Go module or a package of a sibling private repository (#418).
const ActionsSecretReadToken = "THOPUS_READ_TOKEN" //nolint:gosec // the name of an Actions secret

// readTokenSent is the read credential the operator last set on a
// GitProvider's repositories: which, and when it runs out.
type readTokenSent struct {
	repositories []string
	expires      time.Time
}

// ensureJobsReadToken keeps, for every GitProvider of the project's
// namespace whose host mints read credentials and keeps a repository's own
// Actions secrets (ports.ReadAccess, ports.RepositoryActions), each
// repository of the project's Containers on it holding a credential that
// reads them all, in its THOPUS_READ_TOKEN: one token, minted again once it
// is within model.TokenRenewBefore of its end, or a repository was added,
// and set on each repository. What was last set is kept in memory per
// GitProvider, so a restart mints once more. It returns when to look again:
// the soonest renewal, zero for none.
func (r *ProjectReconciler) ensureJobsReadToken(ctx context.Context, project *c4v1beta1.Project,
	providers []c4v1beta1.GitProvider) (time.Duration, error) {
	log := logf.FromContext(ctx)
	now := time.Now()
	var again time.Duration
	for i := range providers {
		gp := &providers[i]
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, project.Namespace, gp.Name)
		if err != nil {
			if !apierrors.IsNotFound(err) {
				log.Info("Skipped the read credential of a GitProvider the operator cannot reach",
					"gitProvider", gp.Name, "reason", err.Error())
			}
			continue
		}
		reader, canRead := provider.(ports.ReadAccess)
		secrets, canSet := provider.(ports.RepositoryActions)
		if !canRead || !canSet {
			continue
		}
		if available, _, _ := ports.AgentAccessState(provider); !available {
			continue
		}
		names, err := projectRepositories(ctx, r.Client, project.Namespace, gp.Name)
		if err != nil {
			return 0, err
		}
		memoKey := project.Namespace + "/" + gp.Name
		if len(names) == 0 {
			r.readTokens.Delete(memoKey)
			continue
		}
		if last, ok := r.readTokens.Load(memoKey); ok {
			sent := last.(readTokenSent)
			renew := sent.expires.Add(-model.TokenRenewBefore)
			if slices.Equal(sent.repositories, names) && now.Before(renew) {
				again = soonestRecheck(again, renew.Sub(now))
				continue
			}
		}
		repos := make([]ports.Repository, 0, len(names))
		for _, name := range names {
			repos = append(repos, provider.Repository(name))
		}
		creds, err := reader.EnsureReadAccess(ctx, repos, project.Namespace+"-ci-read")
		if err != nil {
			return 0, fmt.Errorf("the read credential of GitProvider %s: %w", gp.Name, err)
		}
		for _, repo := range repos {
			if err := secrets.SetRepositoryActionsSecret(ctx, repo, ActionsSecretReadToken, creds.Token); err != nil {
				return 0, fmt.Errorf("the read credential of GitProvider %s: %w", gp.Name, err)
			}
		}
		r.readTokens.Store(memoKey, readTokenSent{repositories: names, expires: creds.Expires})
		log.Info("Set the credential the CI jobs read the project's repositories with",
			"gitProvider", gp.Name, "repositories", len(names))
		if !creds.Expires.IsZero() {
			again = soonestRecheck(again, max(creds.Expires.Add(-model.TokenRenewBefore).Sub(now), time.Minute))
		}
	}
	return again, nil
}

// soonestRecheck is the sooner of two waits, zero meaning none.
func soonestRecheck(a, b time.Duration) time.Duration {
	if a == 0 || b > 0 && b < a {
		return b
	}
	return a
}

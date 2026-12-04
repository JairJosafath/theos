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
	"slices"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The credential that reads a project's repositories (#418): on a host
// whose agent token reaches one repository, such as a GitHub App's
// installation token, a run and a CI job read the project's other
// repositories, a Go module or a related Container's, with a second token
// that reads them all and writes none (ports.ReadAccess).

// readSecretKeyRepositories is the key of a read credential's Secret that
// names the repositories it reads, sorted and comma-separated: a Container
// added since makes it minted again.
const readSecretKeyRepositories = "repositories"

// agentReadSecret is the name of the Secret with the credential that reads
// Container's project's repositories for its runs.
func agentReadSecret(container string) string {
	return container + "-agent-read"
}

// projectRepositories are the repositories of the namespace's Containers on
// GitProvider provider that exist, those with a repository URL, by name.
func projectRepositories(ctx context.Context, c client.Reader, ns, provider string) ([]string, error) {
	var containers c4v1beta1.ContainerList
	if err := c.List(ctx, &containers, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	var names []string
	for _, ct := range containers.Items {
		if ct.Spec.GitProviderRef.Name == provider && ct.Status.RepositoryURL != "" {
			names = append(names, ct.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// ensureReadGit returns the Secret with the credential that reads the
// repositories of the Container's project on its GitProvider, its own among
// them, made the first time, again when a repository was added, and again
// near its end (model.TokenExpiring), as the agent's own is. A provider that
// is no ports.ReadAccess, or a project without a repository yet, has none:
// "".
func (r *TaskReconciler) ensureReadGit(ctx context.Context, container *c4v1beta1.Container,
	provider ports.GitHost) (string, error) {
	reader, ok := provider.(ports.ReadAccess)
	if !ok {
		return "", nil
	}
	names, err := projectRepositories(ctx, r.Client, container.Namespace, container.Spec.GitProviderRef.Name)
	if err != nil || len(names) == 0 {
		return "", err
	}
	repos := make([]ports.Repository, 0, len(names))
	for _, name := range names {
		repos = append(repos, provider.Repository(name))
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	return ensureAgentSecret(ctx, r.Client, r.APIReader, container, agentReadSecret(container.Name),
		map[string]string{c4v1beta1.LabelProject: container.Namespace, c4v1beta1.LabelContainer: container.Name},
		map[string]string{readSecretKeyRepositories: strings.Join(names, ",")}, r.now(),
		func() (ports.Credentials, error) {
			return reader.EnsureReadAccess(gitCtx, repos, model.AgentUsername(container.Namespace, container.Name))
		})
}

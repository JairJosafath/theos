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

package gitea

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The access of a named account, an Agent outside the cluster's
// (docs/plans/external-agents.md, decision 7; #306), as Gitea 1.27.3
// answers it, checked on a real one (make test-gitea):
//
//   - GET .../collaborators/{account}/permission answers a site
//     administrator, an administrator of the repository and the account
//     itself, and 403 to anyone else. Its permission is none, read, write,
//     admin or owner: owner for a site administrator and the repository's
//     owner, and read for any account on a public repository.
//   - An account Gitea does not have is 404 there, and 422 to PUT and
//     DELETE .../collaborators/{account}: the adapter tells it from a
//     missing repository by GET /users/{account}.
//   - PUT and DELETE are 204, also when there is nothing to change.
//
// An agent bot's access is gitea_agents.go's, and never made here.

// collaboratorPath is the API path of account as a collaborator of repo.
func collaboratorPath(repo ports.Repository, account string) string {
	return "/api/v1/repos/" + repoPath(repo) + "/collaborators/" + url.PathEscape(account)
}

// AccountAccess reads account's permission on repo, with ports.AccessOf:
// Gitea's owner, and any word it adds later, read as administration.
func (g *gitea) AccountAccess(ctx context.Context, repo ports.Repository, account string) (ports.Access, error) {
	status, data, err := g.do(ctx, http.MethodGet, collaboratorPath(repo, account)+"/permission", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", g.accountFailed(ctx, "reading the access of "+account+" to "+repoPath(repo), account, status,
			data)
	}
	var permission struct {
		Permission string `json:"permission"`
	}
	if err := json.Unmarshal(data, &permission); err != nil || permission.Permission == "" {
		return "", fmt.Errorf("gitea: reading the access of %s to %s: no permission in the answer", account,
			repoPath(repo))
	}
	return ports.AccessOf(permission.Permission), nil
}

// GiveWriteAccess makes account a collaborator of repo with write access.
func (g *gitea) GiveWriteAccess(ctx context.Context, repo ports.Repository, account string) error {
	body, _ := json.Marshal(map[string]string{"permission": string(ports.AccessWrite)})
	status, data, err := g.do(ctx, http.MethodPut, collaboratorPath(repo, account), body)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent {
		return g.accountFailed(ctx, "giving "+account+" write access to "+repoPath(repo), account, status, data)
	}
	return nil
}

// RemoveAccountAccess removes account as a collaborator of repo; an account
// Gitea does not have has nothing to remove.
func (g *gitea) RemoveAccountAccess(ctx context.Context, repo ports.Repository, account string) error {
	status, data, err := g.do(ctx, http.MethodDelete, collaboratorPath(repo, account), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNoContent {
		return nil
	}
	err = g.accountFailed(ctx, "removing the access of "+account+" to "+repoPath(repo), account, status, data)
	if errors.Is(err, ports.ErrNoSuchAccount) {
		return nil
	}
	return err
}

// accountFailed is the error of a call about account that answered status:
// ports.NoSuchAccount when Gitea has no such account, else what it said.
func (g *gitea) accountFailed(ctx context.Context, what, account string, status int, data []byte) error {
	failed := fmt.Errorf("gitea: %s failed (HTTP %d): %s", what, status, apiMessage(data))
	if status != http.StatusNotFound && status != http.StatusUnprocessableEntity {
		return failed
	}
	userStatus, _, err := g.do(ctx, http.MethodGet, "/api/v1/users/"+url.PathEscape(account), nil)
	if err == nil && userStatus == http.StatusNotFound {
		return ports.NoSuchAccount(account)
	}
	return failed
}

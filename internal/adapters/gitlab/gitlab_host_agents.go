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

package gitlab

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
)

// AgentAccess on GitLab (#299): an agent's credential is a project access
// token of the repository's project, so it reaches that project and no
// other. Its role is developer: it pushes branches, and neither pushes to
// nor merges into a protected branch, nor reads or writes the project's
// variables, where the merge's rule is kept (gitlab_host_rules.go). Its
// scopes are write_repository and read_api: Git, and reading issues and
// merge requests; the operator opens and merges the merge requests. It
// expires two days on, GitLab's expiry being a date, and the controller
// mints it again before then. GitLab makes a bot account for each token,
// so revoking the token takes its account with it.
//
// Project access tokens are on every tier of a self-managed GitLab, and on
// gitlab.com from Premium: where GitLab refuses to make one, the agents get
// no credential, AgentAccessUnavailable with ReasonNeedsProjectAccessTokens.

// ReasonNeedsProjectAccessTokens is the reason of a GitLab provider whose
// instance makes no project access tokens.
const ReasonNeedsProjectAccessTokens = "NeedsProjectAccessTokens"

// agentTokenLife is how long an agent's token lives, in days.
const agentTokenLife = 2

// agentTokenName is the name of user's tokens on a project.
func agentTokenName(user string) string { return "thopus-agent-" + user }

type accessTokenBody struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	Revoked   bool   `json:"revoked"`
	Active    bool   `json:"active"`
}

// minted is where the adapter made each agent's tokens, in the operator's
// memory, for RevokeOldAgentTokens, which names no repository.
type minted struct {
	mu    sync.Mutex
	repos map[string][]ports.Repository
}

func (m *minted) add(user string, repo ports.Repository) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.repos == nil {
		m.repos = map[string][]ports.Repository{}
	}
	if !slices.ContainsFunc(m.repos[user], func(r ports.Repository) bool { return r.Name == repo.Name }) {
		m.repos[user] = append(m.repos[user], repo)
	}
}

func (m *minted) of(user string) []ports.Repository {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.repos[user])
}

// EnsureAgentAccess mints a token for user on repo's project.
func (h *host) EnsureAgentAccess(ctx context.Context, repo ports.Repository, user string) (ports.Credentials, error) {
	expires := h.now().UTC().AddDate(0, 0, agentTokenLife).Format(time.DateOnly)
	var made accessTokenBody
	a, err := h.call(ctx, "minting a token of "+user+" for "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/access_tokens", map[string]any{keyName: agentTokenName(user),
			"scopes": []string{"write_repository", "read_api"}, keyAccessLevel: accessDeveloper, "expires_at": expires},
		&made, http.StatusCreated)
	if err != nil {
		if a.status == http.StatusNotFound || a.status == http.StatusForbidden {
			return ports.Credentials{}, &ports.AgentAccessUnavailable{Reason: ReasonNeedsProjectAccessTokens,
				Message: fmt.Sprintf("GitLab made no project access token for %s/%s (HTTP %d): the agents' "+
					"credentials are project access tokens, which a self-managed GitLab makes on every tier and "+
					"gitlab.com from Premium, and the GitProvider's token must be of a maintainer of the project",
					repo.Owner, repo.Name, a.status)}
		}
		return ports.Credentials{}, err
	}
	if made.Token == "" {
		return ports.Credentials{}, errors.New("gitlab: minting an agent's token: no token in the answer")
	}
	h.minted.add(user, repo)
	creds := ports.Credentials{Username: user, Token: made.Token}
	if at, err := time.Parse(time.DateOnly, made.ExpiresAt); err == nil {
		creds.Expires = at
	}
	return creds, nil
}

// agentTokens lists user's active tokens on repo's project, oldest first.
func (h *host) agentTokens(ctx context.Context, repo ports.Repository, user string) ([]accessTokenBody, error) {
	what := "listing the tokens of " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/access_tokens", nil)
	if err != nil {
		return nil, err
	}
	all, err := decode[accessTokenBody](items, what)
	if err != nil {
		return nil, err
	}
	var out []accessTokenBody
	for _, t := range all {
		if t.Name == agentTokenName(user) && !t.Revoked {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b accessTokenBody) int { return int(a.ID - b.ID) })
	return out, nil
}

// revoke revokes token id of repo's project; one gone already is no error.
func (h *host) revoke(ctx context.Context, repo ports.Repository, id int64) error {
	_, err := h.call(ctx, "revoking a token of "+repo.Owner+"/"+repo.Name, http.MethodDelete,
		projectPath(repo)+"/access_tokens/"+strconv.FormatInt(id, 10), nil, nil, http.StatusNoContent,
		http.StatusNotFound)
	return err
}

// RemoveAgentAccess revokes every token of user on repo's project, read
// from GitLab, so a token an operator made before it restarted goes too.
func (h *host) RemoveAgentAccess(ctx context.Context, repo ports.Repository, user string) error {
	tokens, err := h.agentTokens(ctx, repo, user)
	if err != nil {
		return err
	}
	for _, t := range tokens {
		if err := h.revoke(ctx, repo, t.ID); err != nil {
			return err
		}
	}
	return nil
}

// RevokeOldAgentTokens revokes all but the newest of user's tokens on each
// project this operator minted one on.
func (h *host) RevokeOldAgentTokens(ctx context.Context, user string) error {
	for _, repo := range h.minted.of(user) {
		tokens, err := h.agentTokens(ctx, repo, user)
		if err != nil {
			return err
		}
		for i := 0; i+1 < len(tokens); i++ {
			if err := h.revoke(ctx, repo, tokens[i].ID); err != nil {
				return err
			}
		}
	}
	return nil
}

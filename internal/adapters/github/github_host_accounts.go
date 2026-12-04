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

package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The access of a named account, an Agent outside the cluster's
// (docs/plans/external-agents.md, decision 7; #306). GitHub invites a
// collaborator, who has nothing until the invitation is accepted: until
// then AccountAccess reads what the account had without it, and the Task
// that waits on it waits (AccountNotInvited, step 4). The read is the
// role, role_name, where GitHub names one: its legacy permission reports
// maintain and a custom role as write, which would admit an account that
// administers more than a writer does. An agent's App token is
// github_host_agents.go's, and never made here.

// collaboratorPath is the API path of account as a collaborator of repo.
func (h *host) collaboratorPath(repo ports.Repository, account string) string {
	return h.repoPath(repo) + "/collaborators/" + url.PathEscape(account)
}

// accessOfRole is the Access of the roles GitHub names at or below write;
// ports.AccessOf reads the others, maintain, admin and a custom role, as
// administration.
var accessOfRole = map[string]ports.Access{"none": ports.AccessNone, "read": ports.AccessRead,
	"triage": ports.AccessRead, "write": ports.AccessWrite}

// AccountAccess reads account's role on repo.
func (h *host) AccountAccess(ctx context.Context, repo ports.Repository, account string) (ports.Access, error) {
	what := "reading the access of " + account + " to " + h.repoPath(repo)
	status, data, err := h.do(ctx, http.MethodGet, h.collaboratorPath(repo, account)+"/permission", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", h.accountFailed(ctx, what, account, status, data)
	}
	var answer struct {
		Permission string `json:"permission"`
		RoleName   string `json:"role_name"`
	}
	if err := json.Unmarshal(data, &answer); err != nil || answer.Permission == "" && answer.RoleName == "" {
		return "", failed(what+": no permission in the answer", status, data)
	}
	role := answer.RoleName
	if role == "" {
		role = answer.Permission
	}
	if access, ok := accessOfRole[role]; ok {
		return access, nil
	}
	return ports.AccessOf(role), nil
}

// GiveWriteAccess invites account to repo as a collaborator with the push
// permission, or sets a collaborator's to it.
func (h *host) GiveWriteAccess(ctx context.Context, repo ports.Repository, account string) error {
	status, data, err := h.do(ctx, http.MethodPut, h.collaboratorPath(repo, account),
		map[string]string{"permission": "push"})
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated, http.StatusNoContent:
		return nil
	}
	return h.accountFailed(ctx, "giving "+account+" write access to "+h.repoPath(repo), account, status, data)
}

// RemoveAccountAccess removes account as a collaborator of repo, and takes
// back an invitation to it that is not accepted yet: removing the
// collaborator leaves that standing.
func (h *host) RemoveAccountAccess(ctx context.Context, repo ports.Repository, account string) error {
	status, data, err := h.do(ctx, http.MethodDelete, h.collaboratorPath(repo, account), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNoContent {
		err := h.accountFailed(ctx, "removing the access of "+account+" to "+h.repoPath(repo), account, status, data)
		if errors.Is(err, ports.ErrNoSuchAccount) {
			return nil
		}
		return err
	}
	for page := 1; ; page++ {
		path := h.repoPath(repo) + "/invitations?per_page=100&page=" + strconv.Itoa(page)
		status, data, err := h.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		if status != http.StatusOK {
			return failed("listing the invitations to "+h.repoPath(repo), status, data)
		}
		var invitations []struct {
			ID      int64 `json:"id"`
			Invitee struct {
				Login string `json:"login"`
			} `json:"invitee"`
		}
		if err := json.Unmarshal(data, &invitations); err != nil {
			return failed("reading the invitations to "+h.repoPath(repo), status, data)
		}
		for _, inv := range invitations {
			if !strings.EqualFold(inv.Invitee.Login, account) {
				continue
			}
			status, data, err := h.do(ctx, http.MethodDelete,
				h.repoPath(repo)+"/invitations/"+strconv.FormatInt(inv.ID, 10), nil)
			if err != nil {
				return err
			}
			if status != http.StatusNoContent && status != http.StatusNotFound {
				return failed("taking back the invitation of "+account+" to "+h.repoPath(repo), status, data)
			}
		}
		if len(invitations) < 100 {
			return nil
		}
	}
}

// accountFailed is the error of a call about account that answered status:
// ports.NoSuchAccount when GitHub has no such account, which it answers 404
// as it does a repository it hides, else what it said.
func (h *host) accountFailed(ctx context.Context, what, account string, status int, data []byte) error {
	if status == http.StatusNotFound {
		userStatus, _, err := h.do(ctx, http.MethodGet, "/users/"+url.PathEscape(account), nil)
		if err == nil && userStatus == http.StatusNotFound {
			return ports.NoSuchAccount(account)
		}
	}
	return failed(what, status, data)
}

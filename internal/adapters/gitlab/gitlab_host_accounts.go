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
	"net/http"
	"net/url"
	"strconv"

	"github.com/JairJosafath/thopus/internal/ports"
)

// A named account's access to a project (#306), as a cluster's operator
// gives it on GitLab (#299): a member of the project with the developer
// role, which pushes branches and opens merge requests but neither pushes
// to nor merges into a protected branch. GitLab adds a member at once,
// with no invitation to accept.

// GitLab's roles, as its members API numbers them.
const (
	accessMinimal   = 5
	accessGuest     = 10
	accessPlanner   = 15
	accessReporter  = 20
	accessDeveloper = 30
	accessOwner     = 50
)

// accessOfLevel is the port's Access of a GitLab role: minimal access reads
// nothing, a guest, a planner and a reporter read, a developer writes, and
// a maintainer, an owner or a role this adapter doesn't know administers.
func accessOfLevel(level int) ports.Access {
	switch level {
	case 0, accessMinimal:
		return ports.AccessNone
	case accessGuest, accessPlanner, accessReporter:
		return ports.AccessRead
	case accessDeveloper:
		return ports.AccessWrite
	default:
		return ports.AccessAdmin
	}
}

// userID returns the ID of the account username; ErrNoSuchAccount when the
// instance has none.
func (h *host) userID(ctx context.Context, username string) (int64, error) {
	var users []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if _, err := h.call(ctx, "finding account "+username, http.MethodGet,
		"/users?username="+url.QueryEscape(username), nil, &users, http.StatusOK); err != nil {
		return 0, err
	}
	for _, u := range users {
		if u.Username == username {
			return u.ID, nil
		}
	}
	return 0, ports.NoSuchAccount(username)
}

// memberLevel is account's role in repo's project, inherited ones from its
// groups included, 0 for none.
func (h *host) memberLevel(ctx context.Context, repo ports.Repository, id int64) (int, error) {
	var m struct {
		AccessLevel int `json:"access_level"`
	}
	a, err := h.call(ctx, "reading a member of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/members/all/"+strconv.FormatInt(id, 10), nil, &m, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return 0, err
	}
	return m.AccessLevel, nil
}

// AccountAccess is what account may do on repo, its role read with
// accessOfLevel.
func (h *host) AccountAccess(ctx context.Context, repo ports.Repository, account string) (ports.Access, error) {
	id, err := h.userID(ctx, account)
	if err != nil {
		return "", err
	}
	level, err := h.memberLevel(ctx, repo, id)
	if err != nil {
		return "", err
	}
	return accessOfLevel(level), nil
}

// GiveWriteAccess makes account a developer of repo's project, or raises
// it to one; a higher role it has stays.
func (h *host) GiveWriteAccess(ctx context.Context, repo ports.Repository, account string) error {
	id, err := h.userID(ctx, account)
	if err != nil {
		return err
	}
	what := "giving " + account + " write access to " + repo.Owner + "/" + repo.Name
	a, err := h.call(ctx, what, http.MethodPost, projectPath(repo)+"/members",
		map[string]any{"user_id": id, keyAccessLevel: accessDeveloper}, nil, http.StatusCreated, http.StatusConflict)
	if err != nil || a.status == http.StatusCreated {
		return err
	}
	level, err := h.memberLevel(ctx, repo, id)
	if err != nil || level >= accessDeveloper {
		return err
	}
	_, err = h.call(ctx, what, http.MethodPut, projectPath(repo)+"/members/"+strconv.FormatInt(id, 10),
		map[string]any{keyAccessLevel: accessDeveloper}, nil, http.StatusOK)
	return err
}

// RemoveAccountAccess removes account from repo's project's own members;
// a role it has through a group stays.
func (h *host) RemoveAccountAccess(ctx context.Context, repo ports.Repository, account string) error {
	id, err := h.userID(ctx, account)
	if err != nil {
		return nil //nolint:nilerr // an account the instance doesn't have has no access to take
	}
	_, err = h.call(ctx, "removing "+account+" from "+repo.Owner+"/"+repo.Name, http.MethodDelete,
		projectPath(repo)+"/members/"+strconv.FormatInt(id, 10), nil, nil, http.StatusNoContent, http.StatusNotFound)
	return err
}

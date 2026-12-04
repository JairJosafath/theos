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
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/crypto/nacl/box"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The owner's Actions variables and secrets (#418): what every workflow of
// the organization's repositories reads, as
// https://docs.github.com/en/rest/actions/variables and
// /rest/actions/secrets document them for an organization. A variable or a
// secret is made visible to all of the organization's repositories. GitHub
// takes a secret only sealed with the organization's public key (a libsodium
// sealed box), and never shows it again. A personal account has no
// variables or secrets of its own, only its repositories do:
// ports.ErrNoOwnerActions.

var _ ports.OwnerActions = (*host)(nil)

// actionsVisibility is the visibility of the owner's variables and secrets:
// every repository of the organization reads them.
const actionsVisibility = "all"

// orgActionsPath is the organization's Actions variables or secrets, kind
// "variables" or "secrets", and name's among them when it is given.
func (h *host) orgActionsPath(kind, name string) string {
	p := "/orgs/" + url.PathEscape(h.owner) + "/actions/" + kind
	if name != "" {
		p += "/" + url.PathEscape(name)
	}
	return p
}

// SetActionsVariable creates or updates the organization's variable name,
// visible to all its repositories. GitHub updates with PATCH and answers 404
// for a variable it doesn't have, which POST then makes.
func (h *host) SetActionsVariable(ctx context.Context, name, value string) error {
	what := "setting the Actions variable " + name + " of " + h.owner
	body := struct {
		Name       string `json:"name"`
		Value      string `json:"value"`
		Visibility string `json:"visibility"`
	}{name, value, actionsVisibility}
	status, data, err := h.do(ctx, http.MethodPatch, h.orgActionsPath("variables", name), body)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		status, data, err = h.do(ctx, http.MethodPost, h.orgActionsPath("variables", ""), body)
		if err != nil {
			return err
		}
	}
	switch status {
	case http.StatusCreated, http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusNotFound:
		return h.noOwnerActions(ctx, what)
	}
	return failed(what, status, data)
}

// DeleteActionsVariable removes the organization's variable name; one that
// is gone already is no error.
func (h *host) DeleteActionsVariable(ctx context.Context, name string) error {
	return h.deleteActions(ctx, "variables", name)
}

// SetActionsSecret creates or updates the organization's secret name,
// visible to all its repositories: value sealed with the organization's
// public key, which names the key it was sealed with.
func (h *host) SetActionsSecret(ctx context.Context, name, value string) error {
	what := "setting the Actions secret " + name + " of " + h.owner
	keyID, sealed, err := h.sealForOwner(ctx, what, value)
	if err != nil {
		return err
	}
	status, data, err := h.do(ctx, http.MethodPut, h.orgActionsPath("secrets", name), map[string]string{
		"encrypted_value": sealed, "key_id": keyID, "visibility": actionsVisibility})
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated, http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusNotFound:
		return h.noOwnerActions(ctx, what)
	}
	return failed(what, status, data)
}

// DeleteActionsSecret removes the organization's secret name; one that is
// gone already is no error.
func (h *host) DeleteActionsSecret(ctx context.Context, name string) error {
	return h.deleteActions(ctx, "secrets", name)
}

// deleteActions removes the organization's variable or secret name. GitHub
// answers 404 for one it doesn't have, and for an owner that is no
// organization: the second is ports.ErrNoOwnerActions, so a personal
// account isn't taken for one whose variables are all gone. A token that
// may not manage the organization's Actions fails the Set calls instead.
func (h *host) deleteActions(ctx context.Context, kind, name string) error {
	what := "deleting the Actions " + strings.TrimSuffix(kind, "s") + " " + name + " of " + h.owner
	status, data, err := h.do(ctx, http.MethodDelete, h.orgActionsPath(kind, name), nil)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusNotFound:
		login, err := h.tokenUser(ctx)
		if err != nil {
			return err
		}
		if strings.EqualFold(login, h.owner) {
			return fmt.Errorf("github: %s: %s is a personal account: %w", what, h.owner, ports.ErrNoOwnerActions)
		}
		return nil
	}
	return failed(what, status, data)
}

// noOwnerActions is the error of an Actions call that answered 404, which
// GitHub answers for an owner that is no organization and for one whose
// Actions the token may not manage: ports.ErrNoOwnerActions for the token's
// own account, else what the token needs.
func (h *host) noOwnerActions(ctx context.Context, what string) error {
	login, err := h.tokenUser(ctx)
	if err != nil {
		return err
	}
	if strings.EqualFold(login, h.owner) {
		return fmt.Errorf("github: %s: %s is a personal account: %w", what, h.owner, ports.ErrNoOwnerActions)
	}
	return fmt.Errorf("github: %s: the token may not manage the organization's Actions: it needs the admin:org "+
		"scope, or, for a fine-grained token, the organization's Variables and Secrets permissions to write", what)
}

// sealForOwner seals value with the organization's Actions public key, as
// GitHub takes a secret: base64 of a sealed box, and the key's id.
func (h *host) sealForOwner(ctx context.Context, what, value string) (string, string, error) {
	status, data, err := h.do(ctx, http.MethodGet, h.orgActionsPath("secrets", "public-key"), nil)
	if err != nil {
		return "", "", err
	}
	if status == http.StatusNotFound {
		return "", "", h.noOwnerActions(ctx, what)
	}
	return sealWith(what, value, status, data)
}

var _ ports.RepositoryActions = (*host)(nil)

// SetRepositoryActionsSecret creates or updates repo's own Actions secret
// name, sealed with the repository's public key (#418): what only that
// repository's workflows read, such as the credential its jobs read the
// project's other repositories with.
func (h *host) SetRepositoryActionsSecret(ctx context.Context, repo ports.Repository, name, value string) error {
	what := "setting the Actions secret " + name + " of " + repo.Owner + "/" + repo.Name
	at := h.repoPath(repo) + "/actions/secrets/"
	status, data, err := h.do(ctx, http.MethodGet, at+"public-key", nil)
	if err != nil {
		return err
	}
	keyID, sealed, err := sealWith(what, value, status, data)
	if err != nil {
		return err
	}
	status, data, err = h.do(ctx, http.MethodPut, at+url.PathEscape(name), map[string]string{
		"encrypted_value": sealed, "key_id": keyID})
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated, http.StatusNoContent, http.StatusOK:
		return nil
	}
	return failed(what, status, data)
}

// sealWith seals value with the public key a public-key call answered,
// status and data: base64 of a sealed box, and the key's id.
func sealWith(what, value string, status int, data []byte) (string, string, error) {
	if status != http.StatusOK {
		return "", "", failed(what+": reading the public key", status, data)
	}
	var key struct {
		KeyID string `json:"key_id"`
		Key   string `json:"key"`
	}
	if err := json.Unmarshal(data, &key); err != nil {
		return "", "", fmt.Errorf("github: %s: reading the organization's public key: %w", what, err)
	}
	sealed, err := sealSecret(key.Key, value)
	if err != nil {
		return "", "", fmt.Errorf("github: %s: %w", what, err)
	}
	return key.KeyID, sealed, nil
}

// sealSecret seals value for the Curve25519 public key publicKey (base64),
// as a libsodium sealed box, and returns it in base64.
func sealSecret(publicKey, value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(raw) != 32 {
		return "", fmt.Errorf("the public key %q is no Curve25519 key in base64", publicKey)
	}
	var recipient [32]byte
	copy(recipient[:], raw)
	sealed, err := box.SealAnonymous(nil, []byte(value), &recipient, rand.Reader)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

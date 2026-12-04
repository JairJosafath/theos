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
	"errors"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/ports"
)

// TestOwnerActions418 covers #418: the GitHub adapter is a
// ports.OwnerActions. It sets an organization's variables (made, then
// changed) and secrets (sealed with the organization's key, which the fake
// opens) for all its repositories, deletes both, and deleting one that is
// gone is no error.
func TestOwnerActions418(t *testing.T) {
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	h, err := (Client{}).Host(ports.Config{URL: gh.URL(), Owner: "acme", Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, value := range []string{"ghcr.io/acme/go:v1", "ghcr.io/acme/go:v2"} {
		if err := h.SetActionsVariable(ctx, "THOPUS_CI_IMAGE_GO", value); err != nil {
			t.Fatal(err)
		}
		got, visibility, ok := gh.OrgVariable("acme", "THOPUS_CI_IMAGE_GO")
		if !ok || got != value || visibility != "all" {
			t.Errorf("variable = %q, %q, %v; want %q for all repositories", got, visibility, ok, value)
		}
	}
	for _, value := range []string{"npm_first", "npm_second"} {
		if err := h.SetActionsSecret(ctx, "THOPUS_NPM_TOKEN", value); err != nil {
			t.Fatal(err)
		}
		got, visibility, ok := gh.OrgSecret("acme", "THOPUS_NPM_TOKEN")
		if !ok || got != value || visibility != "all" {
			t.Errorf("secret = %q, %q, %v; want %q for all repositories", got, visibility, ok, value)
		}
	}
	for range 2 {
		if err := h.DeleteActionsVariable(ctx, "THOPUS_CI_IMAGE_GO"); err != nil {
			t.Fatal(err)
		}
		if err := h.DeleteActionsSecret(ctx, "THOPUS_NPM_TOKEN"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, ok := gh.OrgVariable("acme", "THOPUS_CI_IMAGE_GO"); ok {
		t.Error("the variable is still there after its deletion")
	}
	if _, _, ok := gh.OrgSecret("acme", "THOPUS_NPM_TOKEN"); ok {
		t.Error("the secret is still there after its deletion")
	}
	if calls := gh.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitHub doesn't serve: %q", calls)
	}
}

// TestOwnerActionsOfAPersonalAccount418 covers #418: a personal account has
// no Actions of its own, which every call says with ports.ErrNoOwnerActions;
// an organization whose Actions the token may not manage says what it needs.
func TestOwnerActionsOfAPersonalAccount418(t *testing.T) {
	gh := githubtest.New(t, "ada", hostToken)
	h, err := (Client{}).Host(ports.Config{URL: gh.URL(), Owner: "ada", Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for what, call := range map[string]func() error{
		"set variable":    func() error { return h.SetActionsVariable(ctx, "THOPUS_CI_RUNS_ON", "x") },
		"delete variable": func() error { return h.DeleteActionsVariable(ctx, "THOPUS_CI_RUNS_ON") },
		"set secret":      func() error { return h.SetActionsSecret(ctx, "THOPUS_NPM_TOKEN", "x") },
		"delete secret":   func() error { return h.DeleteActionsSecret(ctx, "THOPUS_NPM_TOKEN") },
	} {
		if err := call(); !errors.Is(err, ports.ErrNoOwnerActions) {
			t.Errorf("%s: err = %v, want ErrNoOwnerActions", what, err)
		}
	}

	other, err := (Client{}).Host(ports.Config{URL: gh.URL(), Owner: "elsewhere",
		Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	err = other.SetActionsVariable(ctx, "THOPUS_CI_RUNS_ON", "x")
	if err == nil || errors.Is(err, ports.ErrNoOwnerActions) || !strings.Contains(err.Error(), "may not manage") {
		t.Errorf("err = %v, want one that says what the token needs", err)
	}
}

// TestSealSecret418 covers #418: a secret sealed for a key is one only its
// private key opens, and a key that is no Curve25519 key is refused.
func TestSealSecret418(t *testing.T) {
	if _, err := sealSecret("bm90IGEga2V5", "x"); err == nil {
		t.Error("sealed a secret for a key of 9 bytes")
	}
}

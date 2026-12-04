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
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/ports"
)

// TestAccountAccessReadsTheRole306: the access is the role GitHub names,
// not its legacy permission, which reports maintain and a custom role as
// write: maintain reads as administration and triage as read
// (docs/plans/external-agents.md, decision 7).
func TestAccountAccessReadsTheRole306(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	h, err := (Client{}).GitHost(ports.Config{URL: gh.URL(), Owner: "acme",
		Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := h.EnsureRepository(ctx, "orders-api", "")
	if err != nil {
		t.Fatal(err)
	}
	gh.AddAccount("outside")
	for role, want := range map[string]ports.Access{"read": ports.AccessRead, "triage": ports.AccessRead,
		"write": ports.AccessWrite, "maintain": ports.AccessAdmin, "admin": ports.AccessAdmin} {
		gh.SetCollaborator("acme", "orders-api", "outside", role)
		if got, err := h.AccountAccess(ctx, repo, "outside"); err != nil || got != want {
			t.Errorf("AccountAccess() of a collaborator with %s = %q, %v; want %q", role, got, err, want)
		}
	}
	if login, err := h.AccountAccess(ctx, repo, "ada"); err != nil || login != ports.AccessAdmin {
		t.Errorf("AccountAccess() of the operator = %q, %v; want admin", login, err)
	}
}

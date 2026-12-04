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
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// accountsGitea is a Gitea that answers the permission of every account
// with word, and has no account missing ("" for none missing).
func accountsGitea(t *testing.T, word, missing string) ports.GitHost {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case missing != "" && r.URL.Path == "/api/v1/users/"+missing:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"user redirect does not exist"}`))
		case missing != "" && strings.Contains(r.URL.Path, "/collaborators/"+missing):
			status := http.StatusUnprocessableEntity
			if r.Method == http.MethodGet {
				status = http.StatusNotFound
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"user does not exist"}`))
		case strings.HasSuffix(r.URL.Path, "/permission"):
			_, _ = w.Write([]byte(`{"permission":"` + word + `","role_name":"` + word + `"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	g, err := newGitea(ports.Config{URL: srv.URL, Owner: "acme",
		Credentials: ports.Credentials{Username: "c4admin", Token: rand.Text()}}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestAccountAccessReadsAnUnknownWordAsAdministration306: what Gitea says
// above write, and a word the adapter does not know, read as
// administration, so a miss refuses an account and never admits one; the
// GitHost contract on a real Gitea can't make it send another word.
func TestAccountAccessReadsAnUnknownWordAsAdministration306(t *testing.T) {
	for word, want := range map[string]ports.Access{
		"none": ports.AccessNone, "read": ports.AccessRead, "write": ports.AccessWrite,
		"admin": ports.AccessAdmin, "owner": ports.AccessAdmin, "maintain": ports.AccessAdmin,
		"a-word-gitea-adds-later": ports.AccessAdmin,
	} {
		g := accountsGitea(t, word, "")
		got, err := g.AccountAccess(context.Background(), g.Repository("orders-api"), "outside")
		if err != nil || got != want {
			t.Errorf("AccountAccess() when Gitea says %q = %q, %v; want %q", word, got, err, want)
		}
	}
}

// TestAccountAccessNamesAMissingAccount306: an account Gitea does not have
// is ErrNoSuchAccount naming it, told from a missing repository by the
// user's own 404; removing its access is no error.
func TestAccountAccessNamesAMissingAccount306(t *testing.T) {
	ctx := context.Background()
	g := accountsGitea(t, "read", "ghost")
	repo := g.Repository("orders-api")
	_, err := g.AccountAccess(ctx, repo, "ghost")
	for what, err := range map[string]error{"AccountAccess": err, "GiveWriteAccess": g.GiveWriteAccess(ctx, repo,
		"ghost")} {
		if !errors.Is(err, ports.ErrNoSuchAccount) || !strings.Contains(err.Error(), "ghost") {
			t.Errorf("%s() of a missing account = %v, want ErrNoSuchAccount naming it", what, err)
		}
	}
	if err := g.RemoveAccountAccess(ctx, repo, "ghost"); err != nil {
		t.Errorf("RemoveAccountAccess() of a missing account = %v", err)
	}
}

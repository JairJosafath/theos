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
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// TestGitHostContractIntegration runs the GitHost contract suite on the seeded
// Gitea, each subtest in an organization of its own, like TestGiteaIntegration.
func TestGitHostContractIntegration(t *testing.T) {
	base := os.Getenv("THOPUS_GITEA_URL")
	if base == "" {
		t.Skip("THOPUS_GITEA_URL not set")
	}
	creds := ports.Credentials{Username: os.Getenv("THOPUS_GITEA_USERNAME"), Token: os.Getenv("THOPUS_GITEA_TOKEN")}
	contract.GitHost(t, contract.GitHostEnv{
		New: func(t *testing.T) ports.GitHost {
			owner := fmt.Sprintf("contract-%d", time.Now().UnixNano())
			createOrg(t, base, owner, creds.Token)
			// Cleanups run last first: the repository goes before its organization.
			t.Cleanup(func() { deleteRepo(t, base, owner, "contract", creds.Token) })
			p, err := (Client{}).Provider(ports.Config{URL: base, Owner: owner, Credentials: creds})
			if err != nil {
				t.Fatal(err)
			}
			return p
		},
		Login: creds.Username,
		SetStatus: func(t *testing.T, repo ports.Repository, commit, context, state string) {
			giteaJSON(t, base, creds.Token, http.MethodPost,
				fmt.Sprintf("/api/v1/repos/%s/%s/statuses/%s", repo.Owner, repo.Name, commit),
				map[string]string{"state": state, "context": context}, nil)
		},
		Release: func(t *testing.T, repo ports.Repository, tag, commit, body, asset, content string) {
			id := createRelease(t, base, creds.Token, repo, tag, commit)
			giteaJSON(t, base, creds.Token, http.MethodPatch,
				fmt.Sprintf("/api/v1/repos/%s/%s/releases/%d", repo.Owner, repo.Name, id),
				map[string]string{"body": body}, nil)
			uploadAsset(t, base, creds.Token, repo, id, asset, content)
		},
		Accounts: giteaAccounts(base, creds.Token),
		Cannot: map[string]string{
			"reads a level it does not know as administration": "Gitea answers only its own words; " +
				"TestAccountAccessReadsAnUnknownWordAsAdministration306 sends another",
		},
		// #298: two users of the person's, each a collaborator with write
		// access and a token of its own, as merge: rules wants.
		MergeAccounts: func(t *testing.T, h ports.GitHost, repo ports.Repository) (ports.GitHost, ports.GitHost) {
			as := func(role string) ports.GitHost {
				user := fmt.Sprintf("it-%s-%d", role, time.Now().UnixNano())
				account := accountWithWrite(t, base, creds.Token, repo, user)
				p, err := (Client{}).Provider(ports.Config{URL: base, Owner: repo.Owner, Credentials: account})
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			return as("author"), as("reviewer")
		},
	})
}

// accountWithWrite makes user, a collaborator of repo with write access and
// no administration, and a token of its own, with the site administrator's
// token; the user goes when t ends.
func accountWithWrite(t *testing.T, base, admin string, repo ports.Repository, user string) ports.Credentials {
	t.Helper()
	password := rand.Text() + "-Aa1"
	giteaJSON(t, base, admin, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"username": user, "email": user + "@factory.thopus.io", "password": password, "must_change_password": false,
	}, nil)
	t.Cleanup(func() {
		giteaJSON(t, base, admin, http.MethodDelete, "/api/v1/admin/users/"+user+"?purge=true", nil, nil)
	})
	giteaJSON(t, base, admin, http.MethodPut, "/api/v1/repos/"+repo.Owner+"/"+repo.Name+"/collaborators/"+user,
		map[string]string{"permission": "write"}, nil)
	body, _ := json.Marshal(map[string]any{"name": "contract", "scopes": []string{"write:repository", "write:issue",
		"read:user"}})
	req, _ := http.NewRequest(http.MethodPost, strings.TrimSuffix(base, "/")+"/api/v1/users/"+user+"/tokens",
		bytes.NewReader(body))
	req.SetBasicAuth(user, password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil || resp.StatusCode != http.StatusCreated ||
		token.SHA1 == "" {
		t.Fatalf("making a token for %s: HTTP %d, %v", user, resp.StatusCode, err)
	}
	return ports.Credentials{Username: user, Token: token.SHA1}
}

// giteaAccounts is the GitHost contract's AccountsEnv on the Gitea at base,
// with its site administrator's token (#306): an account the admin API
// makes, with a random password nobody uses and deleted when t ends, and a
// site administrator for an administrator.
func giteaAccounts(base, token string) contract.AccountsEnv {
	return contract.AccountsEnv{
		Add: func(t *testing.T, prefix string) string {
			login := fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
			giteaJSON(t, base, token, http.MethodPost, "/api/v1/admin/users", map[string]any{
				"username": login, "email": login + "@contract.test", "password": rand.Text() + "-Aa1",
				"must_change_password": false,
			}, nil)
			t.Cleanup(func() {
				req, _ := http.NewRequest(http.MethodDelete,
					strings.TrimSuffix(base, "/")+"/api/v1/admin/users/"+login+"?purge=true", nil)
				req.Header.Set("Authorization", "token "+token)
				if resp, err := http.DefaultClient.Do(req); err == nil {
					_ = resp.Body.Close()
				}
			})
			return login
		},
		Administer: func(t *testing.T, _ ports.Repository, login string) {
			giteaJSON(t, base, token, http.MethodPatch, "/api/v1/admin/users/"+login,
				map[string]any{"admin": true, "login_name": login, "source_id": 0}, nil)
		},
	}
}

// TestEventsContractIntegration runs the Events contract suite on the seeded
// Gitea, each subtest in an organization of its own, whose hook delivers to a
// listener of the subtest's own; the listener's second address is localhost
// for 127.0.0.1, which the local Gitea's webhook settings let it reach.
func TestEventsContractIntegration(t *testing.T) {
	base := os.Getenv("THOPUS_GITEA_URL")
	if base == "" {
		t.Skip("THOPUS_GITEA_URL not set")
	}
	creds := ports.Credentials{Username: os.Getenv("THOPUS_GITEA_USERNAME"), Token: os.Getenv("THOPUS_GITEA_TOKEN")}
	contract.Events(t, contract.EventsEnv{
		New: func(t *testing.T) ports.GitHost {
			owner := fmt.Sprintf("contract-events-%d", time.Now().UnixNano())
			createOrg(t, base, owner, creds.Token)
			// Cleanups run last first: the repository goes before its organization.
			t.Cleanup(func() { deleteRepo(t, base, owner, "contract", creds.Token) })
			p, err := (Client{}).Provider(ports.Config{URL: base, Owner: owner, Credentials: creds})
			if err != nil {
				t.Fatal(err)
			}
			return p
		},
		Receiver: func(t *testing.T, _ ports.GitHost) contract.Receiver {
			var mu sync.Mutex
			var got []contract.Delivery
			listener := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				header := r.Header.Clone()
				mu.Lock()
				got = append(got, contract.Delivery{URL: "http://" + r.Host + r.URL.RequestURI(),
					Header: header.Get, Body: body})
				mu.Unlock()
			}))
			t.Cleanup(listener.Close)
			return contract.Receiver{
				Bases: [2]string{listener.URL, strings.Replace(listener.URL, "127.0.0.1", "localhost", 1)},
				Received: func() []contract.Delivery {
					mu.Lock()
					defer mu.Unlock()
					return append([]contract.Delivery(nil), got...)
				},
			}
		},
		Hooks: func(t *testing.T, h ports.GitHost) []string {
			var hooks []giteaHook
			giteaJSON(t, base, creds.Token, http.MethodGet, "/api/v1/orgs/"+h.Repository("contract").Owner+"/hooks",
				nil, &hooks)
			out := make([]string, 0, len(hooks))
			for _, hook := range hooks {
				out = append(out, hook.Config.URL)
			}
			return out
		},
	})
}

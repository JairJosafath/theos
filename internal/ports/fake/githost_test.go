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

package fake_test

import (
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

func TestGitHostContract(t *testing.T) {
	g := fake.New()
	owners := 0
	// statuses are the states SetStatus reported, by owner/name@commit and
	// context.
	statuses := map[string]map[string]string{}
	// #268: a token alone, whose account the host knows.
	token := rand.Text()
	g.SetLogin(token, "contract-operator")
	contract.GitHost(t, contract.GitHostEnv{
		New: func(*testing.T) ports.GitHost {
			owners++
			return g.For(ports.Config{URL: "http://gitea.test", Owner: fmt.Sprintf("contract-%d", owners),
				Credentials: ports.Credentials{Token: token}})
		},
		Login: "contract-operator",
		SetStatus: func(_ *testing.T, repo ports.Repository, commit, context, state string) {
			key := repo.Owner + "/" + repo.Name + "@" + commit
			if statuses[key] == nil {
				statuses[key] = map[string]string{}
			}
			statuses[key][context] = state
			g.SetCheckContexts(repo.Owner, repo.Name, commit, combined(statuses[key]), statuses[key])
		},
		Release: func(_ *testing.T, repo ports.Repository, tag, commit, body, asset, content string) {
			g.SetTag(repo.Owner, repo.Name, tag, commit)
			g.SetRelease(repo.Owner, repo.Name, tag, body, fake.ReleaseFile{Name: asset, Data: []byte(content)})
		},
		Accounts: fakeAccounts(g),
		// #298: two more accounts of the person's, by their tokens alone.
		MergeAccounts: func(_ *testing.T, _ ports.GitHost, repo ports.Repository) (ports.GitHost, ports.GitHost) {
			as := func(login string) ports.GitHost {
				token := rand.Text()
				g.SetLogin(token, login)
				return g.For(ports.Config{URL: "http://host.test", Owner: repo.Owner,
					Credentials: ports.Credentials{Token: token}})
			}
			return as("contract-author"), as("contract-reviewer")
		},
	})
}

// combined is the state Gitea combines contexts into: the worst of them.
func combined(contexts map[string]string) string {
	for _, state := range []string{ports.CheckError, ports.CheckFailure, ports.CheckPending} {
		for _, s := range contexts {
			if s == state {
				return state
			}
		}
	}
	return ports.CheckSuccess
}

// #269: the ports' fake holds a project without a cluster: it passes
// contract.NoCluster, a token alone whose account the host knows.
func TestNoClusterContract(t *testing.T) {
	g, owners := fake.New(), 0
	statuses := map[string]map[string]string{}
	token := rand.Text()
	g.SetLogin(token, "contract-person")
	contract.NoCluster(t, contract.NoClusterEnv{
		New: func(*testing.T) contract.NoClusterHost {
			owners++
			return g.For(ports.Config{URL: "http://host.test", Owner: fmt.Sprintf("no-cluster-%d", owners),
				Credentials: ports.Credentials{Token: token}})
		},
		Login:    "contract-person",
		Assignee: "contract-person",
		SetStatus: func(_ *testing.T, repo ports.Repository, commit, context, state string) {
			key := repo.Owner + "/" + repo.Name + "@" + commit
			if statuses[key] == nil {
				statuses[key] = map[string]string{}
			}
			statuses[key][context] = state
			g.SetCheckContexts(repo.Owner, repo.Name, commit, combined(statuses[key]), statuses[key])
		},
	})
}

// fakeAccounts is the GitHost contract's AccountsEnv on g (#306): fresh
// accounts, an administrator in a host's word above admin for one, owner, and a word no
// adapter knows.
func fakeAccounts(g *fake.Git) contract.AccountsEnv {
	accounts := 0
	return contract.AccountsEnv{
		Add: func(_ *testing.T, prefix string) string {
			accounts++
			login := fmt.Sprintf("%s-%d", prefix, accounts)
			g.AddAccount(login)
			return login
		},
		Administer: func(_ *testing.T, repo ports.Repository, login string) {
			g.SetAccess(repo.Owner, repo.Name, login, "owner")
		},
		Unknown: func(_ *testing.T, repo ports.Repository, login string) {
			g.SetAccess(repo.Owner, repo.Name, login, "custom-role")
		},
	}
}

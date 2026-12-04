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

package fake

import (
	"context"
	"slices"

	"github.com/JairJosafath/thopus/internal/ports"
)

// accountStore is what the host knows of its accounts, for the access of a
// named account (docs/plans/external-agents.md, decision 7): which exist,
// what GiveWriteAccess granted each on each repository, and what each has
// there some other way, in the host's own word, as SetAccess gives it.
type accountStore struct {
	known map[string]bool
	// granted and words are by owner/name, then account.
	granted map[string]map[string]bool
	words   map[string]map[string]string
	// removeFails, when set, is what RemoveAccountAccess fails with
	// (FailAccessRemoval).
	removeFails error
}

func (s *state) accountState() *accountStore {
	if s.accounts == nil {
		s.accounts = &accountStore{known: map[string]bool{}, granted: map[string]map[string]bool{},
			words: map[string]map[string]string{}}
	}
	return s.accounts
}

// AddAccount makes an account the host has, with no access of its own.
func (g *Git) AddAccount(login string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.accountState().known[login] = true
}

// SetAccess makes the host report word as login's access to owner/name, as
// a team, the organization or a site administrator's rights would: any word,
// one no adapter knows too. "" takes it away. It makes the account too.
func (g *Git) SetAccess(owner, name, login, word string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.accountState()
	s.known[login] = true
	key := owner + "/" + name
	if word == "" {
		delete(s.words[key], login)
		return
	}
	if s.words[key] == nil {
		s.words[key] = map[string]string{}
	}
	s.words[key][login] = word
}

// Granted reports whether login holds the write access GiveWriteAccess
// gives on owner/name.
func (g *Git) Granted(owner, name, login string) bool {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	return g.s.accountState().granted[owner+"/"+name][login]
}

func (g *Git) AccountAccess(_ context.Context, repo ports.Repository, account string) (ports.Access, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.accountState()
	if !s.known[account] {
		return "", ports.NoSuchAccount(account)
	}
	key := repo.Owner + "/" + repo.Name
	access := ports.AccessNone
	if s.granted[key][account] {
		access = ports.AccessWrite
	}
	if word, ok := s.words[key][account]; ok && rank(ports.AccessOf(word)) > rank(access) {
		access = ports.AccessOf(word)
	}
	return access, nil
}

// rank orders the levels of access, lowest first.
func rank(a ports.Access) int {
	return slices.Index([]ports.Access{ports.AccessNone, ports.AccessRead, ports.AccessWrite, ports.AccessAdmin}, a)
}

func (g *Git) GiveWriteAccess(_ context.Context, repo ports.Repository, account string) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.accountState()
	if !s.known[account] {
		return ports.NoSuchAccount(account)
	}
	key := repo.Owner + "/" + repo.Name
	if s.granted[key] == nil {
		s.granted[key] = map[string]bool{}
	}
	s.granted[key][account] = true
	return nil
}

// RemoveAccountAccess takes away the grant GiveWriteAccess made; what
// SetAccess set stays, as access through a team does.
func (g *Git) RemoveAccountAccess(_ context.Context, repo ports.Repository, account string) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.accountState()
	if s.removeFails != nil {
		return s.removeFails
	}
	delete(s.granted[repo.Owner+"/"+repo.Name], account)
	return nil
}

// FailAccessRemoval makes every RemoveAccountAccess fail with err, as a host
// that is down would; nil lets them through again.
func (g *Git) FailAccessRemoval(err error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.accountState().removeFails = err
}

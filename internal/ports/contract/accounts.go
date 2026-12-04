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

package contract

import (
	"errors"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// AccountsEnv does on the host what the GitHost suite's subtests of a named
// account's access (#306, docs/plans/external-agents.md, decision 7) need
// done by someone other than the operator.
type AccountsEnv struct {
	// Add makes a fresh account, its login starting with prefix, that has no
	// access to the owner's repositories beyond what any account has, and
	// returns its login.
	Add func(t *testing.T, prefix string) string
	// Administer makes login an administrator of repo the host's own way:
	// a site administrator where the host has one, else a collaborator with admin.
	Administer func(t *testing.T, repo ports.Repository, login string)
	// Unknown makes the host report login's access to repo in a word no
	// adapter knows; nil on a host where nothing can.
	Unknown func(t *testing.T, repo ports.Repository, login string)
	// Accept accepts login's invitation to repo; nil on a host that gives
	// access without one.
	Accept func(t *testing.T, repo ports.Repository, login string)
}

// account is a fresh account on a fresh host's contract repository, and
// what it may do there before anything is given.
func (s suite) account(t *testing.T) (ports.GitHost, ports.Repository, string, ports.Access) {
	t.Helper()
	h := s.env.New(t)
	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the GitHost contract suite"))(t)
	login := s.env.Accounts.Add(t, "outside")
	before := must(h.AccountAccess(s.ctx, repo, login))(t)
	if before != ports.AccessNone && before != ports.AccessRead {
		t.Fatalf("AccountAccess() of a fresh account = %q, want none or read", before)
	}
	return h, repo, login, before
}

// accessIs fails t unless AccountAccess reads want.
func (s suite) accessIs(t *testing.T, h ports.GitHost, repo ports.Repository, login string, want ports.Access,
	when string) {
	t.Helper()
	if got := must(h.AccountAccess(s.ctx, repo, login))(t); got != want {
		t.Errorf("AccountAccess() %s = %q, want %q", when, got, want)
	}
}

func (s suite) givesAccountAccess(t *testing.T) {
	h, repo, login, before := s.account(t)
	for i := range 2 { // giving again is no error
		if err := h.GiveWriteAccess(s.ctx, repo, login); err != nil {
			t.Fatalf("GiveWriteAccess() #%d = %v", i+1, err)
		}
	}
	if s.env.Accounts.Accept != nil {
		s.accessIs(t, h, repo, login, before, "while the invitation waits")
		s.env.Accounts.Accept(t, repo, login)
	}
	s.accessIs(t, h, repo, login, ports.AccessWrite, "once given")
	for i := range 2 { // the second finds it gone
		if err := h.RemoveAccountAccess(s.ctx, repo, login); err != nil {
			t.Fatalf("RemoveAccountAccess() #%d = %v", i+1, err)
		}
	}
	s.accessIs(t, h, repo, login, before, "once removed")
	if s.env.Accounts.Accept != nil {
		// An invitation not accepted is taken back too.
		if err := h.GiveWriteAccess(s.ctx, repo, login); err != nil {
			t.Fatal(err)
		}
		if err := h.RemoveAccountAccess(s.ctx, repo, login); err != nil {
			t.Fatalf("RemoveAccountAccess() of a waiting invitation = %v", err)
		}
		s.accessIs(t, h, repo, login, before, "once its invitation was taken back")
	}
}

func (s suite) readsAdministrator(t *testing.T) {
	h, repo, login, _ := s.account(t)
	s.env.Accounts.Administer(t, repo, login)
	s.accessIs(t, h, repo, login, ports.AccessAdmin, "of an administrator")
}

func (s suite) readsUnknownLevel(t *testing.T) {
	if s.env.Accounts.Unknown == nil {
		t.Fatal("AccountsEnv.Unknown is nil: name this subtest in Cannot, with why")
	}
	h, repo, login, _ := s.account(t)
	s.env.Accounts.Unknown(t, repo, login)
	s.accessIs(t, h, repo, login, ports.AccessAdmin, "in a word no adapter knows")
}

func (s suite) namesMissingAccount(t *testing.T) {
	h := s.env.New(t)
	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the GitHost contract suite"))(t)
	const missing = "nobody-by-this-name"
	named := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, ports.ErrNoSuchAccount) || !strings.Contains(err.Error(), missing) {
			t.Errorf("%s of an account the host does not have = %v, want ErrNoSuchAccount naming %q", what, err,
				missing)
		}
	}
	_, err := h.AccountAccess(s.ctx, repo, missing)
	named("AccountAccess()", err)
	named("GiveWriteAccess()", h.GiveWriteAccess(s.ctx, repo, missing))
	if err := h.RemoveAccountAccess(s.ctx, repo, missing); err != nil {
		t.Errorf("RemoveAccountAccess() of an account the host does not have = %v, want none", err)
	}
}

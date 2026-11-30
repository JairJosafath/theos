/*
Copyright 2026 The theos Authors.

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

package ports

import (
	"errors"
	"fmt"
)

// Access is what an account may do on a repository, as the host reports it
// read through AccountAccess (docs/plans/external-agents.md, decision 7).
type Access string

// The levels of Access, lowest first. AccessAdmin is anything above write:
// administering the repository, owning it, or administering the host.
const (
	AccessNone  Access = "none"
	AccessRead  Access = "read"
	AccessWrite Access = "write"
	AccessAdmin Access = "admin"
)

// AccessOf is the Access a host's word for a level reads as: none, read and
// write as themselves, and every other word as AccessAdmin, so a level above
// write (Gitea's "owner", GitHub's "maintain") or one an adapter does not
// know refuses an account and never admits one. An adapter whose host has
// another word for a level at or below write translates it first.
func AccessOf(word string) Access {
	switch level := Access(word); level {
	case AccessNone, AccessRead, AccessWrite:
		return level
	default:
		return AccessAdmin
	}
}

// ErrNoSuchAccount is the error of AccountAccess and GiveWriteAccess for an
// account the host does not have; the error that wraps it names the account.
var ErrNoSuchAccount = errors.New("the host has no such account")

// NoSuchAccount is ErrNoSuchAccount for account.
func NoSuchAccount(account string) error {
	return fmt.Errorf("account %q: %w", account, ErrNoSuchAccount)
}

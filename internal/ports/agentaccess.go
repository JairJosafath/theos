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

package ports

import (
	"context"
	"errors"
)

// AgentTokenScopes are what an agent bot's token may do, comma-separated: push
// to its repository, and read the owner's packages, where the go command
// fetches the factory's released modules (Gitea answers a token without it
// with a 401, which stops the go command where a 404 lets it go on). A token
// made with other scopes is out of date.
const AgentTokenScopes = "write:repository,read:package"

// AgentAccess is the agent credential port (docs/architecture.md, "Ports"):
// a credential that writes to one repository and no other, minted for an
// agent's sandboxes from the operator's own, revoked when the agent's work
// is done.
type AgentAccess interface {
	// EnsureAgentAccess makes user a bot that can write to repo only, and returns
	// a fresh token for it.
	EnsureAgentAccess(ctx context.Context, repo Repository, user string) (Credentials, error)
	// RemoveAgentAccess takes away what EnsureAgentAccess gave user on repo: a
	// host where user is a bot account deletes it, and its tokens with it. A
	// user already gone is no error.
	RemoveAgentAccess(ctx context.Context, repo Repository, user string) error
	// RevokeOldAgentTokens revokes the tokens EnsureAgentAccess made for user
	// before an upgrade changed their scopes, and keeps the current one. A user
	// that doesn't exist is no error.
	RevokeOldAgentTokens(ctx context.Context, user string) error
}

// AgentAccessUnavailable is the error of an AgentAccess that can't mint a
// credential as its provider is configured, which no retry changes. Reason
// is the reason of the provider's condition, CamelCase, and Message says
// what is missing and where to add it.
type AgentAccessUnavailable struct {
	Reason  string
	Message string
}

func (e *AgentAccessUnavailable) Error() string { return e.Message }

// AgentAccessChecker is an AgentAccess that can say whether it mints as it
// is configured, without minting and without calling its host: nil, or an
// *AgentAccessUnavailable.
type AgentAccessChecker interface {
	CheckAgentAccess() error
}

// ReadAccess is an optional capability of AgentAccess, of a host whose agent
// credential reaches one repository, such as a GitHub App's installation
// token: a second credential that reads repos and does nothing else, so a
// run or a CI job can fetch a Go module or clone a related repository of the
// project from another private repository (#418). A host whose agents read
// the owner's repositories already, as the in-cluster host's bots do, has no
// need of it.
// Find it with a type assertion.
type ReadAccess interface {
	// EnsureReadAccess returns a fresh credential, named user, that reads
	// the contents of repos and nothing else. Its Expires says when it runs
	// out; it is not revoked.
	EnsureReadAccess(ctx context.Context, repos []Repository, user string) (Credentials, error)
}

// RepositoryActions is an optional capability of the CI port: the Actions
// secrets of one repository, which only its own workflows read (#418). A
// CI that has it implements it too; find it with a type assertion.
type RepositoryActions interface {
	// SetRepositoryActionsSecret creates or updates repo's secret name.
	SetRepositoryActionsSecret(ctx context.Context, repo Repository, name, value string) error
}

// The reasons of a provider's agent access that every host shares; a host
// that lacks something of its own names it in an AgentAccessUnavailable.
const (
	ReasonAgentAccessAvailable   = "Available"
	ReasonAgentAccessCheckFailed = "CheckFailed"
)

// AgentAccessState says what a provider's condition says of its agent
// access: whether agents get credentials there, the reason and a message.
// An AgentAccess that is no AgentAccessChecker always mints. Where they get
// none, the provider still scaffolds and reads issues, and no Task starts.
func AgentAccessState(access AgentAccess) (available bool, reason, message string) {
	checker, ok := access.(AgentAccessChecker)
	if !ok {
		return true, ReasonAgentAccessAvailable, "Agents get a credential of their own for each repository."
	}
	err := checker.CheckAgentAccess()
	if err == nil {
		return true, ReasonAgentAccessAvailable, "Agents get a credential of their own for each repository."
	}
	if unavailable, ok := errors.AsType[*AgentAccessUnavailable](err); ok {
		return false, unavailable.Reason, unavailable.Message
	}
	return false, ReasonAgentAccessCheckFailed, err.Error()
}

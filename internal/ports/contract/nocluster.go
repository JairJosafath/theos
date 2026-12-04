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
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// NoClusterHost is what thopus without a cluster reaches on a Git host
// (docs/plans/no-cluster.md): its repositories, its issues, and their
// comments as the host stamped them.
type NoClusterHost interface {
	ports.GitHost
	ports.Issues
	ports.IssueComments
}

// NoClusterEnv builds the host under test.
type NoClusterEnv struct {
	// New returns the host of a fresh owner that holds no repository.
	New func(t *testing.T) NoClusterHost
	// Login is the account the credential New's hosts hold is of, which
	// their Login says.
	Login string
	// Assignee is a user the host lets the credential assign the owner's
	// issues to.
	Assignee string
	// SetStatus reports state for check context on commit, as a CI run does.
	SetStatus func(t *testing.T, repo ports.Repository, commit, context, state string)
}

// The subtests of the GitHost, Issues and IssueComments suites that
// NoCluster runs: what the thopus binary and the lead runtime call. Left out:
// pushing the default branch, tags, updating a pull request, a merge past
// the rule, releases and the source at a tag (GitHost), and milestones
// (Issues). AgentAccess, CI, the Registry and Events are not asked of a
// host without a cluster.
var (
	noClusterGitHost = []string{
		"makes a repository once, empty",
		"pushes the initial commit once",
		"reads files, directories and missing paths",
		"pushes a branch",
		"creates and deletes branches",
		"protects branches and tags again",
		"names the credential's own login",
		"opens and merges a pull request",
		"lists a pull request's files, a rename's old path too",
		"combines the statuses of a commit",
	}
	noClusterIssues = []string{
		"makes labels once, an exclusive one replacing its scope's others",
		"files, lists, reads, edits and closes issues",
		"keeps an issue open while an issue it depends on is, in its repository or another",
	}
	noClusterIssueComments = []string{
		"posts a comment and reads it back as the host stamped it",
		"lists every comment, past a page",
	}
)

// claimers is how many sessions create one claim's branch at once.
const claimers = 4

// NoCluster states what thopus without a cluster relies on of a Git host
// (docs/plans/no-cluster.md, "What no-cluster needs of a host"; #269): of
// GitHost, repositories and the first commit, files, branches, the branch
// rule, the credential's own login, pull requests with their files, merges
// and statuses; of Issues, labels, issues and dependencies; every subtest
// of IssueComments; and a claim's branch, created by several sessions at
// once, created for one of them alone. It skips nothing: a host that cannot
// run one of these cannot hold a project without a cluster.
func NoCluster(t *testing.T, env NoClusterEnv) {
	t.Helper()
	ctx, cancel := suiteContext()
	defer cancel()
	t.Run("GitHost", func(t *testing.T) {
		runSubtests(t, suite{ctx: ctx, env: GitHostEnv{
			New:       func(t *testing.T) ports.GitHost { return env.New(t) },
			Login:     env.Login,
			SetStatus: env.SetStatus,
		}}, nil, only(t, gitHostTests, noClusterGitHost))
	})
	t.Run("Issues", func(t *testing.T) {
		runSubtests(t, issuesSuite{ctx: ctx, env: IssuesEnv{
			New: func(t *testing.T) (ports.GitHost, ports.Issues) {
				h := env.New(t)
				return h, h
			},
			Assignee: env.Assignee,
		}}, nil, only(t, issuesTests, noClusterIssues))
	})
	t.Run("IssueComments", func(t *testing.T) {
		runSubtests(t, issueCommentsSuite{ctx: ctx, env: IssueCommentsEnv{
			New: func(t *testing.T) (ports.GitHost, ports.Issues) {
				h := env.New(t)
				return h, h
			},
		}}, nil, only(t, issueCommentsTests, noClusterIssueComments))
	})
	t.Run("creates a claim's branch for one of the sessions that create it at once", func(t *testing.T) {
		claimsOnce(ctx, t, env)
	})
}

// only is the subtests of tests that names names, in names' order; a name
// no subtest has fails t, so a renamed subtest is not silently dropped.
func only[S any](t *testing.T, tests []subtest[S], names []string) []subtest[S] {
	t.Helper()
	out := make([]subtest[S], 0, len(names))
	for _, name := range names {
		i := slices.IndexFunc(tests, func(test subtest[S]) bool { return test.name == name })
		if i < 0 {
			t.Fatalf("no subtest is named %q", name)
		}
		out = append(out, tests[i])
	}
	return out
}

// claimsOnce: a claim is the branch a session creates, and the session the
// host lets through holds it (docs/plans/no-cluster.md, decision 8). Of
// several creations of one branch at once exactly one goes through, the
// others are refused, and the branch is at the commit it was created from.
func claimsOnce(ctx context.Context, t *testing.T, env NoClusterEnv) {
	h := env.New(t)
	repo := must(h.EnsureRepository(ctx, contractRepo, "the NoCluster contract suite"))(t)
	head := must(h.PushInitialCommit(ctx, repo, seedFiles, "Scaffold\n", contractAuthor))(t)
	const branch = "task/claimed"
	errs := make([]error, claimers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range claimers {
		wg.Go(func() {
			<-start
			errs[i] = h.CreateBranch(ctx, repo, branch, head)
		})
	}
	close(start)
	wg.Wait()
	var through []int
	for i, err := range errs {
		if err == nil {
			through = append(through, i)
		}
	}
	if len(through) != 1 {
		t.Errorf("of %d creations of %s at once, %d went through (%v); want exactly one", claimers, branch,
			len(through), errors.Join(errs...))
	}
	if commit := must(h.BranchCommit(ctx, repo, branch))(t); commit != head {
		t.Errorf("BranchCommit(%s) = %q, want %s", branch, commit, head)
	}
	if err := h.CreateBranch(ctx, repo, branch, head); err == nil {
		t.Errorf("creating %s once more, after the claim, went through", branch)
	}
}

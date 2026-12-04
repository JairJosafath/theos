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

package gitlab

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/scaffold"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/oci/ocitest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// gitHostEnv is the GitHost contract's environment on gl (#299).
func gitHostEnv(gl *gitlabtest.Host) contract.GitHostEnv {
	nc := noClusterEnv(gl)
	accounts := 0
	return contract.GitHostEnv{
		New:       func(t *testing.T) ports.GitHost { return nc.New(t) },
		Login:     hostLogin,
		SetStatus: nc.SetStatus,
		Release: func(t *testing.T, repo ports.Repository, tag, commit, body, asset, content string) {
			t.Helper()
			if err := gl.AddRelease(repo.Owner+"/"+repo.Name, tag, commit, body, asset, content); err != nil {
				t.Fatal(err)
			}
		},
		Accounts: contract.AccountsEnv{
			Add: func(t *testing.T, prefix string) string {
				accounts++
				login := fmt.Sprintf("%s-%d", prefix, accounts)
				gl.AddUser(login, "token-of-"+login)
				return login
			},
			Administer: func(t *testing.T, repo ports.Repository, login string) {
				gl.SetMember(repo.Owner+"/"+repo.Name, login, 40)
			},
			// A role between a developer's and a maintainer's, which no
			// adapter knows.
			Unknown: func(t *testing.T, repo ports.Repository, login string) {
				gl.SetMember(repo.Owner+"/"+repo.Name, login, 35)
			},
		},
	}
}

// #299: the GitLab adapter passes the whole GitHost contract on the fake
// GitLab, accounts' access, releases, the source at a tag and a merge past
// the rule included; a rule with mergers is refused, ErrRuleNotHeld, as
// GitLab's free tier holds no paths at another account's merge.
func TestGitHostContract299(t *testing.T) {
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	contract.GitHost(t, gitHostEnv(gl))
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// clusterHost is a fresh owner's Host on gl as a cluster's operator has it.
func clusterHost(t *testing.T, gl *gitlabtest.Host) *host {
	t.Helper()
	return noClusterEnv(gl).New(t).(*host)
}

// #299: an agent's credential is a project access token: it pushes a
// branch of its own project and no other, never main once main is
// protected, and is refused once revoked.
func TestAgentAccessContract299(t *testing.T) {
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	contract.AgentAccess(t, contract.AgentAccessEnv{
		New: func(t *testing.T) (ports.GitHost, ports.AgentAccess) {
			h := clusterHost(t, gl)
			return h, h
		},
		Push: func(t *testing.T, as ports.Credentials, repo ports.Repository, base, branch string,
			files scaffold.Tree) error {
			_, err := git.PushBranch(context.Background(), repo.CloneURL, &as, base, branch, files, nil, "By the agent",
				ports.Signature{Name: "agent", Email: "agent@example.com", When: time.Now()})
			return err
		},
	})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// #299: where GitLab makes no project access token (gitlab.com's free
// tier), the agents get none, and the error says why.
func TestNoProjectAccessTokens299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	gl.NoProjectTokens()
	h := clusterHost(t, gl)
	repo, err := h.EnsureRepository(ctx, "app", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.EnsureAgentAccess(ctx, repo, "dev-1")
	var unavailable *ports.AgentAccessUnavailable
	if !errors.As(err, &unavailable) || unavailable.Reason != ReasonNeedsProjectAccessTokens {
		t.Errorf("EnsureAgentAccess() = %v, want AgentAccessUnavailable, %s", err, ReasonNeedsProjectAccessTokens)
	}
}

// #299: an agent's token expires two days on, as a date, which the
// credential says.
func TestAgentTokenExpires299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	h.now = func() time.Time { return time.Date(2026, 3, 1, 15, 0, 0, 0, time.UTC) }
	repo, err := h.EnsureRepository(ctx, "app", "")
	if err != nil {
		t.Fatal(err)
	}
	creds, err := h.EnsureAgentAccess(ctx, repo, "dev-1")
	if err != nil || !creds.Expires.Equal(time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("EnsureAgentAccess() = expires %v, %v; want 2026-03-03", creds.Expires, err)
	}
}

// #299: CommitTree reads a merged merge request's head after its branch
// went with the merge, from the ref GitLab keeps of it.
func TestCommitTreeOfAMergedHead299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, err := h.EnsureRepository(ctx, "app", "")
	if err != nil {
		t.Fatal(err)
	}
	author := ports.Signature{Name: "a", Email: "a@example.com", When: time.Now()}
	base, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"a.txt": {Data: []byte("a\n")}}, "Scaffold", author)
	if err != nil {
		t.Fatal(err)
	}
	sha, err := h.PushBranch(ctx, repo, base, "task/a", scaffold.Tree{"b.txt": {Data: []byte("b\n")}}, nil, "B", author)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := h.OpenPullRequest(ctx, repo, "task/a", ports.DefaultBranch, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.MergePullRequest(ctx, repo, pr.Number, sha, "B", ""); err != nil {
		t.Fatal(err)
	}
	if has, _ := h.HasBranch(ctx, repo, "task/a"); has {
		t.Fatal("the merged branch is still there")
	}
	tree, err := h.CommitTree(ctx, repo, sha)
	if err != nil || len(tree) != 40 {
		t.Errorf("CommitTree() of the merged head = %q, %v", tree, err)
	}
}

// #299: CI is GitLab CI's pipelines: none of a commit nobody pushed a
// pipeline for, and a job that sent no log line has none, ErrNoCILog.
// GitLab's or the owner's runners take the jobs, none the factory keeps.
func TestCIContract299(t *testing.T) {
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	contract.CI(t, contract.CIEnv{
		New: func(t *testing.T) (ports.GitHost, ports.CI) {
			h := clusterHost(t, gl)
			return h, h
		},
		NoLog: func(t *testing.T, h ports.GitHost, repo ports.Repository) string {
			t.Helper()
			sha, err := h.BranchCommit(context.Background(), repo, ports.DefaultBranch)
			if err != nil {
				t.Fatal(err)
			}
			_, jobs := gl.StartPipeline(repo.Owner+"/"+repo.Name, sha, ports.DefaultBranch, false, "push",
				gitlabtest.Job{Name: "check", Status: "failed"})
			return repo.WebURL + "/-/jobs/" + fmt.Sprint(jobs[0])
		},
		Cannot: map[string]string{
			"lists the jobs that wait for a runner of their labels": "GitLab's runners take the jobs: the " +
				"factory keeps none (ports.JobRunners)",
			"registers a runner for one job, whose files hold its own credential alone": "GitLab's runners take " +
				"the jobs: the factory keeps none (ports.JobRunners)",
		},
	})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// #299: a pipeline reads as a run: a merge request's names GitLab's ref of
// it, a tag's is among the tag's runs, its jobs name their runner, a
// retry runs the failed jobs again, and a job's log is its trace.
func TestPipelinesAreRuns299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, err := h.EnsureRepository(ctx, "app", "")
	if err != nil {
		t.Fatal(err)
	}
	sha, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"a.txt": {Data: []byte("a\n")}}, "Scaffold",
		ports.Signature{Name: "a", Email: "a@example.com", When: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	full := repo.Owner + "/" + repo.Name
	mr, _ := gl.StartPipeline(full, sha, "refs/merge-requests/1/head", false, "merge_request_event",
		gitlabtest.Job{Name: "check", Status: "failed", Trace: "FAIL\n"})
	tag, _ := gl.StartPipeline(full, sha, "v1.0.0", true, "push", gitlabtest.Job{Name: "release", Status: "running"})
	runs, err := h.CommitRuns(ctx, repo, sha)
	if err != nil || len(runs) != 2 {
		t.Fatalf("CommitRuns() = %+v, %v; want two", runs, err)
	}
	for _, r := range runs {
		switch r.ID {
		case mr:
			if r.Ref != "refs/merge-requests/1/head" || r.Event != "pull_request" || r.Status != "completed" ||
				r.Conclusion != "failure" {
				t.Errorf("the merge request's run = %+v", r)
			}
		case tag:
			if r.Ref != "refs/tags/v1.0.0" || r.Status != "in_progress" || r.Started.IsZero() {
				t.Errorf("the tag's run = %+v", r)
			}
		}
	}
	tagRuns, err := h.TagRuns(ctx, repo, "v1.0.0", sha)
	if err != nil || len(tagRuns) != 1 || tagRuns[0].ID != tag {
		t.Errorf("TagRuns() = %+v, %v; want the tag's", tagRuns, err)
	}
	jobs, err := h.RunJobs(ctx, repo, mr)
	if err != nil || len(jobs) != 1 || jobs[0].Conclusion != "failure" || jobs[0].RunnerName != "shared-runner" {
		t.Errorf("RunJobs() = %+v, %v", jobs, err)
	}
	if err := h.RerunFailedJobs(ctx, repo, mr); err != nil || gl.Retried(full, mr) != 1 {
		t.Errorf("RerunFailedJobs() = %v, retried %d", err, gl.Retried(full, mr))
	}
	trace, err := h.CheckLog(ctx, repo, repo.WebURL+"/-/jobs/"+fmt.Sprint(mr+1))
	if err != nil || trace != "FAIL\n" {
		t.Errorf("CheckLog() = %q, %v", trace, err)
	}
	if _, err := h.CheckLog(ctx, repo, "https://example.com/actions/runs/1"); err == nil {
		t.Error("CheckLog() of no GitLab job went through")
	}
}

// #299: GitLab serves a Go module from its project: nothing is uploaded,
// the tag is the publication, and the module's path must be the
// project's, under the instance's path.
func TestRegistryContract299(t *testing.T) {
	for _, root := range []string{"", "/gitlab"} {
		t.Run("under "+root+"/", func(t *testing.T) {
			gl := gitlabtest.NewHostUnder(t, root, hostLogin, hostToken)
			contract.Registry(t, contract.RegistryEnv{
				New: func(t *testing.T) (ports.GitHost, ports.Registry) {
					h := clusterHost(t, gl)
					return h, h
				},
				// The project's address without the scheme and the port, which a
				// module path can't hold.
				ModulePath: func(repo ports.Repository) string {
					u, err := url.Parse(repo.WebURL)
					if err != nil {
						t.Fatal(err)
					}
					return u.Hostname() + u.Path
				},
				NoUpload: true,
			})
			if calls := gl.Unserved(); len(calls) > 0 {
				t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
			}
		})
	}
}

// #299: an image is pushed to the project's container registry, where
// GitLab says it is, once; its digest is read back, and it is copied to
// another registry by its digest.
func TestImagesOnGitLab299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	reg := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(reg.Close)
	regHost := strings.TrimPrefix(reg.URL, "http://")
	gl.SetRegistry(regHost)
	h := clusterHost(t, gl)
	repo, err := h.EnsureRepository(ctx, "Orders", "")
	if err != nil {
		t.Fatal(err)
	}
	sha, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"a.txt": {Data: []byte("a\n")}}, "Scaffold",
		ports.Signature{Name: "a", Email: "a@example.com", When: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.PublishImage(ctx, repo, "v1.0.0"); err != nil || got.Outcome != ports.ImageNone {
		t.Fatalf("PublishImage() of no release = %+v, %v; want none", got, err)
	}
	archive, digest := ocitest.TwoPlatforms(t)
	if err := gl.AddRelease(repo.Owner+"/"+repo.Name, "v1.0.0", sha, "", "orders.oci.tar", string(archive)); err != nil {
		t.Fatal(err)
	}
	image := regHost + "/" + strings.ToLower(repo.Owner) + "/orders"
	for range 2 {
		got, err := h.PublishImage(ctx, repo, "v1.0.0")
		if err != nil || got.Outcome != ports.ImagePublished || got.Digest != digest || got.Repository != image {
			t.Fatalf("PublishImage() = %+v, %v; want %s published at %s", got, err, digest, image)
		}
	}
	if got, err := h.ImageDigest(ctx, repo, "v1.0.0"); err != nil || got != digest {
		t.Errorf("ImageDigest() = %q, %v; want %s", got, err, digest)
	}
	elsewhere := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(elsewhere.Close)
	to := ports.ImageRegistry{Host: strings.TrimPrefix(elsewhere.URL, "http://"), Insecure: true}
	if err := h.CopyImage(ctx, repo, digest, to, "prod/orders", "v1.0.0"); err != nil {
		t.Fatal(err)
	}
}

// #299: the registry Repository names without asking: gitlab.com's, and
// registry.<host> on a self-managed instance.
func TestImageRegistryOf299(t *testing.T) {
	for at, want := range map[string]string{"": "registry.gitlab.com/acme",
		"https://git.example.com/gitlab": "registry.git.example.com/acme"} {
		h, err := (Client{}).Host(ports.Config{URL: at, Owner: "Acme", Credentials: ports.Credentials{Token: "t"}})
		if err != nil {
			t.Fatal(err)
		}
		if got := h.Repository("shop").ImageRegistry; got != want {
			t.Errorf("ImageRegistry on %q = %q, want %q", at, got, want)
		}
	}
}

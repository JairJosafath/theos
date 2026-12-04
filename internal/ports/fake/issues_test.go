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
	"context"
	"slices"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// The fake Gitea hands out a copy of an issue's labels: what ListIssues and
// GetIssue returned stays as it was when the issue's labels change afterwards,
// as over HTTP, where a caller reading the labels and a reconciler relabeling the
// issue never shared a slice (#1820).
func TestIssuesHandOutACopyOfTheLabels(t *testing.T) {
	git := fake.New()
	provider := git
	repo := ports.Repository{Owner: "tools", Name: "cel-lens"}
	ctx := context.Background()
	if err := provider.EnsureLabels(ctx, repo, []ports.Label{{Name: model.LabelReady, Exclusive: true},
		{Name: model.LabelInProgress, Exclusive: true}, {Name: model.LabelBug}}); err != nil {
		t.Fatal(err)
	}
	n := git.AddIssue(repo.Owner, repo.Name, "The hover shows the rule", "", []string{model.LabelReady, model.LabelBug})
	want := []string{model.LabelReady, model.LabelBug}

	listed, err := provider.ListIssues(ctx, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || !slices.Equal(listed[0].Labels, want) {
		t.Fatalf("ListIssues returned %v, want one issue labeled %v", listed, want)
	}
	got, err := provider.GetIssue(ctx, repo, n)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Labels, want) {
		t.Fatalf("GetIssue returned labels %v, want %v", got.Labels, want)
	}

	// Relabel the issue: a status label replaces the old one in place, and a
	// removal shifts what follows it.
	if err := provider.AddIssueLabel(ctx, repo, n, model.LabelInProgress); err != nil {
		t.Fatal(err)
	}
	if err := provider.RemoveIssueLabel(ctx, repo, n, model.LabelBug); err != nil {
		t.Fatal(err)
	}

	if now := git.Issue(repo.Owner, repo.Name, n).Labels; !slices.Equal(now, []string{model.LabelInProgress}) {
		t.Errorf("the issue's labels are %v, want %v", now, []string{model.LabelInProgress})
	}
	if !slices.Equal(listed[0].Labels, want) {
		t.Errorf("the labels ListIssues returned changed to %v, want still %v (#1820)", listed[0].Labels, want)
	}
	if !slices.Equal(got.Labels, want) {
		t.Errorf("the labels GetIssue returned changed to %v, want still %v (#1820)", got.Labels, want)
	}
}

// The fake lists a pull request's reviews with who submitted each: the
// operator's own, and a person's (docs/plans/done/sdlc-loop.md, step 3).
func TestPullRequestReviews(t *testing.T) {
	git := fake.New()
	repo := ports.Repository{Owner: "tools", Name: "cel-lens"}
	ctx := context.Background()
	agent := git.For(ports.Config{Credentials: ports.Credentials{Username: "tools-cel-lens-agent"}})
	operator := git.For(ports.Config{Credentials: ports.Credentials{Username: "thopus"}})
	git.PushBranchHead(repo.Owner, repo.Name, "task/x", "sha-1")
	pr, err := agent.OpenPullRequest(ctx, repo, "task/x", ports.DefaultBranch, "Spec: x", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := operator.ReviewPullRequest(ctx, repo, pr.Number, "sha-1", ports.ReviewApprove, "Fine."); err != nil {
		t.Fatal(err)
	}
	git.AddReview(repo.Owner, repo.Name, pr.Number, fake.Review{User: "ada", Event: ports.ReviewApprove,
		Commit: "sha-1", Body: "Agreed."})
	got, err := operator.PullRequestReviews(ctx, repo, pr.Number)
	want := []ports.PullReview{
		{User: "thopus", State: ports.ReviewApprove, Commit: "sha-1", Body: "Fine."},
		{User: "ada", State: ports.ReviewApprove, Commit: "sha-1", Body: "Agreed."},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("PullRequestReviews() = %+v, %v; want %+v", got, err, want)
	}
	if _, err := operator.PullRequestReviews(ctx, repo, pr.Number+1); err == nil {
		t.Error("PullRequestReviews() of a missing pull request: no error")
	}
}

// A closed issue's ClosedAt is on the clock the test gave the fake, so a spec
// that moves its clock sees the issue closed when it says (#64).
func TestCloseIssueStampsTheFakesClock(t *testing.T) {
	git := fake.New()
	repo := ports.Repository{Owner: "shop", Name: "orders-api"}
	at := time.Date(2026, 3, 1, 23, 59, 0, 0, time.UTC)
	git.SetClock(func() time.Time { return at })
	n := git.AddIssue(repo.Owner, repo.Name, "Alert: Disk full", "", nil)
	if err := git.CloseIssue(context.Background(), repo, n); err != nil {
		t.Fatal(err)
	}
	got, err := git.GetIssue(context.Background(), repo, n)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ClosedAt.Equal(at) {
		t.Errorf("ClosedAt = %v, want the fake's clock %v", got.ClosedAt, at)
	}
}

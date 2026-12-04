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

package github

import (
	"context"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TestReadAccess418 covers #418: the read credential of a project's
// repositories reads each of them, writes none, and reaches no repository
// it doesn't name; it runs out within the hour.
func TestReadAccess418(t *testing.T) {
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	secret, _ := agentsSecret(gh, "acme", agentPermissions())
	h, err := (Client{}).Host(ports.Config{URL: gh.URL(), Owner: "acme",
		Credentials: ports.Credentials{Token: hostToken}, Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	heads := map[string]string{}
	repos := map[string]ports.Repository{}
	for _, name := range []string{"shop", "lib", "elsewhere"} {
		repo, err := h.EnsureRepository(ctx, name, "")
		if err != nil {
			t.Fatal(err)
		}
		repos[name] = repo
		if heads[name], err = h.PushInitialCommit(ctx, repo, scaffold.Tree{"go.mod": {Data: []byte("module x\n")}},
			"Scaffold\n", ports.Signature{Name: "thopus", Email: "thopus@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	read, err := h.EnsureReadAccess(ctx, []ports.Repository{repos["shop"], repos["lib"]}, "shop-reader")
	if err != nil {
		t.Fatal(err)
	}
	if read.Username != "shop-reader" || read.Expires.After(time.Now().Add(time.Hour+time.Minute)) {
		t.Errorf("credential %q expires %v, want shop-reader within the hour", read.Username, read.Expires)
	}
	for _, name := range []string{"shop", "lib"} {
		if _, err := git.History(ctx, repos[name].CloneURL, &read, 1); err != nil {
			t.Errorf("reading %s: %v", name, err)
		}
		if err := pushAs(read, repos[name], heads[name], "task/x", scaffold.Tree{"x": {Data: []byte("x")}}); err == nil {
			t.Errorf("pushed to %s with a credential that reads", name)
		}
	}
	if _, err := git.History(ctx, repos["elsewhere"].CloneURL, &read, 1); err == nil {
		t.Error("read a repository the credential doesn't name")
	}
	if _, err := h.EnsureReadAccess(ctx, nil, "nobody"); err == nil {
		t.Error("minted a read credential of no repository")
	}
	if calls := gh.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitHub doesn't serve: %q", calls)
	}
}

// TestRepositoryActionsSecret418 covers #418: a repository's own secret is
// sealed with the repository's key, made and then replaced.
func TestRepositoryActionsSecret418(t *testing.T) {
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	h, err := (Client{}).Host(ports.Config{URL: gh.URL(), Owner: "acme", Credentials: ports.Credentials{Token: hostToken}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo, err := h.EnsureRepository(ctx, "shop", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"first", "second"} {
		if err := h.SetRepositoryActionsSecret(ctx, repo, "THOPUS_READ_TOKEN", value); err != nil {
			t.Fatal(err)
		}
		if got, ok := gh.RepoSecret("acme", "shop", "THOPUS_READ_TOKEN"); !ok || got != value {
			t.Errorf("secret = %q, %v; want %q", got, ok, value)
		}
	}
	if err := h.SetRepositoryActionsSecret(ctx, h.Repository("missing"), "THOPUS_READ_TOKEN", "x"); err == nil {
		t.Error("set a secret of a repository that isn't there")
	}
	if calls := gh.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitHub doesn't serve: %q", calls)
	}
}

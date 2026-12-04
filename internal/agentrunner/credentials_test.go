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

package agentrunner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/github"
	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// writeCredentials writes the files the sandbox mounts the agent Git
// Secret as.
func writeCredentials(t *testing.T, dir, username, token string) {
	t.Helper()
	for name, value := range map[string]string{"username": username, "token": token} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWatchCredentials418 covers #418: a run whose token the factory mints
// again keeps working with the new one. The clone's remote names no
// credential, .netrc holds it, and WatchCredentials writes the token the
// mounted Secret has now there; once the first token is gone, git still
// fetches and pushes with the second.
func TestWatchCredentials418(t *testing.T) {
	gh := githubtest.New(t, "ada", "admin-token")
	gh.AddOrg("acme")
	ctx := context.Background()
	h, err := github.Client{}.Host(ports.Config{URL: gh.URL(), Owner: "acme",
		Credentials: ports.Credentials{Token: "admin-token"}})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := h.EnsureRepository(ctx, "shop", "The shop")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"README.md": {Data: []byte("hello\n")}}, "Scaffold\n",
		ports.Signature{Name: "thopus", Email: "thopus@example.com"}); err != nil {
		t.Fatal(err)
	}
	gh.AddUser("shop-agent", "first-token")

	home, creds := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	writeCredentials(t, creds, "shop-agent", "first-token")
	job := Job{Role: RoleImplement, RepoURL: repo.CloneURL, Branch: "thopus/task-1", Base: "main",
		Username: "shop-agent", Token: "first-token", CredentialsDir: creds}
	if err := WriteNetrc(home, job); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "repo")
	r, err := clone(ctx, job, dir)
	if err != nil {
		t.Fatal(err)
	}
	if url, _ := r.git(ctx, dir, "remote", "get-url", "origin"); strings.Contains(url, "first-token") {
		t.Fatalf("the remote keeps the token: %s", url)
	}

	watchCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		WatchCredentials(watchCtx, job, home, 10*time.Millisecond)
		close(done)
	}()
	gh.AddUser("shop-agent", "second-token")
	writeCredentials(t, creds, "shop-agent", "second-token")
	deadline := time.Now().Add(10 * time.Second)
	for {
		netrc, _ := os.ReadFile(filepath.Join(home, ".netrc"))
		if strings.Contains(string(netrc), "second-token") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf(".netrc never took up the second token: %q", netrc)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done
	gh.ForgetToken("first-token")

	if err := os.WriteFile(filepath.Join(dir, "change.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "change.txt"},
		{"commit", "-q", "-m", "Change"},
		{"push", "-q", "origin", "HEAD:" + job.Branch},
		{"fetch", "-q", "origin"},
	} {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s with the second token: %v: %s", strings.Join(args, " "), err, out)
		}
	}
}

// TestReadCredentials418 covers #418: a half-written Secret (a file missing
// or empty) is no credential, and the files' trailing newlines are not
// part of it.
func TestReadCredentials418(t *testing.T) {
	dir := t.TempDir()
	if _, _, ok := ReadCredentials(dir); ok {
		t.Error("read credentials from an empty folder")
	}
	writeCredentials(t, dir, "shop-agent\n", "")
	if _, _, ok := ReadCredentials(dir); ok {
		t.Error("read credentials with an empty token")
	}
	writeCredentials(t, dir, "shop-agent\n", "tok\n")
	if user, token, ok := ReadCredentials(dir); !ok || user != "shop-agent" || token != "tok" {
		t.Errorf("ReadCredentials = %q, %q, %v", user, token, ok)
	}
}

// TestReadAccess418 covers #418: with a read credential, git fetches the
// owner's other repositories with it and the job's own repository with
// .netrc's, the agent's; a read credential minted again replaces it.
func TestReadAccess418(t *testing.T) {
	gh := githubtest.New(t, "ada", "admin-token")
	gh.AddOrg("acme")
	ctx := context.Background()
	h, err := github.Client{}.Host(ports.Config{URL: gh.URL(), Owner: "acme",
		Credentials: ports.Credentials{Token: "admin-token"}})
	if err != nil {
		t.Fatal(err)
	}
	repos := map[string]ports.Repository{}
	for _, name := range []string{"shop", "lib"} {
		if repos[name], err = h.EnsureRepository(ctx, name, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := h.PushInitialCommit(ctx, repos[name], scaffold.Tree{"go.mod": {Data: []byte("module x\n")}},
			"Scaffold\n", ports.Signature{Name: "thopus", Email: "thopus@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	gh.AddUser("shop-agent", "agent-token")
	gh.AddUser("shop-reader", "read-token")

	home, creds, read := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	writeCredentials(t, creds, "shop-agent", "agent-token")
	writeCredentials(t, read, "shop-reader", "read-token")
	job := Job{Role: RoleImplement, RepoURL: repos["shop"].CloneURL, Branch: "task/x", Base: "main",
		Username: "shop-agent", Token: "agent-token", CredentialsDir: creds, ReadDir: read}
	if err := WriteNetrc(home, job); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		// A second call, as a resumed run makes, includes the file once.
		if err := SetUpReadAccess(ctx, home, job); err != nil {
			t.Fatal(err)
		}
	}
	gitOut := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(ctx, "git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if got := gitOut("config", "--global", "--get-all", "include.path"); got != readConfigPath(home) {
		t.Errorf("include.path = %q, want the read config once", got)
	}
	if got := gitOut("ls-remote", "--get-url", repos["lib"].CloneURL); !strings.Contains(got, "shop-reader:read-token@") {
		t.Errorf("lib is fetched from %q, want with the read credential", got)
	}
	if got := gitOut("ls-remote", "--get-url", repos["shop"].CloneURL); got != repos["shop"].CloneURL {
		t.Errorf("the job's own repository is fetched from %q, want its plain URL, with .netrc's credential", got)
	}

	watchCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		WatchCredentials(watchCtx, job, home, 10*time.Millisecond)
		close(done)
	}()
	gh.AddUser("shop-reader", "read-token-2")
	writeCredentials(t, read, "shop-reader", "read-token-2")
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(gitOut("ls-remote", "--get-url", repos["lib"].CloneURL), "read-token-2@") {
		if time.Now().After(deadline) {
			t.Fatal("the read config never took up the second read token")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done
	gh.ForgetToken("read-token")
	gh.ForgetToken("agent-token")
	// Neither token in .netrc nor the first read token works: only the read
	// config's second token clones lib.
	gitOut("clone", "-q", repos["lib"].CloneURL, filepath.Join(t.TempDir(), "lib"))
}

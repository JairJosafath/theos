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
	"net/http"
	"net/http/cgi" //nolint:gosec // a test server on Go 1.26, long past the 1.6.3 Httpoxy fix
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// gitHost is Git's smart HTTP over httptest, from bare repositories under
// a temporary folder, that takes a request whose basic-auth password is one
// of its tokens: what a run reaches its Git host with, as far as git sees.
type gitHost struct {
	url    string
	root   string
	mu     sync.Mutex
	tokens map[string]bool
}

// newGitHost starts a gitHost; the test skips where git has no
// git-http-backend.
func newGitHost(t *testing.T) *gitHost {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skipf("no git: %v", err)
	}
	backend := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, err := os.Stat(backend); err != nil {
		t.Skipf("git has no git-http-backend: %v", err)
	}
	h := &gitHost{root: t.TempDir(), tokens: map[string]bool{}}
	git := &cgi.Handler{Path: backend, Env: []string{"GIT_PROJECT_ROOT=" + h.root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, ok := r.BasicAuth()
		h.mu.Lock()
		known := ok && h.tokens[password]
		h.mu.Unlock()
		if !known {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Header.Set("Remote-User", "agent")
		git.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

// take and forget make token one the host takes, or no longer.
func (h *gitHost) take(token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.tokens[token] = true
}

func (h *gitHost) forget(token string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.tokens, token)
}

// repository makes owner/name with one commit on main, and returns its
// clone URL.
func (h *gitHost) repository(t *testing.T, owner, name string) string {
	t.Helper()
	bare := filepath.Join(h.root, owner, name+".git")
	work := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "--bare", "-b", "main", bare},
		{"-C", bare, "config", "http.receivepack", "true"},
		{"init", "-q", "-b", "main", work},
		{"-C", work, "-c", "user.name=thopus", "-c", "user.email=thopus@example.com", "commit", "-q",
			"--allow-empty", "-m", "Scaffold"},
		{"-C", work, "push", "-q", bare, "main"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	return h.url + "/" + owner + "/" + name + ".git"
}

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
	gh := newGitHost(t)
	ctx := context.Background()
	shop := gh.repository(t, "acme", "shop")
	gh.take("first-token")

	home, creds := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	writeCredentials(t, creds, "shop-agent", "first-token")
	job := Job{Role: RoleImplement, RepoURL: shop, Branch: "thopus/task-1", Base: "main",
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
	gh.take("second-token")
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
	gh.forget("first-token")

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
	gh := newGitHost(t)
	ctx := context.Background()
	repos := map[string]string{"shop": gh.repository(t, "acme", "shop"), "lib": gh.repository(t, "acme", "lib")}
	gh.take("agent-token")
	gh.take("read-token")

	home, creds, read := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	writeCredentials(t, creds, "shop-agent", "agent-token")
	writeCredentials(t, read, "shop-reader", "read-token")
	job := Job{Role: RoleImplement, RepoURL: repos["shop"], Branch: "task/x", Base: "main",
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
	if got := gitOut("ls-remote", "--get-url", repos["lib"]); !strings.Contains(got, "shop-reader:read-token@") {
		t.Errorf("lib is fetched from %q, want with the read credential", got)
	}
	if got := gitOut("ls-remote", "--get-url", repos["shop"]); got != repos["shop"] {
		t.Errorf("the job's own repository is fetched from %q, want its plain URL, with .netrc's credential", got)
	}

	watchCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		WatchCredentials(watchCtx, job, home, 10*time.Millisecond)
		close(done)
	}()
	gh.take("read-token-2")
	writeCredentials(t, read, "shop-reader", "read-token-2")
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(gitOut("ls-remote", "--get-url", repos["lib"]), "read-token-2@") {
		if time.Now().After(deadline) {
			t.Fatal("the read config never took up the second read token")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done
	gh.forget("read-token")
	gh.forget("agent-token")
	// Neither token in .netrc nor the first read token works: only the read
	// config's second token clones lib.
	gitOut("clone", "-q", repos["lib"], filepath.Join(t.TempDir(), "lib"))
}

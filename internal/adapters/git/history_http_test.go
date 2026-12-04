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

package git

import (
	"context"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// #319: History over smart HTTP tells a host's answers apart: 404 is
// ports.ErrRepositoryNotFound, 401 and 403 are ports.ErrGitCredentialRefused,
// an empty repository has no commits and one that answers gives its own.
// The repositories are served by git http-backend; the refusals by a
// handler that answers as a host does, below /unauthorized and /forbidden.
func TestHistoryOverHTTP319(t *testing.T) {
	backend, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git http-backend serves the repositories: %v", err)
	}
	root := t.TempDir()
	empty := filepath.Join(root, "empty.git")
	answers := filepath.Join(root, "answers.git")
	for _, dir := range []string{empty, answers} {
		if out, err := exec.Command(backend, "init", "--bare", "--initial-branch="+ports.DefaultBranch,
			dir).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	if _, err := PushInitialCommit(context.Background(), answers, nil,
		scaffold.Tree{"README.md": {Data: []byte("# answers\n")}}, "Scaffold", testAuthor); err != nil {
		t.Fatal(err)
	}
	serve := &cgi.Handler{Path: backend, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0] {
		case "unauthorized":
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
		case "forbidden":
			http.Error(w, "Forbidden", http.StatusForbidden)
		default:
			serve.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	creds := &ports.Credentials{Username: "thopus", Token: "a-token"}
	for _, tc := range []struct {
		name    string
		path    string
		wantErr error
		commits int
	}{
		{"404 is a missing repository", "/missing.git", ports.ErrRepositoryNotFound, 0},
		{"401 is a refused credential", "/unauthorized/answers.git", ports.ErrGitCredentialRefused, 0},
		{"403 is a refused credential", "/forbidden/answers.git", ports.ErrGitCredentialRefused, 0},
		{"an empty repository has no commits", "/empty.git", nil, 0},
		{"a repository that answers gives its commits", "/answers.git", nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commits, err := History(context.Background(), srv.URL+tc.path, creds, 5)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("History() error = %v, want %v", err, tc.wantErr)
				}
				other := ports.ErrGitCredentialRefused
				if tc.wantErr == other {
					other = ports.ErrRepositoryNotFound
				}
				if errors.Is(err, other) {
					t.Errorf("History() error = %v, is %v as well", err, other)
				}
				return
			}
			if err != nil {
				t.Fatalf("History() error = %v", err)
			}
			if len(commits) != tc.commits {
				t.Errorf("History() = %d commits, want %d", len(commits), tc.commits)
			}
		})
	}
}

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
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// CredentialsEvery is how often a run reads its Git credentials again. The
// kubelet brings a mounted Secret up to date within a minute or two of a
// change; the operator mints a token again with 45 minutes of the old one
// left (model.TokenRenewBefore), so there is ample time.
const CredentialsEvery = 30 * time.Second

// ReadCredentials reads the username and token in dir, as the sandbox
// mounts the agent Git Secret; ok is false when either is missing or
// empty, as in a Secret the kubelet is midway through updating.
func ReadCredentials(dir string) (username, token string, ok bool) {
	user, err := os.ReadFile(filepath.Join(dir, "username")) //nolint:gosec // the folder the sandbox mounts the Secret at
	if err != nil {
		return "", "", false
	}
	tok, err := os.ReadFile(filepath.Join(dir, "token")) //nolint:gosec // the folder the sandbox mounts the Secret at
	if err != nil {
		return "", "", false
	}
	username, token = strings.TrimSpace(string(user)), strings.TrimSpace(string(tok))
	return username, token, username != "" && token != ""
}

// readConfigPath is the Git config file, included from the user's own,
// that sends the project's other repositories to the read credential.
func readConfigPath(home string) string {
	return filepath.Join(home, ".config", "thopus", "read.gitconfig")
}

// readConfig is the Git config that has git fetch the owner's repositories
// with the read credential, username and token, and the job's own
// repository with .netrc's, the agent's (#418): every URL below the owner's
// is rewritten to carry the read credential, and the job's own to itself,
// the longer match, which git then sends .netrc's credential for.
func readConfig(job Job, username, token string) (string, error) {
	own, err := url.Parse(job.RepoURL)
	web := strings.HasPrefix(job.RepoURL, "http://") || strings.HasPrefix(job.RepoURL, "https://")
	if err != nil || own.Host == "" || !web {
		return "", fmt.Errorf("repository URL %q is no http(s) URL", job.RepoURL)
	}
	owner := *own
	owner.User, owner.RawQuery, owner.Fragment = nil, "", ""
	owner.Path = path.Dir(strings.TrimSuffix(own.Path, "/")) + "/"
	reader := owner
	reader.User = url.UserPassword(username, token)
	for _, v := range []string{owner.String(), reader.String(), job.RepoURL} {
		if strings.ContainsAny(v, "\"\\\n") {
			return "", fmt.Errorf("URL %q can't be written to a Git config", v)
		}
	}
	return fmt.Sprintf("[url %q]\n\tinsteadOf = %s\n[url %q]\n\tinsteadOf = %s\n",
		reader.String(), owner.String(), job.RepoURL, job.RepoURL), nil
}

// SetUpReadAccess has git, and go through it, fetch the project's other
// repositories with the credential in job.ReadDir, when there is one: it
// writes readConfig to its own file and includes that from home's Git
// config, once. WatchCredentials keeps the file at the credential the
// operator mints again.
func SetUpReadAccess(ctx context.Context, home string, job Job) error {
	if job.ReadDir == "" {
		return nil
	}
	username, token, ok := ReadCredentials(job.ReadDir)
	if !ok {
		return fmt.Errorf("no read credential in %s", job.ReadDir)
	}
	if err := writeReadConfig(home, job, username, token); err != nil {
		return err
	}
	file := readConfigPath(home)
	global := filepath.Join(home, ".gitconfig")
	//nolint:gosec // git, with the home folder's own config file
	out, _ := exec.CommandContext(ctx, "git", "config", "--file", global, "--get-all", "include.path").Output()
	for included := range strings.SplitSeq(string(out), "\n") {
		if strings.TrimSpace(included) == file {
			return nil
		}
	}
	//nolint:gosec // git, with the home folder's own config file
	if out, err := exec.CommandContext(ctx, "git", "config", "--file", global, "--add", "include.path",
		file).CombinedOutput(); err != nil {
		return fmt.Errorf("including %s in %s: %w: %s", file, global, err, out)
	}
	return nil
}

func writeReadConfig(home string, job Job, username, token string) error {
	config, err := readConfig(job, username, token)
	if err != nil {
		return err
	}
	file := readConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return replaceFile(file, []byte(config))
}

// WatchCredentials keeps home/.netrc at the Git credentials in
// job.CredentialsDir, and the read credential's Git config at the one in
// job.ReadDir, while ctx lives, reading them every interval: a token the
// operator minted again during the run, such as a GitHub App's installation
// token that lives an hour, reaches git, go and uv, which read the files
// for each request (#418). The clone's remote names no credential (clone),
// so .netrc is the one place the agent's is kept. It returns at once
// without either folder. A failed read or write is logged and tried at the
// next interval.
func WatchCredentials(ctx context.Context, job Job, home string, interval time.Duration) {
	if job.CredentialsDir == "" && job.ReadDir == "" {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if job.CredentialsDir != "" {
			job = renewNetrc(job, home)
		}
		if job.ReadDir == "" {
			continue
		}
		renewReadConfig(job, home)
	}
}

// renewReadConfig writes the read credential in job.ReadDir to its Git
// config when the file holds another.
func renewReadConfig(job Job, home string) {
	username, token, ok := ReadCredentials(job.ReadDir)
	if !ok {
		return
	}
	want, err := readConfig(job, username, token)
	if err != nil {
		slog.Error("Failed to write the new read credential", "error", err.Error())
		return
	}
	if have, err := os.ReadFile(readConfigPath(home)); err == nil && string(have) == want {
		return
	}
	if err := writeReadConfig(home, job, username, token); err != nil {
		slog.Error("Failed to write the new read credential; trying again", "error", err.Error())
		return
	}
	slog.Info("Took up the read credential the factory minted again")
}

// renewNetrc writes the credentials in job.CredentialsDir to .netrc when
// they changed, and returns the job with them.
func renewNetrc(job Job, home string) Job {
	username, token, ok := ReadCredentials(job.CredentialsDir)
	if !ok || token == job.Token && username == job.Username {
		return job
	}
	next := job
	next.Username, next.Token = username, token
	if err := WriteNetrc(home, next); err != nil {
		slog.Error("Failed to write the new Git credentials to .netrc; trying again", "error", err.Error())
		return job
	}
	slog.Info("Took up the Git credentials the factory minted again")
	return next
}

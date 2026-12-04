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
	"log/slog"
	"os"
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

// WatchCredentials keeps home/.netrc at the Git credentials in
// job.CredentialsDir while ctx lives, reading them every interval: a token
// the operator minted again during the run, such as a GitHub App's
// installation token that lives an hour, reaches git, go and uv, which read
// .netrc for each request (#418). The clone's remote names no credential
// (clone), so .netrc is the one place it is kept. It returns at once
// without a CredentialsDir. A failed read or write is logged and tried at
// the next interval.
func WatchCredentials(ctx context.Context, job Job, home string, interval time.Duration) {
	if job.CredentialsDir == "" {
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
		username, token, ok := ReadCredentials(job.CredentialsDir)
		if !ok || token == job.Token && username == job.Username {
			continue
		}
		next := job
		next.Username, next.Token = username, token
		if err := WriteNetrc(home, next); err != nil {
			slog.Error("Failed to write the new Git credentials to .netrc; trying again", "error", err.Error())
			continue
		}
		job = next
		slog.Info("Took up the Git credentials the factory minted again")
	}
}

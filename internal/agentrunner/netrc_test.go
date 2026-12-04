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
	"os"
	"path/filepath"
	"testing"
)

func TestWriteNetrc(t *testing.T) {
	for _, tt := range []struct {
		name, repoURL, pypiIndex, pypiToken, want string
	}{
		// Go matches the entry with the port, uv, pip and requests the one
		// without (#1710).
		{"an in-cluster Gitea, with its port", "http://gitea.gitea.svc.cluster.local:3000/apps/image-shrink.git", "", "",
			"machine gitea.gitea.svc.cluster.local:3000\nlogin image-shrink-agent\npassword " + gitToken + "\n" +
				"machine gitea.gitea.svc.cluster.local\nlogin image-shrink-agent\npassword " + gitToken + "\n"},
		// Without a port one entry serves every tool.
		{"an external Gitea", "https://git.example.com/apps/image-shrink.git", "", "",
			"machine git.example.com\nlogin image-shrink-agent\npassword " + gitToken + "\n"},
		{"a PyPI index on the Git host needs no line of its own", "https://git.example.com/apps/image-shrink.git",
			"https://git.example.com/api/packages/apps/pypi/simple", "pypi-read",
			"machine git.example.com\nlogin image-shrink-agent\npassword " + gitToken + "\n"},
		{"a PyPI index on the Git host, with its port, needs no line of its own",
			"http://gitea.gitea.svc.cluster.local:3000/apps/image-shrink.git",
			"http://gitea.gitea.svc.cluster.local:3000/api/packages/apps/pypi/simple", "pypi-read",
			"machine gitea.gitea.svc.cluster.local:3000\nlogin image-shrink-agent\npassword " + gitToken + "\n" +
				"machine gitea.gitea.svc.cluster.local\nlogin image-shrink-agent\npassword " + gitToken + "\n"},
		{"a PyPI index on another host gets its token", "https://git.example.com/apps/image-shrink.git",
			"https://pypi.example.com/simple", "pypi-read",
			"machine git.example.com\nlogin image-shrink-agent\npassword " + gitToken + "\n" +
				"machine pypi.example.com\nlogin __token__\npassword pypi-read\n"},
		// uv matches the hostname alone (#1696).
		{"a PyPI index on another host with a port names the hostname alone",
			"https://git.example.com/apps/image-shrink.git", "https://pypi.example.com:8443/simple", "pypi-read",
			"machine git.example.com\nlogin image-shrink-agent\npassword " + gitToken + "\n" +
				"machine pypi.example.com\nlogin __token__\npassword pypi-read\n"},
		{"a PyPI index on another host without a token gets no line", "https://git.example.com/apps/image-shrink.git",
			"https://pypi.example.com/simple", "",
			"machine git.example.com\nlogin image-shrink-agent\npassword " + gitToken + "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".netrc")
			// One the image left, readable by all, is replaced with the agent's own.
			if err := os.WriteFile(path, []byte("machine old\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			job := Job{RepoURL: tt.repoURL, Username: "image-shrink-agent", Token: gitToken,
				PyPIIndex: tt.pypiIndex, PyPIToken: tt.pypiToken}
			if err := WriteNetrc(home, job); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf(".netrc = %q, want %q", got, tt.want)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if mode := info.Mode().Perm(); mode != 0o600 {
				t.Errorf(".netrc mode %v, want 0600", mode)
			}
		})
	}

	t.Run("none without a host or credentials", func(t *testing.T) {
		home := t.TempDir()
		for _, job := range []Job{
			{RepoURL: "/srv/git/image-shrink.git", Username: "bot", Token: gitToken},
			{RepoURL: "https://git.example.com/apps/image-shrink.git"},
		} {
			if err := WriteNetrc(home, job); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.Stat(filepath.Join(home, ".netrc")); !os.IsNotExist(err) {
			t.Errorf(".netrc written: %v", err)
		}
	})
}

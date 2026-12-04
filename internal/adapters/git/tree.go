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
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"

	"github.com/JairJosafath/thopus/internal/ports"
)

// CommitTree returns the id of the tree commit sha holds, for a host whose
// API names no tree (GitLab, #299). It fetches the repository's branches,
// tags and extra, refspecs of refs the host keeps beside them, such as a
// merge request's head after its branch is gone, without their files, and
// reads the commit from what came. A commit none of them reaches is an
// error.
func CommitTree(ctx context.Context, repoURL string, creds *ports.Credentials, sha string,
	extra ...string) (string, error) {
	repo, err := git.InitWithOptions(memory.NewStorage(), nil, git.InitOptions{})
	if err != nil {
		return "", err
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: remoteName, URLs: []string{repoURL}}); err != nil {
		return "", err
	}
	specs := []config.RefSpec{"+refs/heads/*:refs/remotes/origin/*", "+refs/tags/*:refs/tags/*"}
	for _, e := range extra {
		specs = append(specs, config.RefSpec(e))
	}
	err = repo.FetchContext(ctx, &git.FetchOptions{RemoteName: remoteName, Auth: auth(creds), RefSpecs: specs,
		Tags: git.NoTags})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return "", fmt.Errorf("fetch %s: %w", repoURL, err)
	}
	commit, err := repo.CommitObject(plumbing.NewHash(sha))
	if err != nil {
		return "", fmt.Errorf("commit %s of %s: %w", sha, repoURL, err)
	}
	return commit.TreeHash.String(), nil
}

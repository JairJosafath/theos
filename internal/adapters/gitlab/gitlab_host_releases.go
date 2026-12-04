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
	"archive/zip"
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/ports"
)

// Releases, the source at a tag and a commit's tree on GitLab, for a
// cluster's operator (#299). A release's files are its links, which a
// release job points at the project's generic package registry (#296's
// gitlabCI row): an asset is a link, its size what the link answers.
// GitLab's releases are keyed by their tag and carry no ID, so a release's
// ID is a hash of its tag (releaseID), which SetReleaseBody finds again in
// the project's releases.

type releaseBody struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Upcoming    bool   `json:"upcoming_release"`
	Links       struct {
		Self string `json:"self"`
	} `json:"_links"`
	Assets struct {
		Links []struct {
			ID             int64  `json:"id"`
			Name           string `json:"name"`
			URL            string `json:"url"`
			DirectAssetURL string `json:"direct_asset_url"`
		} `json:"links"`
	} `json:"assets"`
}

// releaseID is the ID of the release of tag: FNV-1a of the tag, positive.
func releaseID(tag string) int64 {
	f := fnv.New64a()
	_, _ = f.Write([]byte(tag))
	return int64(f.Sum64() >> 1)
}

// GetRelease reads the release of tag, nil when the tag has none.
func (h *host) GetRelease(ctx context.Context, repo ports.Repository, tag string) (*ports.Release, error) {
	var rel releaseBody
	a, err := h.call(ctx, "reading release "+tag+" of "+repo.Owner+"/"+repo.Name, http.MethodGet,
		projectPath(repo)+"/releases/"+url.PathEscape(tag), nil, &rel, http.StatusOK, http.StatusNotFound)
	if err != nil || a.status == http.StatusNotFound {
		return nil, err
	}
	out := &ports.Release{ID: releaseID(rel.TagName), Tag: rel.TagName, Name: rel.Name, Body: rel.Description,
		Draft: rel.Upcoming, URL: rel.Links.Self}
	for _, l := range rel.Assets.Links {
		at := l.DirectAssetURL
		if at == "" || !h.onInstance(at) {
			at = l.URL
		}
		size, err := h.assetSize(ctx, at)
		if err != nil {
			return nil, err
		}
		out.Assets = append(out.Assets, ports.ReleaseAsset{ID: l.ID, Name: l.Name, Size: size, UUID: at})
	}
	return out, nil
}

// onInstance says whether address is on the GitLab instance, where the
// token may go.
func (h *host) onInstance(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == h.web.Scheme && strings.EqualFold(u.Host, h.web.Host) &&
		strings.HasPrefix(u.Path, strings.TrimSuffix(h.web.Path, "/")+"/")
}

// download asks for address, with the token when it is on the instance.
func (h *host) download(ctx context.Context, method, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	if h.onInstance(address) {
		req.Header.Set("Authorization", "Bearer "+h.token)
	}
	req.Header.Set("User-Agent", "thopus")
	resp, err := h.http.Do(req) //nolint:gosec // a release's link, the token only to the instance
	if err != nil {
		return nil, fmt.Errorf("gitlab: %s %s: %w", method, address, err)
	}
	return resp, nil
}

// assetSize is the size a link's file answers with, -1 when it says none.
func (h *host) assetSize(ctx context.Context, address string) (int64, error) {
	resp, err := h.download(ctx, http.MethodHead, address)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("gitlab: reading the release file %s: HTTP %d", address, resp.StatusCode)
	}
	return resp.ContentLength, nil
}

// OpenReleaseAsset streams the file asset links to, with its size.
func (h *host) OpenReleaseAsset(ctx context.Context, _ ports.Repository, asset ports.ReleaseAsset) (io.ReadCloser,
	int64, error) {
	resp, err := h.download(ctx, http.MethodGet, asset.UUID)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("gitlab: downloading the release file %s: HTTP %d", asset.Name, resp.StatusCode)
	}
	return resp.Body, resp.ContentLength, nil
}

// SetReleaseBody sets the notes of the release id names; "" changes
// nothing.
func (h *host) SetReleaseBody(ctx context.Context, repo ports.Repository, id int64, body string) error {
	if body == "" {
		return nil
	}
	what := "listing the releases of " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/releases", nil)
	if err != nil {
		return err
	}
	releases, err := decode[releaseBody](items, what)
	if err != nil {
		return err
	}
	for _, rel := range releases {
		if releaseID(rel.TagName) == id {
			_, err := h.call(ctx, "setting the notes of release "+rel.TagName, http.MethodPut,
				projectPath(repo)+"/releases/"+url.PathEscape(rel.TagName), map[string]string{keyDescription: body}, nil,
				http.StatusOK)
			return err
		}
	}
	return fmt.Errorf("gitlab: %s/%s has no release %d", repo.Owner, repo.Name, id)
}

// maxArchive bounds the archive ReadSource spools to disk.
const maxArchive = 2 << 30

// ReadSource reads repo at ref from GitLab's zip of it, git archive's.
func (h *host) ReadSource(ctx context.Context, repo ports.Repository, ref string,
	fn func(ports.SourceFile, io.Reader) error) error {
	resp, err := h.download(ctx, http.MethodGet,
		h.api.String()+projectPath(repo)+"/repository/archive.zip?sha="+url.QueryEscape(ref))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gitlab: reading the source of %s/%s at %s: HTTP %d", repo.Owner, repo.Name, ref,
			resp.StatusCode)
	}
	spool, err := os.CreateTemp("", "thopus-gitlab-source-*.zip")
	if err != nil {
		return err
	}
	defer func() { _ = spool.Close(); _ = os.Remove(spool.Name()) }()
	size, err := io.Copy(spool, io.LimitReader(resp.Body, maxArchive+1))
	if err != nil {
		return err
	}
	if size > maxArchive {
		return fmt.Errorf("gitlab: the source of %s/%s at %s is past %d bytes", repo.Owner, repo.Name, ref, maxArchive)
	}
	zr, err := zip.NewReader(spool, size)
	if err != nil {
		return fmt.Errorf("%w: %w", git.ErrArchive, err)
	}
	return git.ReadArchive(ctx, zr.File, fn)
}

// CommitTree reads the tree of sha over Git: GitLab's commits API names
// none. A merge request's head is fetched too, which GitLab keeps after
// its branch went with the merge.
func (h *host) CommitTree(ctx context.Context, repo ports.Repository, sha string) (string, error) {
	return git.CommitTree(ctx, repo.CloneURL, &h.creds, sha, "+refs/merge-requests/*/head:refs/merge-requests/*/head")
}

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
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/JairJosafath/thopus/internal/adapters/packages"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/oci"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Registry port on GitLab (#299): the owner's images in the project's
// container registry, its npm packages in the project's npm registry, its
// Python packages where the GitProvider says, and its Go modules where
// they are, in their repositories. Where the container registry is GitLab
// says of each project (container_registry_image_prefix); the address
// Repository names without asking is gitlab.com's, registry.gitlab.com,
// and registry.<host> on a self-managed instance, GitLab's usual name for
// it, which a publication corrects to what GitLab answers.

// gitlabRegistry is gitlab.com's container registry.
const gitlabRegistry = "registry.gitlab.com"

// imageRegistryOf is where the owner's images are on the instance at web,
// as Repository names it without asking.
func imageRegistryOf(web *url.URL) string {
	if strings.EqualFold(web.Hostname(), "gitlab.com") {
		return gitlabRegistry
	}
	return "registry." + web.Host
}

// imagePlace is repo's image repository as GitLab names it: the registry's
// host and the path below it.
func (h *host) imagePlace(ctx context.Context, repo ports.Repository) (registry, path string, err error) {
	var p struct {
		Prefix string `json:"container_registry_image_prefix"`
	}
	if _, err := h.call(ctx, "reading project "+repo.Owner+"/"+repo.Name, http.MethodGet, projectPath(repo), nil, &p,
		http.StatusOK); err != nil {
		return "", "", err
	}
	if p.Prefix == "" {
		return "", "", fmt.Errorf("gitlab: %s/%s has no container registry: turn it on in the project's settings",
			repo.Owner, repo.Name)
	}
	registry, path, _ = strings.Cut(strings.ToLower(p.Prefix), "/")
	return registry, path, nil
}

// images is the container registry at host with the operator's token: a
// token with write_registry, which GitLab's registry takes as a password.
func (h *host) images(registry string) oci.Registry {
	return oci.Registry{Host: registry, Username: gitUsername, Password: h.token,
		Insecure: h.web.Scheme == schemeHTTP, Transport: h.http.Transport}
}

// PublishImage pushes the image archive of repo's release of tag, its
// *.oci.tar file, to the project's container registry under tag. A tag is
// pushed once and never replaced; no archive, a wrong one and a tag that
// names another image are outcomes, not errors.
func (h *host) PublishImage(ctx context.Context, repo ports.Repository, tag string) (ports.Image, error) {
	out := ports.Image{Repository: repo.ImageRepository(), Tag: tag}
	rel, err := h.GetRelease(ctx, repo, tag)
	if err != nil {
		return out, err
	}
	var archives []ports.ReleaseAsset
	var names []string
	if rel != nil {
		for _, a := range rel.Assets {
			if model.IsImageArchive(a.Name) {
				archives, names = append(archives, a), append(names, a.Name)
			}
		}
	}
	if len(archives) == 0 {
		out.Outcome = ports.ImageNone
		return out, nil
	}
	if len(archives) > 1 {
		out.Outcome = ports.ImageInvalid
		out.Reason = fmt.Sprintf("release %s has %d image archives, not one: %s", tag, len(archives),
			strings.Join(names, ", "))
		return out, nil
	}
	registry, path, err := h.imagePlace(ctx, repo)
	if err != nil {
		return out, err
	}
	out.Repository = registry + "/" + path
	body, _, err := h.OpenReleaseAsset(ctx, repo, archives[0])
	if err != nil {
		return out, err
	}
	defer func() { _ = body.Close() }()
	pushed, err := oci.Push(ctx, h.images(registry), path, tag, body)
	out.Digest, out.Platforms = pushed.Digest, pushed.Platforms
	switch {
	case errors.Is(err, oci.ErrInvalid):
		out.Outcome, out.Reason, out.Digest, out.Platforms = ports.ImageInvalid, names[0]+": "+err.Error(), "", nil
	case errors.Is(err, oci.ErrTagTaken):
		out.Outcome, out.Reason = ports.ImageTagTaken, err.Error()
	case err != nil:
		return ports.Image{Repository: out.Repository, Tag: tag},
			fmt.Errorf("gitlab: pushing %s of %s/%s: %w", names[0], repo.Owner, repo.Name, err)
	default:
		out.Outcome = ports.ImagePublished
	}
	return out, nil
}

// ImageDigest returns the digest repo's image tag names, or "" when there
// is none.
func (h *host) ImageDigest(ctx context.Context, repo ports.Repository, tag string) (string, error) {
	registry, path, err := h.imagePlace(ctx, repo)
	if err != nil {
		return "", err
	}
	digest, err := oci.Resolve(ctx, h.images(registry), path, tag)
	if err != nil {
		return "", fmt.Errorf("gitlab: %w", err)
	}
	return digest, nil
}

// CopyImage copies repo's image at digest to toRepository at to, tagged
// tag.
func (h *host) CopyImage(ctx context.Context, repo ports.Repository, digest string, to ports.ImageRegistry,
	toRepository, tag string) error {
	registry, path, err := h.imagePlace(ctx, repo)
	if err != nil {
		return err
	}
	dest := oci.Registry{Host: to.Host, Username: to.Username, Password: to.Password, Insecure: to.Insecure}
	if err := oci.Copy(ctx, h.images(registry), path, digest, dest, toRepository, tag); err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	return nil
}

// maxGoMod is the most of a go.mod PublishGoModule reads.
const maxGoMod = 1 << 20

// PublishGoModule says whether the Go module at the root of repo can be
// fetched at tag. GitLab answers go's ?go-get=1 for a project and has no
// module proxy of its own that the factory needs: the tag is the
// publication, and nothing is uploaded, as on GitHub. No go.mod is
// GoModuleNoGoMod; a path that is not the project's, or a version it
// doesn't allow, GoModuleInvalid; a module go can fetch GoModuleExists.
func (h *host) PublishGoModule(ctx context.Context, repo ports.Repository, tag string) (ports.GoModule, error) {
	out := ports.GoModule{Version: tag}
	commit, err := h.GetTag(ctx, repo, tag)
	if err != nil {
		return out, err
	}
	if commit == "" {
		return out, fmt.Errorf("gitlab: %s/%s has no tag %s", repo.Owner, repo.Name, tag)
	}
	goMod, found, err := h.fileAt(ctx, repo, commit, "go.mod")
	if err != nil {
		return out, err
	}
	if !found {
		out.Outcome = ports.GoModuleNoGoMod
		return out, nil
	}
	out.Path = modfile.ModulePath(goMod)
	if reason := packages.UnfetchableModule(h.modulePath(repo), out.Path, tag); reason != "" {
		out.Outcome, out.Reason = ports.GoModuleInvalid, reason
		return out, nil
	}
	out.Outcome = ports.GoModuleExists
	return out, nil
}

// modulePath is the path a Go module at the root of repo declares: where
// the project is, without the scheme or a port.
func (h *host) modulePath(repo ports.Repository) string {
	return strings.TrimSuffix(h.web.Hostname()+strings.TrimSuffix(h.web.Path, "/"), "/") + "/" + repo.Owner + "/" +
		repo.Name
}

// fileAt reads the file at path in repo as of ref; found is false without it.
func (h *host) fileAt(ctx context.Context, repo ports.Repository, ref, path string) (data []byte, found bool,
	err error) {
	resp, err := h.download(ctx, http.MethodGet, h.api.String()+projectPath(repo)+"/repository/files/"+
		url.PathEscape(path)+"/raw?ref="+url.QueryEscape(ref))
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, false, nil
	case http.StatusOK:
	default:
		return nil, false, fmt.Errorf("gitlab: reading %s at %s of %s/%s: HTTP %d", path, ref, repo.Owner, repo.Name,
			resp.StatusCode)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxGoMod))
	return data, err == nil, err
}

// PublishReleasePackages publishes the package files of repo's release of
// tag: an npm tarball to the project's npm registry, or to the one the
// GitProvider names, a wheel and an sdist to the index the GitProvider
// names. GitLab's npm registry takes a publish at the project's endpoint,
// and serves the owner's packages from the instance's, which Repository
// names for installs.
func (h *host) PublishReleasePackages(ctx context.Context, repo ports.Repository, tag string) (ports.ReleasePackages,
	error) {
	rel, err := h.GetRelease(ctx, repo, tag)
	if err != nil {
		return ports.ReleasePackages{Tag: tag}, err
	}
	if rel == nil {
		return ports.ReleasePackages{Tag: tag}, fmt.Errorf("%w: %s of %s/%s", ports.ErrNoRelease, tag, repo.Owner,
			repo.Name)
	}
	to := repo
	if h.ownNpm() {
		to.NpmRegistry = h.api.String() + projectPath(repo) + "/packages/npm/"
	}
	publisher := packages.Publisher{Name: "gitlab", HTTP: h.http, Open: h.OpenReleaseAsset, Sign: h.signRegistry}
	return publisher.Publish(ctx, to, tag, rel.Assets)
}

// ownNpm says whether the owner's npm registry is GitLab's own.
func (h *host) ownNpm() bool { return h.packages.NpmRegistry == "" }

// signRegistry signs req, a request to target: the registry's own token
// when the GitProvider names one, else the operator's token for the
// instance's own npm registry alone.
func (h *host) signRegistry(req *http.Request, target *url.URL, ecosystem string) {
	switch ecosystem {
	case ports.EcosystemNpm:
		switch {
		case h.packages.NpmToken != "":
			req.Header.Set("Authorization", "Bearer "+h.packages.NpmToken)
		case h.ownNpm() && h.onInstance(target.String()):
			req.Header.Set("Authorization", "Bearer "+h.token)
		}
	case ports.EcosystemPyPI:
		if h.packages.PyPIToken != "" {
			req.SetBasicAuth("__token__", h.packages.PyPIToken)
		}
	}
}

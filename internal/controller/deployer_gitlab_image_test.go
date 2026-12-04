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

package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"

	gitlabdeploy "github.com/JairJosafath/thopus/internal/adapters/gitlab"
	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/oci"
	"github.com/JairJosafath/thopus/internal/oci/ocitest"
	"github.com/JairJosafath/thopus/internal/ports"
)

// TestGitLabDeployerImage: the gitlab member copies the release's image to
// the project's container registry as a ship step, by digest, before the
// release goes out, names it in the release and reports it; a repeat copies
// nothing, another digest under the tag is TagTaken, and a project whose
// registry is off, or whose token can't write it, ships without one (#1806).
// gitlabImageRig is the adapter on a fake GitLab with two fake registries:
// owner holds the images a release built, reg is the project's.
type gitlabImageRig struct {
	ctx        context.Context
	owner, reg *fakeRegistry
	gl         *gitlabtest.Server
	d          *gitlabdeploy.Deployer
}

func newGitLabImageRig(t *testing.T) *gitlabImageRig {
	t.Helper()
	r := &gitlabImageRig{ctx: context.Background(), owner: newFakeRegistry(), reg: newFakeRegistry(),
		gl: gitlabtest.New(t), d: gitlabdeploy.New(nil)}
	t.Cleanup(r.owner.server.Close)
	t.Cleanup(r.reg.server.Close)
	return r
}

// pushed is a new image in the owner's registry, and a Shipment of it whose
// CopyImage copies it as the controller's does.
func (r *gitlabImageRig) pushed(t *testing.T, app, version string) (ports.Shipment, string) {
	t.Helper()
	ctx, owner := r.ctx, r.owner
	archive, digest := ocitest.TwoPlatforms(t)
	repo := app
	if _, err := oci.Push(ctx, oci.Registry{Host: owner.host}, repo, version, bytes.NewReader(archive)); err != nil {
		t.Fatalf("push: %v", err)
	}
	return ports.Shipment{App: app, DisplayName: "Orders API", Version: version,
		Type: model.TypeService, Deployment: model.DeploymentK8sManifests,
		Image: owner.host + "/" + repo + "@" + digest,
		CopyImage: func(ctx context.Context, to ports.ImageRegistry, repository, tag string) error {
			return oci.Copy(ctx, oci.Registry{Host: owner.host}, repo, digest,
				oci.Registry{Host: to.Host, Username: to.Username, Password: to.Password}, repository, tag)
		}}, digest
}

// withFile gives s a release file, for a shipment the plan takes no image
// of: a release ships something.
func (*gitlabImageRig) withFile(s ports.Shipment) ports.Shipment {
	s.Files = []ports.File{{Name: "orders.tar.gz", Size: 3,
		Open: func(context.Context) (io.ReadCloser, int64, error) {
			return io.NopCloser(strings.NewReader("bin")), 3, nil
		}}}
	return s
}

// target is a project at path on the fake GitLab, its registry reg, and the
// gitlab target naming it.
func (r *gitlabImageRig) target(path, tagPrefix string) (*gitlabtest.Project, ports.Target) {
	p := r.gl.AddProject(path, "glpat-"+path)
	p.RegistryHost = r.reg.host
	return p, ports.Target{Name: "ns/prod", Member: model.DeployMemberGitLab,
		Secret: map[string][]byte{model.GitLabSecretToken: []byte("glpat-" + path)},
		Settings: map[string]string{model.GitLabSettingURL: r.gl.URL(), model.GitLabSettingProject: path,
			model.GitLabSettingTagPrefix: tagPrefix}}
}

func TestGitLabDeployerImage(t *testing.T) {
	r := newGitLabImageRig(t)
	ctx, d, reg := r.ctx, r.d, r.reg
	pushed, target := r.pushed, r.target

	t.Run("the image reaches the project's registry by digest, the release names it and State reports it",
		func(t *testing.T) {
			p, tg := target("Acme/Shop", "orders-api-")
			s, digest := pushed(t, "ns/orders-api", "v1.0.0")
			shipUntilDeployed(t, d, tg, s)
			repo := "acme/shop/orders-api"
			want := reg.host + "/" + repo + "@" + digest
			if got, err := oci.Resolve(ctx, oci.Registry{Host: reg.host}, repo, "v1.0.0"); err != nil || got != digest {
				t.Fatalf("the registry's v1.0.0 = %q, %v; want %s", got, err, digest)
			}
			rels := p.Releases()
			if len(rels) != 1 || !strings.Contains(rels[0].Description, "Image: `"+want+"`") {
				t.Fatalf("releases = %+v, want one naming %s", rels, want)
			}
			st, err := d.State(ctx, tg, s.App, "v1.0.0")
			if err != nil || st.Image != want {
				t.Fatalf("State() = %+v, %v; want image %s", st, err, want)
			}
			puts := reg.puts.Load()
			if err := d.Ship(ctx, tg, s); err != nil {
				t.Fatalf("Ship() again = %v", err)
			}
			if got := reg.puts.Load(); got != puts {
				t.Errorf("a repeat Ship wrote %d manifests to the registry, want none", got-puts)
			}
			down := newFakeRegistry()
			down.server.Close()
			p.RegistryHost = down.host
			st, err = d.State(ctx, tg, s.App, "v1.0.0")
			if err != nil || st.Phase != model.DeployPhaseDeployed || st.Image != "" {
				t.Fatalf("State() with the registry down = %+v, %v; want Deployed, no image", st, err)
			}
		})

	t.Run("an empty tagPrefix gives the image the project's path", func(t *testing.T) {
		_, tg := target("acme/orders-web", "")
		s, digest := pushed(t, "ns/orders-web", "v2.0.0")
		shipUntilDeployed(t, d, tg, s)
		if got, err := oci.Resolve(ctx, oci.Registry{Host: reg.host}, "acme/orders-web", "v2.0.0"); err != nil ||
			got != digest {
			t.Fatalf("the registry's v2.0.0 = %q, %v; want %s", got, err, digest)
		}
	})

	// The api scope grants the whole container registry (#1980): a token
	// with api alone copies the image, as one with read_registry and
	// write_registry does (#1956).
	for _, tc := range []struct {
		name, project, app string
		scopes             []string
	}{
		{name: "#1980 a token with the api scope alone copies the image", project: "acme/vat", app: "vat",
			scopes: []string{"api"}},
		{name: "#1956 a token with read_registry and write_registry copies the image", project: "acme/toll",
			app: "toll", scopes: []string{"read_api", "read_registry", "write_registry"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, tg := target(tc.project, tc.app+"-")
			p.Scopes = tc.scopes
			s, digest := pushed(t, "ns/"+tc.app, "v1.0.0")
			shipUntilDeployed(t, d, tg, s)
			want := reg.host + "/" + tc.project + "/" + tc.app + "@" + digest
			if rels := p.Releases(); len(rels) != 1 || !strings.Contains(rels[0].Description, "Image: `"+want+"`") {
				t.Fatalf("releases = %+v, want one naming %s", rels, want)
			}
			if st, err := d.State(ctx, tg, s.App, "v1.0.0"); err != nil || st.Image != want {
				t.Fatalf("State() = %+v, %v; want image %s", st, err, want)
			}
		})
	}

	t.Run("another digest under the tag is TagTaken, naming the image", func(t *testing.T) {
		p, tg := target("acme/billing", "billing-")
		other, _ := pushed(t, "ns/billing-old", "v1.0.0")
		if err := other.CopyImage(ctx, ports.ImageRegistry{Host: reg.host}, "acme/billing/billing", "v1.0.0"); err != nil {
			t.Fatalf("copy: %v", err)
		}
		s, _ := pushed(t, "ns/billing", "v1.0.0")
		err := d.Ship(ctx, tg, s)
		if ports.ReleaseReason(err) != ports.ReasonTagTaken ||
			!strings.Contains(err.Error(), reg.host+"/acme/billing/billing:v1.0.0") {
			t.Fatalf("Ship() = %v, want TagTaken naming the image", err)
		}
		if rels := p.Releases(); len(rels) != 0 {
			t.Errorf("releases = %+v, want none", rels)
		}
	})

	t.Run("a copy that fails to write is unreachable", func(t *testing.T) {
		_, tg := target("acme/refused", "x-")
		s, _ := pushed(t, "ns/refused", "v1.0.0")
		s.CopyImage = func(context.Context, ports.ImageRegistry, string, string) error {
			return errors.New("boom")
		}
		if err := d.Ship(ctx, tg, s); !errors.Is(err, ports.ErrUnreachable) {
			t.Errorf("Ship() with a failing copy = %v, want ErrUnreachable", err)
		}
	})
}

// TestGitLabDeployerImageSkipped is the releases that ship without their
// image: the project doesn't take it, or there is nothing to ship at all.
func TestGitLabDeployerImageSkipped(t *testing.T) {
	r := newGitLabImageRig(t)
	ctx, d, reg := r.ctx, r.d, r.reg
	pushed, withFile, target := r.pushed, r.withFile, r.target

	t.Run("a project with its registry off ships without an image", func(t *testing.T) {
		p, tg := target("acme/stock", "stock-")
		p.RegistryEnabled = false
		s, _ := pushed(t, "ns/stock", "v1.0.0")
		puts := reg.puts.Load()
		shipUntilDeployed(t, d, tg, withFile(s))
		if got := reg.puts.Load(); got != puts {
			t.Errorf("the registry got %d manifests, want none", got-puts)
		}
		st, err := d.State(ctx, tg, s.App, "v1.0.0")
		if err != nil || st.Image != "" {
			t.Errorf("State() = %+v, %v; want no image", st, err)
		}
	})

	t.Run("a project whose registry prefix names no path ships without an image (review of #1806)",
		func(t *testing.T) {
			p, tg := target("acme/ledger", "ledger-")
			p.RegistryHost = "" // the prefix is "/acme/ledger": no host, as an instance without a registry gives
			s, _ := pushed(t, "ns/ledger", "v1.0.0")
			puts := reg.puts.Load()
			shipUntilDeployed(t, d, tg, withFile(s))
			if got := reg.puts.Load(); got != puts {
				t.Errorf("the registry got %d manifests, want none", got-puts)
			}
			if rels := p.Releases(); len(rels) != 1 || strings.Contains(rels[0].Description, "Image:") {
				t.Errorf("releases = %+v, want one naming no image", rels)
			}
			st, err := d.State(ctx, tg, s.App, "v1.0.0")
			if err != nil || st.Phase != model.DeployPhaseDeployed || st.Image != "" {
				t.Errorf("State() = %+v, %v; want Deployed with no image", st, err)
			}
		})

	t.Run("a shipment with nothing to publish fails before GitLab is asked (review of #1806)", func(t *testing.T) {
		_, tg := target("acme/empty", "empty-")
		tg.Secret[model.GitLabSecretToken] = []byte("glpat-wrong")
		s := ports.Shipment{App: "ns/empty", DisplayName: "Empty", Version: "v1.0.0",
			Type: model.TypeService, Deployment: model.DeploymentK8sManifests}
		if err := d.Ship(ctx, tg, s); !errors.Is(err, ports.ErrArtifactMissing) {
			t.Errorf("Ship() of nothing with a bad token = %v, want ErrArtifactMissing", err)
		}
	})

	// A token without api that can't both pull and push ships without an
	// image: the copy's first call pulls the source tag, which only
	// read_registry grants (#1956), and the log line names what the token
	// lacks. Scopes without api never pass Check; Ship is asked here directly.
	for _, tc := range []struct {
		name, project, app string
		scopes             []string
		missing            string
	}{
		{name: "a token without write_registry ships without an image", project: "acme/tax", app: "tax",
			scopes: []string{"read_api", "read_registry"}, missing: "write_registry"},
		{name: "#1956 a token without read_registry ships without an image", project: "acme/duty", app: "duty",
			scopes: []string{"read_api", "write_registry"}, missing: "read_registry"},
		{name: "a token with neither registry scope ships without an image", project: "acme/levy", app: "levy",
			scopes: []string{"read_api"}, missing: "read_registry and write_registry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, tg := target(tc.project, tc.app+"-")
			p.Scopes = tc.scopes
			s, _ := pushed(t, "ns/"+tc.app, "v1.0.0")
			puts := reg.puts.Load()
			var logged strings.Builder
			ctx := logr.NewContext(ctx, funcr.New(func(prefix, args string) {
				logged.WriteString(prefix + " " + args + "\n")
			}, funcr.Options{}))
			shipUntilDeployedIn(ctx, t, d, tg, withFile(s))
			if got := reg.puts.Load(); got != puts {
				t.Errorf("the registry got %d manifests, want none", got-puts)
			}
			if rels := p.Releases(); len(rels) != 1 || strings.Contains(rels[0].Description, "Image:") {
				t.Errorf("releases = %+v, want one naming no image", rels)
			}
			want := fmt.Sprintf("the token lacks the api scope, or the %s scope", tc.missing)
			if got := logged.String(); !strings.Contains(got, "No image copied") || !strings.Contains(got, want) {
				t.Errorf("logged %q, want %q naming %q", got, "No image copied", want)
			}
		})
	}
}

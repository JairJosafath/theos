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

package gitea

import (
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// TestRepositoryPackageRegistries checks the npm and PyPI settings a repository
// carries: the host's own registries and scope @thopus by default, and the
// GitProvider's own when Config names them (#1229, decision 5 of
// docs/plans/done/app-packages.md).
func TestRepositoryPackageRegistries(t *testing.T) {
	for _, tt := range []struct {
		name     string
		packages ports.Packages
		want     ports.Repository
	}{
		{"the host's own by default", ports.Packages{}, ports.Repository{
			NpmScope:    "@thopus",
			NpmRegistry: "https://git.example.com/api/packages/webshop/npm/",
			PyPIIndex:   "https://git.example.com/api/packages/webshop/pypi/simple",
			PyPIUpload:  "https://git.example.com/api/packages/webshop/pypi",
		}},
		{"the GitProvider's settings", ports.Packages{NpmScope: "@acme", NpmRegistry: "https://npm.example.com/",
			PyPIIndex: "https://pypi.example.com/simple", PyPIUpload: "https://pypi.example.com/upload"}, ports.Repository{
			NpmScope:    "@acme",
			NpmRegistry: "https://npm.example.com/",
			PyPIIndex:   "https://pypi.example.com/simple",
			PyPIUpload:  "https://pypi.example.com/upload",
		}},
		{"a registry without a trailing slash gets one (#1701)", ports.Packages{NpmRegistry: "https://npm.example.com"}, ports.Repository{
			NpmScope:    "@thopus",
			NpmRegistry: "https://npm.example.com/",
			PyPIIndex:   "https://git.example.com/api/packages/webshop/pypi/simple",
			PyPIUpload:  "https://git.example.com/api/packages/webshop/pypi",
		}},
		{"each setting on its own", ports.Packages{NpmScope: "@acme"}, ports.Repository{
			NpmScope:    "@acme",
			NpmRegistry: "https://git.example.com/api/packages/webshop/npm/",
			PyPIIndex:   "https://git.example.com/api/packages/webshop/pypi/simple",
			PyPIUpload:  "https://git.example.com/api/packages/webshop/pypi",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Client{}.Provider(ports.Config{URL: "https://git.example.com/", Owner: "webshop", Packages: tt.packages})
			if err != nil {
				t.Fatal(err)
			}
			got := p.Repository("shop")
			if got.NpmScope != tt.want.NpmScope || got.NpmRegistry != tt.want.NpmRegistry ||
				got.PyPIIndex != tt.want.PyPIIndex || got.PyPIUpload != tt.want.PyPIUpload {
				t.Errorf("Repository(shop) registries:\n got %+v\nwant %+v", got, tt.want)
			}
			if got.GoProxy != "https://git.example.com/api/packages/webshop/go" {
				t.Errorf("GoProxy = %q", got.GoProxy)
			}
		})
	}
}

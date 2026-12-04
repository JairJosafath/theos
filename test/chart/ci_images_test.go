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

package chart

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// ciImageFlag finds the operator's toolchain images for a scaffolded GitHub
// check in rendered manifests.
var ciImageFlag = regexp.MustCompile(`(?m)^\s*- --ci-image-(go|base)=(\S+)$`)

// TestChartNamesTheCIImages284 covers #284: the chart's ciImages reach the
// operator as --ci-image-go and --ci-image-base, so a scaffolded GitHub check
// falls back to the registry the chart was given. A released chart names its
// own release's images; the committed chart (appVersion dev) names the
// release it follows, model.DefaultCIImages; a repository and a tag of the
// user's replace them, and an empty repository leaves the flag out. Every
// image it renders is pinned, as the operator requires at startup.
func TestChartNamesTheCIImages284(t *testing.T) {
	helm := helmBinary(t)
	const version = "1.2.3"
	dir := t.TempDir()
	if out, err := exec.Command(helm, "package", chartDir, "--version", version, "--app-version", version,
		"--destination", dir).CombinedOutput(); err != nil {
		t.Fatalf("helm package: %v\n%s", err, out)
	}
	defaults := model.DefaultCIImages()
	for _, c := range []struct {
		name  string
		chart string
		sets  []string
		want  map[string]string
	}{
		{"a released chart names its release's images", filepath.Join(dir, "thopus-"+version+".tgz"), nil,
			map[string]string{"go": model.ToolchainRegistry + "/go:" + version,
				"base": model.ToolchainRegistry + "/base:" + version}},
		{"the committed chart names the release it follows", chartDir, nil,
			map[string]string{"go": defaults.Go, "base": defaults.Base}},
		{"a registry and a tag of the user's", chartDir,
			[]string{"ciImages.go.repository=registry.example.com:5000/tools/go", "ciImages.go.tag=9.9.9",
				"ciImages.base.repository=registry.example.com:5000/tools/base"},
			map[string]string{"go": "registry.example.com:5000/tools/go:9.9.9",
				"base": "registry.example.com:5000/tools/base:" + model.ToolchainRelease}},
		{"an empty repository leaves its flag out", chartDir, []string{"ciImages.base.repository="},
			map[string]string{"go": defaults.Go}},
		{"#286 a digest alone", chartDir,
			[]string{"ciImages.go.digest=" + digest286, "ciImages.base.repository=registry.example.com/base",
				"ciImages.base.digest=" + digest286},
			map[string]string{"go": model.ToolchainRegistry + "/go@" + digest286,
				"base": "registry.example.com/base@" + digest286}},
		{"#286 a tag and a digest", chartDir, []string{"ciImages.go.tag=9.9.9", "ciImages.go.digest=" + digest286},
			map[string]string{"go": model.ToolchainRegistry + "/go:9.9.9@" + digest286, "base": defaults.Base}},
		{"#286 a tag that is only a digest names the digest", chartDir, []string{"ciImages.go.tag=@" + digest286},
			map[string]string{"go": model.ToolchainRegistry + "/go@" + digest286, "base": defaults.Base}},
		{"#286 a tag ending in a digest, as before the digest field", chartDir,
			[]string{"ciImages.go.tag=9.9.9@" + digest286},
			map[string]string{"go": model.ToolchainRegistry + "/go:9.9.9@" + digest286, "base": defaults.Base}},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := make([]string, 0, 7+2*len(c.sets))
			args = append(args, "template", release, c.chart, "--namespace", releaseNS,
				"--show-only", "templates/manager/manager.yaml")
			for _, s := range c.sets {
				args = append(args, "--set", s)
			}
			out, err := exec.Command(helm, args...).Output()
			if err != nil {
				t.Fatalf("helm template: %v", err)
			}
			got := map[string]string{}
			for _, m := range ciImageFlag.FindAllSubmatch(out, -1) {
				got[string(m[1])] = string(m[2])
				if problem := model.PinnedImageProblem(string(m[2])); problem != "" {
					t.Errorf("--ci-image-%s: %s", m[1], problem)
				}
			}
			for _, toolchain := range []string{"go", "base"} {
				if got[toolchain] != c.want[toolchain] {
					t.Errorf("--ci-image-%s is %q, want %q", toolchain, got[toolchain], c.want[toolchain])
				}
			}
		})
	}
}

// digest286 is a well-formed image digest.
const digest286 = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestChartRefusesAnUnpinnedCIImage286 covers #286: a ciImages entry the
// operator would refuse at startup fails helm template (and so helm install
// and upgrade), naming the value, instead of rendering a flag that leaves
// the operator crash-looping: a tag or a digest without a repository, each
// tag that moves, a malformed tag or digest, and a digest named twice.
func TestChartRefusesAnUnpinnedCIImage286(t *testing.T) {
	helm := helmBinary(t)
	type refusal struct {
		name string
		sets []string
		want string
	}
	movingTags := []string{"latest", "stable", "nightly", "edge", "dev", "main", "master"}
	fixed := []refusal{
		{"a tag without a repository", []string{"ciImages.go.repository=", "ciImages.go.tag=1.2.3"},
			"ciImages.go.repository is empty"},
		{"a digest without a repository", []string{"ciImages.base.repository=", "ciImages.base.digest=" + digest286},
			"ciImages.base.repository is empty"},
		{"a malformed digest", []string{"ciImages.go.digest=sha256:abc"}, "ciImages.go.digest"},
		{"a digest without its algorithm", []string{"ciImages.go.digest=" + strings.TrimPrefix(digest286, "sha256:")},
			"ciImages.go.digest"},
		{"a tag that is a digest", []string{"ciImages.go.tag=" + digest286}, "ciImages.go.tag"},
		{"a tag with a malformed digest", []string{"ciImages.base.tag=1.2.3@sha256:abc"}, "ciImages.base.digest"},
		{"a digest named twice", []string{"ciImages.go.tag=1.2.3@" + digest286, "ciImages.go.digest=" + digest286},
			"name the digest once"},
	}
	cases := make([]refusal, 0, len(fixed)+len(movingTags))
	cases = append(cases, fixed...)
	for _, tag := range movingTags {
		cases = append(cases, refusal{"the moving tag " + tag, []string{"ciImages.base.tag=" + tag},
			"ciImages.base.tag " + tag + " moves"})
	}
	for _, c := range cases {
		t.Run("#286 "+c.name, func(t *testing.T) {
			args := []string{"template", release, chartDir, "--namespace", releaseNS,
				"--show-only", "templates/manager/manager.yaml"}
			for _, s := range c.sets {
				args = append(args, "--set", s)
			}
			out, err := exec.Command(helm, args...).CombinedOutput()
			if err == nil {
				t.Fatalf("helm template accepted %q:\n%s", c.sets, ciImageFlag.FindAll(out, -1))
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("helm template failed without naming %q:\n%s", c.want, out)
			}
		})
	}
}

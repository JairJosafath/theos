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

package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// gitlabJob is what the tests read of a job of a GitLab CI file.
type gitlabJob struct {
	Image string            `yaml:"image"`
	Needs []string          `yaml:"needs"`
	Vars  map[string]string `yaml:"variables"`
	Rules []struct {
		If string `yaml:"if"`
	} `yaml:"rules"`
	Script []string `yaml:"script"`
}

// TestGitLabContainersTakeInEveryWorkflow296 covers #296: every combo
// renders on GitLab CI with the entry file the scaffold writes, GitLab's
// .gitlab-ci.yml, which takes in every workflow the templates keep under
// .gitlab/workflows/, the one place GitLab reads them from that two
// templates can share. No two workflows name one job; a check job reports
// a context the row requires; a job of a tag runs on a v* tag alone.
func TestGitLabContainersTakeInEveryWorkflow296(t *testing.T) {
	gitlab, err := model.CIByName(model.CIGitLabCI)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range templateCombos {
		t.Run(c.name, func(t *testing.T) {
			in, layers := loadCombo(t, c.typ, c.layers, model.ChecksBeforeRelease)
			in.CI = gitlab
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			jobs := map[string]string{}
			for _, p := range result.Files.Paths() {
				if !strings.HasPrefix(p, ".gitlab/workflows/") {
					continue
				}
				if !strings.HasSuffix(p, ".yaml") {
					t.Errorf("%s is no .yaml, which .gitlab-ci.yml takes in", p)
				}
				for _, job := range gitlabJobs(t, p, result.Files[p].Data) {
					if first, dup := jobs[job]; dup {
						t.Errorf("%s and %s both define the job %q", first, p, job)
					}
					jobs[job] = p
				}
				var doc map[string]gitlabJob
				if err := yaml.Unmarshal(result.Files[p].Data, &doc); err != nil {
					t.Fatalf("%s: %v", p, err)
				}
				for name, job := range doc {
					if strings.HasPrefix(name, ".") {
						continue
					}
					onTag := slices.ContainsFunc(job.Rules, func(r struct {
						If string `yaml:"if"`
					}) bool {
						return strings.Contains(r.If, "CI_COMMIT_TAG")
					})
					reports := len(model.RequiredChecks(gitlab.CheckContexts, map[string]string{name: "success"})) > 0
					if !onTag && !reports {
						t.Errorf("%s: job %q runs on a change and matches none of %v: main would never merge", p, name,
							gitlab.CheckContexts)
					}
					if onTag && (len(job.Rules) != 1 || job.Rules[0].If != "$CI_COMMIT_TAG =~ /^v/") {
						t.Errorf("%s: job %q runs on %+v, want a v* tag alone", p, name, job.Rules)
					}
				}
			}
			entry, written := result.Files[gitlab.Entry]
			if len(jobs) == 0 {
				if written {
					t.Errorf("%s written with no workflow to take in", gitlab.Entry)
				}
				return
			}
			if !written {
				t.Fatalf("%s not written; files: %v", gitlab.Entry, result.Files.Paths())
			}
			if string(entry.Data) != gitlab.EntryText || !strings.Contains(gitlab.EntryText,
				"- local: .gitlab/workflows/*.yaml") {
				t.Errorf("%s = %s, want the row's, taking in .gitlab/workflows/*.yaml", gitlab.Entry, entry.Data)
			}
			for _, p := range result.Files.Paths() {
				for _, name := range model.CINames() {
					if other, _ := model.CIByName(name); name != gitlab.Name && strings.HasPrefix(p, other.Dir()) {
						t.Errorf("%s, %s's, written in a repository on GitLab", p, name)
					}
				}
			}
		})
	}
}

// TestGitLabReleaseNamesTheImageItPushed296 covers the release Deployment on GitLab
// (#296): an operator's release builds the image first, pushes it to the
// project's own registry, and hands make dist its digest; any other
// Container's release has no image job; both upload dist/ and link it from
// the tag's release.
func TestGitLabReleaseNamesTheImageItPushed296(t *testing.T) {
	gitlab, err := model.CIByName(model.CIGitLabCI)
	if err != nil {
		t.Fatal(err)
	}
	const workflow = ".gitlab/workflows/release.yaml"
	for _, c := range []struct {
		name, typ string
		layers    []side
		image     bool
	}{
		{"an operator", "operator", []side{{model.SideFramework, "go-kubebuilder"},
			{model.SideStandard, "go-operator-standard"}, {model.SideDeployment, model.DeploymentGiteaRelease}}, true},
		{"a cli", "cli", []side{{model.SideFramework, "go-cli"}, {model.SideStandard, "go-standard"},
			{model.SideDeployment, model.DeploymentGiteaRelease}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, layers := loadCombo(t, c.typ, c.layers, "")
			in.CI = gitlab
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]gitlabJob
			if err := yaml.Unmarshal(result.Files[workflow].Data, &doc); err != nil {
				t.Fatalf("%s: %v", workflow, err)
			}
			release := doc["release"]
			script := strings.Join(release.Script, "\n")
			if release.Image != "$THOPUS_CI_IMAGE_GO" || release.Vars["THOPUS_CI_IMAGE_GO"] != in.CIImages.OrDefault().Go {
				t.Errorf("the release job runs in %q with %v, want THOPUS_CI_IMAGE_GO, else the pinned Go image",
					release.Image, release.Vars)
			}
			for _, says := range []string{"packages/generic/release/$CI_COMMIT_TAG/", "/assets/links",
				"JOB-TOKEN: $CI_JOB_TOKEN", `export GOPRIVATE="$CI_SERVER_HOST/$CI_PROJECT_NAMESPACE"`} {
				if !strings.Contains(script, says) {
					t.Errorf("the release job doesn't say %q:\n%s", says, script)
				}
			}
			// A top-level image is GitLab's default image, no job: the job is
			// build-image.
			_, hasImage := doc["build-image"]
			if hasImage != c.image || slices.Contains(release.Needs, "build-image") != c.image {
				t.Errorf("image job %v, release needs %v; want an image job: %v", hasImage, release.Needs, c.image)
			}
			if c.image != strings.Contains(script, `IMG="$CI_REGISTRY_IMAGE@$DIGEST"`) {
				t.Errorf("make dist names the image %v, want %v:\n%s", !c.image, c.image, script)
			}
			if c.image && !strings.Contains(strings.Join(doc["build-image"].Script, "\n"), "--push") {
				t.Errorf("the image job doesn't push the image to the project's registry")
			}
		})
	}
}

// TestCatalogPinsCarryTheirGitLabCI296 checks that templates/versions.txt
// pins each entry #296 gave GitLab CI's files at the version that brought
// them, or later: the seed tags only the versions it lists.
func TestCatalogPinsCarryTheirGitLabCI296(t *testing.T) {
	versions, err := os.ReadFile(filepath.Join(templatesDir, "versions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for name, since := range gitlabSince {
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + ` v(\d+)\.(\d+)\.(\d+)$`).FindStringSubmatch(string(versions))
		if m == nil {
			t.Errorf("templates/versions.txt pins no %s", name)
			continue
		}
		var v [3]int
		for i := range v {
			v[i], _ = strconv.Atoi(m[i+1])
		}
		if slices.Compare(v[:], since[:]) < 0 {
			t.Errorf("templates/versions.txt pins %s v%d.%d.%d; its GitLab CI files need v%d.%d.%d or later (#296)",
				name, v[0], v[1], v[2], since[0], since[1], since[2])
		}
	}
	// Every template that keeps GitLab CI's files is in the list.
	entries, err := os.ReadDir(templatesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(templatesDir, e.Name(), ciDir, model.CIGitLabCI)); err == nil {
			if _, ok := gitlabSince[e.Name()]; !ok {
				t.Errorf("%s keeps GitLab CI's files and names no version that brought them", e.Name())
			}
		}
	}
}

// gitlabSince is each template that keeps GitLab CI's files, with the
// version that brought them (#296).
var gitlabSince = map[string][3]int{
	"aws-standard":               {1, 27, 0},
	"factory-self":               {1, 2, 0},
	model.DeploymentGiteaRelease: {1, 11, 0},
	"go-operator-standard":       {1, 9, 0},
	"go-standard":                {1, 9, 0},
	"hello-html":                 {1, 3, 0},
	"hello-standard":             {1, 4, 0},
	"k8s-manifests":              {1, 11, 0},
	"python-standard":            {1, 12, 0},
	"ts-standard":                {1, 12, 0},
}

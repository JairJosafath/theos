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
	"errors"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

func giteaActions(t *testing.T) model.CI {
	t.Helper()
	ci, err := model.CIByName(model.CIGiteaActions)
	if err != nil {
		t.Fatal(err)
	}
	return ci
}

// otherCI stands in for a CI system no template supports.
var otherCI = model.CI{Name: "otherCI", CheckContexts: []string{"check"}, ProtectedPaths: []string{".other-ci.yml"}}

// todaysLayout moves a layer's Gitea Actions files back to the root, where
// they were before templates kept them under .thopus/ci/giteaActions/, and
// leaves out the files of the CI systems templates had none for then.
func todaysLayout(layer Layer) Layer {
	files := Tree{}
	for p, f := range layer.Files {
		if rest, ok := strings.CutPrefix(p, ciDir+model.CIGiteaActions+"/"); ok {
			p = rest
		} else if rest, ok := strings.CutPrefix(p, ciDir); ok && strings.Contains(rest, "/") {
			continue
		}
		files[p] = f
	}
	layer.Files = files
	return layer
}

// ciSystemsOf names the CI systems a layer keeps files for, sorted.
func ciSystemsOf(layer Layer) []string {
	var names []string
	for _, p := range layer.Files.Paths() {
		rest, ok := strings.CutPrefix(p, ciDir)
		name, _, inFolder := strings.Cut(rest, "/")
		if ok && inFolder && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func keepsCIFiles(l Layer) bool {
	return slices.ContainsFunc(l.Files.Paths(), func(p string) bool { return strings.HasPrefix(p, ciDir) })
}

// TestTemplatesRenderTheirCIFilesForGiteaActions renders every combo, so
// every Standard and gitea-release, for Gitea Actions: the files are today's,
// the CI files among them at the root, and every template that keeps CI files
// writes a workflow under .gitea/workflows/.
func TestTemplatesRenderTheirCIFilesForGiteaActions(t *testing.T) {
	for _, c := range templateCombos {
		t.Run(c.name, func(t *testing.T) {
			in, layers := loadCombo(t, c.typ, c.layers, "")
			got, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			today := make([]Layer, 0, len(layers))
			for _, l := range layers {
				today = append(today, todaysLayout(l))
			}
			want, err := Build(in, today, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Files, want.Files) {
				t.Errorf("paths = %v, want today's %v", got.Files.Paths(), want.Files.Paths())
			}
			for _, l := range layers {
				if !keepsCIFiles(l) {
					continue
				}
				files, err := RenderLayer(in, l)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.ContainsFunc(files.Paths(), func(p string) bool {
					return strings.HasPrefix(p, ".gitea/workflows/")
				}) {
					t.Errorf("%s writes no workflow under .gitea/workflows/: %v", l.Name, files.Paths())
				}
				if slices.ContainsFunc(files.Paths(), func(p string) bool { return strings.HasPrefix(p, metaDir) }) {
					t.Errorf("%s writes under %s: %v", l.Name, metaDir, files.Paths())
				}
			}
		})
	}
}

// TestTemplatesRefuseACISystemTheyDontSupport renders every combo for a CI
// system no template has files for: the first layer with CI files fails it.
func TestTemplatesRefuseACISystemTheyDontSupport(t *testing.T) {
	for _, c := range templateCombos {
		t.Run(c.name, func(t *testing.T) {
			in, layers := loadCombo(t, c.typ, c.layers, "")
			in.CI = otherCI
			var first string
			var supported []string
			for _, l := range layers {
				if keepsCIFiles(l) {
					first, supported = l.Name, ciSystemsOf(l)
					break
				}
			}
			_, err := Build(in, layers, Options{})
			if first == "" {
				if err != nil {
					t.Fatalf("Build() = %v, want no error: no layer keeps CI files", err)
				}
				return
			}
			unsupported, ok := errors.AsType[*UnsupportedCIError](err)
			if !ok {
				t.Fatalf("Build() = %v, want an UnsupportedCIError", err)
			}
			want := &UnsupportedCIError{Layer: first, CI: "otherCI", Supported: supported}
			if !reflect.DeepEqual(unsupported, want) {
				t.Errorf("Build() = %+v, want %+v", unsupported, want)
			}
		})
	}
}

// TestTemplatesKeepingCIFiles names the templates that keep CI files, so one
// that writes a CI system's files outside .thopus/ci/ can't go unnoticed.
func TestTemplatesKeepingCIFiles(t *testing.T) {
	want := []string{"aws-standard", "factory-self", "gitea-release", "go-operator-standard", "go-standard", "hello-html",
		"hello-standard", "k8s-manifests", "python-standard", "ts-standard"}
	var got []string
	for _, c := range templateCombos {
		_, layers := loadCombo(t, c.typ, c.layers, "")
		for _, l := range layers {
			for _, p := range l.Files.Paths() {
				if strings.HasPrefix(p, ".gitea/") || strings.HasPrefix(p, ".github/") ||
					strings.HasPrefix(p, ".gitlab/") || p == ".gitlab-ci.yml" {
					t.Errorf("%s keeps %s outside %s", l.Name, p, ciDir)
				}
			}
			if keepsCIFiles(l) && !slices.Contains(got, l.Name) {
				got = append(got, l.Name)
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("templates keeping CI files = %v, want %v", got, want)
	}
}

func TestRenderLayerCI(t *testing.T) {
	gitea := giteaActions(t)
	files := tree(
		"Makefile", "check:",
		ciDir+"giteaActions/.gitea/workflows/check.yaml.tmpl", "name: {{ .CI.Name }} for {{ .Container }}",
		ciDir+"otherCI/.other-ci.yml", "check:",
		metaDir+"README.md", "about",
	)
	tests := []struct {
		name    string
		ci      model.CI
		files   Tree
		want    Tree
		wantErr string
	}{
		{name: "gitea actions renders its folder at the root", ci: gitea, files: files, want: tree(
			"Makefile", "check:",
			".gitea/workflows/check.yaml", "name: giteaActions for orders-api",
		)},
		{name: "another CI system renders its own folder only", ci: otherCI, files: files, want: tree(
			"Makefile", "check:",
			".other-ci.yml", "check:",
		)},
		{name: "a layer without CI files works with any CI system", ci: otherCI,
			files: tree("main.go", "package main"), want: tree("main.go", "package main")},
		{name: "a CI system without a folder is refused", ci: model.CI{Name: "jenkins"}, files: files,
			wantErr: "std doesn't support jenkins; it supports giteaActions, otherCI"},
		{name: "no CI system is refused by a layer with CI files", files: files,
			wantErr: "std doesn't support no CI system; it supports giteaActions, otherCI"},
		{name: "a file beside the CI folders names no CI system", ci: otherCI,
			files: tree("main.go", "package main", ciDir+"README.md", "about"), want: tree("main.go", "package main")},
		{name: "CI files can't write the template's own folder", ci: gitea,
			files:   tree(ciDir+"giteaActions/.thopus/x", "y"),
			wantErr: "std: .thopus/ci/giteaActions/.thopus/x: CI files can't write .thopus/"},
		{name: "#296 no layer writes GitLab CI's entry file, the scaffold's", ci: model.CI{Name: model.CIGitLabCI,
			ProtectedPaths: []string{".gitlab/", ".gitlab-ci.yml"}, Entry: ".gitlab-ci.yml"},
			files:   tree(ciDir+"gitlabCI/.gitlab-ci.yml", "check:"),
			wantErr: "std and the operator both write .gitlab-ci.yml"},
		{name: "a CI file and a root file on one path conflict", ci: gitea,
			files:   tree("Makefile", "a", ciDir+"giteaActions/Makefile", "b"),
			wantErr: "std and std both write Makefile"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := ordersAPI
			in.CI = tt.ci
			got, err := RenderLayer(in, Layer{Side: model.SideStandard, Name: "std", Ref: "v1", Files: tt.files})
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("RenderLayer() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !maps.EqualFunc(got, tt.want, func(a, b File) bool { return string(a.Data) == string(b.Data) }) {
				t.Errorf("RenderLayer() = %v, want %v", got.Paths(), tt.want.Paths())
			}
		})
	}
}

// standardsWithCI are the Standards that keep CI files for every CI system
// the factory knows (#78). factory-self joined them with v1.1.0 (#300): the
// factory's own home on GitHub still adopts its repository and names the
// checks of its own workflows (spec.checkContexts), but a Container that
// picks the catalog entry on GitHub no longer ends in UnsupportedCIError.
var standardsWithCI = []string{"aws-standard", "factory-self", "go-operator-standard", "go-standard",
	"hello-standard", "python-standard", "ts-standard"}

// namedWorkflow is what a CI system reads of a workflow to name its checks.
type namedWorkflow struct {
	Name string `yaml:"name"`
	Jobs map[string]struct {
		Name  string `yaml:"name"`
		Steps []struct {
			Uses string `yaml:"uses"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// reportedContexts are the contexts a workflow's jobs report under on a
// pull request: the job's own name on GitHub Actions, and
// "<workflow> / <job> (<event>)" where a context names all three.
func reportedContexts(ci model.CI, w namedWorkflow) []string {
	var contexts []string
	for id, job := range w.Jobs {
		name := job.Name
		if name == "" {
			name = id
		}
		if ci.Name == model.CIGitHubActions {
			contexts = append(contexts, name)
		} else {
			contexts = append(contexts, w.Name+" / "+name+" (pull_request)")
		}
	}
	slices.Sort(contexts)
	return contexts
}

// gitlabKeywords are the top-level keys of a GitLab CI file that are no job.
var gitlabKeywords = []string{"default", "include", "stages", "variables", "workflow", "image", "services",
	"cache", "before_script", "after_script"}

// gitlabJobs are the names of the jobs a GitLab CI file at p defines, the
// contexts GitLab reports their statuses under (#296): every top-level key
// but the keywords and hidden ones, each with a script. A GitLab file reads
// no Actions expression.
func gitlabJobs(t *testing.T, p string, data []byte) []string {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	if strings.Contains(string(data), "${{") {
		t.Errorf("%s holds an Actions expression, which GitLab CI doesn't read", p)
	}
	var jobs []string
	for key, value := range doc {
		if slices.Contains(gitlabKeywords, key) || strings.HasPrefix(key, ".") {
			continue
		}
		job, ok := value.(map[string]any)
		if _, script := job["script"]; !ok || !script {
			t.Errorf("%s: %s is no job with a script", p, key)
			continue
		}
		jobs = append(jobs, key)
	}
	slices.Sort(jobs)
	return jobs
}

// pinnedAction is an action named by a commit, never by a tag or a branch.
var pinnedAction = regexp.MustCompile(`^[\w.-]+/[\w./-]+@[0-9a-f]{40}$`)

// TestStandardsRenderForEveryCISystem covers #78: every Standard renders
// for both CI systems, with either choice of checks. Each time it writes a
// workflow where that system reads them, whose jobs all report a context
// the system's row requires, and nothing outside the paths the row keeps
// from agents.
func TestStandardsRenderForEveryCISystem(t *testing.T) {
	systems := model.CINames()
	if len(systems) < 2 {
		t.Fatalf("the factory knows the CI systems %v, want more than one", systems)
	}
	// Every Standard under templates/ that keeps CI files is in the list.
	for _, c := range templateCombos {
		_, layers := loadCombo(t, c.typ, c.layers, "")
		for i, l := range layers {
			if c.layers[i].Side == model.SideStandard && keepsCIFiles(l) && !slices.Contains(standardsWithCI, l.Name) {
				t.Errorf("the Standard %s keeps CI files and is not rendered for every CI system here", l.Name)
			}
		}
	}
	for _, standard := range standardsWithCI {
		typ, sides := standardCombo(t, standard)
		for _, system := range systems {
			for _, checks := range []string{model.ChecksEveryChange, model.ChecksBeforeRelease} {
				t.Run(standard+" on "+system+" with "+checks, func(t *testing.T) {
					in, layers := loadCombo(t, typ, sides, checks)
					ci, err := model.CIByName(system)
					if err != nil {
						t.Fatal(err)
					}
					in.CI = ci
					layer := layers[slices.IndexFunc(layers, func(l Layer) bool { return l.Name == standard })]
					if got := ciSystemsOf(layer); !slices.Equal(got, systems) {
						t.Fatalf("%s keeps CI files for %v, want %v", standard, got, systems)
					}
					testStandardCI(t, in, layer)
				})
			}
		}
	}
}

func testStandardCI(t *testing.T, in Input, layer Layer) {
	t.Helper()
	files, err := RenderLayer(in, layer)
	if err != nil {
		t.Fatal(err)
	}
	workflows := 0
	for _, p := range files.Paths() {
		if strings.HasPrefix(p, metaDir) {
			t.Errorf("%s is written under %s", p, metaDir)
		}
		// Its guides and ignore lists name this system's folder, no other's.
		for _, name := range model.CINames() {
			if other, _ := model.CIByName(name); name != in.CI.Name && strings.Contains(string(files[p].Data), other.Dir()) {
				t.Errorf("%s names %s, the folder of %s, in a repository on %s", p, other.Dir(), name, in.CI.Name)
			}
		}
		// What only this CI system's folder writes is the system's own, and
		// no agent may change it.
		if _, shared := todaysLayout(layer).Files[p]; !shared && !fromTemplate(layer, p) {
			if !slices.ContainsFunc(in.CI.ProtectedPaths, func(dir string) bool { return strings.HasPrefix(p, dir) }) {
				t.Errorf("%s comes from %s%s/ and is outside %v, which agents may change", p, ciDir, in.CI.Name,
					in.CI.ProtectedPaths)
			}
		}
		if !slices.ContainsFunc(in.CI.ProtectedPaths, func(dir string) bool {
			return strings.HasPrefix(p, dir+"workflows/")
		}) {
			continue
		}
		workflows++
		data := string(files[p].Data)
		var w namedWorkflow
		var contexts []string
		if in.CI.Name == model.CIGitLabCI {
			contexts = gitlabJobs(t, p, files[p].Data)
		} else {
			if err := yaml.Unmarshal(files[p].Data, &w); err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			contexts = reportedContexts(in.CI, w)
		}
		if len(contexts) == 0 {
			t.Errorf("%s has no job", p)
		}
		for _, context := range contexts {
			if len(model.RequiredChecks(in.CI.CheckContexts, map[string]string{context: "success"})) == 0 {
				t.Errorf("%s reports %q, which matches none of %v: main would never merge", p, context,
					in.CI.CheckContexts)
			}
		}
		// Each system's files speak its own language.
		for _, name := range model.CINames() {
			if other, _ := model.CIByName(name); name != in.CI.Name && strings.Contains(data, "{{ "+expressionContext(other)) {
				t.Errorf("%s reads %s expressions, which are %s's", p, expressionContext(other), name)
			}
		}
		for _, job := range w.Jobs {
			for _, step := range job.Steps {
				if step.Uses != "" && !pinnedAction.MatchString(step.Uses) {
					t.Errorf("%s uses %q, which is no action pinned to a commit", p, step.Uses)
				}
			}
		}
	}
	if workflows == 0 {
		t.Errorf("%s writes no workflow under %v for %s: %v", layer.Name, in.CI.ProtectedPaths, in.CI.Name, files.Paths())
	}
}

// expressionContext is what a CI system's expressions read a run from,
// named as its folder is: the system that reads .github/ says github.*.
func expressionContext(ci model.CI) string {
	return strings.Trim(ci.ProtectedPaths[0], "./") + "."
}

// fromTemplate says whether a rendered path comes from a file of the layer
// outside its CI folders, a template (.tmpl) or not.
func fromTemplate(layer Layer, p string) bool {
	for _, name := range []string{p, p + ".tmpl"} {
		if _, ok := layer.Files[name]; ok {
			return true
		}
	}
	return false
}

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
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// toolchainVersions reads the versions the Go toolchain image is built with
// (hack/toolchain-go/Dockerfile): the image CI, agents and the devcontainers
// run, and so the versions the Go Standards are cut with.
func toolchainVersions(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("../../hack/toolchain-go/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{}
	for tool, re := range map[string]*regexp.Regexp{
		"Go":            regexp.MustCompile(`(?m)^FROM golang:(\d+\.\d+\.\d+)-`),
		"Node":          regexp.MustCompile(`(?m)^ARG NODE_VERSION=(\d+\.\d+\.\d+)$`),
		"golangci-lint": regexp.MustCompile(`(?m)^ARG GOLANGCI_LINT_VERSION=(\d+\.\d+\.\d+)$`),
		"uv":            regexp.MustCompile(`(?m)^ARG UV_IMAGE=ghcr\.io/astral-sh/uv:(\d+\.\d+\.\d+)@`),
	} {
		m := re.FindSubmatch(data)
		if m == nil {
			t.Fatalf("hack/toolchain-go/Dockerfile: no %s version (%s)", tool, re)
		}
		versions[tool] = string(m[1])
	}
	return versions
}

// majorMinor returns "1.26" for "1.26.11".
func majorMinor(v string) string {
	parts := strings.SplitN(v, ".", 3)
	return parts[0] + "." + parts[1]
}

// major returns "24" for "24.21.0".
func major(v string) string {
	return strings.SplitN(v, ".", 2)[0]
}

// TestGoStandardsNameOneSetOfToolVersions278 pins #278: the Go Standards'
// AGENTS.md has a Tools section naming the toolchain image's Go, Node,
// golangci-lint and uv, and every other file that names one of them agrees:
// .golangci.yml, go.mod, the README, package.json, the devcontainer, the
// Standard's SOURCES.md and the golangci-lint this repository's Makefile
// renders the templates' checks with.
func TestGoStandardsNameOneSetOfToolVersions278(t *testing.T) {
	want := toolchainVersions(t)

	makefile, err := os.ReadFile("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(makefile), "\nGOLANGCI_LINT_VERSION ?= v"+want["golangci-lint"]+"\n") {
		t.Errorf("Makefile: GOLANGCI_LINT_VERSION is not v%s, the toolchain image's: test-templates would lint "+
			"the renders with another golangci-lint than their CI", want["golangci-lint"])
	}

	row := regexp.MustCompile(`(?m)^\| (Go|Node|golangci-lint|uv) +\| ([^ |]+) +\|`)
	engines := regexp.MustCompile(`^>=(\d+)$`)
	for _, c := range []struct {
		name      string
		typ       string
		framework string
		standard  string
		goMod     string
		node      bool // the Framework has a package.json
	}{
		{"go cli", "cli", "go-cli", "go-standard", "go.mod", false},
		{"aws lambda function in go", model.TypeFunction, "aws-lambda-go", "aws-standard", "src/go.mod", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, r := renderCombo(t, c.typ, []side{{model.SideFramework, c.framework}, {model.SideStandard, c.standard}})
			file := func(path string) string {
				t.Helper()
				f, ok := r.Files[path]
				if !ok {
					t.Fatalf("%s + %s writes no %s", c.framework, c.standard, path)
				}
				return string(f.Data)
			}

			agents := file("AGENTS.md")
			if !strings.Contains(agents, "\n## Tools\n") {
				t.Fatalf("AGENTS.md has no Tools section")
			}
			got := map[string]string{}
			for _, m := range row.FindAllStringSubmatch(agents, -1) {
				got[m[1]] = m[2]
			}
			for tool, v := range want {
				if got[tool] != v {
					t.Errorf("AGENTS.md's Tools name %s %q, want %q, the toolchain image's", tool, got[tool], v)
				}
			}

			lint := "golangci-lint v" + majorMinor(want["golangci-lint"])
			if !strings.Contains(file(".golangci.yml"), lint) {
				t.Errorf(".golangci.yml does not say it is for %s", lint)
			}
			goLine := "\ngo " + majorMinor(want["Go"]) + ".0\n"
			if !strings.Contains(file(c.goMod), goLine) {
				t.Errorf("%s has no %q", c.goMod, strings.TrimSpace(goLine))
			}
			readme := file("README.md")
			if !strings.Contains(readme, "Go "+majorMinor(want["Go"])) {
				t.Errorf("README.md does not name Go %s", majorMinor(want["Go"]))
			}
			if !strings.Contains(file("docs/style/SOURCES.md"), "**v"+want["golangci-lint"]+"**") {
				t.Errorf("docs/style/SOURCES.md does not name golangci-lint v%s", want["golangci-lint"])
			}

			dc, err := os.ReadFile(templatesDir + "/" + c.framework + "/.thopus/devcontainer.json")
			if err != nil {
				t.Fatal(err)
			}
			var devcontainer struct {
				Image string `json:"image"`
			}
			if err := json.Unmarshal(dc, &devcontainer); err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(devcontainer.Image, "/go:"+majorMinor(want["Go"])) {
				t.Errorf("devcontainer image %q is not the Go %s toolchain image", devcontainer.Image, majorMinor(want["Go"]))
			}

			if !c.node {
				return
			}
			if !strings.Contains(readme, "Node "+major(want["Node"])) {
				t.Errorf("README.md does not name Node %s", major(want["Node"]))
			}
			if !strings.Contains(readme, "golangci-lint "+majorMinor(want["golangci-lint"])) {
				t.Errorf("README.md does not name golangci-lint %s", majorMinor(want["golangci-lint"]))
			}
			var pkg struct {
				Engines struct {
					Node string `json:"node"`
				} `json:"engines"`
			}
			if err := json.Unmarshal([]byte(file("package.json")), &pkg); err != nil {
				t.Fatal(err)
			}
			if m := engines.FindStringSubmatch(pkg.Engines.Node); m == nil || m[1] != major(want["Node"]) {
				t.Errorf("package.json engines.node = %q, want >=%s", pkg.Engines.Node, major(want["Node"]))
			}
		})
	}
}

// TestGoStandardKeepsFakeSecretsApart279 pins #279: intentional fake secrets
// live in *_fakesecrets.go and *_fakesecrets_test.go, where the Go Standards'
// .golangci.yml turns off gosec's G101 alone, and nowhere else; the digest
// names the files for secret scanners and says when nilerr may be silenced;
// the implementer runs make check-light before each commit and make check
// before each push.
func TestGoStandardKeepsFakeSecretsApart279(t *testing.T) {
	for _, c := range []struct {
		name      string
		typ       string
		framework string
		standard  string
	}{
		{"go cli", "cli", "go-cli", "go-standard"},
		{"aws lambda function in go", model.TypeFunction, "aws-lambda-go", "aws-standard"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, r := renderCombo(t, c.typ, []side{{model.SideFramework, c.framework}, {model.SideStandard, c.standard}})
			file := func(path string) string {
				t.Helper()
				f, ok := r.Files[path]
				if !ok {
					t.Fatalf("%s + %s writes no %s", c.framework, c.standard, path)
				}
				return string(f.Data)
			}

			var cfg struct {
				Linters struct {
					Exclusions struct {
						Rules []struct {
							Path    string   `yaml:"path"`
							Linters []string `yaml:"linters"`
							Text    string   `yaml:"text"`
						} `yaml:"rules"`
					} `yaml:"exclusions"`
				} `yaml:"linters"`
			}
			if err := yaml.Unmarshal([]byte(file(".golangci.yml")), &cfg); err != nil {
				t.Fatalf(".golangci.yml: %v", err)
			}
			var found int
			for _, rule := range cfg.Linters.Exclusions.Rules {
				if !strings.Contains(rule.Text, "G101") && !slices.Contains(rule.Linters, "gosec") {
					continue
				}
				found++
				if rule.Text != "G101" || !slices.Equal(rule.Linters, []string{"gosec"}) {
					t.Errorf("the fake secrets' rule excludes %v %q, want gosec's G101 alone", rule.Linters, rule.Text)
				}
				re, err := regexp.Compile(rule.Path)
				if err != nil {
					t.Fatalf("the fake secrets' path %q: %v", rule.Path, err)
				}
				for path, want := range map[string]bool{
					"internal/canary/tokens_fakesecrets.go":      true,
					"internal/canary/tokens_fakesecrets_test.go": true,
					"tokens_fakesecrets_test.go":                 true,
					"internal/canary/tokens.go":                  false,
					"internal/canary/tokens_test.go":             false,
					"internal/fakesecrets/tokens.go":             false,
					"tokens_fakesecrets.go.orig":                 false,
				} {
					if got := re.MatchString(path); got != want {
						t.Errorf("the fake secrets' path %q matches %s = %v, want %v", rule.Path, path, got, want)
					}
				}
			}
			if found != 1 {
				t.Errorf(".golangci.yml has %d exclusions for gosec, want the one for *_fakesecrets.go", found)
			}

			digest := file("docs/style/go.md")
			for _, want := range []string{
				"`*_fakesecrets.go`", "`*_fakesecrets_test.go`", ".gitguardian.yaml", ".gitleaks.toml",
				"//nolint:nilerr // <protocol> reports this failure",
			} {
				if !strings.Contains(digest, want) {
					t.Errorf("docs/style/go.md does not say %s", want)
				}
			}
		})
	}

	_, r := renderCombo(t, "cli", []side{{model.SideFramework, "go-cli"}, {model.SideStandard, "go-standard"}})
	for path, wants := range map[string][]string{
		"AGENTS.md":                  {"`make check` must pass before every push", "Before each commit, run `make check-light`"},
		"docs/agents/implementer.md": {"`make check-light` green before every commit, `make check` before every\n  push."},
	} {
		for _, want := range wants {
			if !strings.Contains(string(r.Files[path].Data), want) {
				t.Errorf("go-standard's %s does not say %q", path, want)
			}
		}
	}
}

// goLintLimits is the part of a .golangci.yml the readability limits live in.
type goLintLimits struct {
	Linters struct {
		Enable   []string `yaml:"enable"`
		Settings struct {
			Cyclop struct {
				MaxComplexity int `yaml:"max-complexity"`
			} `yaml:"cyclop"`
			Gocognit struct {
				MinComplexity int `yaml:"min-complexity"`
			} `yaml:"gocognit"`
			Nestif struct {
				MinComplexity int `yaml:"min-complexity"`
			} `yaml:"nestif"`
			Maintidx struct {
				Under int `yaml:"under"`
			} `yaml:"maintidx"`
			Funlen struct {
				Lines          int  `yaml:"lines"`
				Statements     int  `yaml:"statements"`
				IgnoreComments bool `yaml:"ignore-comments"`
			} `yaml:"funlen"`
			Lll struct {
				LineLength int `yaml:"line-length"`
			} `yaml:"lll"`
			Revive struct {
				Rules []struct {
					Name      string `yaml:"name"`
					Arguments []any  `yaml:"arguments"`
				} `yaml:"rules"`
			} `yaml:"revive"`
		} `yaml:"settings"`
		Exclusions struct {
			Rules []struct {
				Path    string   `yaml:"path"`
				Linters []string `yaml:"linters"`
			} `yaml:"rules"`
		} `yaml:"exclusions"`
	} `yaml:"linters"`
}

// TestGoStandardLimitsComplexityAndSize262 pins #262: go-standard's lint
// keeps agent-written Go readable, with few paths, short functions, shallow
// nesting, short lines and files of at most 300 lines of code, and the digest
// says so and that a limit is never raised in a task. aws-standard copies
// both files (TestAWSStandardKeepsGoStandardsFilesForGo).
func TestGoStandardLimitsComplexityAndSize262(t *testing.T) {
	_, r := renderCombo(t, "cli", []side{{model.SideFramework, "go-cli"}, {model.SideStandard, "go-standard"}})
	var cfg goLintLimits
	if err := yaml.Unmarshal(r.Files[".golangci.yml"].Data, &cfg); err != nil {
		t.Fatalf("go-standard's .golangci.yml: %v", err)
	}
	for _, linter := range []string{"cyclop", "funlen", "gocognit", "lll", "maintidx", "nestif", "revive"} {
		if !slices.Contains(cfg.Linters.Enable, linter) {
			t.Errorf("go-standard does not enable %s", linter)
		}
	}
	s := cfg.Linters.Settings
	for name, c := range map[string]struct{ got, want int }{
		"cyclop max-complexity":   {s.Cyclop.MaxComplexity, 10},
		"gocognit min-complexity": {s.Gocognit.MinComplexity, 15},
		"nestif min-complexity":   {s.Nestif.MinComplexity, 4},
		"maintidx under":          {s.Maintidx.Under, 20},
		"funlen lines":            {s.Funlen.Lines, 60},
		"funlen statements":       {s.Funlen.Statements, 40},
		"lll line-length":         {s.Lll.LineLength, 120},
	} {
		if c.got != c.want {
			t.Errorf("go-standard's %s is %d, want %d", name, c.got, c.want)
		}
	}
	if !s.Funlen.IgnoreComments {
		t.Error("go-standard's funlen counts comments")
	}

	rules := map[string]string{}
	for _, rule := range s.Revive.Rules {
		args, err := yaml.Marshal(rule.Arguments)
		if err != nil {
			t.Fatal(err)
		}
		rules[rule.Name] = strings.Join(strings.Fields(string(args)), " ")
	}
	for rule, want := range map[string]string{
		"argument-limit":        "- 5",
		"function-result-limit": "- 3",
		"file-length-limit":     "- max: 300 skipBlankLines: true skipComments: true",
	} {
		if got, ok := rules[rule]; !ok || got != want {
			t.Errorf("go-standard's revive %s has arguments %q, want %q", rule, got, want)
		}
	}

	var testsExempt bool
	for _, rule := range cfg.Linters.Exclusions.Rules {
		if slices.Contains(rule.Linters, "funlen") {
			testsExempt = rule.Path == `_test\.go$` && slices.Equal(rule.Linters, []string{"funlen"})
		}
	}
	if !testsExempt {
		t.Error("go-standard does not exempt _test.go files from funlen alone")
	}

	digest := string(r.Files["docs/style/go.md"].Data)
	i := strings.Index(digest, "\n## Functions and declarations\n")
	j := strings.Index(digest, "\n## Global state")
	if i < 0 || j < i {
		t.Fatal("docs/style/go.md has no Functions and declarations section")
	}
	section := digest[i:j]
	for _, want := range []string{
		"funlen", "cyclop", "gocognit", "nestif", "maintidx", "lll",
		"file-length-limit", "argument-limit", "function-result-limit",
		"A limit is never raised",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("docs/style/go.md's Functions and declarations does not name %s", want)
		}
	}
}

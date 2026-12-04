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

package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/moby/patternmatcher"
	"github.com/moby/patternmatcher/ignorefile"
)

// goBuild finds a go build command in a Dockerfile, after its line
// continuations are joined.
var goBuild = regexp.MustCompile(`\bgo build\b([^;&|\n]*)`)

// TestDockerContextHasEmbeddedFiles fails when a Dockerfile's ignore file
// drops a file a //go:embed directive of the packages it builds needs: such a
// file is missing from the image build while go build outside Docker still
// passes. It checks every Dockerfile that builds this module (it copies
// go.mod) from the repository root, against its Dockerfile.dockerignore or
// else the root .dockerignore, and matches with the library Docker itself uses.
func TestDockerContextHasEmbeddedFiles(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	var dockerfiles []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", ".dev", "bin", "node_modules", "templates", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "Dockerfile" {
			dockerfiles = append(dockerfiles, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	checked := map[string]bool{}
	embedded := 0
	for _, dockerfile := range dockerfiles {
		rel, _ := filepath.Rel(root, dockerfile)
		data, err := os.ReadFile(dockerfile)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(data), "\\\n", " ")
		if !regexp.MustCompile(`(?m)^COPY go\.mod\b`).MatchString(text) {
			continue
		}
		// Each go build is listed on its own: one go list can't mix a file
		// (cmd/main.go) with a package (./cmd/model-proxy).
		var builds [][]string
		for _, m := range goBuild.FindAllStringSubmatch(text, -1) {
			if targets := buildTargets(m[1]); len(targets) > 0 {
				builds = append(builds, targets)
			}
		}
		if len(builds) == 0 {
			continue
		}
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			ignore := dockerfile + ".dockerignore"
			if _, err := os.Stat(ignore); err != nil {
				ignore = filepath.Join(root, ".dockerignore")
			}
			ignoreRel, _ := filepath.Rel(root, ignore)
			pm := readIgnore(t, ignore)
			for _, targets := range builds {
				for _, file := range embedFiles(t, root, targets) {
					embedded++
					excluded, err := pm.MatchesOrParentMatches(file)
					if err != nil {
						t.Fatal(err)
					}
					if excluded {
						t.Errorf("%s is embedded (//go:embed) in %s but %s leaves it out of the image build; re-include it there",
							file, strings.Join(targets, " "), filepath.ToSlash(ignoreRel))
					}
				}
			}
		})
		checked[filepath.ToSlash(rel)] = true
	}
	if embedded == 0 {
		t.Fatal("go list found no embedded files; the test no longer sees the //go:embed directives")
	}
	for _, want := range []string{"Dockerfile", "ui/Dockerfile", "hack/agent/Dockerfile", "hack/session/Dockerfile"} {
		if !checked[want] {
			t.Errorf("%s was not checked; the test no longer finds its go build", want)
		}
	}
}

// buildTargets returns the packages or files a go build command line names,
// skipping its flags and their values.
func buildTargets(args string) []string {
	var targets []string
	fields := strings.Fields(args)
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		switch {
		case f == "-o" || f == "-tags" || f == "-ldflags" || f == "-gcflags":
			i++
		case strings.HasPrefix(f, "-"):
		default:
			if !strings.HasPrefix(f, "./") && !strings.HasSuffix(f, ".go") {
				f = "./" + f
			}
			targets = append(targets, f)
		}
	}
	return targets
}

func readIgnore(t *testing.T, path string) *patternmatcher.PatternMatcher {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	patterns, err := ignorefile.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	pm, err := patternmatcher.New(patterns)
	if err != nil {
		t.Fatal(err)
	}
	return pm
}

// embedFiles returns the files, relative to root, that the //go:embed
// directives of this module's packages the targets compile embed.
func embedFiles(t *testing.T, root string, targets []string) []string {
	t.Helper()
	args := append([]string{"list", "-deps",
		"-f", "{{if .Module}}{{if .Module.Main}}{{.Dir}}{{range .EmbedFiles}}\t{{.}}{{end}}{{end}}{{end}}"}, targets...)
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %v: %v", targets, err)
	}
	var files []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Split(line, "\t")
		for _, file := range fields[1:] {
			rel, err := filepath.Rel(root, filepath.Join(fields[0], file))
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	return files
}

// TestDockerContextHasCopiedFiles fails when a Dockerfile built from the
// repository root COPYs a file its ignore file leaves out of the build
// context, which only an image build would otherwise find: the agent image's
// harness lockfile (hack/agent/harnesses, Scorecard alerts 43 and 44) is one.
// It checks the root Dockerfile and every Dockerfile with an ignore file of
// its own, NAME.dockerignore, which Docker reads only for a build from the
// root with -f; a source that is a folder or a pattern is left out.
func TestDockerContextHasCopiedFiles(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	ignores, err := filepath.Glob(filepath.Join(root, "*", "*", "*.dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	more, err := filepath.Glob(filepath.Join(root, "*", "*.dockerignore"))
	if err != nil {
		t.Fatal(err)
	}
	pairs := map[string]string{filepath.Join(root, "Dockerfile"): filepath.Join(root, ".dockerignore")}
	for _, ignore := range append(ignores, more...) {
		if filepath.Base(ignore) == ".dockerignore" {
			continue // a folder's own context, not a root build's
		}
		pairs[strings.TrimSuffix(ignore, ".dockerignore")] = ignore
	}
	copied := 0
	for dockerfile, ignore := range pairs {
		data, err := os.ReadFile(dockerfile)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, dockerfile)
		pm := readIgnore(t, ignore)
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\\\n", " "), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 || !strings.EqualFold(fields[0], "COPY") {
				continue
			}
			var sources []string
			for _, f := range fields[1:] {
				if strings.HasPrefix(f, "--from") {
					sources = nil
					break
				}
				if !strings.HasPrefix(f, "--") {
					sources = append(sources, f)
				}
			}
			for _, src := range sources[:max(len(sources)-1, 0)] {
				info, err := os.Stat(filepath.Join(root, src))
				if err != nil || !info.Mode().IsRegular() {
					continue
				}
				copied++
				excluded, err := pm.MatchesOrParentMatches(src)
				if err != nil {
					t.Fatal(err)
				}
				if excluded {
					t.Errorf("%s copies %s but %s leaves it out of the build context; re-include it there",
						filepath.ToSlash(rel), src, filepath.Base(ignore))
				}
			}
		}
	}
	if copied == 0 {
		t.Fatal("no COPY of a file was checked; the test no longer reads the Dockerfiles")
	}
}

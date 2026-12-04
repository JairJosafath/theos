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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestEveryComboBuildsOnEveryCISystem300 covers #300: every combination of
// templates/ builds on every CI system the factory knows, so no catalog
// entry, and none `thopus init` writes, ends a Container in
// UnsupportedCIError. Before #300 hello-html, k8s-manifests, gitea-release
// and factory-self kept Gitea Actions' files alone. Every template that
// keeps CI files keeps them for every system, and a repository gets no file
// in another system's folder.
func TestEveryComboBuildsOnEveryCISystem300(t *testing.T) {
	systems := model.CINames()
	for _, c := range templateCombos {
		for _, system := range systems {
			t.Run(c.name+" on "+system, func(t *testing.T) {
				in, layers := loadCombo(t, c.typ, c.layers, "")
				ci, err := model.CIByName(system)
				if err != nil {
					t.Fatal(err)
				}
				in.CI = ci
				for _, l := range layers {
					if got := ciSystemsOf(l); keepsCIFiles(l) && !slices.Equal(got, systems) {
						t.Errorf("%s keeps CI files for %v, want %v", l.Name, got, systems)
					}
				}
				result, err := Build(in, layers, Options{})
				if unsupported, ok := errors.AsType[*UnsupportedCIError](err); ok {
					t.Fatalf("Build() = %v (#300)", unsupported)
				}
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range result.Files.Paths() {
					for _, name := range systems {
						if other, _ := model.CIByName(name); name != system && other.Dir() != "" &&
							strings.HasPrefix(p, other.Dir()) {
							t.Errorf("%s is in %s, the folder of %s, in a repository on %s", p, other.Dir(), name, system)
						}
					}
				}
			})
		}
	}
}

// workflowStep is a step of a GitHub workflow's job.
type workflowStep struct {
	Name string `yaml:"name"`
	Uses string `yaml:"uses"`
	Run  string `yaml:"run"`
}

// releaseWorkflow is what the tests read of a GitHub workflow.
type releaseWorkflow struct {
	On struct {
		Push struct {
			Branches []string `yaml:"branches"`
			Tags     []string `yaml:"tags"`
		} `yaml:"push"`
	} `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Name      string            `yaml:"name"`
		RunsOn    string            `yaml:"runs-on"`
		Container string            `yaml:"container"`
		Needs     string            `yaml:"needs"`
		Env       map[string]string `yaml:"env"`
		Steps     []workflowStep    `yaml:"steps"`
	} `yaml:"jobs"`
}

// runs is every script of a job, joined.
func (w releaseWorkflow) runs(job string) string {
	var b strings.Builder
	for _, s := range w.Jobs[job].Steps {
		b.WriteString(s.Run)
		b.WriteString("\n")
	}
	return b.String()
}

// TestCatalogEntriesShipGitHubActions300 covers #300: each of the four
// catalog entries that kept Gitea Actions' files alone renders its GitHub
// Actions workflow. The checks run make check under a job named check in
// the factory's toolchain image; the image and release workflows run on a
// version tag, build the image on the runner's Docker labelled with the
// repository, and attach to the tag's GitHub release through its API. Every
// action is pinned to a commit, no file reads Gitea's expressions, and the
// guides a release writes name .github/, not .gitea/.
func TestCatalogEntriesShipGitHubActions300(t *testing.T) {
	github, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	images := model.DefaultCIImages()
	for _, c := range []struct {
		name     string
		typ      string
		sides    []side
		workflow string
		// jobs are the workflow's jobs, by ID, each with the image it runs
		// in ("" for the runner itself) and what its scripts must say.
		jobs   map[string]string
		says   map[string][]string
		tagged bool
		guides []string
	}{
		{
			name: "hello-html", typ: "static-site",
			sides: []side{
				{model.SideFramework, "hello-html"},
				{model.SideStandard, "hello-html-standard"},
			},
			workflow: ".github/workflows/check.yaml",
			jobs:     map[string]string{"check": images.Base},
			says:     map[string][]string{"check": {"make check"}},
		},
		{
			name: "factory-self", typ: "operator",
			sides: []side{
				{model.SideFramework, "go-kubebuilder"},
				{model.SideStandard, "factory-self"},
			},
			workflow: ".github/workflows/check.yaml",
			jobs:     map[string]string{"check": images.Go},
			says:     map[string][]string{"check": {"make check"}},
		},
		{
			name: "k8s-manifests", typ: "service",
			sides: []side{
				{model.SideFramework, "python-fastapi"},
				{model.SideDeployment, "k8s-manifests"},
			},
			workflow: ".github/workflows/image.yaml",
			jobs:     map[string]string{"image": ""},
			says: map[string][]string{"image": {
				"docker buildx build", "--platform linux/amd64,linux/arm64",
				"generator=docker/buildkit-syft-scanner:1.9.0@sha256:", "type=provenance,mode=min",
				`org.opencontainers.image.source=$SOURCE`, `type=oci,dest=$archive`,
				`${REPOSITORY##*/}-$TAG.oci.tar`, "No Dockerfile at the root",
				`$API/releases/tags/$TAG`, `.upload_url`, `"$upload?name=$name"`,
			}},
			tagged: true,
			guides: []string{"deploy/k8s/README.md"},
		},
		{
			name: "gitea-release for a go cli", typ: "cli",
			sides: []side{
				{model.SideFramework, "go-cli"},
				{model.SideStandard, "go-standard"},
				{model.SideDeployment, "gitea-release"},
			},
			workflow: ".github/workflows/release.yaml",
			jobs:     map[string]string{"release": images.Go},
			says: map[string][]string{"release": {
				`make dist VERSION="$TAG"`, `find dist -maxdepth 1 -type f ! -name '.*'`,
				`$API/releases/tags/$TAG`, `"$upload?name=$name"`,
			}},
			tagged: true,
			guides: []string{"RELEASING.md"},
		},
		{
			name: "gitea-release for an operator", typ: "operator",
			sides: []side{
				{model.SideFramework, "go-kubebuilder"},
				{model.SideStandard, "go-operator-standard"},
				{model.SideCompute, "small"},
				{model.SideDeployment, "gitea-release"},
			},
			workflow: ".github/workflows/release.yaml",
			jobs:     map[string]string{"image": "", "release": images.Go},
			says: map[string][]string{
				"image": {
					"docker buildx build", `org.opencontainers.image.source=$SOURCE`,
					`echo "digest=$digest" >> "$GITHUB_OUTPUT"`, "a release that builds an image needs one",
				},
				"release": {
					"registry=ghcr.io", "registry=containers.$host", `/v2/$repository/manifests/$TAG`,
					`make dist VERSION="$TAG" IMG="$image"`, `image="$registry/$repository@$DIGEST"`,
				},
			},
			tagged: true,
			guides: []string{"RELEASING.md"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, layers := loadCombo(t, c.typ, c.sides, "")
			in.CI = github
			result, err := Build(in, layers, Options{})
			if err != nil {
				t.Fatal(err)
			}
			f, ok := result.Files[c.workflow]
			if !ok {
				t.Fatalf("%s not written; files: %v", c.workflow, result.Files.Paths())
			}
			data := string(f.Data)
			if strings.Contains(data, "gitea.") {
				t.Errorf("%s reads Gitea's expressions:\n%s", c.workflow, data)
			}
			var w releaseWorkflow
			if err := yaml.Unmarshal(f.Data, &w); err != nil {
				t.Fatalf("%s: %v", c.workflow, err)
			}
			checkTriggers(t, github, c.workflow, w, c.tagged)
			if len(w.Jobs) != len(c.jobs) {
				t.Errorf("%s has %d jobs, want %v", c.workflow, len(w.Jobs), c.jobs)
			}
			for id, image := range c.jobs {
				checkGitHubJob(t, c.workflow, w, id, image, c.says[id])
			}
			for _, g := range c.guides {
				guide, ok := result.Files[g]
				if !ok {
					t.Errorf("%s not written", g)
					continue
				}
				if text := string(guide.Data); strings.Contains(text, ".gitea") || strings.Contains(text, "Gitea") ||
					!strings.Contains(text, ".github/workflows/") {
					t.Errorf("%s names Gitea or not .github/workflows/ on GitHub:\n%s", g, text)
				}
			}
		})
	}
}

// checkTriggers checks what starts a GitHub workflow and what its token may
// do: a release on a v* tag writes the release; a check reads the
// repository, under a name main's rule requires.
func checkTriggers(t *testing.T, github model.CI, path string, w releaseWorkflow, tagged bool) {
	t.Helper()
	if tagged {
		if !slices.Equal(w.On.Push.Tags, []string{"v*"}) || len(w.On.Push.Branches) > 0 {
			t.Errorf("%s runs on %+v, want a push of a v* tag alone", path, w.On.Push)
		}
		if w.Permissions["contents"] != "write" {
			t.Errorf("%s's token may %v, want it to write contents, the release", path, w.Permissions)
		}
		return
	}
	if w.Permissions["contents"] != "read" || len(w.Permissions) != 1 {
		t.Errorf("%s's token may %v, want it to read the repository and no more", path, w.Permissions)
	}
	// GitHub reports a job under its name.
	context := w.Jobs["check"].Name
	if len(model.RequiredChecks(github.CheckContexts, map[string]string{context: "success"})) == 0 {
		t.Errorf("%s reports %q, which matches none of %v: main would never merge", path, context,
			github.CheckContexts)
	}
}

// checkGitHubJob checks one job of a GitHub workflow: its name, its runner,
// the image it runs in ("" for the runner itself), that it checks out first
// and uses only actions pinned to a commit, and what its scripts say.
func checkGitHubJob(t *testing.T, path string, w releaseWorkflow, id, image string, says []string) {
	t.Helper()
	job, ok := w.Jobs[id]
	if !ok {
		t.Errorf("%s has no job %s", path, id)
		return
	}
	if job.Name != id {
		t.Errorf("job %s is named %q, want %q", id, job.Name, id)
	}
	if job.RunsOn != "${{ vars.THOPUS_CI_RUNS_ON || 'ubuntu-latest' }}" {
		t.Errorf("job %s runs on %q, want the organization's runners, else GitHub's", id, job.RunsOn)
	}
	if image == "" {
		if job.Container != "" {
			t.Errorf("job %s runs in %q, want the runner itself, whose Docker builds the image", id, job.Container)
		}
	} else if m := containerFallback.FindStringSubmatch(job.Container); m == nil || m[2] != image {
		t.Errorf("job %s runs in %q, want the toolchain image an Actions variable names, else %s",
			id, job.Container, image)
	}
	if len(job.Steps) == 0 || !pinnedAction.MatchString(job.Steps[0].Uses) ||
		!strings.HasPrefix(job.Steps[0].Uses, "actions/checkout@") {
		t.Errorf("job %s doesn't start by checking out with actions/checkout pinned to a commit", id)
	}
	for _, s := range job.Steps {
		if s.Uses != "" && !pinnedAction.MatchString(s.Uses) {
			t.Errorf("job %s uses %q, which is no action pinned to a commit", id, s.Uses)
		}
	}
	assertContains(t, path+" job "+id, w.runs(id), says)
}

// TestGitHubReleaseFindsTheOwnersPackages300 checks that gitea-release's
// GitHub release job says where the owner's packages are with the same
// script as every Standard's check, which TestGitHubJobsFindTheOwnersPackages
// runs, before make dist.
func TestGitHubReleaseFindsTheOwnersPackages300(t *testing.T) {
	github, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	script := ownersPackagesScript(t)
	in, layers := loadCombo(t, "cli", []side{
		{model.SideFramework, "node-cli"},
		{model.SideStandard, "ts-standard"},
		{model.SideDeployment, "gitea-release"},
	}, "")
	in.CI = github
	result, err := Build(in, layers, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var w releaseWorkflow
	if err := yaml.Unmarshal(result.Files[".github/workflows/release.yaml"].Data, &w); err != nil {
		t.Fatal(err)
	}
	steps := w.Jobs["release"].Steps
	at := slices.IndexFunc(steps, func(s workflowStep) bool { return s.Name == packagesStep })
	makes := slices.IndexFunc(steps, func(s workflowStep) bool { return strings.Contains(s.Run, "make dist") })
	if at < 0 || makes < at {
		t.Fatalf("the release job has no step %q before make dist", packagesStep)
	}
	if steps[at].Run != script {
		t.Errorf("the release job's packages step differs from the Standards':\n%s", steps[at].Run)
	}
	if w.Jobs["release"].Env["TOKEN"] != "${{ github.token }}" || w.Permissions["packages"] != "read" {
		t.Errorf("the release job's token is %q and may %v, want the job's own, reading packages",
			w.Jobs["release"].Env["TOKEN"], w.Permissions)
	}
}

// TestCatalogPinsCarryTheirGitHubActions300 checks that templates/versions.txt
// pins each entry #300 gave GitHub Actions' files at the version that brought
// them, or later: the seed tags only the versions it lists.
func TestCatalogPinsCarryTheirGitHubActions300(t *testing.T) {
	versions, err := os.ReadFile(filepath.Join(templatesDir, "versions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for name, since := range map[string][3]int{
		"hello-html":    {1, 2, 0},
		"k8s-manifests": {1, 10, 0},
		"gitea-release": {1, 10, 0},
		"factory-self":  {1, 1, 0},
	} {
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
			t.Errorf("templates/versions.txt pins %s v%d.%d.%d; its GitHub Actions files need v%d.%d.%d or later (#300)",
				name, v[0], v[1], v[2], since[0], since[1], since[2])
		}
	}
}

// TestGitHubReleaseNamesTheImageAsTheOperatorPushesIt300 runs the make dist
// step of gitea-release's GitHub release job for an operator against a stub
// make and a stub registry (#300), as
// TestGiteaReleaseNamesTheImageAsTheOperatorPushesIt does for Gitea's: the
// image is ghcr.io/<owner>/<repository>@<digest>, or containers.<host> on an
// Enterprise Server, lowercase; the digest is checked (#1581); the registry
// is asked with the bearer token the job's token gets, and the release files
// name the digest it holds (#1583). 401, 403 and 404 name the one just
// built: GHCR answers alike for an image that is not there and one the token
// may not read.
func TestGitHubReleaseNamesTheImageAsTheOperatorPushesIt300(t *testing.T) {
	for _, tool := range []string{"sh", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	github, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	in, layers := loadCombo(t, "operator", []side{
		{model.SideFramework, "go-kubebuilder"},
		{model.SideStandard, "go-operator-standard"},
		{model.SideDeployment, "gitea-release"},
	}, "")
	in.CI = github
	result, err := Build(in, layers, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var w releaseWorkflow
	if err := yaml.Unmarshal(result.Files[".github/workflows/release.yaml"].Data, &w); err != nil {
		t.Fatal(err)
	}
	if got := w.Jobs["release"].Needs; got != "image" {
		t.Errorf("the release job needs %q, want image", got)
	}
	var script string
	for _, step := range w.Jobs["release"].Steps {
		if step.Name == "make dist" {
			script = step.Run
		}
	}
	if script == "" {
		t.Fatalf("no make dist step in the release job: %+v", w.Jobs["release"].Steps)
	}
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const held = "sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	const ghcr = "https://ghcr.io/v2/owner/repo/manifests/v1.2.3"
	cases := []struct {
		name, serverURL, digest string
		// code is the registry's answer to HEAD on the tag's manifest, 404
		// by default; held the Docker-Content-Digest header it sends.
		code, held string
		wantIMG    string // "" when the step must fail before make dist
		wantSays   string // in the step's output when it fails
		wantAsks   string // the manifest URL the step asks; "" for never
	}{
		{name: "github.com, a first release", serverURL: "https://github.com", digest: digest,
			wantIMG: "ghcr.io/owner/repo@" + digest, wantAsks: ghcr},
		{name: "an Enterprise Server", serverURL: "https://github.example.com", digest: digest,
			wantIMG:  "containers.github.example.com/owner/repo@" + digest,
			wantAsks: "https://containers.github.example.com/v2/owner/repo/manifests/v1.2.3"},
		{name: "an image the token may not read", serverURL: "https://github.com", digest: digest,
			code: "403", wantIMG: "ghcr.io/owner/repo@" + digest, wantAsks: ghcr},
		{name: "an unknown name", serverURL: "https://github.com", digest: digest,
			code: "401", wantIMG: "ghcr.io/owner/repo@" + digest, wantAsks: ghcr},
		{name: "a tag the registry holds", serverURL: "https://github.com", digest: digest,
			code: "200", held: held, wantIMG: "ghcr.io/owner/repo@" + held, wantAsks: ghcr},
		{name: "a tag the registry holds without a digest", serverURL: "https://github.com", digest: digest,
			code: "200", wantSays: "gave no digest for it", wantAsks: ghcr},
		{name: "a registry that fails", serverURL: "https://github.com", digest: digest,
			code: "500", wantSays: "HTTP 500", wantAsks: ghcr},
		{name: "an empty digest", serverURL: "https://github.com", wantSays: "gave no digest"},
		{name: "a short digest", serverURL: "https://github.com", digest: "sha256:0123456789abcdef",
			wantSays: "gave no digest"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			got := filepath.Join(dir, "make.args")
			asked := filepath.Join(dir, "curl.url")
			bearer := filepath.Join(dir, "curl.bearer")
			write(t, bin, "make", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \""+got+"\"\n")
			code := c.code
			if code == "" {
				code = "404"
			}
			// The registry: its token endpoint answers with a bearer token;
			// the manifest records the URL asked (curl's last argument) and
			// the Authorization header sent, writes the headers to -D's file
			// and prints the status code.
			write(t, bin, "curl", "#!/bin/sh\n"+
				"for a; do url=$a; done\n"+
				"case $url in *'/token?'*) printf '{\"token\":\"b3arer\"}'; exit 0 ;; esac\n"+
				"printf '%s\\n' \"$url\" > \""+asked+"\"\n"+
				"while [ $# -gt 0 ]; do case $1 in -D) headers=$2 ;; -H) case $2 in Authorization:*) printf '%s' \"$2\" > \""+
				bearer+"\" ;; esac ;; esac; shift; done\n"+
				"printf 'HTTP/1.1 "+code+"\\r\\n' > \"$headers\"\n"+
				"[ -n '"+c.held+"' ] && printf 'Docker-Content-Digest: "+c.held+"\\r\\n' >> \"$headers\"\n"+
				"printf '"+code+"'\n")
			for _, f := range []string{"make", "curl"} {
				if err := os.Chmod(filepath.Join(bin, f), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", "-e", "-c", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "TAG=v1.2.3", "TOKEN=t0k3n",
				"SERVER_URL="+c.serverURL, "REPOSITORY=Owner/Repo", "DIGEST="+c.digest)
			out, err := cmd.CombinedOutput()
			url, _ := os.ReadFile(asked)
			if strings.TrimSpace(string(url)) != c.wantAsks {
				t.Errorf("the step asked the registry %q; want %q:\n%s", strings.TrimSpace(string(url)), c.wantAsks, out)
			}
			if c.wantAsks != "" {
				if sent, _ := os.ReadFile(bearer); string(sent) != "Authorization: Bearer b3arer" {
					t.Errorf("the step sent %q to the registry, want the bearer token it got", sent)
				}
			}
			if c.wantIMG == "" {
				if err == nil {
					t.Fatalf("the step passed; want it to fail before make dist:\n%s", out)
				}
				if _, statErr := os.Stat(got); statErr == nil {
					t.Errorf("make dist ran:\n%s", out)
				}
				if !strings.Contains(string(out), c.wantSays) {
					t.Errorf("the step's failure doesn't say %q:\n%s", c.wantSays, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("the step failed: %v\n%s", err, out)
			}
			args, readErr := os.ReadFile(got)
			if readErr != nil {
				t.Fatalf("make dist didn't run:\n%s", out)
			}
			if want := "dist\nVERSION=v1.2.3\nIMG=" + c.wantIMG + "\n"; string(args) != want {
				t.Errorf("make received:\n%s\nwant:\n%s", args, want)
			}
		})
	}
}

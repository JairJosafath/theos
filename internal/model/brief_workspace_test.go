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

package model

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func workspaceFiles(t *testing.T, ws BriefWorkspace) map[string]string {
	t.Helper()
	files, err := BriefWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestBriefWorkspaceFilesPaths(t *testing.T) {
	files := workspaceFiles(t, BriefWorkspace{Brief: "cel-lens", Idea: "A linter.", GitProvider: "gitea"})
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	want := slices.Sorted(slices.Values(WorkspaceFiles))
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	if files[PlannerGuide] != plannerGuideText || plannerGuideText == "" {
		t.Fatalf("PLANNER.md is not the embedded guide")
	}
}

// model/test-environments.yaml lists the project's test environments, by
// name, each with the label an issue asks for it with and the one a
// workflow runs on it with (docs/plans/done/test-environments.md, T13).
func TestBriefWorkspaceEnvironments(t *testing.T) {
	files := workspaceFiles(t, BriefWorkspace{Brief: "ext", Environments: []WorkspaceEnvironment{
		{Name: "godot", Description: "Godot 4 on a GPU"},
		{Name: "browser", Description: "Chromium with Playwright;\nrun headed programs under xvfb-run -a."},
	}})
	want := "- name: browser\n  description: Chromium with Playwright; run headed programs under xvfb-run -a.\n" +
		"  label: env/browser\n  runsOn: env-browser\n- name: godot\n  description: Godot 4 on a GPU\n" +
		"  label: env/godot\n  runsOn: env-godot\n"
	if got := files[WorkspaceEnvironmentsFile]; got != want {
		t.Errorf("%s =\n%s\nwant\n%s", WorkspaceEnvironmentsFile, got, want)
	}
	if got := workspaceFiles(t, BriefWorkspace{Brief: "ext"})[WorkspaceEnvironmentsFile]; got != "[]\n" {
		t.Errorf("%s without environments = %q, want an empty list", WorkspaceEnvironmentsFile, got)
	}
}

func TestBriefWorkspaceBrief(t *testing.T) {
	for _, tc := range []struct {
		name string
		ws   BriefWorkspace
		want []string
		not  []string
	}{
		{
			name: "the first round plans the idea",
			ws: BriefWorkspace{Brief: "cel-lens", Idea: "  A linter for CEL rules.\n", Namespace: "lint",
				GitProvider: "gitea"},
			want: []string{"# Brief cel-lens\n", "## Idea (**new**)\n\nA linter for CEL rules.\n",
				"a Project the plan makes is named `lint`", "`gitProviderRef: {name: gitea}`"},
			not: []string{"## Prompts"},
		},
		{
			name: "prompts before the first round are new with the idea",
			ws:   BriefWorkspace{Brief: "b", Idea: "Idea.", Prompts: []string{"one", "two"}},
			want: []string{"## Idea (**new**)", "1. (**new**) one\n2. (**new**) two\n"},
		},
		{
			name: "a follow-up round marks only the prompts after the planned ones",
			ws: BriefWorkspace{Brief: "b", Idea: "Idea.", IdeaPlanned: true, PromptsPlanned: 1,
				Prompts: []string{"one", "two", "three"}},
			want: []string{"## Idea\n", "1. (planned) one\n2. (**new**) two\n3. (**new**) three\n"},
			not:  []string{"## Idea (**new**)"},
		},
		{
			name: "retired prompts keep their numbers and are said, not listed",
			ws: BriefWorkspace{Brief: "b", Idea: "Idea.", IdeaPlanned: true, PromptsPlanned: 3,
				Prompts: []string{"", "", "three", "four"}},
			want: []string{"The oldest 2 prompts were planned and retired",
				"\n\n3. (planned) three\n4. (**new**) four\n"},
			not: []string{"1. ", "2. "},
		},
		{
			name: "without spec.releases there is no Releases section",
			ws:   BriefWorkspace{Brief: "b", Idea: "Idea.", GitProvider: "gitea"},
			not:  []string{"## Releases", "releases.yaml"},
		},
		{
			name: "spec.releases entries are listed by Container",
			ws: BriefWorkspace{Brief: "b", Idea: "Idea.", GitProvider: "gitea", Releases: []WorkspaceRelease{
				{Container: "sprout", Repository: "acme/sprout"},
				{Container: "cel-lens", Repository: "JairJosafath/cel-lens", TagPrefix: "cli-"},
			}},
			want: []string{"## Releases\n", "`plan/releases.yaml`",
				"the Crew tags `vX.Y.Z` in Gitea", "builds the release's files on `v*` tags",
				"the Crew publishes the release to GitHub under the tag below",
				"never to tag or publish a release, to change which tags start the release workflow, " +
					"or to put a GitHub token in CI",
				"- `cel-lens`, published by the factory to github.com/JairJosafath/cel-lens as `cli-vX.Y.Z`\n" +
					"- `sprout`, published by the factory to github.com/acme/sprout as `vX.Y.Z`\n"},
		},
		{
			name: "a prompt's line breaks stay inside its list item",
			ws:   BriefWorkspace{Brief: "b", Idea: "Idea.", IdeaPlanned: true, Prompts: []string{"first line\n\n- not a list"}},
			want: []string{"1. (**new**) first line - not a list\n"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := workspaceFiles(t, tc.ws)[BriefFile]
			for _, s := range tc.want {
				if !strings.Contains(got, s) {
					t.Errorf("brief.md lacks %q:\n%s", s, got)
				}
			}
			for _, s := range tc.not {
				if strings.Contains(got, s) {
					t.Errorf("brief.md has %q:\n%s", s, got)
				}
			}
		})
	}
}

// The planner copies model/model.yaml to plan/model.yaml: what the operator
// writes must parse back to the same objects.
// brief.md names each path no issue may change, and where agents' notes go
// instead (docs/plans/done/out-of-reach-asks.md).
func TestBriefWorkspaceBriefNamesWhatNoIssueCanChange(t *testing.T) {
	brief := renderBrief(BriefWorkspace{Brief: "b", Idea: "Idea."})
	_, section, ok := strings.Cut(brief, "\n## What no issue can change\n")
	if !ok {
		t.Fatalf("brief.md has no section on what no issue can change:\n%s", brief)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, want := range append(slices.Clone(AgentNeverPaths), ProjectNotesPath, PlanSummaryFile, PlanChoicesFile) {
		if !strings.Contains(section, "`"+want+"`") {
			t.Errorf("the section doesn't name `%s`:\n%s", want, section)
		}
	}
}

func TestBriefWorkspaceModelRoundTrip(t *testing.T) {
	objects, err := parsePlanModel(happyModel + `---
apiVersion: factory.thopus.io/v1beta1
kind: Container
metadata:
  name: worker
spec:
  description: |
    Runs jobs.
    Two lines: and a colon.
  softwareSystemRef: {name: shop}
  type: worker
  gitProviderRef: {name: gitea}
  frameworkRef: {name: go-service}
  standardRef: {name: go-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s}
---
apiVersion: factory.thopus.io/v1beta1
kind: Container
metadata:
  name: mailer
spec:
  description: Sends the mail.
  softwareSystemRef: {name: shop}
  type: worker
  gitProviderRef: {name: gitea}
  bundleRef: {name: go-worker}
---
apiVersion: factory.thopus.io/v1beta1
kind: Person
metadata:
  name: ann
spec:
  displayName: Ann
---
apiVersion: factory.thopus.io/v1beta1
kind: SoftwareSystem
metadata:
  name: payments
spec:
  description: Takes the money.
  location: External
`)
	if err != nil {
		t.Fatal(err)
	}
	for i := range objects {
		objects[i].APIVersion = ""
	}
	// The namespace's objects come in any order; the file doesn't.
	reversed := slices.Clone(objects)
	slices.Reverse(reversed)
	got := workspaceFiles(t, BriefWorkspace{Objects: objects})[WorkspaceModelFile]
	if again := workspaceFiles(t, BriefWorkspace{Objects: reversed})[WorkspaceModelFile]; again != got {
		t.Fatalf("model.yaml depends on the objects' order:\n%s\n---- vs ----\n%s", got, again)
	}
	parsed, err := parsePlanModel(got)
	if err != nil {
		t.Fatalf("model.yaml doesn't parse as a plan: %v\n%s", err, got)
	}
	// #1150: the planner sees each system's location, the default included.
	for _, want := range []string{"location: External", "location: Internal"} {
		if !strings.Contains(got, want) {
			t.Errorf("model.yaml doesn't say %q:\n%s", want, got)
		}
	}
	if len(parsed) != len(objects) {
		t.Fatalf("parsed %d objects, want %d", len(parsed), len(objects))
	}
	for _, o := range objects {
		p, ok := findObject(parsed, o.Ref())
		if !ok {
			t.Fatalf("%s is missing from model.yaml", o.Ref())
		}
		if p.APIVersion != PlanAPIVersion {
			t.Errorf("%s: apiVersion %q", o.Ref(), p.APIVersion)
		}
		p.APIVersion = ""
		if !reflect.DeepEqual(p, o) {
			t.Errorf("%s round-trips as\n%+v\nwant\n%+v", o.Ref(), p, o)
		}
	}
	if first := parsed[0]; first.Kind != KindProject {
		t.Errorf("model.yaml starts with %s, want the Project", first.Ref())
	}
	if last := parsed[len(parsed)-1]; last.Kind != KindRelationship {
		t.Errorf("model.yaml ends with %s, want a Relationship", last.Ref())
	}
}

func TestBriefWorkspaceCatalog(t *testing.T) {
	catalog := []CatalogEntry{
		{Side: SideFramework, Name: "python-fastapi", SupportedTypes: []string{"worker", "service"}},
		{Side: SideFramework, Name: "go-service", Description: " A Go service. ", SupportedTypes: []string{"service"},
			TemplateURL: "http://gitea/templates/go-service", TemplateRef: "v1.0.0"},
		{Side: SideStandard, Name: "go-standard", SupportedTypes: []string{"service"},
			SupportedFrameworks: []string{"go-service"}},
		{Side: SideConnector, Name: "postgres", SupportedTypes: []string{"service"}},
		// #1958: a Connector lists the Frameworks that wire it, sorted.
		{Side: SideConnector, Name: "dynamodb", SupportedTypes: []string{"service"}, WiredBy: []string{"python-fastapi", "aws-lambda-ts"}},
		// #1760: a Domain lists its name and description, no types.
		{Side: SideDomain, Name: "webshop", Description: " Sells things online. ", SupportedTypes: nil},
	}
	got := workspaceFiles(t, BriefWorkspace{Catalog: catalog})[WorkspaceCatalogFile]
	want := `frameworks:
    - name: go-service
      description: A Go service.
      supportedTypes:
        - service
    - name: python-fastapi
      supportedTypes:
        - service
        - worker
standards:
    - name: go-standard
      supportedTypes:
        - service
      supportedFrameworks:
        - go-service
computes: []
deployments: []
connectors:
    - name: dynamodb
      supportedTypes:
        - service
      wiredBy:
        - aws-lambda-ts
        - python-fastapi
    - name: postgres
      supportedTypes:
        - service
domains:
    - name: webshop
      description: Sells things online.
bundles: []
`
	if got != want {
		t.Fatalf("catalog.yaml =\n%s\nwant\n%s", got, want)
	}

	// #1622: a Bundle lists its entries and the types they all support; one on
	// an entry that isn't installed supports no type.
	// A Bundle the operator's check refuses for every type, here a Standard
	// that doesn't fit its Framework, supports no type either.
	bundles := []Bundle{
		{Name: "py-worker", Description: " Python jobs. ", Framework: "python-fastapi", Compute: "small"},
		{Name: "go-web", Framework: "go-service", Standard: "go-standard"},
		{Name: "py-misfit", Framework: "python-fastapi", Standard: "go-standard"},
	}
	got = workspaceFiles(t, BriefWorkspace{Catalog: catalog, Bundles: bundles})[WorkspaceCatalogFile]
	want = `bundles:
    - name: go-web
      framework: go-service
      standard: go-standard
      supportedTypes:
        - service
    - name: py-misfit
      framework: python-fastapi
      standard: go-standard
      supportedTypes: []
    - name: py-worker
      description: Python jobs.
      framework: python-fastapi
      compute: small
      supportedTypes: []
`
	if i := strings.Index(got, "bundles:"); i < 0 || got[i:] != want {
		t.Fatalf("catalog.yaml =\n%s\nwant it to end with\n%s", got, want)
	}
}

func TestBriefWorkspaceContainers(t *testing.T) {
	many := make([]WorkspaceIssue, MaxWorkspaceIssues+2)
	for i := range many {
		many[i] = WorkspaceIssue{Number: len(many) - i, Title: fmt.Sprintf("issue %d", len(many)-i)}
	}
	for _, tc := range []struct {
		name       string
		containers []WorkspaceContainer
		want       []string
		not        []string
	}{
		{
			name:       "none",
			containers: nil,
			want:       []string{"[]\n"},
		},
		{
			name: "sorted by name, issues by number",
			containers: []WorkspaceContainer{
				{Name: "web", Repository: "http://gitea/o/web", Issues: []WorkspaceIssue{{7, "Style"}, {2, "Login\npage"}}},
				{Name: "api", Repository: "http://gitea/o/api"},
			},
			want: []string{"- name: api\n  repository: http://gitea/o/api\n  released: false\n  checks: EveryChange\n  openIssues: []\n" +
				"- name: web\n  repository: http://gitea/o/web\n  released: false\n  checks: EveryChange\n  openIssues:\n" +
				"    - '#2 Login page'\n    - '#7 Style'\n"},
		},
		{
			name:       "a released Container says so",
			containers: []WorkspaceContainer{{Name: "sprout", Repository: "r", Released: true}, {Name: "api", Repository: "r"}},
			want:       []string{"- name: api\n  repository: r\n  released: false\n", "- name: sprout\n  repository: r\n  released: true\n"},
		},
		{
			name:       "unread issues say so",
			containers: []WorkspaceContainer{{Name: "api", Repository: "r", IssuesUnread: true}},
			want:       []string{"issuesUnread: true"},
		},
		{
			name:       "past the cap, issues are counted",
			containers: []WorkspaceContainer{{Name: "api", Repository: "r", Issues: many}},
			want:       []string{"'#1 issue 1'", fmt.Sprintf("'#%d issue %d'", MaxWorkspaceIssues, MaxWorkspaceIssues), "moreIssues: 2"},
			not:        []string{fmt.Sprintf("'#%d issue", MaxWorkspaceIssues+1)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := workspaceFiles(t, BriefWorkspace{Containers: tc.containers})[WorkspaceContainersFile]
			for _, s := range tc.want {
				if !strings.Contains(got, s) {
					t.Errorf("containers.yaml lacks %q:\n%s", s, got)
				}
			}
			for _, s := range tc.not {
				if strings.Contains(got, s) {
					t.Errorf("containers.yaml has %q:\n%s", s, got)
				}
			}
		})
	}
}

// PLANNER.md says what #278 asks of the planner.
func TestPlannerGuide(t *testing.T) {
	for _, s := range []string{
		"Plan the story kinds only",
		"Use only the listed catalog",
		"Write ready issues",
		"## Acceptance criteria",
		"Explain each choice in `choices.md`, in plain words",
		"Write `needs-input.md` only for what costs money or touches access",
		"Name the Domains a new Internal system is about", // #1760
	} {
		if !strings.Contains(plannerGuideText, s) {
			t.Errorf("PLANNER.md lacks %q", s)
		}
	}
}

// PLANNER.md says what #399 asks of the planner: the idea picks the kind of
// app, and a kind the catalog can't build is a question, not another kind.
func TestPlannerGuideChoosesTheKindOfAppByTheIdea(t *testing.T) {
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, s := range []string{
		"Choose the kind of app by the idea, not by the catalog",
		"Container type a person picturing the idea would expect",
		"When no Framework in `model/catalog.yaml` supports that type, write `needs-input.md`",
		"the catalog can't build it yet",
		"don't build another kind instead",
		`("a CLI is fine")`,
		`never what the catalog lacks ("the catalog only has ...")`,
	} {
		if !strings.Contains(guide, s) {
			t.Errorf("PLANNER.md lacks %q", s)
		}
	}
}

// TestPlannerGuideWritesPlanAPIVersion holds every apiVersion the planner's
// guide shows to PlanAPIVersion, what the planner writes (#1617).
func TestPlannerGuideWritesPlanAPIVersion(t *testing.T) {
	found := 0
	for i, line := range strings.Split(plannerGuideText, "\n") {
		if !strings.Contains(line, "apiVersion: ") {
			continue
		}
		found++
		if !strings.Contains(line, PlanAPIVersion) {
			t.Errorf("planner.md:%d: %q, want %s", i+1, line, PlanAPIVersion)
		}
	}
	if found == 0 {
		t.Fatal("planner.md shows no apiVersion")
	}
}

func TestRenderCadence(t *testing.T) {
	for _, tc := range []struct {
		cadence ReleaseCadence
		want    string
	}{
		{ReleaseCadence{}, ""},
		{ReleaseCadence{Every: CadenceRelease}, ""},
		{ReleaseCadence{Every: CadenceDay}, "Released apps release every day at 18:00 UTC: "},
		{ReleaseCadence{Every: CadenceWeek, At: "09:30", TimeZone: "Europe/Amsterdam"},
			"Released apps release every Friday at 09:30 Europe/Amsterdam: "},
	} {
		got := renderBrief(BriefWorkspace{Brief: "b", Idea: "Idea.", GitProvider: "host", Cadence: tc.cadence})
		if tc.want == "" {
			if strings.Contains(got, "## Release cadence") {
				t.Errorf("brief.md for %+v says a cadence:\n%s", tc.cadence, got)
			}
			continue
		}
		if !strings.Contains(got, "## Release cadence\n\n"+tc.want) || !strings.Contains(got, "`release: now`") {
			t.Errorf("brief.md for %+v lacks %q and release: now:\n%s", tc.cadence, tc.want, got)
		}
	}
}

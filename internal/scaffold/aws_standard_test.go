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
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// aws-standard is a whole TypeScript Standard copied from ts-standard
// (plans/done/aws.md, retrospective rule 3): a Container has one Standard, so it
// can't sit on top of ts-standard. These tests keep the copy from drifting.

// tsStandardFrameworks is every Framework ts-standard renders for, with its type.
var tsStandardFrameworks = []side{
	{"extension", "vscode-extension"},
	{"static-site", "react-vite"},
	{"cli", "node-cli"},
}

// awsStandardShared lists the files aws-standard shares with ts-standard.
// whole: its rendering for the TypeScript Frameworks (all but aws-lambda-go)
// is byte for byte ts-standard's for node-cli. Else, and for aws-lambda-go, every line that
// ts-standard renders the same for all its Frameworks is in aws-standard's
// rendering, in the same order: aws-standard replaces only what ts-standard
// varies per Framework, and adds what an AWS Framework needs.
var awsStandardShared = []struct {
	path  string
	whole bool
}{
	{".editorconfig", true},
	{".prettierrc.json", true},
	{"docs/style/typescript.md", true},
	{"eslint.config.mjs", false},
	{"docs/style/principles.md", false},
}

// awsFrameworks is every Framework aws-standard renders for, with a type it
// supports.
var awsFrameworks = []side{
	{model.TypeFunction, "aws-lambda-ts"},
	{model.TypeFunction, "aws-lambda-go"},
	{model.TypeService, "aws-ec2-ts"},
	{model.TypeService, "aws-fargate-ts"},
	{model.TypeFunction, "aws-lambda-py"},
	{model.TypeStaticSite, "aws-static-site-ts"},
	{model.TypeWorker, "aws-queue-ts"},
	{model.TypeJob, "aws-schedule-ts"},
	{model.TypeWorker, "aws-event-ts"},
}

func TestAWSStandardKeepsTSStandardsSharedFiles(t *testing.T) {
	ts := make([]Result, 0, len(tsStandardFrameworks))
	for _, f := range tsStandardFrameworks {
		_, r := renderCombo(t, f.Side, []side{{model.SideFramework, f.Name}, {model.SideStandard, "ts-standard"}})
		ts = append(ts, r)
	}
	node := ts[len(ts)-1]
	const fix = "copy ts-standard's change into templates/aws-standard and name ts-standard's version " +
		"in its docs/style/SOURCES.md"
	for _, f := range awsFrameworks {
		framework := f.Name
		_, aws := renderCombo(t, f.Side, []side{
			{model.SideFramework, framework},
			{model.SideStandard, "aws-standard"},
		})
		for _, s := range awsStandardShared {
			t.Run(framework+"/"+s.path, func(t *testing.T) {
				got, ok := aws.Files[s.path]
				if !ok {
					t.Fatalf("aws-standard writes no %s", s.path)
				}
				if s.whole && framework != "aws-lambda-go" {
					if want := node.Files[s.path].Data; string(got.Data) != string(want) {
						t.Errorf("aws-standard's %s differs from ts-standard's: %s", s.path, fix)
					}
					return
				}
				renders := make([][]string, 0, len(ts))
				for _, r := range ts {
					renders = append(renders, strings.Split(string(r.Files[s.path].Data), "\n"))
				}
				lines := strings.Split(string(got.Data), "\n")
				i := 0
				for _, want := range sharedLines(renders) {
					for i < len(lines) && lines[i] != want {
						i++
					}
					if i == len(lines) {
						t.Fatalf("aws-standard's %s lacks ts-standard's line %q (or has it out of order): %s",
							s.path, want, fix)
					}
					i++
				}
			})
		}
	}
}

// awsStandardGoShared lists the files aws-standard copies from go-standard,
// byte for byte, for aws-lambda-go, and writes for no other Framework.
var awsStandardGoShared = []string{".golangci.yml", "docs/style/go.md"}

func TestAWSStandardKeepsGoStandardsFilesForGo(t *testing.T) {
	_, goStd := renderCombo(t, "cli", []side{{model.SideFramework, "go-cli"}, {model.SideStandard, "go-standard"}})
	_, goAWS := renderCombo(t, model.TypeFunction, []side{
		{model.SideFramework, "aws-lambda-go"},
		{model.SideStandard, "aws-standard"},
	})
	_, tsAWS := renderCombo(t, model.TypeFunction, []side{
		{model.SideFramework, "aws-lambda-ts"},
		{model.SideStandard, "aws-standard"},
	})
	for _, path := range awsStandardGoShared {
		want, ok := goStd.Files[path]
		if !ok {
			t.Fatalf("go-standard writes no %s", path)
		}
		got, ok := goAWS.Files[path]
		if !ok {
			t.Errorf("aws-standard writes no %s for aws-lambda-go", path)
		} else if string(got.Data) != string(want.Data) {
			t.Errorf("aws-standard's %s differs from go-standard's: copy go-standard's change into "+
				"templates/aws-standard and name go-standard's version in its docs/style/SOURCES.md", path)
		}
		if _, ok := tsAWS.Files[path]; ok {
			t.Errorf("aws-standard writes %s for aws-lambda-ts, which has no Go", path)
		}
	}
}

// sharedLines returns the non-blank lines of the first rendering, in order,
// that every rendering has the same number of times: the lines ts-standard
// doesn't vary per Framework.
func sharedLines(renders [][]string) []string {
	count := func(lines []string) map[string]int {
		m := map[string]int{}
		for _, l := range lines {
			m[l]++
		}
		return m
	}
	counts := make([]map[string]int, 0, len(renders))
	for _, r := range renders {
		counts = append(counts, count(r))
	}
	var shared []string
	for _, l := range renders[0] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		same := true
		for _, c := range counts[1:] {
			if c[l] != counts[0][l] {
				same = false
			}
		}
		if same {
			shared = append(shared, l)
		}
	}
	return shared
}

// TestAWSStandardNamesTheTSStandardItCopies checks that aws-standard's
// SOURCES.md names the ts-standard version its shared files were copied from,
// and the go-standard version its Go files were.
func TestAWSStandardNamesTheTSStandardItCopies(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(templatesDir, "aws-standard", "docs", "style", "SOURCES.md.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, standard := range []string{"ts-standard", "go-standard"} {
		if !regexp.MustCompile(`copied\s+from\s+` + standard + `\s+v\d+\.\d+\.\d+`).Match(src) {
			t.Errorf("aws-standard's SOURCES.md doesn't say which %s version it was copied from", standard)
		}
	}
}

// The part of python-standard's python.md that
// aws-standard's carries for aws-lambda-py: its general sections, from the
// first up to the Framework-specific ones.
const (
	pythonStandardFirstSection = "## Layout and formatting"
	pythonStandardEndSection   = "## FastAPI (applies to FastAPI services)"
)

// TestAWSStandardKeepsPythonStandardsRules checks that aws-standard, for
// aws-lambda-py, writes python-standard's ruff.toml and mypy.ini byte for
// byte and its python.md's general sections, and writes none of them for
// aws-lambda-ts.
func TestAWSStandardKeepsPythonStandardsRules(t *testing.T) {
	_, py := renderCombo(t, "cli", []side{{model.SideFramework, "python-cli"}, {model.SideStandard, "python-standard"}})
	_, aws := renderCombo(t, model.TypeFunction, []side{
		{model.SideFramework, "aws-lambda-py"},
		{model.SideStandard, "aws-standard"},
	})
	_, awsTS := renderCombo(t, model.TypeFunction, []side{
		{model.SideFramework, "aws-lambda-ts"},
		{model.SideStandard, "aws-standard"},
	})
	const fix = "copy python-standard's change into templates/aws-standard and name python-standard's " +
		"version in its docs/style/SOURCES.md"
	for _, path := range []string{"ruff.toml", "mypy.ini", "docs/style/python.md"} {
		if _, ok := awsTS.Files[path]; ok {
			t.Errorf("aws-standard writes %s for aws-lambda-ts", path)
		}
		if _, ok := aws.Files[path]; !ok {
			t.Errorf("aws-standard writes no %s for aws-lambda-py", path)
		}
	}
	for _, path := range []string{"ruff.toml", "mypy.ini"} {
		if string(aws.Files[path].Data) != string(py.Files[path].Data) {
			t.Errorf("aws-standard's %s differs from python-standard's: %s", path, fix)
		}
	}
	want := string(py.Files["docs/style/python.md"].Data)
	first, end := strings.Index(want, pythonStandardFirstSection), strings.Index(want, pythonStandardEndSection)
	if first < 0 || end < first {
		t.Fatalf("python-standard's python.md has no %q before %q: update this test", pythonStandardFirstSection,
			pythonStandardEndSection)
	}
	if !strings.Contains(string(aws.Files["docs/style/python.md"].Data), strings.TrimRight(want[first:end], "\n")) {
		t.Errorf("aws-standard's python.md lacks python-standard's general sections, byte for byte: %s", fix)
	}
}

// TestAWSStandardNamesThePythonStandardItCopies checks that aws-standard's
// SOURCES.md names the python-standard version its Python rules came from:
// the one templates/versions.txt pins.
func TestAWSStandardNamesThePythonStandardItCopies(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(templatesDir, "aws-standard", "docs", "style", "SOURCES.md.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	versions, err := os.ReadFile(filepath.Join(templatesDir, "versions.txt"))
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`(?m)^python-standard (v\d+\.\d+\.\d+)$`).FindSubmatch(versions)
	if pinned == nil {
		t.Fatal("templates/versions.txt pins no python-standard")
	}
	// The rules are copied from the pinned version, which the drift test
	// compares against.
	if !strings.Contains(string(src), "are python-standard "+string(pinned[1])+"'s") {
		t.Errorf("aws-standard's SOURCES.md doesn't say its Python rules are python-standard %s's", pinned[1])
	}
}

// TestAWSStandardWellArchitectedFitsTheLanguage checks that each Framework's
// docs/well-architected.md gives build and cold-start advice for its own
// language: a Go function names no Node tooling. Since aws-standard v1.12.0
// the three Lambda Frameworks share the digest of the tiers, and only the
// TypeScript and Python ones have Powertools: there is none for Go.
func TestAWSStandardWellArchitectedFitsTheLanguage(t *testing.T) {
	cases := []struct {
		framework string
		want      []string
		never     []string
	}{
		{"aws-lambda-ts", []string{"esbuild", "module scope", "Powertools' Idempotency", "infra/operations.ts"},
			[]string{"go build", "bootstrap"}},
		{"aws-lambda-go", []string{
			"go build", "provided.al2023", "arm64", "package scope", "infra/operations.ts",
			"no Powertools for Go", "`log/slog`", "Idempotency, by hand",
		}, []string{"esbuild", "module scope", "npm", "bundle", "Powertools'", "Idempotency-Key"}},
		{"aws-ec2-ts", []string{"esbuild", "cfn-signal", "CertificateArn", "Instances hold no data", "AwsSolutions-AS3"},
			[]string{"go build", "sends no resource signals", "the load balancer speaks HTTP", "X-Ray tracing |"}},
		{"aws-fargate-ts", []string{"one per zone", "collector", "deployment alarm"}, []string{"go build", "bootstrap"}},
		{"aws-lambda-py", []string{
			"uv.lock", "module scope", "infra/operations.ts", "Powertools' Idempotency, in `app/once.py`",
		}, []string{"esbuild", "go build", "bootstrap"}},
		{"aws-static-site-ts", []string{"Vite", "CloudFront"}, []string{"go build", "bootstrap", "cold start"}},
		{"aws-queue-ts", []string{"esbuild", "module scope", "dead-letter queue", "ReportBatchItemFailures"},
			[]string{"go build", "bootstrap", "API Gateway"}},
		{"aws-schedule-ts", []string{"esbuild", "module scope", "dead-letter queue", "EventBridge Scheduler"},
			[]string{"go build", "bootstrap", "API Gateway", "ReportBatchItemFailures"}},
		{"aws-event-ts", []string{"esbuild", "module scope", "dead-letter queue", "EventBridge and Lambda both deliver an event"},
			[]string{"go build", "bootstrap", "API Gateway", "ReportBatchItemFailures", "EventBridge Scheduler"}},
	}
	types := map[string]string{}
	for _, f := range awsFrameworks {
		types[f.Name] = f.Side
	}
	for _, c := range cases {
		t.Run(c.framework, func(t *testing.T) {
			typ := types[c.framework]
			_, r := renderCombo(t, typ, []side{{model.SideFramework, c.framework}, {model.SideStandard, "aws-standard"}})
			f, ok := r.Files["docs/well-architected.md"]
			if !ok {
				t.Fatal("aws-standard writes no docs/well-architected.md")
			}
			doc := string(f.Data)
			for _, w := range c.want {
				if !strings.Contains(doc, w) {
					t.Errorf("docs/well-architected.md for %s doesn't say %q", c.framework, w)
				}
			}
			for _, n := range c.never {
				if strings.Contains(doc, n) {
					t.Errorf("docs/well-architected.md for %s says %q, advice for another language", c.framework, n)
				}
			}
		})
	}
}

// TestAWSStandardRunsServerlessChecks checks that every AWS Framework's
// stacks synthesize under CDK Nag's Serverless pack beside AwsSolutions, and
// that the digest no longer leaves to review what a Serverless rule checks
// (#1112).
func TestAWSStandardRunsServerlessChecks(t *testing.T) {
	for _, fw := range awsFrameworks {
		t.Run(fw.Name, func(t *testing.T) {
			_, r := renderCombo(t, fw.Side, []side{{model.SideFramework, fw.Name}, {model.SideStandard, "aws-standard"}})
			standard := string(r.Files["infra/standard.ts"].Data)
			for _, w := range []string{"new ServerlessChecks(app)", "carriesOperations()", "'Serverless-LambdaDLQ'"} {
				if !strings.Contains(standard, w) {
					t.Errorf("infra/standard.ts for %s doesn't say %q", fw.Name, w)
				}
			}
			doc := string(r.Files["docs/well-architected.md"].Data)
			if !strings.Contains(doc, "`AwsSolutions` and `Serverless` checks on both") {
				t.Errorf("docs/well-architected.md for %s doesn't say both packs run", fw.Name)
			}
			for _, n := range []string{"it is not run", "DefaultTimeout`: by hand", "`APIGWDefaultThrottling`: by hand",
				"`LambdaDefaultMemorySize`: by hand", "`EventBusDLQ`: by hand"} {
				if strings.Contains(doc, n) {
					t.Errorf("docs/well-architected.md for %s says %q, which a Serverless rule now checks", fw.Name, n)
				}
			}
		})
	}
}

// staleFileRule is where aws-standard's one rule on a file a change makes
// stale starts and ends, in AGENTS.md and both role guides (#282).
const (
	staleFileRuleStart = "**A file the change makes stale.**"
	staleFileRuleEnd   = "is blocking when it isn't."
)

// staleFileRule returns the rule in doc, on one line, or "" without it.
func staleFileRule(doc string) string {
	start := strings.Index(doc, staleFileRuleStart)
	if start < 0 {
		return ""
	}
	end := strings.Index(doc[start:], staleFileRuleEnd)
	if end < 0 {
		return ""
	}
	return strings.Join(strings.Fields(doc[start:start+end+len(staleFileRuleEnd)]), " ")
}

// aws-standard's AGENTS.md, implementer guide and reviewer guide say one rule
// on what a change does with a file it makes stale, word for word: a
// protected one goes to a Standard change and never blocks a normal pull
// request, one the Container owns is updated in the same pull request. The
// reviewer guide no longer calls a stale Standard file blocking, says which
// checks count as CI, and names the review steps the MCP Customs reviews
// were missing (#282).
func TestAWSStandardGuidesAgreeOnStaleFiles282(t *testing.T) {
	reviewerSays := []string{
		"## The diff you review", "git diff origin/<base>...HEAD", "stacked pull",
		"## Which checks count", "workflows/check.yaml", "GitGuardian", "docs/project-notes.md",
		"rotates it", "No network in tests wins",
		"## Code the checklist doesn't cover", "/proc/<pid>/environ", "setsid", "Supply chain",
		"An IAM policy", "A container image", "An SDK client", "`cdk.out/`",
		"## Running what was built", "GOPROXY=file://", "--find-links",
		"`git stash`", "A test that passes either way", "the document says it",
		"Across rounds", "may describe what the Task it serves adds",
	}
	for _, f := range awsFrameworks {
		t.Run(f.Name, func(t *testing.T) {
			r := renderAWS(t, f.Side, f.Name)
			var want string
			for _, path := range []string{"AGENTS.md", "docs/agents/implementer.md", "docs/agents/reviewer.md"} {
				rule := staleFileRule(string(r.Files[path].Data))
				switch {
				case rule == "":
					t.Errorf("%s has no rule on a file the change makes stale", path)
				case want == "":
					want = rule
				case rule != want:
					t.Errorf("%s's rule on stale files differs from AGENTS.md's:\n%s\nwant\n%s", path, rule, want)
				}
			}
			_, resources := r.Files[runbookResources]
			if strings.Contains(want, runbookResources) != resources {
				t.Errorf("the rule names %s: %t, but the Standard writes it: %t", runbookResources, !resources, resources)
			}
			reviewer := string(r.Files["docs/agents/reviewer.md"].Data)
			oneLine := strings.Join(strings.Fields(reviewer), " ")
			for _, w := range reviewerSays {
				if !strings.Contains(oneLine, w) {
					t.Errorf("docs/agents/reviewer.md lacks %q", w)
				}
			}
			for _, never := range []string{"in a Standard change is blocking", "in a Standard change, is blocking"} {
				if strings.Contains(oneLine, never) {
					t.Errorf("docs/agents/reviewer.md still blocks on a stale Standard file: %q", never)
				}
			}
			durable := !slices.Contains([]string{"aws-fargate-ts", "aws-ec2-ts", "aws-static-site-ts"}, f.Name)
			if got := strings.Contains(reviewer, "Lambda durable functions"); got != durable {
				t.Errorf("docs/agents/reviewer.md names Lambda durable functions: %t, want %t", got, durable)
			}
			if f.Name == "aws-lambda-go" {
				for _, path := range []string{"AGENTS.md", "docs/agents/reviewer.md"} {
					if !strings.Contains(string(r.Files[path].Data), `"cannot find main module"`) {
						t.Errorf("%s doesn't say Go runs in src/", path)
					}
				}
			}
		})
	}
}

// operatorOnly is wording that holds only when thopus's operator runs the
// repository's agents: its Git host, its Tasks' workspace, its Crews and the
// labels and verdict keys it reads (#277).
var operatorOnly = regexp.MustCompile("\\bGitea\\b|/workspace/related|\\bCrew\\b|taskBudgetUSD|" +
	"status/ready|status/proposed|proposal branch|Git host|`\"introduced\"`|`\"holes\"`")

// guideSentences splits a Markdown guide into sentences, each on one line: a
// heading, a list item and a paragraph start a new block, and a block splits
// after each '.', '!' or '?' followed by a space.
func guideSentences(doc string) []string {
	var blocks []string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, strings.Join(cur, " "))
			cur = nil
		}
	}
	item := regexp.MustCompile(`^(- |\* |\d+\. |#|\||<!--)`)
	for line := range strings.SplitSeq(doc, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || item.MatchString(line) {
			flush()
		}
		if line != "" {
			cur = append(cur, line)
		}
	}
	flush()
	end := regexp.MustCompile(`[.!?]\s+`)
	sentences := make([]string, 0, len(blocks))
	for _, b := range blocks {
		sentences = append(sentences, end.Split(b, -1)...)
	}
	return sentences
}

// aws-standard's guides hold for a repository worked without thopus's
// operator: every sentence with wording only the operator makes true names
// the operator; both role guides say where the issue and its context come
// from and what happens to a protected edit without it; AGENTS.md says which
// review rules a package that isn't the entry point is held to, and the
// reviewer guide points there; the pull request template's stack sections
// apply only when the change touches the stack (#277).
func TestAWSStandardGuidesHoldWithoutTheOperator277(t *testing.T) {
	guideSays := map[string][]string{
		"AGENTS.md": {
			"Without thopus's operator nothing moves it",
			"**A package that isn't the", "The pull request says which rules don't apply and why",
		},
		"docs/agents/implementer.md": {
			"**Where the work comes from.**", "Without the operator (a person, or an agent they run",
			"the Standard change rides in your pull request",
		},
		"docs/agents/reviewer.md": {
			"**Where the work comes from.**", "Without the operator (a person, or an agent they run",
			"a Standard change rides in the same pull request",
			"**A package that isn't the", "review rules `AGENTS.md` says apply to it (after rule 15)",
		},
	}
	// Each CI system's pull request template is the same file.
	ciDir := filepath.Join("..", "..", "templates", "aws-standard", ".thopus", "ci")
	var templates []string
	err := filepath.WalkDir(ciDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && (d.Name() == "PULL_REQUEST_TEMPLATE.md.tmpl" || d.Name() == "Default.md.tmpl") {
			templates = append(templates, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) != 3 {
		t.Fatalf("pull request templates under %s: %v, want one per CI system", ciDir, templates)
	}
	first, err := os.ReadFile(templates[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range templates[1:] {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(data, first) {
			t.Errorf("%s differs from %s", p, templates[0])
		}
	}
	for _, f := range awsFrameworks {
		t.Run(f.Name, func(t *testing.T) {
			r := renderAWS(t, f.Side, f.Name)
			for path, says := range guideSays {
				doc := string(r.Files[path].Data)
				for _, s := range guideSentences(doc) {
					if operatorOnly.MatchString(s) && !strings.Contains(s, "operator") {
						t.Errorf("%s says, without naming the operator: %q", path, s)
					}
				}
				oneLine := strings.Join(strings.Fields(doc), " ")
				for _, w := range says {
					if !strings.Contains(oneLine, w) {
						t.Errorf("%s lacks %q", path, w)
					}
				}
			}
			var template string
			for p, file := range r.Files {
				if strings.Contains(p, "PULL_REQUEST_TEMPLATE") || strings.Contains(p, "merge_request_templates") {
					template = string(file.Data)
				}
			}
			for _, w := range []string{"If this changes the stack", `"No change to the stack."`, "which of AGENTS.md's review rules don't apply"} {
				if !strings.Contains(template, w) {
					t.Errorf("the pull request template lacks %q", w)
				}
			}
		})
	}
}

// aws-standard's AGENTS.md says how a host name that decides access is
// compared, and where the repository's own tools may fetch from; the
// reviewer guide's adversarial section for security code holds code to both
// and to the domain's common mistakes (#320).
func TestAWSStandardRulesOnHostsAndFetches320(t *testing.T) {
	says := map[string][]string{
		"AGENTS.md": {
			"15. **Host names and what tools fetch:**", "lowercased and loses one trailing dot",
			"plain ASCII LDH", "compared only in that form", "U+00AD", "U+3002", "fullwidth letters",
			"IP literals and punycode (`xn--` labels) are refused unless the code says why",
			"fetch only over `https`, only from hosts named in the code, and follow no redirect",
			"against a digest it already holds", "12, 13, 14 and 15 hold for all",
		},
		"docs/agents/reviewer.md": {
			"## Security code, adversarially", "`AGENTS.md`'s rule 15 on host names",
			"Rule 15 on what tools fetch", "U+00AD", "U+3002", "an `xn--` label",
			"*Common mistakes*", "(after rule 15)",
		},
	}
	for _, f := range awsFrameworks {
		t.Run(f.Name, func(t *testing.T) {
			r := renderAWS(t, f.Side, f.Name)
			for path, want := range says {
				doc := strings.Join(strings.Fields(string(r.Files[path].Data)), " ")
				for _, w := range want {
					if !strings.Contains(doc, w) {
						t.Errorf("%s lacks %q", path, w)
					}
				}
			}
		})
	}
}

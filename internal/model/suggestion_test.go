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
	"strings"
	"testing"
)

func TestIsSuggestion(t *testing.T) {
	filed := FollowUpIssue(FollowUp{Title: "Reject control characters", Body: "Todo text takes them.",
		Criteria: []string{"A todo with a control character is refused"}}, "Agent `reviewer`",
		"http://gitea/apps/todo/pulls/4", 3, "todo-3")
	tests := []struct {
		name   string
		labels []string
		body   string
		want   bool
	}{
		{"a filed follow-up, proposed", []string{LabelProposed}, filed, true},
		{"one filed before v0.6", []string{LabelProposed}, "Text.\n\n---\nSuggested by stand-in while reviewing " +
			"approve for #7 (Task `hello-7`). To have agents do it, label it status/ready.", true},
		{"taken: ready", []string{LabelReady}, filed, false},
		{"a person's proposed issue", []string{LabelProposed}, "Suggested by a colleague over lunch.", false},
		{"no labels", nil, filed, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSuggestion(tc.labels, tc.body); got != tc.want {
				t.Errorf("IsSuggestion = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParsePlanAnswers(t *testing.T) {
	files := map[string]string{PlanModelFile: happyModel, PlanChoicesFile: "- one\n",
		PlanSuggestionsFile: "- container: todo\n  issue: 5\n  answer: take\n  why: The prompt takes input safety.\n"}
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}
	want := []SuggestionAnswer{{Container: "todo", Issue: 5, Answer: AnswerTake, Why: "The prompt takes input safety."}}
	if !reflect.DeepEqual(plan.Answers, want) {
		t.Errorf("answers = %+v, want %+v", plan.Answers, want)
	}

	files[PlanSuggestionsFile] = "- container: todo\n  issue: 5\n  answer: take\n  why: It adds a test.\n  fix: true\n"
	if plan, err := ParsePlan(files); err != nil || len(plan.Answers) != 1 || !plan.Answers[0].Fix {
		t.Errorf("fix: true: answers %+v, err %v; want one fix", plan.Answers, err)
	}
	files[PlanSuggestionsFile] = "- container: todo\n  number: 5\n"
	if _, err := ParsePlan(files); err == nil || !strings.Contains(err.Error(), PlanSuggestionsFile) {
		t.Errorf("an unknown field: err = %v, want one naming %s", err, PlanSuggestionsFile)
	}
	files[PlanSuggestionsFile] = ""
	if plan, err := ParsePlan(files); err != nil || len(plan.Answers) != 0 {
		t.Errorf("an empty file: answers %v, err %v; want none and no error", plan.Answers, err)
	}
}

func TestCheckAnswers(t *testing.T) {
	waiting := []Suggestion{
		{Container: "todo", Number: 5, Title: "Reject control characters", Criteria: true},
		{Container: "todo", Number: 6, Title: "Think about caching"},
	}
	tests := []struct {
		name    string
		answers []SuggestionAnswer
		want    []string // substrings, one per refusal
	}{
		{"take and skip", []SuggestionAnswer{
			{"todo", 5, AnswerTake, "The prompt takes input safety.", false, false},
			{"todo", 6, AnswerSkip, "The prompt skips the rest.", false, false}}, nil},
		{"none", nil, nil},
		{"not waiting", []SuggestionAnswer{{"todo", 7, AnswerSkip, "why", false, false}}, []string{"todo#7, which is not a waiting"}},
		{"another Container's number", []SuggestionAnswer{{"web", 5, AnswerSkip, "why", false, false}},
			[]string{"web#5, which is not a waiting suggestion; answer only those model/suggestions.yaml lists " +
				"(#5 waits in Container todo: a suggestion is its Container and number)"}},
		{"a number that waits nowhere names no Container", []SuggestionAnswer{{"web", 7, AnswerSkip, "why", false, false}},
			[]string{"lists"}},
		{"too many", manyAnswers(MaxSuggestionAnswers + 1), []string{"answers 101 suggestions; answer at most 100"}},
		{"twice", []SuggestionAnswer{{"todo", 5, AnswerSkip, "why", false, false}, {"todo", 5, AnswerTake, "why", false, false}},
			[]string{"twice"}},
		{"no criteria", []SuggestionAnswer{{"todo", 6, AnswerTake, "why", false, false}}, []string{"no acceptance criteria"}},
		{"a fix taken", []SuggestionAnswer{{"todo", 5, AnswerTake, "It adds a test.", true, false}}, nil},
		{"a fix skipped", []SuggestionAnswer{{"todo", 6, AnswerSkip, "The prompt skips it.", true, false}},
			[]string{"skips todo#6 as a fix"}},
		{"unknown answer", []SuggestionAnswer{{"todo", 5, "maybe", "why", false, false}}, []string{`"maybe"`}},
		{"no why", []SuggestionAnswer{{"todo", 5, AnswerTake, " ", false, false}}, []string{"no why"}},
		{"long why", []SuggestionAnswer{{"todo", 5, AnswerTake, strings.Repeat("a", MaxAnswerWhy+1), false, false}},
			[]string{"keep it under"}},
		{"missing one that doesn't wait", []SuggestionAnswer{
			{"todo", 7, AnswerMissing, "The prompt names todo #7.", false, false}}, nil},
		{"missing one that waits", []SuggestionAnswer{{"todo", 5, AnswerMissing, "The prompt names it.", false, false}},
			[]string{"answers todo#5 missing, but it waits for an answer: take or skip it"}},
		{"missing with no why", []SuggestionAnswer{{"todo", 7, AnswerMissing, "", false, false}}, []string{"no why"}},
		{"missing as a fix", []SuggestionAnswer{{"todo", 7, AnswerMissing, "The prompt names it.", true, false}},
			[]string{"answers todo#7 missing as a fix"}},
		{"missing twice", []SuggestionAnswer{{"todo", 7, AnswerMissing, "why", false, false},
			{"todo", 7, AnswerMissing, "why", false, false}}, []string{"twice"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckAnswers(tc.answers, waiting)
			if len(got) != len(tc.want) {
				t.Fatalf("refusals = %v, want %d", got, len(tc.want))
			}
			for i, r := range got {
				if r.Subject != PlanSuggestionsFile || !strings.Contains(r.Reason, tc.want[i]) {
					t.Errorf("refusal %d = %v, want one on %s containing %q", i, r, PlanSuggestionsFile, tc.want[i])
				}
			}
		})
	}
}

// manyAnswers skips todo#5 n times.
func manyAnswers(n int) []SuggestionAnswer {
	out := make([]SuggestionAnswer, n)
	for i := range out {
		out[i] = SuggestionAnswer{"todo", 5, AnswerSkip, "why", false, false}
	}
	return out
}

func TestSuggestionComment(t *testing.T) {
	prompts := []string{"Take the reviewer's suggestions about input safety,\nskip the rest."}
	take := SuggestionComment(SuggestionAnswer{"todo", 5, AnswerTake, "The prompt takes input safety.", false, false}, "todo", 2, prompts)
	for _, want := range []string{"Taken for Brief `todo` in round 2", LabelReady, "The planner: The prompt takes input safety.",
		"> Take the reviewer's suggestions about input safety, skip the rest."} {
		if !strings.Contains(take, want) {
			t.Errorf("take comment %q lacks %q", take, want)
		}
	}
	skip := SuggestionComment(SuggestionAnswer{"todo", 6, AnswerSkip, "Skipped: the rest.", false, false}, "todo", 2, prompts)
	if !strings.HasPrefix(skip, "Closed for Brief `todo` in round 2: not taken.") || strings.Contains(skip, LabelReady) {
		t.Errorf("skip comment = %q", skip)
	}
}

func TestWorkspaceSuggestions(t *testing.T) {
	ws := BriefWorkspace{Brief: "todo", Idea: "A todo list", GitProvider: "gitea", Suggestions: []Suggestion{
		{Container: "web", Repository: "web", Number: 2, Title: "Add\nalt text", URL: "http://gitea/apps/web/issues/2",
			Criteria: true},
		{Container: "api", Repository: "api", Number: 9, Title: "Rate limit", URL: "http://gitea/apps/api/issues/9"},
	}}
	files, err := BriefWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	want := "- container: api\n  repository: api\n  issue: 9\n  title: Rate limit\n" +
		"  url: http://gitea/apps/api/issues/9\n  criteria: false\n" +
		"- container: web\n  repository: web\n  issue: 2\n  title: Add alt text\n" +
		"  url: http://gitea/apps/web/issues/2\n  criteria: true\n"
	if got := files[WorkspaceSuggestionsFile]; got != want {
		t.Errorf("%s =\n%s\nwant\n%s", WorkspaceSuggestionsFile, got, want)
	}
	if !strings.Contains(files[BriefFile], "## Reviewer suggestions\n\n2 wait") {
		t.Errorf("brief.md doesn't say suggestions wait:\n%s", files[BriefFile])
	}

	files, err = BriefWorkspaceFiles(BriefWorkspace{Brief: "todo", Idea: "A todo list", GitProvider: "gitea"})
	if err != nil {
		t.Fatal(err)
	}
	if files[WorkspaceSuggestionsFile] != "[]\n" || strings.Contains(files[BriefFile], "Reviewer suggestions") {
		t.Errorf("with none: %s = %q, brief.md:\n%s", WorkspaceSuggestionsFile, files[WorkspaceSuggestionsFile], files[BriefFile])
	}
}

// TestWorkspaceSuggestionsPastTheStatus takes the cel-lens case (#1019): 62
// suggestions wait across two Containers, more than the status lists, and the
// workspace lists every one, telling the same number in each apart.
func TestWorkspaceSuggestionsPastTheStatus(t *testing.T) {
	tests := []struct {
		name      string
		engine    int // suggestions waiting in each
		extension int
		listed    int
		unlisted  string // what brief.md says past MaxWorkspaceSuggestions
	}{
		{"cel-lens: 62", 30, 32, 62, ""},
		{"past the workspace's bound", 300, 210, MaxWorkspaceSuggestions, "10 more wait unlisted"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var waiting []Suggestion
			add := func(container string, n int) {
				for i := range n {
					number := 340 + i
					waiting = append(waiting, Suggestion{Container: container, Repository: container, Number: number,
						Title: fmt.Sprintf("Suggestion %d", number),
						URL:   fmt.Sprintf("http://gitea/apps/%s/issues/%d", container, number), Criteria: true})
				}
			}
			add("cel-lens-vscode", tc.extension)
			add("cel-lens", tc.engine)
			files, err := BriefWorkspaceFiles(BriefWorkspace{Brief: "cel-lens", Idea: "CEL", GitProvider: "gitea",
				Suggestions: waiting})
			if err != nil {
				t.Fatal(err)
			}
			got := files[WorkspaceSuggestionsFile]
			if n := strings.Count(got, "- container: "); n != tc.listed {
				t.Errorf("%s lists %d, want %d", WorkspaceSuggestionsFile, n, tc.listed)
			}
			for _, want := range []string{
				"- container: cel-lens\n  repository: cel-lens\n  issue: 364\n  title: Suggestion 364\n" +
					"  url: http://gitea/apps/cel-lens/issues/364\n",
				"- container: cel-lens-vscode\n  repository: cel-lens-vscode\n  issue: 364\n",
				"url: http://gitea/apps/cel-lens-vscode/issues/371\n",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("%s lacks %q", WorkspaceSuggestionsFile, want)
				}
			}
			brief := files[BriefFile]
			for _, want := range []string{fmt.Sprintf("%d wait for the person's answer", tc.engine+tc.extension),
				"the same number in two Containers is two suggestions", "`repository` or `url`"} {
				if !strings.Contains(brief, want) {
					t.Errorf("brief.md lacks %q:\n%s", want, brief)
				}
			}
			if tc.unlisted == "" && strings.Contains(brief, "unlisted") ||
				tc.unlisted != "" && !strings.Contains(brief, tc.unlisted) {
				t.Errorf("brief.md, want unlisted %q:\n%s", tc.unlisted, brief)
			}
		})
	}
}

func TestUnansweredLine(t *testing.T) {
	suggestion := "Do this.\n\nSuggested by reviewer-1 while reviewing PR #3 for #2 (Task `todo-2`)."
	a := SuggestionAnswer{Container: "cel-lens-vscode", Issue: 385, Answer: AnswerMissing}
	tests := []struct {
		name         string
		exists, open bool
		labels       []string
		want         string
	}{
		{"gone", false, false, nil, "it doesn't exist."},
		{"closed", true, false, []string{LabelProposed}, "it is closed."},
		{"ready", true, true, []string{LabelReady}, "it is labelled status/ready."},
		{"in progress", true, true, []string{"kind/feature", "status/in-progress"}, "it is labelled status/in-progress."},
		{"not a suggestion", true, true, nil, "it isn't a reviewer's suggestion."},
		{"waits again", true, true, []string{LabelProposed}, "waits for an answer again"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := UnansweredLine(a, FoundIssue(tc.exists, tc.open, tc.labels, suggestion))
			if !strings.HasPrefix(got, "A prompt named cel-lens-vscode#385, which ") || !strings.Contains(got, tc.want) {
				t.Errorf("line = %q, want one containing %q", got, tc.want)
			}
		})
	}
}

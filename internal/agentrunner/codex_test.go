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

package agentrunner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// Codex's tokens: OpenAI counts the cached input in input_tokens, so the
// run's Input is what wasn't cached, and its largest prompt the turn's whole
// input (#58).
func TestCodexTokens(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "harness", HarnessCodex, "change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := parseCodexOutput(data)
	want := model.TokenUsage{Input: 315, CacheRead: 24448, Output: 122, LargestSession: 24763}
	if out.turns != 1 || out.tokens != want || out.answer != "Added the handler and its test." {
		t.Errorf("parseCodexOutput = %+v, want one turn, tokens %+v and the last message", out, want)
	}
	two := []byte(`{"type":"turn.completed","usage":{"input_tokens":100,"cached_input_tokens":0,"output_tokens":5}}
{"type":"item.completed","item":{"type":"agent_message","text":"first"}}
not json
{"type":"item.completed","item":{"type":"agent_message","text":"  "}}
{"type":"turn.completed","usage":{"input_tokens":300,"cached_input_tokens":250,"output_tokens":7}}
`)
	out = parseCodexOutput(two)
	want = model.TokenUsage{Input: 150, CacheRead: 250, Output: 12, LargestSession: 300}
	if out.turns != 2 || out.tokens != want || out.answer != "first" {
		t.Errorf("two turns: %+v, want tokens %+v and the last message with words", out, want)
	}
}

// A sandbox on the model proxy sends Codex to the proxy's OpenAI upstream
// with a placeholder key; one with its own key keeps it, and one without the
// proxy is left alone (docs/plans/harnesses.md, decisions 4 and 5).
func TestCodexProxyEnv(t *testing.T) {
	for _, tc := range []struct {
		name string
		vars map[string]string
		want []string
	}{
		{"no proxy: Codex talks to OpenAI", map[string]string{envCodexAPIKey: "sk-own"}, nil},
		{"the proxy, no key: a placeholder", map[string]string{EnvModelBaseURL: "http://c4-model-proxy.ns.svc:8080/"},
			[]string{"OPENAI_BASE_URL=http://c4-model-proxy.ns.svc:8080/upstreams/openai", "CODEX_API_KEY=c4-model-proxy"}},
		{"the Agent's own upstream", map[string]string{EnvModelBaseURL: "http://p:8080", EnvModelUpstream: "local"},
			[]string{"OPENAI_BASE_URL=http://p:8080/upstreams/local", "CODEX_API_KEY=c4-model-proxy"}},
		{"the proxy and a key of the sandbox's own: kept", map[string]string{EnvModelBaseURL: "http://p:8080",
			envOpenAIAPIKey: "sk-own"}, []string{"OPENAI_BASE_URL=http://p:8080/upstreams/openai"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := codexProxyEnv(func(name string) string { return tc.vars[name] })
			if !slices.Equal(got, tc.want) {
				t.Errorf("codexProxyEnv = %q, want %q", got, tc.want)
			}
		})
	}
	agent := AgentFor(Job{Harness: HarnessCodex, Model: "gpt-5.1-codex"},
		func(name string) string { return map[string]string{EnvModelBaseURL: "http://p:8080"}[name] }, "/self")
	want := CodexAgent{Model: "gpt-5.1-codex",
		Env: []string{"OPENAI_BASE_URL=http://p:8080/upstreams/openai", "CODEX_API_KEY=c4-model-proxy"}}
	if a, ok := agent.(CodexAgent); !ok || a.Model != want.Model || !slices.Equal(a.Env, want.Env) || a.Command != nil {
		t.Errorf("AgentFor(codex) = %#v, want %#v", agent, want)
	}
	if _, ok := agent.(sessionKeeper); ok {
		t.Error("Codex keeps sessions; decision 2 says its one session runs to its end")
	}
}

// What Codex and OpenAI say when the service is down, and words of the
// agent's own that only look like it (#58).
func TestCodexUnavailable(t *testing.T) {
	for _, s := range []string{
		"exceeded retry limit, last status: 429 Too Many Requests",
		"unexpected status 503 Service Unavailable: upstream connect error",
		"You've hit your usage limit. Upgrade to Pro or try again later.",
		"Quota exceeded. Check your plan and billing details.",
		`{"error":{"type":"insufficient_quota"}}`,
		"stream disconnected before completion: error sending request",
		"unexpected status 401 Unauthorized: Incorrect API key provided",
		"An error occurred: server_error",
	} {
		if down, at := codexUnavailable(s, time.Now()); !down || !at.IsZero() {
			t.Errorf("codexUnavailable(%q) = %v, %v; want true and no time", s, down, at)
		}
	}
	for _, s := range []string{
		"the tool crashed",
		"make test: FAIL TestHandler: want status 200, got 500",
		"Added a 429 response for too many uploads.",
		"exit status 1",
	} {
		if down, _ := codexUnavailable(s, time.Now()); down {
			t.Errorf("codexUnavailable(%q) = true; it is the agent's own failure", s)
		}
	}
}

// A Codex run with no completed turn and no failure is an error, not an
// empty answer.
func TestCodexWithoutATurn(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "codex")
	body := "#!/bin/sh\ncat >/dev/null\necho '{\"type\":\"thread.started\",\"thread_id\":\"t\"}'\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil { //nolint:gosec // a test's own script
		t.Fatal(err)
	}
	_, usage, err := CodexAgent{Command: []string{script}}.RunReportingUsage(context.Background(), dir, "p")
	if err == nil || usage.Tokens != nil || usage.Reported {
		t.Errorf("a run with no turn: usage %+v, error %v; want an error and nothing reported", usage, err)
	}
}

// TestRecordedRuns holds each harness's parser to the real runs a person
// recorded with the record-harness.sh script, in testdata/harness/<name>/recorded
// (docs/plans/harnesses.md, decision 11). A harness with none is skipped:
// it is experimental, held by its documentation's examples alone.
func TestRecordedRuns(t *testing.T) {
	for _, h := range harnesses {
		t.Run(h.Name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join("testdata", "harness", h.Name, "recorded")); err != nil {
				t.Skipf("no recorded run of %s: the record-harness script records one", h.Name)
			}
			agent, _, _ := standInCLI(t, h, "recorded/change", 0)
			answer, usage, err := agent.(UsageReporter).RunReportingUsage(context.Background(), t.TempDir(), "p")
			if err != nil || answer == "" || usage.Tokens == nil || usage.Tokens.Output == 0 {
				t.Errorf("the recorded change: answer %q, tokens %+v, error %v", answer, usage.Tokens, err)
			}
			agent, _, _ = standInCLI(t, h, "recorded/review", 0)
			answer, err = agent.Run(context.Background(), t.TempDir(), "p")
			if v, verr := ParseVerdict(answer); err != nil || verr != nil || v.Verdict != VerdictApprove {
				t.Errorf("the recorded review: answer %q (%v) gave %+v (%v)", answer, err, v, verr)
			}
			agent, _, _ = standInCLI(t, h, "recorded/blocked", 0)
			answer, err = agent.Run(context.Background(), t.TempDir(), "p")
			if note := model.BlockedNote(answer); err != nil || note == "" {
				t.Errorf("the recorded Blocked line: answer %q (%v) gave no note", answer, err)
			}
		})
	}
}

// Claude Code goes to the proxy's Anthropic path the operator sets, unless
// its Agent names an upstream of its own (#58, step 5).
func TestClaudeProxyEnv(t *testing.T) {
	for _, tc := range []struct {
		name string
		vars map[string]string
		want []string
	}{
		{"no proxy", map[string]string{EnvModelUpstream: "local"}, nil},
		{"the proxy, no upstream: the operator's ANTHROPIC_BASE_URL", map[string]string{EnvModelBaseURL: "http://p:8080"}, nil},
		{"the proxy and an upstream", map[string]string{EnvModelBaseURL: "http://p:8080/", EnvModelUpstream: "litellm"},
			[]string{"ANTHROPIC_BASE_URL=http://p:8080/upstreams/litellm"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := func(name string) string { return tc.vars[name] }
			if got := claudeProxyEnv(env); !slices.Equal(got, tc.want) {
				t.Errorf("claudeProxyEnv = %q, want %q", got, tc.want)
			}
			agent, ok := AgentFor(Job{Harness: HarnessClaudeCode}, env, "").(ClaudeAgent)
			if !ok || !slices.Equal(agent.Env, tc.want) {
				t.Errorf("AgentFor(claude-code).Env = %q, want %q", agent.Env, tc.want)
			}
		})
	}
}

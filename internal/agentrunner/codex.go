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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
)

// The Codex harness (docs/plans/harnesses.md, step 4) is experimental: its
// parser is written against the event stream OpenAI's documentation of
// `codex exec --json` shows, and nobody has recorded a real run yet
// (hack/record-harness.sh codex records one).

// CodexAgent runs OpenAI's Codex CLI headless, `codex exec --json`. The
// sandbox is the fence, so it runs without approvals and without Codex's
// own sandbox. Its one session runs to its end: Codex compacts its own
// context, and has no hook to pause it between tool calls (decision 2).
type CodexAgent struct {
	// Command is the CLI and its flags; the prompt goes to its standard input.
	Command []string
	// Env is added to the agent's environment.
	Env []string
	// Model is passed with --model; empty leaves the CLI's default.
	Model string
}

// DefaultCodexCommand runs Codex once, headless, printing its events as
// JSON lines, so the run's tokens can be read. The prompt's "-" is added
// last, after the model.
var DefaultCodexCommand = []string{
	"codex", "exec", "--json", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check",
}

// What the Codex harness sets when the operator hands it the model proxy:
// the proxy's upstream for OpenAI, and a placeholder key Codex needs to
// start and the proxy drops (decision 4).
const (
	codexUpstream       = "openai"
	envOpenAIBaseURL    = "OPENAI_BASE_URL"
	envCodexAPIKey      = "CODEX_API_KEY"  //nolint:gosec // an environment variable's name
	envOpenAIAPIKey     = "OPENAI_API_KEY" //nolint:gosec // an environment variable's name
	codexProxyKeyHolder = "c4-model-proxy" //nolint:gosec // a placeholder the proxy drops, not a credential
)

// codex is OpenAI's Codex CLI: the job's model, and with EnvModelBaseURL
// the model proxy's OpenAI upstream. With EnvAgentCommand it runs that
// command instead.
var codex = Harness{
	Name: HarnessCodex,
	Agent: func(job Job, env func(string) string, _ string) Agent {
		agent := CodexAgent{Model: job.Model}
		if command := strings.Fields(env(EnvAgentCommand)); len(command) > 0 {
			agent.Command = command
		}
		agent.Env = codexProxyEnv(env)
		return agent
	},
	Unavailable: codexUnavailable,
}

// codexProxyEnv is what a sandbox on the model proxy adds to Codex's
// environment: its base URL, the proxy's OpenAI upstream or the Agent's
// own (EnvModelUpstream), and a placeholder
// key when the sandbox has none of its own. Without EnvModelBaseURL, none:
// Codex talks to OpenAI with the Agent's own key.
func codexProxyEnv(env func(string) string) []string {
	base := strings.TrimRight(env(EnvModelBaseURL), "/")
	if base == "" {
		return nil
	}
	upstream := cmp.Or(env(EnvModelUpstream), codexUpstream)
	out := []string{envOpenAIBaseURL + "=" + base + "/upstreams/" + upstream}
	if env(envCodexAPIKey) == "" && env(envOpenAIAPIKey) == "" {
		out = append(out, envCodexAPIKey+"="+codexProxyKeyHolder)
	}
	return out
}

// Run runs the agent in dir and returns its final answer.
func (a CodexAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	answer, _, err := a.RunReportingUsage(ctx, dir, prompt)
	return answer, err
}

// RunReportingUsage runs Codex in dir and returns its last message and the
// tokens it used, from its --json events. Codex reports no cost: the
// manager's price table may work one out (decision 7).
func (a CodexAgent) RunReportingUsage(ctx context.Context, dir, prompt string) (string, Usage, error) {
	command := a.Command
	if len(command) == 0 {
		command = DefaultCodexCommand
	}
	command = slices.Clone(command)
	if a.Model != "" {
		command = append(command, "--model", a.Model)
	}
	command = append(command, "-")
	cmd := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // the Agent's command; running it is the runner's job
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Env = append(os.Environ(), a.Env...)
	cmd.WaitDelay = stopWait
	// Ending the run ends what its tools started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	out := parseCodexOutput(stdout.Bytes())
	var usage Usage
	if out.turns > 0 {
		usage.Tokens = &out.tokens
	}
	switch {
	case runErr != nil || out.failed:
		why := strings.Join(append(out.errors, stderr.String()), "\n")
		if runErr == nil {
			runErr = fmt.Errorf("its turn failed")
		}
		return "", usage, fmt.Errorf("%s failed: %v: %s", command[0], runErr, tail(why, 1500))
	case !out.streamed:
		// Plain text output, from a custom command.
		return strings.TrimSpace(stdout.String()), usage, nil
	case out.turns == 0:
		return "", usage, fmt.Errorf("%s ended without a completed turn: %s", command[0],
			tail(stdout.String()+"\n"+stderr.String(), 1500))
	}
	return out.answer, usage, nil
}

// codexEvent is one line of `codex exec --json`.
type codexEvent struct {
	Type string `json:"type"`
	// Item is an item.* event's item; an agent_message's Text is its words.
	Item *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
	// Usage is a turn.completed's tokens. InputTokens counts the cached ones
	// too, as OpenAI's API does.
	Usage *struct {
		InputTokens       int64 `json:"input_tokens"`
		CachedInputTokens int64 `json:"cached_input_tokens"`
		OutputTokens      int64 `json:"output_tokens"`
	} `json:"usage"`
	// Message is an error event's; Error a turn.failed's.
	Message string `json:"message"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// codexOutput is what a run's events say.
type codexOutput struct {
	// answer is the last agent message.
	answer string
	tokens model.TokenUsage
	// turns counts the completed turns.
	turns int
	// failed means a turn failed; errors are the stream's error messages.
	failed bool
	errors []string
	// streamed means the output had events at all.
	streamed bool
}

// parseCodexOutput reads Codex's JSON lines. A turn's prompt, its input
// tokens, is how full the session got: the largest is LargestSession.
func parseCodexOutput(stdout []byte) codexOutput {
	var out codexOutput
	for raw := range bytes.SplitSeq(stdout, []byte("\n")) {
		var e codexEvent
		if json.Unmarshal(raw, &e) != nil || e.Type == "" {
			continue
		}
		out.streamed = true
		switch e.Type {
		case "item.completed":
			if e.Item != nil && e.Item.Type == "agent_message" && strings.TrimSpace(e.Item.Text) != "" {
				out.answer = strings.TrimSpace(e.Item.Text)
			}
		case "turn.completed":
			out.turns++
			if u := e.Usage; u != nil {
				cached := min(u.CachedInputTokens, u.InputTokens)
				out.tokens.Add(model.TokenUsage{Input: u.InputTokens - cached, CacheRead: cached,
					Output: u.OutputTokens, LargestSession: u.InputTokens})
			}
		case "turn.failed":
			out.failed = true
			if e.Error != nil && e.Error.Message != "" {
				out.errors = appendNew(out.errors, e.Error.Message)
			}
		case "error":
			if e.Message != "" {
				out.errors = appendNew(out.errors, e.Message)
			}
		}
	}
	return out
}

// appendNew appends s unless it is the last of list already.
func appendNew(list []string, s string) []string {
	if len(list) > 0 && list[len(list)-1] == s {
		return list
	}
	return append(list, s)
}

// codexUnavailableSigns are what Codex and OpenAI's API say when the
// service, not the agent, can't go on: a rate or usage limit, a spent
// quota, a temporary server error (429 or any 5xx) or overload, a dropped
// stream, and a key the service refuses.
var codexUnavailableSigns = regexp.MustCompile(`(?i)\b(?:status:?|unexpected status) (?:429|5\d\d)\b|` +
	`\b429 too many requests\b|\b5\d\d (?:internal server error|bad gateway|service unavailable|gateway timeout)\b|` +
	`usage limit|rate limit|rate_limit_exceeded|quota exceeded|insufficient_quota|\bserver_error\b|overloaded|` +
	`stream disconnected|\b401 unauthorized\b|invalid_api_key|incorrect api key`)

// codexUnavailable reports whether output says OpenAI's service is
// unavailable. Codex says no time it is back.
func codexUnavailable(output string, _ time.Time) (bool, time.Time) {
	return codexUnavailableSigns.MatchString(output), time.Time{}
}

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

// Command thopus-agent runs inside an agent's sandbox. It reads its job from the
// environment, does it with the agent, and writes one JSON result to the
// termination message file, where the operator reads it. It exits 0 when it
// could report; the result says whether the work succeeded.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JairJosafath/thopus/internal/agentrunner"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == agentrunner.SessionGuardCommand {
		os.Exit(agentrunner.SessionGuardMain(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == agentrunner.PauseGuardCommand {
		os.Exit(agentrunner.PauseGuardMain(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	resultPath := flag.String("result", "/dev/termination-log", "where to write the JSON result")
	workdir := flag.String("workdir", "/workspace/repo", "where to clone the repository")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	result := run(ctx, *workdir)
	slog.Info("Finished job", "role", result.Role, "commit", result.Commit, "verdict", result.Verdict,
		"paused", result.Paused, "error", result.Error)
	fmt.Println(result.Summary)
	if err := os.WriteFile(*resultPath, result.Encode(), 0o600); err != nil {
		slog.Error("Failed to write the result", "path", *resultPath, "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, workdir string) agentrunner.Result {
	job, err := agentrunner.JobFromEnv(os.Getenv)
	if err != nil {
		return agentrunner.Result{Role: os.Getenv(agentrunner.EnvRole), Error: "thopus-agent: " + err.Error()}
	}
	slog.Info("Starting job", "role", job.Role, "container", job.Container, "brief", job.Brief, "branch", job.Branch,
		"round", job.Round)
	if err := os.MkdirAll(workdir, 0o750); err != nil {
		return agentrunner.Result{Role: job.Role, Error: err.Error()}
	}
	// For an Agent whose own GOPROXY names the Git host's registry, and for
	// uv's installs from the owner's index.
	home, err := os.UserHomeDir()
	if err == nil {
		err = agentrunner.WriteNetrc(home, job)
	}
	if err != nil {
		return agentrunner.Result{Role: job.Role, Error: "thopus-agent: .netrc: " + err.Error()}
	}
	// For npm's installs of the owner's scope.
	if err := agentrunner.WriteNpmrc(home, job); err != nil {
		return agentrunner.Result{Role: job.Role, Error: "thopus-agent: .npmrc: " + err.Error()}
	}
	// The project's other repositories, read with their own credential (#418).
	if err := agentrunner.SetUpReadAccess(ctx, home, job); err != nil {
		return agentrunner.Result{Role: job.Role, Error: "thopus-agent: read credential: " + err.Error()}
	}
	// A token the factory mints again during the run reaches .netrc (#418).
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	go agentrunner.WatchCredentials(watchCtx, job, home, agentrunner.CredentialsEvery)
	stopProxy, err := serveGoProxy(job)
	if err != nil {
		return agentrunner.Result{Role: job.Role, Error: "thopus-agent: Go module proxy: " + err.Error()}
	}
	defer stopProxy()
	return agentrunner.Run(ctx, job, agentFor(job), workdir)
}

// serveGoProxy serves the job's Go module proxy on loopback, where GOPROXY
// points, while the agent works; the returned func stops it.
func serveGoProxy(job agentrunner.Job) (func(), error) {
	proxy, err := agentrunner.NewGoProxy(job)
	if err != nil || proxy == nil {
		return func() {}, err
	}
	ln, err := net.Listen("tcp", agentrunner.GoProxyAddr)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = server.Serve(ln) }()
	return func() { _ = server.Close() }, nil
}

// agentFor picks the job's agent by its harness (agentrunner.AgentFor), with
// thopus-agent itself as the guard of a harness that guards its sessions.
func agentFor(job agentrunner.Job) agentrunner.Agent {
	self, err := os.Executable()
	if err != nil {
		slog.Error("Running sessions unguarded, and paused only between steps: thopus-agent can't find itself",
			"error", err)
		self = ""
	}
	return agentrunner.AgentFor(job, os.Getenv, self)
}

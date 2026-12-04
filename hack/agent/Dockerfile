# syntax=docker/dockerfile:1
# The agent image: thopus-agent and Claude Code on a toolchain image (BASE: the minimal
# one in hack/toolchain-base by default, or hack/toolchain-go), so the agent
# checks its work with exactly the tools CI uses. Tasks run it in an Agent Sandbox.
# It holds thopus-env too: the agent runs commands in a leased test environment
# with it, and a local environment's lease pod copies it in from this image
# (docs/plans/done/test-environments.md, T4).
# Build from the repository root: docker build -f hack/agent/Dockerfile .
ARG BASE=thopus/base:dev
FROM golang:1.26.11@sha256:dd1390438221f8eeb6ac8d2c298a22a55a7212a09d2e66bee100f6103e036d62 AS build
WORKDIR /src
COPY go.mod go.sum ./
# go mod download retries (retry: 5 tries, 10 to 40 seconds apart), so one
# slow handshake with the module proxy doesn't fail a release (#1494).
RUN --mount=type=cache,target=/go/pkg/mod \
    retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
    && retry go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /thopus-agent ./cmd/thopus-agent \
    && CGO_ENABLED=0 go build -o /thopus-env ./cmd/thopus-env

FROM ${BASE}
# Every harness's CLI, pinned, so an Agent's harness picks and not its image
# (docs/plans/harnesses.md, decision 9): Claude Code, and Codex, which is
# experimental (step 4). hack/agent/harnesses pins them with a lockfile, so
# npm ci checks every package's integrity (Scorecard Pinned-Dependencies);
# bump one with npm install --package-lock-only NAME@VERSION there.
COPY hack/agent/harnesses/package.json hack/agent/harnesses/package-lock.json /opt/harnesses/
RUN npm ci --prefix /opt/harnesses --fetch-retries=5 --no-audit --no-fund && npm cache clean --force \
    && ln -s /opt/harnesses/node_modules/.bin/claude /usr/local/bin/claude \
    && ln -s /opt/harnesses/node_modules/.bin/codex /usr/local/bin/codex \
    && claude --version && codex --version
COPY --from=build /thopus-agent /usr/local/bin/thopus-agent
COPY --from=build /thopus-env /usr/local/bin/thopus-env
# IS_SANDBOX: the pod is the sandbox, so Claude Code may skip permission prompts
# as root. The rest keeps the CLI from updating itself or phoning home for
# anything but the model.
ENV IS_SANDBOX=1 \
    DISABLE_AUTOUPDATER=1 \
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 \
    DISABLE_TELEMETRY=1
ENTRYPOINT ["/usr/local/bin/thopus-agent"]

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE

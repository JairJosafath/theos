# Development environment

thopus develops directly on Linux, WSL or macOS, without a dev container. VS
Code sets the environment up when you open the folder, and everything the
project downloads or writes lives in `.dev/` inside the checkout. Delete the
folder and the project is gone from the machine.

## Supported systems

| System | Status |
| --- | --- |
| Linux (amd64, arm64) | Supported; what the owner's devices and CI run. |
| WSL 2 on Windows | Supported, as Linux. |
| macOS (Apple silicon and Intel) | Supported with Homebrew (#54). The *macOS* workflow runs `./dev setup` and the shell tests on GitHub's hosted Mac; a person's run of `make check` and Kind on a Mac is #366. |
| Windows without WSL | Not supported. |

On macOS, `./dev setup` needs Apple's command line tools (`xcode-select
--install`) and [Homebrew](https://brew.sh). It installs with Homebrew what macOS
lacks and the scripts under `hack/` are written for: bash 4 or later (macOS
ships 3.2; `./dev` runs again under Homebrew's), GNU make 4 (Apple's is 3.81),
the GNU userland (coreutils, sed, grep, findutils, tar, awk, diffutils) and
`flock`. The project environment (`hack/dev/env.sh`) puts the GNU tools first
on `PATH` under their plain names, so `sed -i`, `readlink -f`, `date -d` and
the rest behave as on Linux. That holds in the project shell and under `./dev
run`: run `make` there, not from a terminal outside it. Your own shell keeps
macOS's tools. The tools `./dev setup` downloads are the darwin builds, each
checked against the sha256 its publisher lists, as on Linux.

What doesn't run on macOS: `make gitea-local`, and with it `make test-gitea`
and `make seed-local` (the Gitea binary it downloads is Linux's, and it starts
Gitea with `setsid`), and the tiers that build Linux images or run Kind need
Docker Desktop or Colima (`brew install colima docker`, then `colima start`),
checked by a person in #366.

## Getting started

You need git, the GitHub CLI (`gh`), VS Code (on Windows with the WSL
extension), and Docker: on Windows Docker Desktop with WSL integration turned
on for your distro, on macOS Docker Desktop or Colima (none of it on a lite
device).

```sh
git clone https://github.com/JairJosafath/thopus.git
cd thopus
code .
```

When the folder opens, the **Dev: open** task runs `./dev setup`. The first run
takes a few minutes; after that it only checks and finishes in seconds. On
Linux, if git or a C compiler is missing, it asks for your sudo password once
to install them with apt; on macOS it installs what is missing with Homebrew,
without sudo. Then open a new terminal: it starts in the project shell.

The first time, VS Code may ask whether to allow automatic tasks for this
folder. Choose **Allow**.

Log in once per machine: `gh auth login` and `gh auth setup-git` (machine-wide;
`hack/lib/github.sh` takes its token from the git credential helper), and
`claude` in the project shell (per project, stored in `.dev/claude`).

Git needs an identity on the device, or no session can commit:
`git config --global user.name 'Your Name'` and
`git config --global user.email 'you@example.com'`. `./dev setup` says so when
it is missing. Set it in
`~/.gitconfig`, not under `~/.config/git/`: the project shell points
`XDG_CONFIG_HOME` into `.dev/`, so git in a session does not read that folder.

## The `dev` script

| Command | What it does |
| --- | --- |
| `./dev setup` | Downloads what is missing into `.dev/`. Safe to run again. |
| `./dev setup --lite` | The same without Kind, kubectl, Helm and Docker, and with `THOPUS_CLUSTER=none`. The choice is remembered. |
| `./dev setup --full` | Switches a lite device back. |
| `./dev setup --upgrade` | Downloads the newest version of every tool again. |
| `./dev shell` | Opens the project shell outside VS Code, for example in Windows Terminal. |
| `./dev run CMD` | Runs one command with the project environment, for example `./dev run go test ./...`. |
| `./dev clean` | Deletes the Makefile tools left in each checkout's and worktree's `bin/` from before they moved to `.dev/make/bin/`. |
| `./dev nuke` | Deletes this project's Kind clusters and all of `.dev/`, after asking; in a worktree, only the worktree's own `.dev/` or link. |

The same actions are VS Code tasks (**Terminal → Run Task → Dev: …**).

A lite device runs every test tier but Kind
([docs/dev/testenv.md](docs/dev/testenv.md#test-tiers)), and those tiers are
the gate, so it verifies every issue:

- `make check`: the table tests, every template rendered, the YAML validated
  offline against the CRDs and their CEL rules, envtest, and the UI's check
  (`make ui-test`: typecheck, eslint, Prettier and its tests).
- `make test-gitea`, which tests `internal/gitprovider` against a Gitea of this
  checkout's own (`make gitea-local`, no Kubernetes; see
  [docs/dev/testenv.md](docs/dev/testenv.md#local-gitea)), and `make
  seed-local`, which seeds that Gitea like Kind's.

Kind runs only when a human asks (`THOPUS_HUMAN_CLUSTER=1`; agents never lease a
cluster), and no issue needs it: the `needs/cluster` label is gone, and `pick`
hands a lite device every ready issue. What only a real node would catch
(Agent Sandbox pods running, node or kubelet behaviour, the Gitea Actions
runner itself) is not tested before release.

## What lives where

| Path | Contents |
| --- | --- |
| `.dev/tools/` | Go (newest 1.26.x) and Node.js (newest LTS) |
| `.dev/bin/` | kubebuilder, Kind, kubectl, Helm, uv, jq, fzf |
| `.dev/gnubin/` | macOS only: `awk` as GNU awk, where Homebrew's gawk has no `gnubin/` |
| `.dev/npm/` | Claude Code and the Dev Container CLI |
| `.dev/go/`, `.dev/cache/` | Go workspace, module cache, build cache, gopls, uv, npm |
| `.dev/kube/config` | Contexts of the Kind clusters created from this folder |
| `.dev/zsh/` | oh-my-zsh, plugins and shell history |
| `.dev/claude/` | Claude Code login, settings and history for this project |
| `.dev/secrets/claude-token` | The agents' Claude token, mode 0600; `make claude-secret` stores it once in the Kind cluster's `thopus-system`, where the model proxy reads it ([docs/dev/devices.md](docs/dev/devices.md#the-agents-claude-token)) |
| `.dev/make/bin/` | Tools the Makefile downloads (controller-gen, golangci-lint, kustomize, setup-envtest and the envtest binaries in `k8s/`), under versioned names |
| `bin/` | What `make build` writes (`bin/manager`) |

`hack/dev/env.sh` sets the variables that point every tool at `.dev/`, and
`hack/dev/zshrc` is the shell configuration. Both are versioned; `.dev/` is not.

## Worktrees

A git worktree needs no setup of its own. `hack/dev/env.sh` points `./dev run`,
`./dev shell` and the project shell of a worktree at the main checkout's `.dev/`,
so tools and caches exist once per device, also when make, a test or VS Code made
a `.dev/` in the worktree first. `./dev setup` in a worktree links the main
checkout's `.dev/` there for VS Code, whose settings name the folder's own
`.dev/`. Where the worktree already has a `.dev/` of its own, `./dev setup` says so
and leaves it: `./dev nuke` deletes it, never the main checkout's or a Kind
cluster, and `./dev setup` then links. In a linked worktree `./dev nuke` removes
only the link.

The Makefile finds the main checkout through git, so a worktree without the link
(one git made by hand) uses the same `.dev/make/bin/`. Several worktrees can install
into it at once: each tool installs under a lock and appears under its versioned
name only when complete. Before this, every checkout had its own tools in `bin/`;
`./dev clean` deletes them in the main checkout and every worktree, once no branch
in flight still predates the change.

## Removing the project

Delete the folder. Every tool, cache, login and the shell history go with it;
Go's module cache is kept writable (`GOFLAGS=-modcacherw`) so a plain delete
works, from WSL or from Windows Explorer.

What lives outside the folder belongs to the machine, not the project:

- **Docker and the GitHub CLI**, installed before the repo. Kind clusters run
  in Docker: delete them first with `./dev nuke`, or later in Docker Desktop.
- **VS Code extensions**, in `~/.vscode-server`, shared with other projects.
- **System packages** (git, zsh, make, gcc), and on macOS the Homebrew
  formulae `./dev setup` installed (`BREW_FORMULAE` in `dev`).

## Troubleshooting

- **The Go extension can't find Go.** Check that `.dev/tools/go/bin/go` exists
  (run **Dev: set up environment**), then reload the window. If it still fails,
  set `go.alternateTools` in `.vscode/settings.json` to the absolute path.
- **The Kubernetes panel shows no clusters.** Run **Kubernetes: Set Kubeconfig**
  and choose `.dev/kube/config`.
- **Folder-open tasks don't start.** Set `"task.allowAutomaticTasks": "on"` in
  your user settings as well, or run **Dev: open** by hand.
- **`./dev: Permission denied`.** Run `chmod +x dev` once (or `bash dev setup`).
- **Runners offline: CI runs wait in the queue.** While the repository variable
  `RUNS_ON` is `self-hosted`, every job runs on the runners in containers on
  the device's Docker (`make gh-runner`, [docs/dev/devices.md](docs/dev/devices.md#github-actions-on-self-hosted-runners)).
  On WSL that Docker is Docker Desktop, so the runners need it running, with
  WSL integration on for this distro (Settings > Resources > WSL integration).
  They stop when it stops and come back when it starts, and GitHub has no other
  runner to fall back on: a queued run never fails, it waits. When Docker
  Desktop comes back without their containers, the keeper
  (`hack/gh-runner/gh-runner.sh install`) makes them again within 2 minutes. Nothing reports
  a run that waits for a runner since the relay watch was retired, so look
  when a check stays queued. Run `make gh-runner-status`.
  It says whether Docker answers from this distro, whether each container is up, and
  whether GitHub sees each runner online, and what to do: start Docker
  Desktop, or run `make gh-runner RUNNERS=N` to start the containers that are
  down. Switching `RUNS_ON` back to GitHub's runners is the owner's call.
  A pull request from a fork never uses these runners: its jobs run on
  GitHub's hosted `ubuntu-latest` whatever `RUNS_ON` says, so a stranger's
  code doesn't run on a device (#49; `hack/check-workflows.sh` keeps it so).

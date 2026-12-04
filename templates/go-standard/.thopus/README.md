# go-standard (Standard)

How Go code in a thopus Container is written, checked and reviewed: a strict
golangci-lint v2 config, the agent guide and role guides, offline style digests,
issue and pull request templates, and the `make check` contract CI runs.

- **Supports:** `cli`; Frameworks: `go-cli`
- **Writes:** `.golangci.yml`, `Makefile`, `.editorconfig`, `AGENTS.md`,
  `docs/style/`, `docs/agents/implementer.md`, `docs/agents/reviewer.md`,
  `.gitea/workflows/check.yaml`, `.gitea/ISSUE_TEMPLATE/task.md`,
  `.gitea/PULL_REQUEST_TEMPLATE.md`
- **Lints:** golangci-lint v2.14 with the standard linters plus 27 more and a
  curated revive rule set; gofumpt and goimports as formatters. No exclusion
  presets, no per-line deduplication, no caps on findings. Every linter was
  checked to fire on code written to break it.
- **Tools** (since v1.10.0, #278): `AGENTS.md`'s Tools section names the
  versions `make check` runs with, the toolchain image's: Go 1.26.11,
  golangci-lint 2.14.0, Node 24.21.0 and uv 0.12.21. `.golangci.yml`, the
  Framework's `go.mod`, README and devcontainer agree with it;
  `TestGoStandardsNameOneSetOfToolVersions278` in thopus checks them against
  `hack/toolchain-go/Dockerfile`.
- **Fake secrets** (since v1.11.0, #279): fixtures and canaries in a real
  credential's format live in `*_fakesecrets.go` and `*_fakesecrets_test.go`;
  `.golangci.yml` turns gosec's G101 off there alone, and `docs/style/go.md`
  names the files for GitGuardian and gitleaks and says when `nilerr` may be
  silenced. Agents run `make check-light` before each commit and `make check`
  before each push.
- **Size and complexity** (since v1.12.0, #262): cyclop (10), gocognit (15),
  nestif (4), maintidx (20), funlen (60 lines, 40 statements; not in
  `_test.go`), lll (120) and revive's `file-length-limit` (300 lines of code),
  `argument-limit` (5) and `function-result-limit` (3). A limit is never
  raised in a task.
- **Check contract:** `make check` = `go mod download`, `go mod tidy -diff`,
  `golangci-lint fmt --diff`, `go vet`, `golangci-lint run`,
  `go test -race -count=1`. `.gitea/workflows/check.yaml` runs it on pull
  requests and on `main` on a runner labelled `go`, under the status context
  `check / check`, which the protected `main` requires (Gitea Actions' check contexts, `model.CI` in `internal/model/ci.go`).
  A change to only `CHANGELOG.md`, `docs/` or images (`.png`, `.jpg`, `.gif`,
  `.svg`) skips the steps after the checkout and passes, so the context still
  reports; any other file, `README.md` included, or a first push runs them.
  It keeps the toolchain image's Go build cache, which the image ships warm;
  nothing in this Standard redirects `GOCACHE`. The factory publishes its
  apps' released modules to the owner's Gitea package registry, under
  `thopus.local` paths: a step before `make check` downloads the ones
  `go.sum` lists with `GOPROXY` set to the registry alone (the job's token
  in `~/.netrc`), and `make check` runs with `GOPRIVATE=thopus.local`, so
  no proxy is asked for them; other modules come from proxy.golang.org. The
  factory's agent pods send those paths to the registry alone too.
- **Checks before a release** (`checksBeforeRelease: true`): with the
  Container's `checks: BeforeRelease`, `check.yaml` renders a `check` job that
  runs `make check-light` (`go mod download`, `go mod tidy -diff`,
  `golangci-lint fmt --diff`, `go vet`, `golangci-lint run` and `make build`;
  no tests) on pull requests and on `main`, with the same skip, and a `full`
  job that runs `make check` on a push to a `release-check/**` branch,
  whatever the push changes (status context `check / full (push)`). With
  `EveryChange`, the default, it renders as before.
- **Releases:** `make build` writes `bin/<container>`; `make dist` cross-compiles
  `dist/<container>_<os>_<arch>[.exe]` for Linux, macOS and Windows on amd64 and
  arm64, with `CGO_ENABLED=0`, `-trimpath`, `-X main.version=$(VERSION)` and a
  `SHA256SUMS`. `VERSION` defaults to `git describe --tags --always --dirty`;
  gitea-release passes the tag.
- **Framework contract:** the main package is the module root (`.`) and has a
  package-level `version` string variable for `-ldflags -X`, as go-cli's
  `main.go` does.
- **Role guides:** `docs/agents/implementer.md` and `docs/agents/reviewer.md`,
  which the factory gives its implementer and reviewer Agents, read from `main`.
- **Role subagents** (since v1.8.0, #259): `.claude/agents/` holds the Claude
  Code subagents the role guides name: the reviewer's three read-only lenses
  (`review-correctness`, `review-security`, `review-style`) and the
  implementer's read-only `explorer` and its `test-writer`. The guides say
  when to delegate and that the role's decision is never delegated. The five
  files are the same in go-standard, go-operator-standard, ts-standard,
  python-standard and aws-standard; a test in thopus keeps them so.
- **Issues:** `.gitea/ISSUE_TEMPLATE/task.md` has the sections the factory needs;
  an issue without an unchecked item under "Acceptance criteria" is never picked up.
- **Style digests:** `docs/style/` distils Effective Go, Go Code Review Comments,
  the Google Go Style Guide, Go Doc Comments and the Go Proverbs, plus
  cross-language principles. Every rule is marked `[lint]` or `[review]`;
  `docs/style/SOURCES.md` lists the sources with dates.
- **Protect:** list `AGENTS.md`, `Makefile`, `.golangci.yml`, `.editorconfig`,
  `docs/style/`, `docs/agents/`, `.claude/agents/`, `.claude/`, `CLAUDE.md` and
  `.mcp.json` in the catalog entry's `protectedPaths`;
  `.gitea/` is always protected. `.claude/`, `CLAUDE.md` and `.mcp.json`
  configure the agents that check a change, so no agent changes them, not
  even through a Standard change (#259).

## CI systems

`.thopus/ci/` keeps the files of each CI system, and a Container gets its own
host's: `giteaActions/` writes `.gitea/`, `githubActions/` writes `.github/`
(the same `make check`, the same issue and pull request templates). On GitHub
Actions the job is named `check` (and `check (full)` with checks before a
release), which is the check main requires; it runs on the runner the
organization's Actions variable `THOPUS_CI_RUNS_ON` names (`ubuntu-latest`
without one) and in the toolchain image `THOPUS_CI_IMAGE_GO` names, which the operator
sets for an organization: GitHub's own runners carry none of the factory's
toolchain. Since v1.7.0, without the variable the job runs in the toolchain
image the operator was configured with: the chart's `ciImages.go`
(`--ci-image-go`; `-ci-image-go` for `hack/render`), by default the
factory release's own `ghcr.io/jairjosafath/thopus/go:<release>`, the
release the scaffold names (`model.ToolchainRelease` in thopus). So a
repository in a personal account, rendered by `hack/render` or adopted by
hand runs its check too (#263, #284, #286). The runner must be able to pull that image:
the variable names another where it can't. `.github/` is always protected
there, as `.gitea/` is on Gitea.

Before `make check`, the job on GitHub Actions says where the owner's own
packages are. GitHub serves a Go module from its repository, so `GOPRIVATE`
is the owner's module paths and the job's token is Git's credential in
`~/.netrc`. `~/.npmrc` sends the owner's npm scope to GitHub's npm registry,
and `~/.netrc` logs in to a Python index only when the GitProvider's
`spec.packages` names one: GitHub has none. The job's token reads this
repository and the packages this repository may read, and goes to GitHub
alone.

**On GitLab CI** (since v1.9.0, #296) `gitlabCI/` writes `.gitlab/`: the
workflow `.gitlab/workflows/check.yaml`, which the `.gitlab-ci.yml` thopus
writes takes in, the merge request template
`.gitlab/merge_request_templates/Default.md` and the issue template
`.gitlab/issue_templates/task.md`. The job is named `check` (and
`check (full)` with checks before a release), the status GitLab reports
under; it runs on the project's runners in the toolchain image
`THOPUS_CI_IMAGE_GO` names, a CI/CD variable of the project or its group,
else the factory release's own. Before `make check` it says where the
owner's packages are, with the job's token: Go fetches the module paths
below `<host>/<namespace>` from their repositories, `~/.npmrc` sends the
owner's scope (`THOPUS_NPM_SCOPE`, else the top-level group's) to the
instance's npm registry (`THOPUS_NPM_REGISTRY` names another), and
`THOPUS_PYPI_INDEX` names a Python index. `.gitlab/` and `.gitlab-ci.yml`
are always protected there.

## How a template works

Everything in this repository is copied into the new Container repository at the
same path, except `.thopus/`, which is input for the factory. Files ending in
`.tmpl` are rendered with Go `text/template` (missing keys are errors) and lose the
suffix. Other files, such as the workflow with its `${{ }}` expressions, are copied
byte for byte.

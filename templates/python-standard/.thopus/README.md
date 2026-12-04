# python-standard (Standard)

How Python code in a thopus Container is written, checked and reviewed:
ruff with every rule, ruff's formatter, mypy `--strict`, pytest, the agent guide
and role guides, offline style digests, issue and pull request templates, and
the `make check` contract CI runs.

- **Supports:** `service`, `cli`, `worker` (since v1.4.0, with `python-cli`),
  `job` (since v1.6.0, with `python-cli`);
  Frameworks: `python-fastapi`, `python-cli`
- **Writes:** `ruff.toml`, `mypy.ini`, `.editorconfig`, `Makefile`, `AGENTS.md`,
  `docs/style/`, `docs/agents/implementer.md`, `docs/agents/reviewer.md`,
  `.gitea/workflows/check.yaml`, `.gitea/ISSUE_TEMPLATE/task.md`,
  `.gitea/PULL_REQUEST_TEMPLATE.md`
- **Lints:** ruff 0.16 with `select = ["ALL"]` less four rules (trailing
  commas, which the formatter decides; copyright headers; a TODO's author and
  the ban on TODOs, as a TODO must still name its issue), Google docstrings,
  no relative imports; tests may `assert` and skip docstrings. mypy 2.4 with
  `strict`, `warn_unreachable` and the optional error codes that catch real
  bugs (`ignore-without-code`, `redundant-expr`, `truthy-bool`,
  `possibly-undefined`, `explicit-override`, ...). Both read their own files
  before `pyproject.toml`, so a `[tool.ruff]` or `[tool.mypy]` table there
  changes nothing.
- **Check contract:** `make check` = `uv sync --locked` (fails when `uv.lock`
  is stale), `ruff format --diff`, `ruff check`, `mypy .`,
  `pytest --strict-markers --strict-config`, and `uv build` into a temporary
  directory, so a packaging problem fails CI. `.gitea/workflows/check.yaml`
  runs it on pull requests and on `main` on a runner labelled `base`, whose
  toolchain image has uv; uv installs the Python `.python-version` pins. Its
  cache and that Python (about 250 MB for python-fastapi) go in `.uv/` in the
  checkout, in the runner's memory-backed work directory, which the job's end
  frees; the checks skip `.uv/`. The status context is `check / check`, which
  the protected `main` requires (Gitea Actions' check contexts, `model.CI` in `internal/model/ci.go`).
  A change to only `CHANGELOG.md`, `docs/` or images (`.png`, `.jpg`, `.gif`,
  `.svg`) skips the steps after the checkout and passes, so the context still
  reports; any other file, `README.md` included, or a first push runs them.
- **Checks before a release** (`checksBeforeRelease: true`): with the
  Container's `checks: BeforeRelease`, `check.yaml` renders a `check` job that
  runs `make check-light` (`uv sync --locked`, `ruff format --diff`, `ruff
  check`, `mypy .`; no tests) on pull requests and on `main`, with the same
  skip, and a `full` job that runs `make check` on a push to a
  `release-check/**` branch, whatever the push changes (status context `check
  / full (push)`). With `EveryChange`, the default, it renders as before.
- **Releases:** `make dist VERSION=v1.2.3` builds `dist/<name>-1.2.3.tar.gz`
  and the wheel, and fails when the tag doesn't match `pyproject.toml`'s
  `version`; gitea-release attaches both for a CLI.
- **Factory packages:** the index comes from the GitProvider's `spec.packages`
  (the host's own PyPI index by default,
  `<gitea>/api/packages/<owner>/pypi/simple`); the agent's pod and CI log in
  to its host through a `~/.netrc` they write (since v1.5.0). On your own
  machine, add `machine <index hostname, no port> login <you> password <token>` to
  `~/.netrc` (mode 0600) with a token of yours that may read packages.
  `AGENTS.md` says how a package is declared in `pyproject.toml`.
- **Framework contract:** the Framework owns `pyproject.toml`, `uv.lock` and
  `.python-version`. `pyproject.toml` lists this Standard's tools in its `dev`
  dependency group with exact versions (`ruff`, `mypy`, `pytest`), has a
  `[build-system]` that `uv build` can use, and sets pytest's `testpaths`;
  `uv.lock` matches it. Its code passes every check. python-fastapi (v1.3.0
  and later) and python-cli do all of this.
- **Role guides:** `docs/agents/implementer.md` and `docs/agents/reviewer.md`,
  which the factory gives its implementer and reviewer Agents, read from `main`.
- **Role subagents** (since v1.11.0, #259): `.claude/agents/` holds the Claude
  Code subagents the role guides name: the reviewer's three read-only lenses
  (`review-correctness`, `review-security`, `review-style`) and the
  implementer's read-only `explorer` and its `test-writer`. The guides say
  when to delegate and that the role's decision is never delegated. The five
  files are the same in go-standard, go-operator-standard, ts-standard,
  python-standard and aws-standard; a test in thopus keeps them so.
- **Issues:** `.gitea/ISSUE_TEMPLATE/task.md` has the sections the factory needs;
  an issue without an unchecked item under "Acceptance criteria" is never picked up.
- **Style digests:** `docs/style/` distils PEP 8, PEP 257, the Google Python
  Style Guide, the typing and mypy docs, pytest's good practices and the
  FastAPI tutorial (for services) and the `argparse` docs (for CLIs), plus
  cross-language principles. Every rule is marked
  `[lint]` or `[review]`; `docs/style/SOURCES.md` lists the sources with dates.
- **Protect:** list `AGENTS.md`, `Makefile`, `ruff.toml`, `mypy.ini`,
  `.editorconfig`, `docs/style/`, `docs/agents/`, `.claude/agents/`, `.claude/`,
  `CLAUDE.md` and `.mcp.json` in the catalog entry's `protectedPaths`; `.gitea/`
  is always protected. `.claude/`, `CLAUDE.md` and `.mcp.json` configure the
  agents that check a change, so no agent changes them, not even through a
  Standard change (#259).

## CI systems

`.thopus/ci/` keeps the files of each CI system, and a Container gets its own
host's: `giteaActions/` writes `.gitea/`, `githubActions/` writes `.github/`
(the same `make check`, the same issue and pull request templates). On GitHub
Actions the job is named `check` (and `check (full)` with checks before a
release), which is the check main requires; it runs on the runner the
organization's Actions variable `THOPUS_CI_RUNS_ON` names (`ubuntu-latest`
without one) and in the toolchain image `THOPUS_CI_IMAGE_BASE` names, which the operator
sets for an organization: GitHub's own runners carry none of the factory's
toolchain. Since v1.10.0, without the variable the job runs in the toolchain
image the operator was configured with: the chart's `ciImages.base`
(`--ci-image-base`; `-ci-image-base` for `hack/render`), by default the
factory release's own `ghcr.io/jairjosafath/thopus/base:<release>`, the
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

**On GitLab CI** (since v1.12.0, #296) `gitlabCI/` writes `.gitlab/`: the
workflow `.gitlab/workflows/check.yaml`, which the `.gitlab-ci.yml` thopus
writes takes in, the merge request template
`.gitlab/merge_request_templates/Default.md` and the issue template
`.gitlab/issue_templates/task.md`. The job is named `check` (and
`check (full)` with checks before a release), the status GitLab reports
under; it runs on the project's runners in the toolchain image
`THOPUS_CI_IMAGE_BASE` names, a CI/CD variable of the project or its group,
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

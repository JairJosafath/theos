# ts-standard (Standard)

How a TypeScript VS Code extension, React web app or Node command-line
program in a thopus Container is written, checked and reviewed: typescript-eslint's strictest configs, Prettier, the agent
guide and role guides, offline style digests, issue and pull request templates,
and the `make check` contract CI runs.

- **Supports:** `extension`, `static-site` and `cli`; Frameworks:
  `vscode-extension`, `react-vite` and `node-cli`
- **Per Framework:** every file but the workflow, `.editorconfig` and
  `.prettierrc.json` renders `.Framework`: the lint rules,
  the `Makefile`'s build and release targets, `AGENTS.md`'s review rules and
  the role guides' notes. `docs/style/vscode.md` is written only for
  `vscode-extension`, `docs/style/react.md` only for `react-vite`,
  `docs/style/node.md` only for `node-cli`. What a `vscode-extension`
  Container gets is the same as in v1.1.3, but for the rule that no test
  starts VS Code (v1.3.2), what a `react-vite` one gets the
  same as in v1.2.0.
- **Writes:** `eslint.config.mjs`, `.prettierrc.json`, `.prettierignore`,
  `.editorconfig`, `Makefile`, `AGENTS.md`, `docs/style/`,
  `docs/agents/implementer.md`, `docs/agents/reviewer.md`,
  `.gitea/workflows/check.yaml`, `.gitea/ISSUE_TEMPLATE/task.md`,
  `.gitea/PULL_REQUEST_TEMPLATE.md`
- **Lints:** ESLint 10 with `@eslint/js` recommended, typescript-eslint
  `strictTypeChecked` and `stylisticTypeChecked` (typed, through the project
  service), plus exhaustive switches, explicit module boundary types,
  `prefer-readonly`, sort compare functions, `no-console`, `eqeqeq` and
  `curly`; unused disable comments are errors. For `react-vite`,
  `eslint-plugin-react-hooks`' recommended preset too (the Rules of Hooks and
  the React Compiler's checks of the Rules of React), with `exhaustive-deps`
  an error, and Node's globals and `node:` imports refused in `src/`,
  which runs in the browser. For `node-cli`, `process.exit` refused, so
  output flushes. Prettier formats everything but
  the platform's files and the lockfile.
- **Check contract:** `make check` = `npm ci`, `prettier --check`,
  `eslint --max-warnings 0`, `tsc --noEmit`, `vitest run`, and `vsce package`
  (`vscode-extension`), `vite build` (`react-vite`) or `npm pack` and a run
  of the packed program's `--version` (`node-cli`) into a temporary
  directory, so a packaging or build problem fails CI.
  `.gitea/workflows/check.yaml` runs it on pull requests and on `main` on a
  runner labelled `go`, under the status context `check / check`, which the
  protected `main` requires (Gitea Actions' check contexts, `model.CI` in `internal/model/ci.go`). npm's cache goes to the
  runner's memory-backed `/tmp`.
  A change to only `CHANGELOG.md`, `docs/` or images (`.png`, `.jpg`, `.gif`,
  `.svg`) skips the steps after the checkout and passes, so the context still
  reports; any other file, `README.md` included, or a first push runs them.
- **Checks before a release** (`checksBeforeRelease: true`): with the
  Container's `checks: BeforeRelease`, `check.yaml` renders a `check` job that
  runs `make check-light` (`npm ci`, `prettier --check`, `eslint
  --max-warnings 0`, `tsc --noEmit`; no tests) on pull requests and on `main`,
  with the same skip, and a `full` job that runs `make check` on a push to a
  `release-check/**` branch, whatever the push changes (status context `check
  / full (push)`). With `EveryChange`, the default, it renders as before.
- **Releases:** `make dist VERSION=v1.2.3` packages
  `dist/<container>-1.2.3.vsix` and fails when the tag doesn't match
  `package.json`'s `version`; gitea-release attaches it to the release. For
  `react-vite`, `make dist` builds the site into `dist/`, which a Deployment
  ships. For `node-cli`, `make dist VERSION=v1.2.3` packs
  `dist/<container>-1.2.3.tgz` with `npm pack`, with the same tag check;
  `npm install --global` installs it.
- **Factory packages:** the scope and registry come from the GitProvider's
  `spec.packages` (`@thopus` and the host's own npm registry by default);
  the agent's pod and CI route the scope through a `~/.npmrc` they write
  (since v1.6.0). On your own machine, route it the same way:
  `npm config set <scope>:registry <registry>` and
  `npm config set //<registry without its scheme>:_authToken <token>`, with
  a token of yours that may read packages. `AGENTS.md` says how a package is
  added.
- **Framework contract:** the Framework owns `package.json`, which must list
  this Standard's tools with exact versions (`eslint`, `@eslint/js`,
  `typescript-eslint`, `prettier`, `typescript`, `vitest`, `@vscode/vsce`) and a
  `vscode:prepublish` script that writes the production bundle; it also owns
  `tsconfig.json` (with `vitest.config.mts` in its `include`) and
  `esbuild.mjs`. vscode-extension does all of this. react-vite lists `eslint`,
  `@eslint/js`, `typescript-eslint`, `eslint-plugin-react-hooks`, `prettier`,
  `typescript`, `vitest` and `vite`, and owns `tsconfig.json` (with
  `vite.config.ts` in its `include`) and `vite.config.ts`. node-cli lists
  `eslint`, `@eslint/js`, `typescript-eslint`, `prettier`, `typescript`,
  `vitest` and `esbuild`, a `prepack` script that writes the bundle `bin`
  points at, and owns `tsconfig.json` (with `vitest.config.mts` in its
  `include`), `vitest.config.mts` and `esbuild.mjs`.
- **Role guides:** `docs/agents/implementer.md` and `docs/agents/reviewer.md`,
  which the factory gives its implementer and reviewer Agents, read from `main`.
- **Role subagents** (since v1.11.0, #259): `.claude/agents/` holds the Claude
  Code subagents the role guides name: the reviewer's three read-only lenses
  (`review-correctness`, `review-security`, `review-style`) and the
  implementer's read-only `explorer` and its `test-writer`. The guides say
  when to delegate and that the role's decision is never delegated. The five
  files are the same in go-standard, go-operator-standard, ts-standard,
  python-standard and aws-standard; a test in thopus keeps them so. Prettier
  skips `.claude/` as it does `docs/agents/`: no agent may reformat them.
- **Issues:** `.gitea/ISSUE_TEMPLATE/task.md` has the sections the factory needs;
  an issue without an unchecked item under "Acceptance criteria" is never picked up.
- **Style digests:** `docs/style/` distils the Google TypeScript Style Guide, the
  TypeScript handbook's do's and don'ts, typescript-eslint, plus cross-language
  principles; for `vscode-extension`, VS Code's extension and UX guidelines,
  activation events, bundling, the language server guide and LSP 3.17; for
  `react-vite`, the Rules of React, react.dev's guides on state and effects,
  Vite's guides, WCAG 2.2 and Testing Library; for `node-cli`, Node's `util`,
  `process` and `fs` docs, the Command Line Interface Guidelines, GNU's
  command-line standards, npm's `package.json` and `npm pack`, esbuild's API
  and NO_COLOR. Every rule is marked `[lint]` or
  `[review]`; `docs/style/SOURCES.md` lists the sources with dates.
- **Protect:** list `AGENTS.md`, `Makefile`, `eslint.config.mjs`,
  `.prettierrc.json`, `.prettierignore`, `.editorconfig`, `docs/style/`,
  `docs/agents/`, `.claude/agents/`, `.claude/`, `CLAUDE.md` and `.mcp.json`
  (which configure the agents that check a change, so no agent changes them,
  not even through a Standard change, #259) in the catalog entry's `protectedPaths`,
  plus the Framework's
  `tsconfig.json` and `vitest.config.mts` (`vite.config.ts` for `react-vite`),
  which decide what the type check and
  tests cover; `.gitea/` is always protected.

## CI systems

`.thopus/ci/` keeps the files of each CI system, and a Container gets its own
host's: `giteaActions/` writes `.gitea/`, `githubActions/` writes `.github/`
(the same `make check`, the same issue and pull request templates). On GitHub
Actions the job is named `check` (and `check (full)` with checks before a
release), which is the check main requires; it runs on the runner the
organization's Actions variable `THOPUS_CI_RUNS_ON` names (`ubuntu-latest`
without one) and in the toolchain image `THOPUS_CI_IMAGE_GO` names, which the operator
sets for an organization: GitHub's own runners carry none of the factory's
toolchain. Since v1.10.0, without the variable the job runs in the toolchain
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

**On GitLab CI** (since v1.12.0, #296) `gitlabCI/` writes `.gitlab/`: the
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

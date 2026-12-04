# Rename theos to thopus

Parent issue: #394. Step 2 of [open-and-hosted.md](open-and-hosted.md).
Written 2026-12-01 in a session the owner ran, with their words for it:
"thopus it is, add the rename to the plan", then "write the plan, in such a
way I can start another session that picks up the work based on that plan".

This plan is written to be worked by sessions that have read nothing else
of the conversation that made it. Everything a step needs is here or in the
files it names.

## Goal

The project is called thopus everywhere a reader or a program meets its
name today: the API group, the Go module, the commands, the chart, the
images, the UI, what the scaffold writes into an application's repository,
and the docs. History keeps the old name. A check in `make check` keeps a
new `theos` from coming back.

## Where we stand (main at 6a393f6)

Counted with `git grep -i theos`: 2,069 files, 14,514 matches. The kinds of
name, and where they live:

| Name | Count | Where |
| --- | --- | --- |
| API group `theos.factory.io` (kinds, annotation, label and finalizer keys: 107 distinct `theos.factory.io/...` keys) | ~930 | `api/v1beta1`, `internal/`, `config/`, `dist/chart/templates/crd/`, `test/`, `ui/src`, docs; `PROJECT` (`domain: factory.io`, `group: theos`) |
| Go module `github.com/JairJosafath/theos` | ~1,700 imports | every Go file, `go.mod`, `PROJECT` (`repo`, `path`) |
| Commands `cmd/theos`, `theos-agent`, `theos-chat`, `theos-env`, `theos-session`; the MCP server name in `cmd/theos/lead.go` | ~1,000 | `cmd/`, `Dockerfile`, `Makefile`, `hack/`, docs |
| Namespace `theos-system`, Deployment `theos-controller-manager` | ~160 | `config/`, `dist/chart`, `hack/`, docs |
| Environment variables `THEOS_*` (about 60 names, `THEOS_GITHUB_REPO` the most used) | ~1,500 | `hack/`, `Makefile`, `.github/workflows`, Go tests, docs |
| Metrics `theos_*` and alerts `Theos*` | ~200 | `internal/`, `dist/chart`, `docs/monitoring.md`, `docs/alerts.md` |
| Images `ghcr.io/jairjosafath/theos/...` (operator, ui, agent-base, agent-go, base, go, env-browser, env-android, gitea-runner-*, seed) and the chart `ghcr.io/jairjosafath/theos/charts/theos` | ~110 | `.github/workflows/release.yml`, `verify-release.yml`, `dist/chart/values.yaml`, `templates/`, `hack/`, docs |
| Chart name `theos` and its helpers (`theos.name`, `theos.resourceName`, `theos.giteaLabels`, `theos.uiName`, ...) | ~400 | `dist/chart` |
| UI package `theos-ui` and its strings | ~70 | `ui/` |
| `.theos.yaml`, the identity file the scaffold writes | ~205 | `internal/model/fence.go` (`AgentNeverPaths`, `OperatorPaths`), `internal/scaffold`, the `Task` CRD's CEL rule on `allowedProtectedPaths`, `templates/`, this repository's own `.theos.yaml` |
| Kind clusters `theos`, `theos-2`, ... (`kind-theos`) | ~30 | `hack/`, `dev`, `.claude/skills/factory-ops`, docs |
| Copyright line "The theos Authors" | every Go file | `hack/boilerplate.go.txt`, `hack/check-license-headers.sh`, `NOTICE` |
| Prose | the rest | `*.md`, comments, log lines |

## The values

Two values are the owner's ([GOVERNANCE.md](../../GOVERNANCE.md),
"Reserved to the owner"). A session gets them from the owner's prompt that
starts it (see *Starting a session* below), never from an issue or a file.
A session that starts a step without them stops and asks the owner.

| Value | Meaning | Example |
| --- | --- | --- |
| `DOMAIN` | a domain the owner holds | `thopus.dev` |
| `REPO` | where the repository lives on GitHub, `owner/name` | `thopus/thopus` |

Derived from them, by this plan's decisions:

| Old | New |
| --- | --- |
| `theos.factory.io` (group) | `factory.DOMAIN` (kubebuilder `group: factory`, `domain: DOMAIN`) |
| `theos.factory.io/<key>` (annotations, labels, finalizers) | `factory.DOMAIN/<key>` |
| `github.com/JairJosafath/theos` | `github.com/REPO` |
| `ghcr.io/jairjosafath/theos/<image>` | `ghcr.io/<lowercase REPO>/<image>` |
| `ghcr.io/jairjosafath/theos/charts/theos` | `ghcr.io/<lowercase REPO>/charts/thopus` |
| `theos`, `theos-agent`, `theos-chat`, `theos-env`, `theos-session` | `thopus`, `thopus-agent`, `thopus-chat`, `thopus-env`, `thopus-session` |
| `theos-system`, `theos-controller-manager` | `thopus-system`, `thopus-controller-manager` |
| `THEOS_*` | `THOPUS_*` |
| `theos_*` metrics, `Theos*` alerts | `thopus_*`, `Thopus*` |
| chart `theos`, helpers `theos.*` | chart `thopus`, helpers `thopus.*` |
| `theos-ui` | `thopus-ui` |
| `.theos.yaml` | `.thopus.yaml` |
| Kind `theos`, `theos-2` | `thopus`, `thopus-2` |
| "The theos Authors" | "The thopus Authors" |

## Decisions, and why

1. **The group is `factory.DOMAIN`.** The old group sat under `factory.io`,
   which the project never held; a group under a domain the owner holds
   can't collide with anyone's. `factory` keeps the word the old group had
   and reads well in a key (`factory.thopus.dev/retry`). The version stays
   `v1beta1` and every kind keeps its name: what the kinds are is the
   ontology plan's business, not this one's.
2. **No compatibility, no fallback.** Nobody outside the project runs
   theos (open-and-hosted.md, "Where we stand"). The operator does not read
   the old group, `.theos.yaml` or `THEOS_*` after the rename, and nothing
   converts old objects. The one install that exists, the owner's factory,
   is reinstalled by a person (step 8).
3. **History keeps the old name.** `docs/plans/done/`,
   `docs/design-history.md`, `docs/screenshots/`, `docs/results*.md` and the
   commits say what was true when they were written. So do this plan and
   [open-and-hosted.md](open-and-hosted.md), which are about the rename.
4. **A ratchet keeps the work honest.** Step 1 adds a check that fails on
   any `theos` outside an allow-list of path prefixes, and puts every
   prefix that still has the name on the list. Each later step removes the
   prefixes it cleared, so `make check` proves that step is whole and that
   no earlier step regressed. The last step leaves only history on the list.
5. **Steps go one after another, each its own pull request.** They touch
   the same files (the docs, `docs/design.md`, the tests' fixtures), so two
   at once would conflict on every merge. A step starts from a main that
   has the step before it.
6. **`PROJECT` is changed by hand, once, on the owner's word.** AGENTS.md
   says `PROJECT` is only changed by `kubebuilder`, and no `kubebuilder`
   command renames a group, a domain or a repository. Step 2 changes
   `domain`, `group`, `repo`, `path` and `projectName` with the owner's word
   given in its prompt, and proves the file still works: in a throwaway
   copy of the tree, `kubebuilder create api --group factory --version
   v1beta1 --kind Probe --resource --controller=false` succeeds and makes
   `factory.DOMAIN`; the copy is then deleted.
7. **Images follow the repository.** They move with the module path in
   step 3, so `REPO` is the one place the name of the project's home is
   decided. Old images stay where they are; a release after step 3 puts the
   new ones up.
8. **An owner's session does every step, not the factory's Crew.** Almost
   every step touches the fence ([.github/CODEOWNERS](../../.github/CODEOWNERS):
   `hack/`, `Makefile`, `dist/chart/`, `.github/`, `.claude/`, `CLAUDE.md`,
   `internal/model/fence.go`). The owner's prompt gives the word for it.

## Steps

Each step is one pull request from `main`, merged before the next starts,
and passes `make check`. Where a step changes `*_types.go` or a marker it
runs `make manifests generate`; generated files are never edited by hand.
Every step ends by removing its prefixes from the ratchet's allow-list.

| Step | Issue | Done when |
| --- | --- | --- |
| 1. The ratchet (built) | #395 | `hack/check-names.sh` and `hack/check-names_test.sh`; the allow-list `hack/names-allowlist.txt`; the check runs in `make check` (its own step in `hack/check.sh`, selected when any tracked file changes); the test shows a `theos` outside the list fails, inside passes, and that the match is case-insensitive and whole-word (`theos`, `Theos`, `THEOS_X`, `theos-agent`, `theos.factory.io`, but not `theosophy`) |
| 2. The API group (built, #405) | #396 | `factory.DOMAIN` everywhere the group, its keys and its CRD file names appear: `PROJECT`, `api/v1beta1/groupversion_info.go`, the `+kubebuilder:rbac` markers, every annotation, label and finalizer key in `internal/`, `config/` (the old `config/crd/bases/theos.factory.io_*.yaml` deleted, the kustomizations naming the new ones), `config/samples`, `test/`, `ui/src`, the chart's CRDs and role from `make manifests`, and `docs/design.md`; decision 6's check of `PROJECT` passed; `make check FORCE=1` and `make validate-yaml` pass |
| 3. The module, the repository and the images (built, #434) | #397 | the owner has renamed or moved the repository to `REPO` on GitHub; `go.mod`, every import (`gofmt`/`goimports` clean), `PROJECT`'s `repo` and `path`, `.golangci.yml`'s import rules, the image and chart references in `.github/workflows`, `dist/chart/values.yaml`, `templates/`, `hack/` and the docs; `make check FORCE=1`, `make test-templates` and `make test-gitea` pass; the pull request says that a release is the next thing to happen (decision 7) |
| 4. Commands, namespace, environment, metrics (built, #435) | #398 | `cmd/thopus*` (directories moved with `git mv`), the binaries in `Dockerfile` and `Makefile`, the MCP server name, `thopus-system` and `thopus-controller-manager`, every `THEOS_*` to `THOPUS_*`, the `theos_*` metrics and `Theos*` alerts with the chart's dashboard and rules, the Kind cluster names in `hack/`, `dev` and the factory-ops skill, and the copyright line ("The thopus Authors" in `hack/boilerplate.go.txt`, `hack/check-license-headers.sh`, `NOTICE` and every Go file); `make check FORCE=1`, `make test-hack`, `make test-gitea` and `make seed-local` pass |
| 5. The chart and the UI (built, #436) | #399 | `dist/chart` named `thopus` with `thopus.*` helpers, `make chart` and the chart tests pass; `ui/` package `thopus-ui`, its title and strings; `make ui-test` passes |
| 6. What the scaffold writes (built, #437) | #400 | `.thopus.yaml` in `AgentNeverPaths`, `OperatorPaths`, `internal/scaffold` and the `Task` CRD's CEL rule (`make manifests`); every template under `templates/`, `factory-self` included; this repository's own `.theos.yaml` moved to `.thopus.yaml` with `project`, `softwareSystem` and `container` renamed; the `internal/scaffold` table tests and the envtest for the CEL rule name #400; `make test-templates` passes |
| 7. The docs and the agents' files (built, #STEP7PR) | #401 | `README.md`, `AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `DEVELOPMENT.md`, `GOVERNANCE.md`, `MAINTAINERS.md`, `ROADMAP.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`, `docs/` but for decision 3, `docs/agents/`, `.claude/skills/`, the issue forms and pull request template; the allow-list holds only decision 3's paths; `make check FORCE=1` passes; open-and-hosted.md marks step 2 done |
| 8. The owner's install, by a person (open) | #402 | see below |

### Step 1, as built (#395)

`hack/check-names.sh` fails on a `theos` in a file's text or its path
outside `hack/names-allowlist.txt`; `make names` runs it, `make check` runs
it as the step `names` whenever any file changed, the shell tests run it
(`hack/check-names_test.sh`), and so does *Secrets* (`make names`), the one
workflow every pull request and push to main starts, whatever its paths.
Choices the plan left open, and why:

- **The list names files, not directories.** Every kind of name above lives
  in the same files, so no step clears a whole directory before step 7; a
  directory on the list would let a new `theos` in it pass until then. One
  line per file that says `theos` on main at the start (1,913 lines with the
  comments), and decision 3's history as prefixes (`docs/plans/done/`,
  `docs/screenshots/`, `docs/results`, ...), keeps every new file honest
  from now on.
- **A stale line fails.** A line that no longer names a file that says
  `theos` fails the check, so a step must remove the lines of the files it
  cleared and its pull request shows them; the list only shrinks.
  `hack/check-names.sh --paths` prints what still says the name, the list
  aside: a step compares it with the list.
- **What a match is.** The five letters in any case, not followed by a
  lower-case letter (nor `THEOS` by a capital) and not preceded by a letter,
  except a capital `T` after a lower-case letter or digit (`newTheosChat`),
  a backslash escape (`\ntheos-Source:`) or URL encoding (`%23theos`): so
  `theos`, `Theos`, `THEOS_X`, `theos-agent`, `theos.factory.io`,
  `theos_tasks`, `TheosTasksFailing` match, and `theosophy` does not.
  Binary files are left out; the ratchet's own three files are too, since
  they must say the name.
- **Untracked files count**, as in the rest of `make check`, so a new file
  fails before it is committed.

### Step 3, as built (#397, pull request #434)

`github.com/JairJosafath/theos` became `github.com/JairJosafath/thopus`
(`go.mod`, `ui/go.mod`, every import, `PROJECT`'s `repo` and `path`,
`.golangci.yml`, the `-X` ldflags), `ghcr.io/jairjosafath/theos` became
`ghcr.io/jairjosafath/thopus`, and the repository's slug everywhere it is
named outside decision 3's history: the links, `gh` calls and defaults in
`hack/`, the docs, the samples, the templates and the UI. Choices the plan
left open, and why:

- **The workflows read the registry from the repository.** Release and
  Verify Release set `REGISTRY=ghcr.io/${GITHUB_REPOSITORY,,}` instead of
  the owner plus a fixed `theos`, so the images follow `REPO` wherever it
  moves (decision 7) and no later rename touches them.
- **Only the first segment moves.** `ghcr.io/jairjosafath/thopus/charts/theos`
  keeps the chart's name and `github.com/JairJosafath/thopus/cmd/theos` the
  command's: the chart is step 5's, the commands step 4's. So does
  `PROJECT`'s `projectName`, which the kubebuilder helm plugin names the
  chart after: step 5 changes it with the chart.
- **The legacy toolchain images move too.** `model.LegacyCIImages`, the
  images a Container scaffolded before #284 is read as rendered with, is
  built on `ToolchainRegistry` and so now names `ghcr.io/jairjosafath/thopus`.
  Decision 2: no compatibility; the one install is reinstalled (step 8).
- **A release must come next.** Until it does, the new paths hold no image
  or chart, and `ToolchainRelease`'s fallback names an image that does not
  exist yet; the release after this step publishes them and moves it.
  Verify Release's upgrade job installs the previous release from the same
  registry, so for that one release it finds none there; the group rename
  of step 2 had already made that upgrade impossible.

### Step 4, as built (#398, pull request #435)

`cmd/theos`, `theos-agent`, `theos-chat`, `theos-env` and `theos-session`
moved to `cmd/thopus*` with `git mv`, and every name of a program followed:
the binaries in `Dockerfile`, `Makefile`, `hack/agent/Dockerfile`,
`ui/Dockerfile` and the release (`thopus-linux-amd64`, ...), the
devcontainer feature (`features/src/thopus-session`, `features.ThopusSession`),
the invocations (`thopus status`, `thopus mcp`), the MCP server (`thopus`,
its tools `thopus_next` ... `thopus_status`, `mcp__thopus__*` in the
subagents, `.mcp.json` and `.codex/config.toml`), thopus-env's work
directory `.thopus-env/` and its `Thopus-Command` header. `THEOS_*` became
`THOPUS_*` everywhere, the Actions variables and secrets the operator and the
templates name included. The metrics and the `thopus_container` label, the
alerts (`ThopusTasksFailing`, ...), the rules group and the dashboard
(`dist/chart/files/thopus-dashboard.json`, uid `thopus-factory`) followed.
The namespace is `thopus-system`, and config/default's `namePrefix` is
`thopus-`, so a kustomize install's Deployment is `thopus-controller-manager`
and its Services `thopus-git-events`, `thopus-model-proxy`, .... The Kind
pool is `thopus`, `thopus-2`, ..., the quickstart's cluster
`thopus-quickstart`. The copyright line is "The thopus Authors". Choices the
plan left open, and why:

- **The chart's own names wait for step 5.** Under the chart, a Deployment's
  name comes from the release and the chart's name (`theos-controller-manager`,
  `theos-chat`, `theos-git-events`), so the chart's tests and the docs that
  install it keep those until step 5 renames the chart and the release; only
  the namespace moved. `HELM_RELEASE` stays `theos` with it.
- **What no row names stays,** for the step that takes its files or for step 7
  to sweep: the CRD category `theos` (`kubectl get theos`), the local image
  tags `theos/<image>:dev`, the cache directories (`/var/cache/theos`,
  `~/.cache/theos`), the hosts `theos.local` and `theos.internal`, the Gitea
  user `theos-bot` and the fixtures' `theos-shop`, the subagents' prefix
  (`theos-implementer`), the Linear operation names, `X-Theos-Signature`, the
  GitHub runners' labels `theos` and `theos-kind` (renaming those needs every
  device's runners registered again), uv's index `theos`
  (`UV_INDEX_THEOS_*`, step 6's templates name it), and the project's name
  in prose and comments.
- **Upgrading a running install** (step 8): the operator reads only
  `THOPUS_*`, so an environment or a Gitea Actions variable or secret set by
  hand under a `THEOS_*` name must be set again under the new one, and so
  must the Git hosts' Actions variables and secrets of that name the
  scaffolded CI reads (`THOPUS_CI_IMAGE_GO`, `THOPUS_NPM_TOKEN`, ...). A
  kustomize install moves to `thopus-system`; a chart install keeps the
  namespace it is installed into. Prometheus series and alerts start anew
  under `thopus_*` and `Thopus*`.

### Step 5, as built (#399, pull request #436)

`PROJECT`'s `projectName` is `thopus` (decision 6's word), so `make chart`
regenerates the chart as `thopus` with `thopus.*` helpers (`thopus.name`,
`thopus.resourceName`, `thopus.uiName`, ...: all 47 renamed in the
templates kept by hand too). The release is `thopus` (`HELM_RELEASE`, every
`helm install` in the docs, hack and the workflows), so a chart install's
objects are `thopus-controller-manager`, `thopus-ui`, `thopus-chat`,
`thopus-matrix`, `thopus-git-events`, ..., the same names config/default's
`namePrefix` gives a kustomize install since step 4. The chart is pushed as
`oci://ghcr.io/<repo>/charts/thopus` and packed as `thopus-<version>.tgz`.
The UI is package `thopus-ui`, its title, brand and page titles say thopus,
its own names follow (config/ui's namespace, ServiceAccount and ClusterRoles
`thopus-ui*`, `--ui-service-account=thopus-ui/thopus-ui`,
`UIPodReaderName`), and so does its cache (`$XDG_CACHE_HOME/thopus/chromium-libs`).
Choices the plan left open, and why:

- **Names the chart renders follow the chart, wherever they are read.** The
  ConfigMaps `thopus-catalog` and `thopus-gitproviders`, the field manager
  `thopus-chart`, the label `app.kubernetes.io/name: thopus` (also in
  `config/`, where kubebuilder scaffolded it from `projectName`), and the
  project's NetworkPolicy `thopus-test-environment`
  (`model.TestEnvNetworkPolicy`), which the chart and the UI name and the
  operator makes: one name in one place.
- **The UI's preferences start anew.** Its localStorage keys are
  `thopus.theme`, `thopus.density`, ... (decision 2: nothing reads the old
  keys), so a browser forgets its theme once.
- **The chat bot is `@thopus`.** `chat.homeserver.bot.localpart` defaults to
  `thopus`; only the chart names it.
- **What other steps own stays,** in the chart's and the UI's files too,
  which keeps those files on the list: `.theos.yaml` (step 6), the hosts
  `theos.internal` and `theos.local`, the room alias prefix `theos-<namespace>`
  (`model.ChatAliasPrefix`, which the UI mirrors), the npm scope default
  `@theos`, the local image tags `theos/<image>:dev`, `/var/cache/theos`, the
  fixtures' `theos-webshop`, and the CRD category `theos`.
- **`make chart` writes four templates the chart keeps elsewhere**
  (`templates/extras/` and `templates/network-policy/` copies of git-events and
  model-proxy, which `templates/git-events/` and `templates/model-proxy/` hold
  by hand); they were deleted after it, as before this step.
- **Upgrading a running install** (step 8): the chart's name and its
  release's both change, so `helm upgrade theos` cannot carry it over.
  Uninstall release `theos`, install `oci://ghcr.io/<repo>/charts/thopus` as
  release `thopus`; every object the chart makes has a new name (decision 2,
  and step 8's checklist already reinstalls). A kustomize install of the UI
  moves from namespace `theos-ui` to `thopus-ui`: delete the old namespace
  and its ClusterRoles `theos-ui*`. Each browser picks its theme again.

### Step 6, as built (#400, pull request #437)

The identity file is `.thopus.yaml` (`scaffold.IdentityPath`,
`model.AgentNeverPaths`, `model.OperatorPaths`, the Task CRD's CEL rule on
`allowedProtectedPaths`, from `make manifests`), and this repository's own
moved with `git mv`, naming system and Container `thopus`. Every template
under `templates/` is clean of the old name, factory-self included: each
template's inputs moved from `.theos/` to `.thopus/` (`git mv`; the
renderer's `metaDir`, `hack/template-go-kubebuilder`), and what the
templates name followed in the code that has to agree with them. The tests
naming #400 are `TestWritesThopusNames` (`internal/scaffold`) and the
envtest "refuses the identity file .thopus.yaml (#400)". Every template's
minor version went up (`templates/versions.txt`, the chart's catalog, the
samples' pins, the e2e fixture's). Choices the plan left open, and why:

- **project stays `factory` in `.thopus.yaml`.** It names the owner's
  project namespace, not the program; `softwareSystem` and `container` are
  `thopus`, so the owner's adopting Container is `thopus` in system `thopus`
  (step 8 applies it so).
- **What the scaffold writes says thopus.** The initial commit's trailer is
  `thopus-Container`, its author `thopus`, and the identity file's and
  devcontainer's headers and the GitLab entry say thopus.
- **What the templates name moved with them, in the code too:** Go module
  paths under `thopus.local/` (`model.FactoryModulePrefix`,
  `agentrunner.FactoryModules`, GOPRIVATE), the npm scope default `@thopus`
  (`ports.DefaultNpmScope`, `agentrunner.DefaultNpmScope`, hack/render, the
  CRD's doc), uv's index `thopus` (`UV_INDEX_THOPUS_*`), the AWS tags
  `thopus:project`, `thopus:system` and `thopus:container`, the CDK change
  set prefix `thopus-` (`model.CDKChangeSetName`) and the role session name
  `thopus-<namespace>-<target>`, GitLab's hidden job `.thopus-check`, and the
  local image tags `thopus/<image>:<tag>` (`thopus/go:1.26`, which the AWS
  devcontainers name, and with it every `theos/<image>:dev` the Makefile,
  hack/, config/ and the chart build or name). Left for step 7, as no
  template names them: the stack tags `theos.io/*`, the bootstrap change set,
  the publish trailer `theos-Source`, the cache directories, and prose.
- **No old names are read (decision 2).** The operator renders only
  `.thopus/` and reads only `.thopus.yaml` and the `thopus-Container`
  trailer. A template tag from before this step would have its `.theos/`
  copied into the repository, so every catalog entry and sample pins the new
  versions; the old tags stay in Gitea and are not used.
- **Upgrading a running install** (step 8): an application repository
  scaffolded before this step has `.theos.yaml` on main and a
  `theos-Container` trailer in its first commit, which this operator does
  not recognise: re-applied as it was, its Container fails, as for a
  repository with commits the operator did not make. Per repository, either
  (a) delete the repository and let the Container scaffold it anew (for the
  demo apps), or (b) keep it: `git mv .theos.yaml .thopus.yaml` on main,
  pushed by a person, and apply the Container with `spec.adopt`, which reads
  only `.thopus.yaml`; its Standard then follows by pull request as for any
  adopted repository. The factory's own repository already has
  `.thopus.yaml` from this step, naming Container `thopus`. Go modules under
  `theos.local/` in the Gitea registry stay where they are; a repository
  kept under (b) keeps its module path until a person changes it, and its
  GOPRIVATE from the new Standard names `thopus.local`, so a person changes
  the module path with it. The npm packages published as `@theos/<name>`
  stay; new ones are `@thopus/<name>`. Hand-set Actions variables naming
  `theos/go:1.26` or `theos/<image>:dev` move to the `thopus/` tags.

### Step 7, as built (#401, pull request #STEP7PR)

Steps 2 to 7 are built; step 8 is a person's. The step's files (README,
AGENTS.md, CLAUDE.md, the contributor and governance files, `docs/` but for
decision 3's history, `.claude/skills/`, the issue forms and the pull request
template) and every file earlier steps left on the list, code included, say
thopus: 502 files, made by a script in the session's scratchpad that renames
the word as the ratchet matches it, case kept (`theos` to `thopus`, `Theos` to
`Thopus`, `THEOS` to `THOPUS`, a leftover `theos.factory.io` to
`factory.thopus.io`), skipping decision 3's paths, the ratchet's own three
files and the generated files, which `make manifests generate` rewrote from
the markers. `hack/names-allowlist.txt` holds decision 3's six prefixes and
nothing else. Choices the plan left open, and why:

- **Every name a step before left for this one moved,** with no fallback
  (decision 2): the CRD category (`kubectl get thopus`), the cache
  directories (`/var/cache/thopus`, `~/.cache/thopus`), the hosts
  `thopus.local` and `thopus.internal`, the Gitea user `thopus-bot`, the
  fixtures' `thopus-shop` and `thopus-webshop`, the subagents
  (`thopus-implementer`, ...), the marks the operator writes in issues and
  comments (`<!-- thopus:request ... -->`, `thopus:claim`, `thopus:offer`,
  `thopus:blocked-by`, ...) and `thopus:allow-secret`, the webhook header
  `X-Thopus-Signature`, the stack tags `thopus.io/app`, `thopus.io/stacks`,
  ..., the bootstrap change set `thopus-bootstrap-v`, the publish trailer
  `thopus-Source`, the test environments' `thopus-ci-runner` and
  `thopus-ci-job`, the field manager `thopus`, the Linear operation names,
  and the devices' runners: the labels `thopus` and `thopus-kind`, the
  runners `thopus-gh-runner-N` and their systemd units
  (`thopus-gh-runner-keep.*`, `thopus-verifier.*`, the latter two files
  moved with `git mv`).
- **What describes the rename says "the old name",** not a word the check
  would catch outside the list: the `names` target in the Makefile, its
  comment, and `hack/check-workflows.sh`'s message. The design's paragraph
  on the dropped `v1alpha1` no longer names the old group nor links the
  done plan of the rename before this one; `docs/plans/done/drop-v1alpha1.md`
  still does, as history.
- **Two pieces of evidence were renamed, their text kept.**
  `docs/plans/no-cluster.md`, a plan still open, links its step 5 and 7
  evidence; the files moved from `docs/screenshots/theos-plan-293.txt` and
  `theos-move-295.txt` to `no-cluster-plan-293.txt` and
  `no-cluster-move-295.txt` (`git mv`), so the open plan names neither while
  what they hold stays as it was recorded (decision 3).
- **An open plan is not history.** Only the prefixes of decision 3 keep the
  old name; the plans under `docs/plans/` still being worked
  (`self-hosting.md`, `no-cluster.md`, ...) say thopus throughout, dated
  entries included, since they describe the project as it is now.
- **The compatibility baseline** (`test/compat/baseline/`) took the new
  category and descriptions as the earlier steps' group did: the promise is
  about the schemas, which did not change.

### Step 8: what a person does

No agent does this ("Agents Never Touch a Cluster", AGENTS.md). Step 7's
session wrote this checklist, and put it on #402 too. `vX.Y.Z` is the first
release tagged after step 7 is merged.

1. **Release.** `hack/release.sh` as for any release, then push the tag
   `vX.Y.Z`, so Release publishes the images to `ghcr.io/jairjosafath/thopus/...`
   and the chart to `oci://ghcr.io/jairjosafath/thopus/charts/thopus`. Make
   each new GHCR package public, as the old ones were.
2. **Back up** what the factory holds that is not in Git: the Gitea data
   (its volume, or `gitea dump` in the Gitea pod) and the Secrets
   (`kubectl get secrets -A -o yaml > secrets.yaml`, kept off any
   repository). The old group's objects are not upgraded; the new group's
   CRDs are new kinds.
3. **Reinstall.** `helm uninstall theos -n theos-system`, delete the old
   CRDs (`kubectl get crd -o name | grep theos.factory.io | xargs kubectl
   delete`), then `helm install thopus oci://ghcr.io/jairjosafath/thopus/charts/thopus
   --version X.Y.Z -n thopus-system --create-namespace` with the old values
   file, its `theos` names changed to `thopus`. Apply the factory's objects
   again: from the seed (`make seed`), or from a dump of the old objects
   with `theos.factory.io` rewritten to `factory.thopus.io` and every
   `theos` key or value to `thopus`.
4. **Set again what the operator reads under a new name:** every
   environment variable or Actions variable and secret set by hand as
   `THEOS_*` (step 4), now `THOPUS_*`; the image tags `thopus/<image>:dev`
   built again (`make toolchain-go`, `runner-go`, `agent-image-go`, ...) in place of `theos/...`.
5. **The repositories in Gitea** (step 6): for each application repository
   scaffolded before the rename, delete it so its Container scaffolds it
   anew, or `git mv .theos.yaml .thopus.yaml` on main and apply the
   Container with `spec.adopt`. Open issues the operator filed carry the old
   marks (`theos:request`, `theos:claim`, ...), which it no longer reads:
   close them and let it file new ones. The Gitea user the seed makes is
   `thopus-bot`; make it or rename `theos-bot`.
6. **The devices.** Register each GitHub runner again with the labels
   `self-hosted`, `thopus` and `thopus-kind` (`hack/gh-runner/gh-runner.sh up`,
   which registers a runner again when its labels differ),
   stop and remove the old `theos-gh-runner-*` containers and the
   `theos-gh-runner-keep` and `theos-verifier` systemd units, and install
   the `thopus-*` ones. Until a device has the new labels, Test Chart, Test
   E2E and Verify Release wait for a runner when `RUNS_ON` is
   `self-hosted`. Rename the Kind clusters to `thopus`, `thopus-2`, ...
   (make new ones; Kind cannot rename), and move or delete
   `/var/cache/theos` and `~/.cache/theos` to the `thopus` paths.
7. **AWS** (if a project deploys there): stacks the operator made carry the
   tags `theos.io/*` and change sets `theos-*`, which it no longer
   recognises; delete them or tag them `thopus.io/*` by hand before the
   Deployment runs again.
8. **Old GHCR packages:** leave them (old tags keep working) or delete them.

## Starting a session

The owner starts one session per step, in order, after the step before it
is merged, with this prompt (fill in the values and the step):

```text
Do step N of docs/plans/rename-thopus.md (issue #<the step's issue>) on a branch from main.
DOMAIN is <domain> and REPO is <owner/name>.
By my word, for this rename only: you may change the files the fence and
CODEOWNERS protect, PROJECT by hand as decision 6 says, the license headers
and NOTICE. Open a pull request; do not merge it.
```

A session that does the step:

1. Reads this plan, [AGENTS.md](../../AGENTS.md),
   [docs/dev/testenv.md](../dev/testenv.md) and the step's issue.
2. Makes the change with scripts it writes in its scratchpad, not by hand,
   and reads the diff by category before committing: a blind replace
   catches `theos` in history paths and in third-party text.
3. Removes the step's prefixes from `hack/names-allowlist.txt`.
4. Runs what the step's row says, and `make check FORCE=1`.
5. Opens the pull request, `Refs` the step's issue and #394, with the commands
   it ran and their output, and the counts of `git grep -i theos` before
   and after.

## Done when

Every step is merged, `hack/check-names.sh` passes with only decision 3's
paths on its allow-list, and the owner's factory runs the new release.

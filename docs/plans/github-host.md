# GitHub as a Git host

GitHub issue #57, a step of [open-source-launch.md](open-source-launch.md)
(#46). Written 2026-11-10 in a session the owner ran. It follows
[done/git-host-ports.md](done/git-host-ports.md), which cut the ports this
plan fills a second time.

## Goal

A `GitProvider` with `provider: github` makes thopus work where most people's
code already is: Containers are scaffolded as repositories of the user's
organization on github.com (or a GitHub Enterprise Server), a Crew takes a
labelled issue there to a merged pull request, CI is GitHub Actions, and
`spec.adopt` takes over a repository that exists. Nothing moves into a Gitea,
and the chart's Gitea becomes optional.

## Where we stand (main at cf21ea3)

- `GitProvider.spec.provider` is an enum of one, `gitea`
  (`api/v1beta1/gitprovider_types.go`).
- The host is five ports, plus Events (`internal/ports`): GitHost (34
  methods), Issues (22), CI, AgentAccess, Registry, Events. Each has a fake
  (`internal/ports/fake`) and a contract suite (`internal/ports/contract`)
  that the fake passes in `make test` and the Gitea adapter in
  `make test-gitea`, against a real local Gitea.
- `internal/adapters/github` already talks to GitHub for other ends: App
  installation tokens (`github_app.go`), the release copy
  (`deployer.go`, `github_source.go`) and a Brief's requests
  (`github_issues.go`). `internal/adapters/gitlab/gitlabtest` and
  `matrix/matrixtest` are fakes of a remote API served over HTTP in tests.
- `model.HostCI("github")` is an error; `model.CI` has one row,
  `giteaActions`, and each Standard keeps its CI files under
  `.thopus/ci/giteaActions/`.
- `TestHostNeutral` (`internal/ports/hostneutral_test.go`) counts every
  mention of Gitea outside its adapter against an allowlist.

## Decisions, and why

1. **A token is the operator's identity; a GitHub App is the agents'.**
   `spec.credentialsSecretRef` holds a `token` of an account that
   administers the owner's repositories, which the operator acts with, and
   the `appId` and `privateKey` of a GitHub App installed on the owner,
   which mints the agents' credentials. The App gives what the fence needs:
   an installation token for one repository, with named permissions, that
   expires in an hour and can be revoked. With a token alone the provider
   is Ready for scaffolding and issues, but AgentAccess is missing, and the
   GitProvider says so (`AgentAccess=False`, reason `NeedsGitHubApp`): a
   person's token never reaches a sandbox. This decision first read "a
   GitHub App is the operator's identity". Steps 2 and 4 found that one App
   can't be both: a ruleset tells accounts apart, not tokens, and nobody
   reviews the pull request they opened. An operator that is an App of its
   own, with a second App for the agents, would need no person's token at
   all; nobody has asked for that yet.
2. **`spec.url` names the instance.** `https://github.com` means the API at
   `api.github.com`; any other URL is a GitHub Enterprise Server, API under
   `/api/v3`. `spec.owner` is an organization, or the user the token is of.
3. **What GitHub lacks the adapter emulates, or the port makes optional,**
   as the design says of every host:

   | Port | GitHub gives | Emulated or optional |
   | --- | --- | --- |
   | GitHost | repositories, Git over HTTPS, refs, tags, releases, pull requests, reviews, squash merges with a head SHA, update-branch, commit statuses | branch rules as a repository ruleset; the protected paths stay the operator's own check of a pull request's files, which no host setting replaces |
   | Issues | issues, labels, milestones, comments, assignees, the dependencies API (`blocked_by`) | an exclusive scoped label: adding `status/x` removes the issue's other `status/*`; closing an issue with an open dependency is refused by the adapter (`ErrOpenDependencies`), since GitHub closes it |
   | CI | Actions runs of a commit, re-runs, job logs | a project's own runners (`JobRunners`) are optional: GitHub's hosted runners are the default; a pool of just-in-time runners is a later step |
   | AgentAccess | an installation token scoped to one repository, revoked by `DELETE /installation/token` | no bot user: the commits' author is the agent's `@agents.factory.thopus.io` address, as on Gitea; a token the operator no longer holds runs out instead of being revoked |
   | Registry | GHCR for images, npm on `npm.pkg.github.com` | Go modules come straight from the repository (`GOPRIVATE`, the token as a Git credential) with no proxy; PyPI is missing, so `spec.packages` must name an index or Python packages aren't published |
   | Events | an organization webhook, `X-Hub-Signature-256` | none |

4. **A fake GitHub in the repository, the real one for a human.**
   `internal/adapters/github/githubtest` serves the REST endpoints the
   adapter calls and Git's smart HTTP (go-git's server side) from memory.
   The contract suites run against it in `make test` on every change. The
   same suites run against a real organization in a tier a human starts
   (`make test-github`, with `THOPUS_GITHUB_ORG` and a token), as
   `make test-gitea` does for Gitea; agents never hold a GitHub credential.
   A fake drifts from the real API, so each step's pull request says which
   documented behaviour the fake encodes, with the link.
5. **GitHub Actions is a second row of `model.CI`,** `githubActions`:
   workflows under `.github/workflows/`, the check context of its job, and
   `.github/` among the paths no agent may change. Each Standard gets a
   `.thopus/ci/githubActions/` beside `giteaActions/`; the scaffold already
   writes the files of the Container's CI system. The two differ in runner
   labels and little else, and a test renders both for every Standard.
6. **The controllers learn nothing about GitHub.** `cmd/main.go` picks the
   adapter by `Config.Kind`; where a controller branches on the host today,
   the allowlist of `TestHostNeutral` shrinks instead of gaining a second
   name.
7. **The order is the contract suites',** smallest first, each step a
   mergeable pull request that leaves `provider: github` unreachable until
   step 8 turns it on: nothing half-built ships.

## Steps

Each step is its own issue, names #57 and lands with `make check`.

| Step | Issue | Depends on | Done when |
| --- | --- | --- | --- |
| 1. The fake GitHub, and repositories, files and refs (done) | #74 | | `githubtest` serves repositories, Git over HTTP, refs and tags; the adapter passes the GitHost contract's repository, file, branch and tag subtests, the rest listed in `Cannot` |
| 2. Pull requests, reviews, merges and statuses (done) | #75 | #74 | the GitHost contract passes whole; `Cannot` is empty or names what GitHub can't do, with why |
| 3. Issues (done) | #76 | #74 | the Issues contract passes, exclusive labels and refused closes emulated |
| 4. AgentAccess from a GitHub App (done) | #77 | #75 | the AgentAccess contract passes: a token for one repository, a push to main refused, revoked on removal; a provider with a token alone reports `NeedsGitHubApp` |
| 5. CI on GitHub Actions (done) | #78 | #75 | the CI contract passes with `JobRunners` in `Cannot`; `model.CI` has `githubActions`, and every Standard renders its workflow for both hosts |
| 6. Events (done) | #79 | #74 | the Events contract passes: one organization hook, signed deliveries, a bad signature refused |
| 7. Registry (done) | #80 | #74 | the Registry contract passes for images and npm; Go modules resolve from the repository; PyPI is in `Cannot` |
| 8. `provider: github` (done) | #81 | #74 to #80 | the CRD takes it, `cmd/main.go` wires it, envtest scaffolds a Container, runs a Task to a merge and adopts a repository on the fake; the GitProvider's `AgentAccess` condition comes from `ports.AgentAccessState` and no Task starts without it; an agent's credential is minted again before it expires; the GitProvider's hook names its Containers' and Briefs' repositories (`ports.EventHook.Repositories`), for an owner that is a user's account; no production controller file is in `TestHostNeutral`'s allowlist |
| 8b. What step 8 left | #418 | #81 | the organization's `THOPUS_CI_*` variables are set from the GitProvider and its own registries reach a job (`ports.OwnerActions`); a Framework's Go module path is the repository's own where the host serves modules from repositories, and `DecideModule` takes such a module as published; a run and a job get a credential that reads the project's other repositories; a running sandbox gets a re-minted token; the controllers' test files leave `TestHostNeutral`'s allowlist |
| 9. The guide, and a run on the real thing | #82 | #81, #418 | "Use the factory on your GitHub organization" in the guide, the App's permissions listed with why; a human runs `make test-github` and the first-app Crew on a test organization, with the output as evidence |

## What step 8 found

`provider: github` is on: a GitProvider names an organization (or the
token's user) on github.com or a GitHub Enterprise Server, and every
reconciler reaches it through the `ports.Provider` cmd/main.go builds.
Envtest runs the real GitHub adapter against the fake GitHub
(`githubtest.Start`, the suite's `githubHostFake`): a Container is
scaffolded as a repository of the organization with its workflows under
`.github/workflows/` and `main` fenced by a ruleset; a Task's implementer
pushes with an installation token of the App, the operator opens the pull
request, waits for GitHub Actions' `check`, reviews and squash-merges it;
a repository scaffolded without a cluster is adopted, nothing pushed; a
token-only provider scaffolds and starts no Task
(`internal/controller/container_github_test.go`).

- **`url` defaults to github.com for `provider: github` alone.** A CRD
  default can't depend on another field, so `url` is optional and a CEL
  rule on the spec requires it for every other provider ("url is
  required: only a github provider has a default"); `model.ProviderURL`
  (through `modelfacts.URL`) fills it in wherever the controllers and the
  no-cluster commands read the address. The chart renders no `url` for a
  github entry that gives none.
- **The Secret is checked by the adapter, not by CEL.** The issue asked
  for "a token, or an App, one or the other" in CEL; a GitProvider's CEL
  can't read its Secret, and decision 1 as rewritten in step 4 makes the
  token the operator's and the App the agents', both at once. So the token
  is required (the adapter refuses to build without one) and the App is
  optional: without it `AgentAccess` is False, `NeedsGitHubApp`.
- **`ports.Config.Secret` is filled.** `readProviderSecret` reads the
  GitProvider's Secret once and hands the adapter every key beside
  `username` and `token` (`appId`, `privateKey`, `installationId`), in
  every place a Provider is built with the operator's credentials:
  `gitAccessFor`, `providerOf`, the Brief's workspace.
- **Two conditions say what the host lacks,** set by the GitProvider
  reconciler from the adapter alone, without calling the host:
  `AgentAccess` (`ports.AgentAccessState`: `Available`, or the adapter's
  reason and message) and `Capabilities` (`Complete`, or `Missing` with
  "own runners" for a CI that is no `ports.OwnerRunners` and "PyPI" for a
  provider whose Repository names no index, `model.MissingCapabilities`).
  A printer column shows `AgentAccess`'s reason.
- **No Task runs without agent access.** `runInputs` asks
  `ports.AgentAccessState` before it touches the host's rules or mints:
  the Task's `Progressing` is False with the adapter's reason
  (`NeedsGitHubApp`) and "GitProvider github gives agents no credential, so
  no run starts", and it looks again after the Secret recheck. A
  person's token never reaches a sandbox.
- **A token that runs out is minted again before it does.** An agent Git
  Secret keeps `expires` (RFC 3339) when the host's token runs out, and
  `ensureAgentSecret` mints a new one once it has less than
  `model.TokenRenewBefore`, 45 minutes, left: a run starts with at least
  45 minutes of an installation token's hour, and a Container's token is
  minted at most every quarter of an hour. The old one stays until no
  sandbox started before it runs (`annotationOldTokensBefore`, as for a
  scope change). A run holds the token it started with, as an
  environment variable: one that outlasts its hour can no longer push,
  which #418 takes up.
- **The hook names the GitProvider's repositories:** its Containers' and
  its Briefs' (`model.BriefRepository`), sorted, on every ensure; a
  repository made after an ensure is hooked at the next, within 10
  minutes.
- **No production controller names Gitea.** The publish pass's release is
  the Git host's (`hostError`, `PublishReadHostRelease`,
  `PublishFacts.HostRelease`); the runner pool is
  `GitProviderSpec.RunnerPool()` of type `RunnerPoolSpec`, and the runner
  image's variable and job file are `model.RunnerInstanceEnv` and
  `model.RunnerJobEnvPath`, beside `model.CI`'s rows. Those two moved
  names raise the API type's and `model/ci.go`'s entries by two and three;
  every controller's non-test file left the allowlist. The 48 controller
  test files that still name Gitea, mostly fixtures with its URL, are
  #418's.
- **The chart without Gitea.** `helm-lint` renders `gitea.enabled=false`
  with a github entry beside a gitea one; `hack/chart-pools.sh` counts the
  runner pools of the gitea providers only, since a github or gitlab
  provider's jobs run on its host's runners.
- **Left to #418, and why.** The Actions variables need `ports.OwnerActions`
  on the GitHub adapter, whose secrets GitHub takes only sealed with the
  organization's public key; the Go module path is a scaffold value and
  `DecideModule` a model rule of their own; a credential that reads the
  project's other repositories is a decision about the fence; and a
  running sandbox's token needs the agent runner to read its credential
  again. None of them stops a Container from being scaffolded, adopted or
  worked on GitHub.

## What step 8b found

Step 8b (#418) is a stack of pull requests, one part each.

### Part a: the organization's Actions

- **The GitHub adapter is a `ports.OwnerActions`** (`github_host_actions.go`):
  an organization's variables (`PATCH`, else `POST`) and secrets, each
  visible to all its repositories. GitHub takes a secret only sealed with
  the organization's public key, a libsodium sealed box
  (`golang.org/x/crypto/nacl/box`'s `SealAnonymous`), and never shows it
  again, so the operator's memory of what it applied is all there is to
  compare; a restart sends it once more, as for Gitea. The fake GitHub
  serves the six calls (`githubtest/orgactions.go`) and opens each secret
  with its private key, so a test reads back what a workflow would get.
- **A personal account has no Actions of its own**, only its
  repositories do. GitHub answers 404 there, as it does for an
  organization whose Actions the token may not manage; the adapter asks
  who the token is, as for webhooks, and says `ports.ErrNoOwnerActions`
  for the token's own account, else what the token needs (`admin:org`, or
  the organization's Variables and Secrets permissions). The Project
  reconciler leaves such an owner alone, logs it once and sends nothing
  again until the spec changes. Its repositories' workflows run on their
  own defaults (`ubuntu-latest`, the image they were rendered with,
  GitHub's registries).
- **`spec.ci.githubActions` names what the jobs run on:** `runsOn`
  (`THOPUS_CI_RUNS_ON`) and `images.go` and `images.base`
  (`THOPUS_CI_IMAGE_GO`, `THOPUS_CI_IMAGE_BASE`). A CEL rule keeps it to a
  github provider; a github provider's `giteaActions` is not read, as
  before. The operator keeps the three
  variables only while the block is there: a field left empty deletes its
  variable, and without the block the variables are the organization's
  own, which a person may set by hand and the operator never deletes. That
  is the one difference from the package registries' variables, which the
  operator always owns: a runner label or an image is a setting people had
  before thopus set it. An image that isn't pinned
  (`model.PinnedImageProblem`, the rule of `--ci-image-go`) is left out and
  its variable deleted, so the workflow's own pinned image applies, and the
  log says why; a CEL rule can't read that grammar. **Not the operator's
  `--ci-image-*` flags:** setting the organization's variable from them
  would move every repository's image with an operator release, which #284
  ruled out (the images a repository renders with are recorded); the
  GitProvider's images are a choice a person makes for the organization.
- **Its own registries reach a job.** Nothing new was needed beyond the
  adapter: `ensurePackagesActions` already set `THOPUS_NPM_*`,
  `THOPUS_PYPI_INDEX` and the two token secrets on any host that is a
  `ports.OwnerActions`, and the Standards' GitHub check reads them
  (step 7). The envtest spec (`project_actions_github_test.go`) sets a
  GitProvider's npm registry on the fake GitHub and finds its `readToken`
  sealed as the organization's `THOPUS_NPM_TOKEN`.

The fake encodes `actions/variables` and `actions/secrets` for an
organization (`visibility` required, `all`, `private` or `selected`; a
name kept in upper case, never `GITHUB_*`; `POST` 409 for a name taken,
`PATCH` and `DELETE` 404 without one; a secret's `PUT` 201 made, 204
replaced; the public key's `key_id` and base64 key; 404 for an owner that
is no organization). Not verified against github.com: that a 404, not a
403, answers a classic token without `admin:org`.

### Part b: a Go module's path on GitHub

- **The path is a scaffold value, as the npm scope is.**
  `model.GoModulePath` is the repository's own path below
  `ports.Repository.GoPrivate` on a host that serves modules from
  repositories (`github.com/<owner>/<name>`), and
  `thopus.local/<project>/<container>` on a host with a Go package
  registry, as before. `scaffold.Input.GoModule` carries it
  (`{{ .GoModule }}`); an empty one renders as the `thopus.local/` path,
  so a render without a provider (`hack/render`, a test) is what it was.
  `modelfacts.Build` and `ScaffoldInput` take the Container's
  `ports.Repository` in place of its npm scope, for both. It is set at
  scaffold time and never again: a Container scaffolded on GitHub before
  this keeps its `thopus.local/` path, which `PublishGoModule` reports
  `Invalid`, until someone runs `go mod edit -module`.
- **Two Frameworks take it:** go-cli v1.2.0 (`go.mod`) and go-kubebuilder
  v1.5.0 (`go.mod`, `PROJECT`'s `repo`, the e2e suite's import, and
  `hack/template-go-kubebuilder`'s replacement, so a regeneration writes
  it). What they render on a host with a registry is byte for byte what it
  was. **aws-lambda-go keeps `thopus.local/`:** its module is a Lambda
  function's handler, deployed and never imported, so nothing fetches it by
  its path, and #274 is changing that template meanwhile.
- **`DecideModule` takes a path below `GoPrivate` as published** by its
  tag: `PublishGoModule` on GitHub has already found the tag, a `go.mod`
  there and a path go accepts (`Exists`, else `Invalid`), so asking a
  public proxy, which can't read a private repository, would only say
  `NotFetchable`. The message names the `GOPRIVATE` prefix to fetch it
  with. `ModuleFacts.GoPrivate` is the repository's, set by
  `publishGoModule`. A path beside the owner's prefix (`github.com/acme-x`
  for `github.com/acme`) is not the host's.
- Tests: `TestGoModulePath418`, `TestDecideModule`'s three `#418` rows,
  `TestScaffoldInput`'s `GoPrivate` case, and the envtest spec "A Go
  Framework on GitHub (#418)", which scaffolds go-cli on the fake GitHub
  and reads `module 127.0.0.1/<owner>/orders-cli` back (the fake's
  `GoPrivate` is its host without the port).
### Part c: a running sandbox's token

- **The sandbox mounts the agent Git Secret,** its `username` and `token`
  and no other key, at `/etc/thopus-agent/git`
  (`THOPUS_GIT_CREDENTIALS_DIR`), beside the environment variables it
  had. The kubelet brings a mounted Secret up to date within a minute or
  two of a change; an environment variable never changes. The fence's
  test (`TestBuildSandboxModelProxy`) and the env tables allow
  that one Secret volume, with those two keys.
- **thopus-agent reads it again every 30 seconds** (`WatchCredentials`)
  and writes a new token to `~/.netrc`, replaced by a rename so git, go
  and uv never read half a file. The clone's remote keeps the plain URL
  once cloned: a token kept in `.git/config` would be the run's first to
  its end, and git takes `.netrc`'s when the URL names none.
  `TestWatchCredentials418` clones from the fake GitHub, mints a second
  token, forgets the first, and pushes and fetches with the second.
- **The operator mints it while the run holds the old one.** A Task whose
  sandbox runs reads its Container's agent Secret at each reconcile and,
  once the token is within `model.TokenRenewBefore` (45 minutes) of its
  end, mints it again as a run's start does (`ensureAgentGit`), then
  looks again at the next renewal (`model.TokenRenewAt`), so a Task
  wakes for it even when nothing else happens. A Secret without
  `expires`, Gitea's, costs one read and nothing more. The old token stays
  until no sandbox started before the new one runs, as for any renewal,
  and runs out within its hour on GitHub anyway. The envtest spec "A
  running sandbox's token on GitHub (#418)" sets a token's end ten
  minutes out and finds a new one in the Secret, the sandbox still
  running.
- **Left: a Brief's plan run,** whose sandbox mounts its Brief's Secret
  the same way, is not renewed while it runs: the Brief reconciler mints
  it at the run's start, and a plan run is one agent session that writes
  a plan, well inside the 45 minutes it starts with.
### Part d: reading the project's other repositories

- **A second credential, that reads and writes nothing.** An agent's
  installation token reaches its own repository, and a job's
  `GITHUB_TOKEN` its own, so neither fetches a Go module or clones a
  related Container from another private repository of the project.
  `ports.ReadAccess` is an optional capability of a host whose agent
  token reaches one repository: the GitHub adapter mints an installation
  token of the App for the named repositories with `contents: read` and
  nothing else (at most 500, GitHub's limit), and refuses one that came
  back wider, as for an agent's (`mint`, shared with `EnsureAgentAccess`).
  It is not kept for revocation: it writes nothing, and runs out within
  its hour. Gitea's agent bots read the owner's repositories already, so
  the Gitea adapter has no need of it. **The repositories** are the
  project's Containers on the same GitProvider that have a repository
  (`projectRepositories`), the run's own among them; a Brief's are not.
- **A run** gets it in a Secret of its own, `<container>-agent-read`,
  with a `repositories` key, so a Container added since mints it again,
  minted with the agent's at a run's start and renewed with it while the
  run goes on (part c). The sandbox mounts its `username` and `token` at
  `/etc/thopus-agent/git-read` (`THOPUS_GIT_READ_DIR`). thopus-agent
  writes a Git config, included from `~/.gitconfig`, that rewrites every
  URL below the owner's to carry the read credential and the job's own
  repository to itself, the longer match, which git then sends `.netrc`'s
  agent credential for. So git and go (through git, for a `GOPRIVATE`
  path) fetch the owner's other repositories with it, a related
  Container's clone too, while the push to the run's own repository keeps
  the agent's. The file is replaced, by a rename, when the mounted Secret
  changes. `TestReadAccess418` (`internal/agentrunner`) reads the
  rewritten URLs back with `git ls-remote --get-url`, then clones a
  sibling repository with the second read token once the agent's and the
  first read token are gone.
- **A CI job** gets it in its repository's own Actions secret
  `THOPUS_READ_TOKEN` (`ports.RepositoryActions`, sealed with the
  repository's key): one token for the GitProvider's repositories in the
  project, set on each, minted again by the Project reconciler once it is
  within `model.TokenRenewBefore` of its end or a repository was added,
  which wakes it then. A repository's own secret, not the
  organization's: two Projects on one organization would overwrite one
  organization secret, and a repository outside the project would read
  it. The GitHub workflows of aws-standard v1.33.0, go-operator-standard
  v1.11.0, go-standard v1.14.0, python-standard v1.14.0, ts-standard
  v1.14.0 and gitea-release v1.13.0 write it to `~/.netrc` in place of
  the job's token when it is set; npm keeps the job's token, which may
  read packages where an installation token can't
  (`TestGitHubJobsFindTheOwnersPackages`). What they render without it,
  and for Gitea Actions, is what it was.
- **The fence.** A job of a pull request an agent opened runs with the
  repository's secrets, so code an agent wrote can read
  `THOPUS_READ_TOKEN`: it reads what the agent's own run reads with its
  read credential, and writes nothing. No secret that writes is given to
  a repository's jobs.
- The envtest spec "Reading a project's other repositories on GitHub
  (#418)" finds the repository's `THOPUS_READ_TOKEN` and a run's mounted
  read credential, each reading the repository on the fake GitHub;
  `TestReadAccess418` and `TestRepositoryActionsSecret418` cover the
  adapter, with the fake serving a repository's secrets.

### Part e: the controllers' tests leave the allowlist

`TestHostNeutral`'s allowlist has no `internal/controller` file any more,
test or not: the 48 test files that named Gitea name none.

- **The suite's GitProvider is `forge`,** of the default kind, at
  `http://forge.forge.svc.cluster.local:3000`, with its Secret
  `forge-credentials`; every fixture URL that said `gitea` says `forge`.
  Nothing in the controllers reads a provider's name or host for its
  kind: the names a runner pool's pods, its token Secret and its fence
  take from the provider follow (`c4-ci-runner-forge`,
  `ci-forge-go-`, the namespace `forge`).
- **What only the default host has is reached by a neutral name:**
  `c4v1beta1.GitProviderDefault`, the kind a GitProvider without
  `spec.provider` is (the CRD's default); `c4v1beta1.RunnerPoolCI`, the
  `ci` block that keeps a pool of runners, beside `RunnerPool()`;
  `model.DeploymentHostRelease`, the release Deployment by what it does;
  and the default kind's CI row (`defaultCI()` in `catalog_test.go`), whose
  `Dir()` and `Name` the tests compare paths and messages with, where they
  spelled `.gitea/` and `giteaActions`. Those three names raise the API
  type's entry by two and `model/image.go`'s by one, where the mentions
  belong.
- **Two unit tests used the Gitea adapter** to get a repository's
  registries (`TestBuildSandboxGoProxy`, `TestBuildSandboxPackages`,
  `TestStandardUpdateRendersWithScaffoldedDomains`); they take the fake
  host's (`fake.New().For`), which lays its registries out the same way.
  What the Gitea adapter derives is its own tests' business.
- The fake's registry fails with "the host is unavailable".

## What step 1 found

- The fake serves Git with Git's own `git-http-backend` through
  `net/http/cgi`, from bare repositories on disk: a push and a clone in the
  tests are real ones, and the fake's refs endpoints run `git` on the same
  repositories, so the REST and the Git views can't disagree. A machine
  whose Git lacks `git-http-backend` skips the tests.
- One endpoint answers three questions: `GET /repos/{owner}/{repo}/commits/{ref}`
  resolves a SHA, `heads/<branch>` and `tags/<tag>`, peels an annotated tag,
  and carries the tree, so `BranchCommit`, `HasBranch`, `GetTag` and
  `CommitTree` share it. An empty repository answers 409 there, a missing
  ref 422.
- An owner that is neither an organization the token sees nor the token's
  own account is refused before anything is made: falling back to
  `POST /user/repos` unasked would put the repository in the wrong account.
- "pushes the default branch" is in the contract's `Cannot` until step 2,
  because the subtest ends by pushing past a branch rule; the adapter's own
  test covers the pushes before that point.

## What step 2 found

The GitHost contract passes whole against the fake, with nothing in
`Cannot`. Getting there settled these:

- **A branch rule is a ruleset and a check the adapter makes.** The ruleset
  `thopus: <branch> (rule <digest>)` fences the branch: the rules `update`,
  `deletion` and `non_fast_forward`, bypassed by the repository's admin role
  alone, `pull_request` mode (a merge, never a push) unless the rule says
  `OperatorPushes`, then `always`. Tags get `thopus: tags <pattern>` with
  `creation`, `update` and `deletion`. So nobody but the operator merges
  into the branch or pushes to it.
- **The checks and the protected paths are checked by `MergePullRequest`,**
  before it merges: no file of the pull request is under a protected path,
  and every status pattern has a check that passed on the head
  (`model.UnpassedChecks`, the same matching the controllers use).
  `ForceMergePullRequest` skips the check. GitHub can't hold either: a
  ruleset's required checks are exact names where ours are patterns
  (`check / *`), a path restriction belongs to push rulesets, which refuse
  the push of the branch itself and exist on some plans only, and the
  operator bypasses its own ruleset anyway. A person who administers the
  repository and merges in GitHub's own UI is held to neither; that is the
  owner's own doing, as it is on any host.
- **The rule is kept in the Actions variable `THOPUS_BRANCH_RULES`, and the
  ruleset says which rule.** The adapter has to read the rule back at merge
  time, and a repository variable is the one free-form place GitHub's API
  gives a repository. It is not an administrator's alone: GitHub lets
  anyone with write access set a variable through the API. So the
  ruleset's name, which only an administrator writes, carries the first 32
  hex digits of the rule's SHA-256, and a variable whose rule is another,
  or is gone, refuses every merge into that branch until `ProtectBranch`
  runs again. Weakening the variable stops merges; it never loosens one.
  `ProtectBranch` writes the variable first, so a call cut short leaves the
  branch refusing merges, not unchecked.
- **A check run is a status.** Actions reports each job as a check run under
  the job's name, and a commit status is what anyone else reports, so
  `CombinedStatus` and `CommitStatuses` read both as one list by context: a
  run is pending until completed, then success for `success`, `neutral`
  and `skipped`, failure for anything else. A commit with no check has no
  state, where GitHub says `pending`.
- **`Behind` is asked of the comparison,** `compare/{base}...{head}`'s
  `behind_by`: `mergeable_state` says `behind` only on a branch whose
  protection wants branches up to date. `update-branch` answers 202 and
  moves the head a moment later; "no new commits on the base branch" (422)
  is no error, a conflict (422) is `ErrConflict`.
- **A draft release is found in the list.** `releases/tags/{tag}` finds
  published releases only, so `GetRelease` reads the list for a draft of
  the tag. `SetReleaseBody` of `""` makes no call: GitHub would empty the
  notes.
- **The source comes from the zipball,** which is `git archive`'s zip as
  Gitea's is, so both adapters read it with `git.ReadArchive`, moved out
  of the Gitea adapter. A merge deletes the head branch itself, and
  repositories are made with `delete_branch_on_merge`, whichever comes
  first.
- **For step 4: the operator and the agents can't be one App.** A ruleset
  tells actors apart, not tokens. An installation token minted for an
  agent, however few its permissions, is the same App as the operator's
  own, so a ruleset that lets the operator merge into main or make a `v*`
  tag lets the agent's token do it too: `contents: write`, which an agent
  needs to push its branch, is all either takes. Decision 1 and #77 have
  one App for both, and that can't hold the fence. What this step built
  fits the other way round: the operator acts with a token of an account
  that administers the repositories, whose admin role is the ruleset's
  bypass actor, and the App mints the agents' tokens, which are outside
  it. An operator that is itself an App needs `Integration` as the bypass
  actor and a second App for the agents. Step 4 settles which and rewrites
  decision 1. Either way the agents' tokens get `contents` and
  `pull_requests` and never `administration`.
- **The operator's token needs** `administration` (rulesets), `variables`
  of Actions, `contents`, `pull_requests`, `statuses` and `checks: read`,
  for step 9's list of what the operator's token and the agents' App are
  given.

What the fake encodes of GitHub's documented behaviour, by the page it is
taken from (docs.github.com/en/rest/...): `pulls/pulls` (422 for a second
pull request of a head and for a head with no commits, `mergeable` and the
size of the change on one pull request only, merge with `sha` answering 409
on a moved head and 405 on a conflict, `update-branch` 202 and its two
422s), `pulls/reviews` (422 when the author approves or asks for changes on
their own pull request, `PENDING` and `DISMISSED` states),
`commits/statuses` (the combined status pages its statuses, a description
is at most 140 characters), `checks/runs` (`filter=latest` by default),
`repos/rules` (the list carries no rules; 403 without administration),
`actions/variables` (201, 204, 409 for a name taken; collaborator access is
enough), `releases` (a draft is not found by its tag; an asset's bytes with
`Accept: application/octet-stream`) and `repos/contents` (the zipball's one
top directory). Not verified against github.com, which no agent holds a
credential for: that the admin role's `pull_request` bypass lets a merge
through the `update` rule, that variables are served for a repository
with Actions turned off, and that a fine-grained personal access token
reads the check runs of a private repository. Step 9's run on a real
organization is where those three show.

## What step 5 found

- **The CI contract passes** against the fake with its two `JobRunners`
  subtests in `Cannot`: GitHub's hosted runners take the jobs, so the
  adapter is no `ports.JobRunners` and no `ports.OwnerRunners`, and
  `RunnersOnline` says it doesn't know. Whoever needs a pool of
  just-in-time runners adds both then.
- **A run names a branch or a tag, never a ref.** GitHub's `head_branch` is
  the tag's name for the push of a tag. `TagRuns` asks for the push runs
  of that name at the commit and says `refs/tags/<tag>`; `CommitRuns` says
  `refs/heads/<name>` for every push, a tag's too, and `refs/pull/<n>/head`
  for a pull request's. The one reader of a run's ref compares it with a
  branch (`crew_full_check.go`).
- **A check's page is its job's:** `.../actions/runs/<run>/job/<job>`, and
  the log is `actions/jobs/<job>/logs`, a redirect the client follows
  without the token. GitHub gives no log of a job that still runs, where
  Gitea gives what was sent so far: `ErrNoCILog` until the job ends.
- **The row.** `githubActions`: the required contexts are `check*`, as on
  Gitea, but what reports is the job's own name with no workflow or event
  in it, so a Standard's jobs there are named `check` and `check (full)`.
  All of `.github/` is protected, not the workflows alone: the pull
  request template and the code owners are there too. It has no fallback
  paths; GitHub reads workflows from one place.
- An agent's token has no `actions` permission: it can't run a job again.
- **Six Standards render for both systems:** aws-standard,
  go-operator-standard, go-standard, hello-standard, python-standard and
  ts-standard keep `.thopus/ci/githubActions/` beside `giteaActions/`, with
  the same `make check` and the same issue and pull request templates
  (`TestStandardsRenderForEveryCISystem`). Their tags moved a minor
  version; what they render for Gitea Actions is byte for byte what it
  was. factory-self kept one system: the factory's own repository has
  workflows of its own on GitHub, so adopting it there names those checks
  (`spec.checkContexts`) and takes no workflow from a Standard. Since #300
  (factory-self v1.1.0) it keeps GitHub's too, for a Container that picks
  it on GitHub; the factory's own home still adopts.
- **A Standard's own files name the system's folder, not `.gitea/`.** Its
  agent guides and the TypeScript Standards' Prettier ignore list said
  `.gitea/`; they say `{{ .CI.Dir }}` now, `model.CI`'s folder, so a
  repository on GitHub is told `.github/` is the platform's and where its
  pull request template is. Three guides became templates for it.
- **GitHub's runners carry none of the factory's toolchain,** and a
  Standard's `make check` calls its tools from the `PATH`, as it does in an
  agent's sandbox and on a Gitea runner. So the job runs in the toolchain
  image, named by an Actions variable of the organization:
  `THOPUS_CI_IMAGE_GO` for the Standards that run on the `go` label on
  Gitea, `THOPUS_CI_IMAGE_BASE` for those on `base`, and on the runner
  `THOPUS_CI_RUNS_ON` names, `ubuntu-latest` without one. Step 8
  has the operator set the three from the GitProvider (`ports.OwnerActions`,
  which the adapter gets then), the images defaulting to the release's own
  runner images; those must be ones the organization's jobs can pull.
  **Changed by #263:** a job whose image variable is empty no longer fails.
  Only the operator sets the variables, and only on an organization, so a
  personal account's repository, one `hack/render` wrote or one adopted by
  hand had a check that was red for good. The job now runs in
  `${{ vars.THOPUS_CI_IMAGE_GO || '<image>' }}` (`_BASE` alike), the
  fallback rendered at scaffold time from `scaffold.Input.CIImages`: the
  toolchain images `go` and `base` of the release `model.ToolchainRelease`
  names, on `ghcr.io/jairjosafath/thopus`, pinned to that release's tag
  (`model.DefaultCIImages`; `hack/render -ci-image-go`/`-ci-image-base`
  name others). The variable still overrides it. One constant, not a
  literal in six Standards: a Standard's files can't share a value, and
  each scaffold or Standard update renders the release the factory names
  then; a repository scaffolded before keeps its image until its
  Standard's ref is bumped. The fallback runs only where the runner can
  pull it: while the release's images on GHCR are private (#56, the
  owner's step), a repository outside the owner's packages must name a
  pullable image in the variable. `TestGitHubCheckFallsBackToAPinnedImage263`
  renders every Standard's GitHub check with no image named and finds the
  pinned fallback; `TestToolchainReleaseIsPublished263` keeps the release
  at or before the chart's.
  **Changed by #284:** the fallback is a chart setting, since the registry
  is one a user who runs elsewhere picks. The chart's `ciImages.go` and
  `ciImages.base` (`repository`, and `tag`, which defaults to
  `Chart.appVersion`, or to `Chart.version` for an unreleased chart whose
  appVersion is `dev`, the release it follows) become the operator's
  `--ci-image-go` and `--ci-image-base`, which `ContainerReconciler.CIImages`
  carries into what a scaffold, an adoption or a Standard update brings. The
  files a repository already holds render with the images
  `status.standard.ciImages` records they were rendered with (and a file
  behind with its own), so an operator release alone moves no repository's
  image and the next Standard update moves it cleanly
  ([design.md](../design.md), "The CI fallback images are recorded as
  rendered"). A flag left out
  (the kustomize deploy, an empty `repository`) keeps
  `model.DefaultCIImages`; a flag naming an image that isn't pinned stops
  the operator at startup, as an invalid `--cluster-dns` does, rather than
  scaffold with an image the chart wasn't given. Pinned now means the
  image-reference grammar (lowercase path components after an optional
  host with a port, one tag of `[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}` or a
  `sha256` digest) and no tag that moves (`latest`, `stable`, `nightly`,
  `edge`, `dev`, `main`, `master`). The release has one source:
  `hack/release.sh`'s bump writes `model.ToolchainRelease` with the chart's
  version and its check refuses a tag the constant doesn't name, and
  `TestToolchainReleaseIsPublished263` requires the two equal.
  `TestScaffoldedGitHubCheckRunsInTheOperatorsImage284` renders a
  scaffolded check with the reconciler's images, and
  `TestChartNamesTheCIImages284` renders the chart's flags.
- **The checkout is `actions/checkout` pinned to a commit,** the one the
  factory's own workflows pin. The workflow asks for `contents: read` and
  nothing else, and a newer push ends the run of an older one on the same
  pull request.
- **No registry step yet.** The Gitea workflows fetch the factory's own
  packages from the owner's registry before `make check`. Where those come
  from on GitHub is step 7's, so a Container that depends on another of
  the project's packages has no check that passes on GitHub until then.

The fake encodes `actions/workflow-runs` (the `head_sha`, `event` and
`branch` filters; a re-run of failed jobs is a new attempt, refused while
the run is not completed) and `actions/workflow-jobs` (`filter=latest`; a
job's log by a redirect, 404 without one). Not verified against github.com:
that `branch=<tag>` selects the push of a tag. And no Standard's workflow
has run on GitHub Actions: they render, parse and name the check the row
requires. (A job's `container:` is never empty since #263, below.)

## What step 7 found

The Registry contract passes against the fake, with nothing in `Cannot`.
It has two subtests, both of Go modules. It has none for images, npm or
PyPI, so those are covered by the adapter's own tests against the fake's
registries (`TestImagesOnGitHub`, `TestPackagesOnGitHub`), as Gitea's are
by its own, and nothing of PyPI is in `Cannot`.

- **Where things are.** `Repository` names, for an owner on github.com:
  images at `ghcr.io/<owner>`, npm at `https://npm.pkg.github.com/` under
  the scope `@<owner>`, no Go proxy, and a Python index only when
  `spec.packages` names one. On an Enterprise Server the two registries
  are `containers.<host>` and `https://npm.<host>/`, which is how GitHub
  names them with subdomain isolation, and the container registry needs
  that anyway; an instance without it gives `spec.packages.npm.registry`.
- **The scope.** GitHub's npm registry takes a package under its owner's
  scope and no other, in lower case. So the scope defaults to `@<owner>`
  there, and a `spec.packages.npm.scope` that is another fails the
  provider with the reason, before anything is scaffolded under a name
  that could never be published. A registry that is not GitHub's takes any
  scope, and defaults to `@thopus` as on every host.
- **Images** go through `internal/oci`: push the release's `*.oci.tar`,
  resolve a tag, copy by digest. GitHub links an image to a repository by
  the image's own `org.opencontainers.image.source` label and has no call
  that links one after the push, so the link is the build's to make:
  whatever builds a release's image on GitHub sets the label.
- **npm**: the publish document, with the operator's token or
  `spec.packages.npm`'s. A manifest that names no repository gets this
  one in the document, which is what links the package.
- **PyPI**: published where `spec.packages.pypi` says. Without one a wheel
  or an sdist is `Invalid`, with the reason that there is no index.
- **Go modules: nothing is uploaded.** GitHub has no module proxy, and `go`
  reads a module of github.com from its repository at the tag, so the tag
  is the publication. `PublishGoModule` checks what `go` would need: a
  `go.mod` at the tag, a version the path allows, and a path that is the
  repository's own (`github.com/<owner>/<name>`), since that is the only
  place `go` looks. It answers `Exists`, never `Published`. The contract's
  module subtest learned both: the path a host wants (`ModulePath`) and a
  host with nothing to upload (`NoUpload`). The path has no port: an
  Enterprise Server on a port of its own can serve no Go module.
- **A run fetches them with `GOPRIVATE`.** `ports.Repository.GoPrivate` is
  the prefix of the owner's module paths on a host that serves modules
  from repositories, `github.com/<owner>`. A sandbox there gets
  `GOPRIVATE` for it and no proxy of ours, and `go` fetches with the Git
  credential the agent already has in `~/.netrc`. A host with a module
  proxy keeps the loopback proxy (`TestBuildSandboxGoModules`).
- **A GitHub job finds the owner's packages.** The check workflow of the
  five Standards whose check installs packages has the step step 5 left
  out, the same in all five: Git's credential and `GOPRIVATE` for the
  owner's Go modules, `~/.npmrc` for the owner's scope on GitHub's
  registry, and a login for a Python index only when the GitProvider names
  one. The job's token may read packages (`packages: read`) and goes to
  GitHub alone: a registry the GitProvider names gets the GitProvider's
  token for it, or none. `TestGitHubJobsFindTheOwnersPackages` runs the
  step's script as a job would and reads back what it wrote. The five
  moved a minor version; what they render for Gitea Actions is unchanged.
- **The publishing code is shared.** The reading of a release's package
  files and the npm and PyPI protocols moved out of the Gitea adapter into
  `internal/adapters/packages`, as `git.ReadArchive` did in step 2. Each
  adapter reads the release and signs its own requests. `.golangci.yml`
  lists the adapters that stay out of Kubernetes by name, and the package
  is added to it. CodeQL read the moved code as new and found the npm
  publish document joined by hand around the tarball; it is marshalled
  whole now and cut where the tarball is streamed in, byte for byte what
  it was (`TestNpmPublishDocument`).
- **GitHub's registries take a classic personal access token and no
  other** kind of a person's token, and an installation token has no
  permission for packages. So the operator's token must be a classic one
  with `write:packages` for anything to be published, which narrows what
  steps 2 and 6 asked of it: the guide (step 9) says so, and names
  `spec.packages.npm`'s own token as the way to publish with another.
- **The operator's token goes to GitHub's own registries only.** A
  registry or an index the GitProvider names gets the token the
  GitProvider names for it, or none.
- **Left to step 8, and why.** A Framework's `go.mod` says
  `thopus.local/<project>/<container>` today, which `PublishGoModule`
  reports `Invalid` on GitHub: the path must be the repository's, a
  scaffold value as the npm scope is. `DecideModule` must take a module
  its host serves as published, where it asks a public proxy today. An
  agent's token and a job's token each read one repository, so a module or
  a package of another private repository needs a credential that reads
  it. And the Actions variables and secrets that carry a GitProvider's own
  registry to a job are set only through `ports.OwnerActions`, which the
  adapter gets in step 8. All four need a GitProvider that reaches GitHub
  to be tested end to end.

The fake encodes `working-with-the-npm-registry` (a scoped name, in lower
case, under an account's scope; a Bearer token),
`working-with-the-container-registry` (Basic auth with a token as the
password; an Enterprise Server's registry at `containers.<host>`) and
`repos/contents` (a file at a ref, its bytes for the raw media type). Not
verified against github.com: that the container registry doesn't check the
user name sent with the token; that the npm registry answers 404 for a
package it doesn't have, 409 for a version it has and 200 or 201 for a
publish; that it links a package by the `repository` of the publish
document where the tarball's own manifest names none; that the contents
call answers a file's bytes at a commit when asked for the raw media type;
and that a job's token with `packages: read` installs a package linked to
its repository. No Standard's workflow has run on GitHub Actions.

## What step 6 found

The Events contract passes against the fake, with nothing in `Cannot`.

- **One webhook, the organization's.** `EnsureEventHook` reads the
  organization's webhooks, makes the one to the receiver's path or edits
  it, and removes the others with that path; a webhook to another path is
  somebody else's and stays. It asks for the nine events the issue lists
  (`issues`, `issue_comment`, `pull_request`, `pull_request_review`,
  `status`, `check_run`, `workflow_run`, `push`, `release`), as JSON, with
  the receiver's certificate checked. A branch or a tag made or deleted
  arrives as a `push`, so `create` and `delete` are not asked for.
- **The secret is set each time, and its fingerprint is in the URL.**
  GitHub shows `********` for a secret, so nothing can be compared. As on
  Gitea, the URL the webhook holds carries `?fingerprint=`, the first 12
  hex digits of the secret's SHA-256: a webhook whose URL is the one
  wanted has the secret wanted, and `changed` is true only for a webhook
  that was made or whose URL, so its secret, changed. GitHub's edit takes
  a new secret, where Gitea 1.27's does not, so a rotation edits the
  webhook and keeps its id and its list of deliveries. Every ensure, each
  10 minutes, sets the events, the content type and the secret again, so
  what somebody changed in the organization's settings is put back.
- **A user's account has no webhook of its own,** and the issue asks for
  the repository's there. The port could not say which repositories, so
  `ports.EventHook` has `Repositories` now: the owner's repositories the
  operator works in. A host whose owner holds the hook ignores it. For an
  owner that is the token's own account the adapter ensures the webhook on
  each of them that exists, and on no other repository of the account: a
  person's other repositories are none of the factory's. Step 8 fills it
  from the GitProvider's Containers and Briefs; until then a user's
  account has no webhook and the operator polls. A repository made after
  an ensure is hooked at the next. A webhook on a repository whose
  Container is gone stays, and what it delivers concerns nothing.
- **404 means two things on GitHub:** an owner that is no organization,
  and webhooks the token may not manage. The adapter asks who the token is
  to tell them apart, and reads the repository for a user's account, so
  the error names what to grant instead of saying "Not Found".
- **What a delivery concerns:**

  | Event | Number | Branch |
  | --- | --- | --- |
  | `issues`, `issue_comment` | the issue's, or the pull request's a comment is on | |
  | `pull_request`, `pull_request_review` | the pull request's | its head, unless the head is in a fork |
  | `push` | | the branch; none for a tag |
  | `check_run` | | its check suite's `head_branch` |
  | `workflow_run` | | its `head_branch`, which is a tag's name for the run of a tag |
  | `status` | | the one branch whose newest commit it is on |
  | `release` | | |

  A status lists up to ten branches that hold its commit, and the commit
  "may or may not be the head of the branch": a status on a commit that is
  the newest of none of them, or of several, names no branch, and the
  receiver enqueues every unfinished Task of the repository, as it does
  for Gitea's status.
- **GitHub pings a new webhook,** and an organization's ping names no
  repository. `ParseEvent` reads a signed delivery without one as an Event
  with its kind alone: the receiver finds nothing to reconcile, answers
  202 and counts it as verified. So the GitProvider's `Events` says
  `Receiving` as soon as GitHub reaches the receiver, before anything
  happens in a repository, and GitHub's page of the webhook shows a
  delivery that arrived.
- **The signature is `X-Hub-Signature-256`,** `sha256=` and the hex
  HMAC-SHA256 of the body. `TestParseEventSignature` checks it against the
  secret, the payload and the signature GitHub's documentation gives to
  test a receiver with. The SHA-1 header GitHub also sends is not read.
- **For step 9's guide.** The operator's token takes `admin:org_hook`, or,
  fine-grained, the organization's "Webhooks" permission to write; for a
  user's account `admin:repo_hook`, or the repository's "Webhooks". A
  cluster GitHub can't reach gets no deliveries: `Events` stays
  `Registered` and GitHub's page of the webhook lists the deliveries that
  failed. The two ways out are an ingress that serves the receiver's path
  (`/git-events/`) and nothing else, with `gitEvents.url` its public
  address, or `gitEvents` left off and polling alone. The webhook checks
  the receiver's certificate, so one GitHub doesn't trust fails every
  delivery; there is no setting that turns the check off.

`TestParseEvent` maps each event's payload as github.com/octokit/webhooks
records GitHub's deliveries (the examples GitHub's documentation showed),
cut down to what says what a delivery concerns; the adapter read the whole
examples to the same events while this was built. The fake encodes
`orgs/webhooks` and `repos/webhooks` (a name that must be `web`, a secret
shown as `********`, an edit whose config replaces the config whole, 404
for an owner that is no organization and for a token that may not manage
webhooks, the `repository_hooks` permission of an installation token) and
`webhooks/webhook-events-and-payloads` (the delivery's headers, a ping for
a new webhook, each payload's shape, a status's branches). It delivers
before the call that caused the event returns, where GitHub delivers a
moment later. Not verified against github.com: that a second webhook with
the URL of another is refused (422), which the pages don't say and the
adapter doesn't rely on; and that a classic token without the scope gets
404, not 403, for an organization's webhooks.

## What step 4 found

The AgentAccess contract passes against the fake, with nothing in `Cannot`.

- **Who is who.** Decision 1, rewritten: the operator is the Secret's
  `token`, the agents are a GitHub App's installation tokens. Nothing of
  step 2 changed for it: the ruleset's bypass actor is the admin role, the
  operator's account holds it and the App doesn't. The pull request an
  agent opens is the App's, so the operator's account may approve it, which
  GitHub refuses the account that opened it.
- **What a token is asked for.** One repository, and `contents: write`,
  `pull_requests: write`, `issues: read`. Never `workflows`,
  `administration` or `actions_variables`. A token GitHub answers with that
  may do more than was asked is revoked and never handed on.
- **What holds it.** Another repository answers 404. `main` and the `v*`
  tags are the rulesets'. A push that changes a file under
  `.github/workflows/` is refused by GitHub for want of the `workflows`
  permission, on any branch; that matters there, because a pull request's
  checks run the workflow of its own branch. The rest of `.github/` and
  the Standard's protected paths are the merge's own check
  (`MergePullRequest`). The rulesets, the kept rule and a check's status
  need permissions the token lacks.
- **A token is revoked with itself alone.** GitHub has no call that revokes
  another token, and no bot user to delete. So the adapter keeps the tokens
  it minted, in the operator's memory, by repository and agent:
  `EnsureAgentAccess` adds one and leaves the earlier ones to a run that
  may hold them, `RevokeOldAgentTokens` revokes all but the newest, and
  `RemoveAgentAccess` all of them. A token minted before the operator
  restarted is not among them and runs out within its hour.
- **An hour.** `ports.Credentials` has `Expires` now, zero for a token that
  lives until revoked. Step 8 makes the controller mint the agent's Secret
  again before that and gets the new token to a sandbox that is still
  running.
- **The provider's Secret reaches the adapter whole.** `ports.Config.Secret`
  is what the Secret holds beside the user and the token; the adapter reads
  `appId`, `privateKey` and, where it is given, `installationId` (else it
  asks GitHub for the installation that reaches the repository). Step 8's
  controller fills it.
- **The condition.** An adapter that can say whether it mints is a
  `ports.AgentAccessChecker`, and `ports.AgentAccessState` turns its answer
  into a condition's status, reason and message: `Available`,
  `NeedsGitHubApp` for a token alone or half an App, `GitHubAppInvalid` for
  an id or a key that can't be read. Step 8 sets the GitProvider's
  condition from it and starts no Task without it.
- **A refused deletion is no branch gone.** `DeleteBranch` read every 422 as
  "Reference does not exist"; a ruleset's refusal is a 422 too. It reads
  the message now.
- **The fake holds everyone to the rulesets now,** the operator too: a push
  in each repository's `pre-receive` hook, a merge and a ref over REST in
  the handler. Step 2's tests pass unchanged against it: the operator's
  merges go through by the `pull_request` bypass, its pushes only where the
  rule says `OperatorPushes`.
- **For step 7 (#80).** An agent's token reaches one repository and has no
  `packages` permission. A Go module in a sibling private repository can't
  be fetched with it as a Git credential, and GitHub's npm registry and
  GHCR won't read for it. Step 7 decides what an agent reads the owner's
  packages with: a second, read-only token, or a proxy.

What the fake encodes, by the page it is taken from: `apps/apps` (a JSON
Web Token of at most ten minutes, signed by the App's key; an installation
by repository, organization or user; a token for `repositories` and
`permissions`, 422 for a repository the installation doesn't reach or a
permission the App lacks), `apps/installations` (`DELETE
/installation/token`), "About rulesets" (`GH013: Repository rule violations
found`), and the push refusal "refusing to allow a GitHub App to create or
update workflow ... without `workflows` permission". Not verified against
github.com, for step 9's run: that Git over HTTPS takes an installation
token with the agent's name as the user (GitHub documents `x-access-token`),
and the exact status of a merge and of a ref deletion that a ruleset
refuses over REST, which the fake answers 405 and 422.

## What step 3 found

- GitHub's dependencies API is `…/issues/{n}/dependencies/blocked_by`, takes
  the blocking issue's `issue_id` (its id, not its number) and works across
  repositories; adding one that is there answers 422, which the adapter
  tells apart by reading the list.
- A label's exclusive scope is kept as a note ending its description,
  " (one per issue)". `EnsureLabels` sets and clears only that note, so a
  description a person edited stays.
- `AddIssueLabel` of an exclusive label sets the issue's whole label list in
  one `PUT`: two writers at once leave one label of the scope, the last
  one's. The cost is that a label of another scope added in the same instant
  by someone else can be lost; GitHub has no call that does both.
- A milestone's ID in the port is GitHub's milestone number, which is what
  its API takes. GitHub refuses a second milestone of one title, where
  Gitea makes it; nothing in the contract relies on the second.
- Lists are read 100 a page, to the end, and fail past 5,000 entries
  instead of coming back cut short. Pull requests, which GitHub lists among
  the issues, are left out.

## Done when

Step 9 is closed: a person with an organization on GitHub and a cluster
follows the guide and gets a merged pull request from an issue, and
[docs/comparison.md](../comparison.md) says "GitHub" in thopus's Git host row
without "not yet".

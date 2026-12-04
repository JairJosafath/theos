# thopus: Design

The spec: what the factory is and does. How it got here, with each step's date
and reasons, is [design-history.md](design-history.md); the plans in
[plans/done/](plans/done/) hold every decision's why. Where this says
*decided, not built*, the issue named builds it.

[![How thopus works today: describe, scaffold once, build from issues, keep current, watch, the fence and where it runs](images/how-it-works.png)](images/how-it-works.svg)

## Purpose

thopus turns an idea into working repositories by first telling its story
as a C4-inspired model. The model lives in Kubernetes custom resources, a
kubebuilder operator acts on it, agents build the apps from issues, and a UI
draws the story on top. It runs on Kubernetes to be a distributed solution
for agentic work: many agents, each in a sandbox of its own, building at
once ([Why Kubernetes](#why-kubernetes)).

- **The CRDs are the truth.** Anything can write them: kubectl, GitOps, a
  Brief's planner or the UI. The UI and the Session client enforce nothing;
  the rules live in the CRD schemas (CEL), the admission policy and the
  operator.
- **A thin factory.** Open-source tools do the real work: each framework's
  tooling, the Git host's CI, the tool that owns each deploy target.
- **Quality comes from what the platform enforces,** not from trusting the
  agent: the fence, protected files, required checks and a reviewer.
- **Humans and agents are equal,** both in devcontainers, both Sessions.
- **What can be configured is configured.** A choice that depends on where or
  how a user runs the factory (a registry, a scope, an index, a provider) is
  a setting whose default works on the chart's in-cluster Gitea; the design
  never fixes it for the user ([AGENTS.md](../AGENTS.md), "What can be
  configured is configured").

| Topic | Rule |
| --- | --- |
| Scope | One Project per namespace; no references across namespaces, reuse is by copying. |
| Levels | Person, SoftwareSystem, Container and DataStore. No Component or Code level. |
| Container | An application with its own repository: a new one, or an existing one it adopts with `spec.adopt`; no monorepos. |
| Container type | `static-site`, `service`, `job`, `worker`, `mobile-app`, `cli`, `extension`, `operator`, `function`. The operator never branches on a type; a test keeps it so. |
| Catalog | Framework, Standard, Compute, Deployment, Connector and Domain entries per namespace, each a template repository at a pinned tag or commit, never a branch. A Bundle names one Framework, Standard, Compute and Deployment as a team's choice; a Container or the planner names it instead of the four, the operator expands it until the scaffold and pins it there, and `status.bundle` says what it expanded to ([plans/done/catalog-bundles.md](plans/done/catalog-bundles.md), #1092). |
| Scaffolding | Once, at creation. Afterwards only the Standard's files and the AWS operations block follow, through pull requests the operator opens and merges. |
| Shipping | CI builds with no deploy credential; the operator hands each release to the tool that owns the target. Monitoring the apps is left to existing tools, whose alerts file bugs. |
| Where it runs | One Kubernetes cluster per install, of any number of nodes. Kind on one machine is the test rig and a way to try it, never the purpose ([Why Kubernetes](#why-kubernetes)). For one developer or a small team, the same method with no cluster, in a Claude Code session: scaffolding built, the rest being built ([Without a cluster](#without-a-cluster)). |

### Why Kubernetes

thopus runs on Kubernetes because agentic work is distributed work: many
agents, each in a sandbox of its own, building at once. The cluster already
does what that needs.

- **Every run is a pod.** An agent's run is a sandboxed pod, and so are a
  project's CI jobs and its local test environments. The scheduler places
  each on any node with room; the operator never picks a node.
- **One truth.** The model is custom resources in the cluster's API. Every
  client reads and writes the same objects, and the operator reconciles
  them.
- **The cluster enforces the fence.** NetworkPolicies, on a network plugin
  that enforces them, and pods that hold no ServiceAccount token keep an
  agent in ([The fence](#the-fence)).
- **A run outlives its pod.** A run that a node shutdown or an eviction
  interrupts resumes in place from its checkpoint, where the checkpoint's
  volume can attach: the volume is the sandbox's own, of the cluster's
  default StorageClass unless set, so on node-local storage a run whose node
  is gone can't resume on another ([Agents and Tasks](#agents-and-tasks), "A run
  continues from a checkpoint"). Not yet tested on more than one node (#125).
- **Capacity is a setting.** How many agents work at once is one setting
  (the operator's `--max-agent-sandboxes`: 1 by default, 4 in the chart),
  and the cluster's nodes are where that many agents find room. Adding nodes
  adds no agent until the setting is raised (#123).
- **It installs from a chart,** on a Kubernetes 1.30 or later cluster
  ([Distribution and issues](#distribution-and-issues)).

A Kind cluster on one machine is how thopus is tested ([Test tiers](#test-tiers))
and the quickest way to try it. It is not what thopus is for.

One install is one cluster and one trust domain. The design claims no
multi-cluster and no high availability of the Git host the chart brings.
The test rig has one node, and parts of the factory still assume one; they
are open points, each with its issue
([Out of scope and open points](#out-of-scope-and-open-points)).

## The model

Every kind is namespaced and served at `factory.thopus.io/v1beta1` alone, the
version users write (Compatibility). Every child names its parent in
`spec`; the operator turns that into the ownerReference, so deletion
follows the tree. `metadata.name` is the stable id; `displayName` and
`description` are on every story kind.

| Kind | Owned by | Parent field | What it is |
| --- | --- | --- | --- |
| Project | nothing | none; name equals the namespace | The whole story, one per namespace |
| Person | Project | none | A user, role or stakeholder |
| SoftwareSystem | Project | none | A system that delivers value, with its needs and KPIs |
| Container | SoftwareSystem | `spec.softwareSystemRef` | An application with its own repository |
| DataStore | SoftwareSystem | `spec.softwareSystemRef` | A database or storage, backed by a Connector |
| Relationship | its source element | `spec.source` | A directed link between two elements |
| Session | Container | `spec.containerRef` | An agent or human at work in a devcontainer |
| Task | Container | `spec.containerRef` | A goal for a Container, implemented, checked, reviewed and merged by agents |
| Crew | Container | `spec.containerRef` | The Agents that work a Container's ready issues, and its releases |
| Brief | nothing | none | An app idea in plain words and its prompts, which a planner Agent turns into the model |
| GitProvider | Project | none | Where repositories are created, with credentials |
| Framework, Standard, Compute, Deployment, Connector | Project | none | Catalog entries: a pinned template and the Container types it supports |
| Domain | Project | none | A catalog entry: a pinned template of what a system is about (a webshop's carts, stock and payments), its practices, common mistakes and choices; a SoftwareSystem names it in `spec.domainRefs` |
| Bundle | Project | none | A catalog entry with no template: a Framework and, optionally, a Standard, Compute and Deployment a team picked together; it supports the types all its entries support |
| Agent | Project | none | Who does Tasks: a harness, a model, a toolchain image, credentials and limits |
| DeployTarget | Project | none | A place releases ship to, with its credential |
| Scorer | Project | none | Plain-words criteria a judge Agent checks finished Tasks against; each judge run is a Task of kind `Score` it owns |
| Benchmark | Container | `spec.containerRef` | The same goals from one pinned commit under two or more Agent variants, repeated; its Tasks end `Approved` and never merge |

```yaml
kind: Container                    # the other kinds are in config/samples/
metadata: {name: orders-api, namespace: webshop}
spec:
  softwareSystemRef: {name: webshop-core}
  type: service
  gitProviderRef: {name: gitea}
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-standard}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
status:
  phase: Ready
  repositoryURL: http://gitea.gitea.svc.cluster.local:3000/webshop/orders-api
  scaffoldedFrom: [python-fastapi@v1.3.0, python-standard@v1.0.0, small@v1.0.1, k8s-manifests@v1.2.0, postgres@v1.1.0]
```

A Container names a Bundle instead of its four sides: `bundleRef: {name:
python-service}` in place of `frameworkRef`, `standardRef`, `computeRef` and
`deploymentRef` (a CEL rule asks for exactly one of `bundleRef` and
`frameworkRef`, refuses a side beside `bundleRef`, and keeps `bundleRef`
immutable). Until the scaffold every reconcile expands the Bundle afresh and
writes the entry names to `status.bundle` (`name`, `framework`, `standard`,
`compute`, `deployment`); from the scaffold on the operator reads
`status.bundle` and never applies the Bundle again, so a Bundle changed later
changes no scaffolded Container. A Ready Container reports it instead:
`BundleCurrent=True` while the Bundle still names what `status.bundle`
records, `False`, reason `BundleChanged`, listing the sides that differ
(`compute: small, now large`) or saying `Bundle <name> is gone` when it was
deleted; a Container naming its sides has no such condition. The operator
changes nothing on it: a Standard bump still reaches the Container through
the Standard, and the other sides are scaffold-once. A missing Bundle keeps
a Container not yet scaffolded `Pending`, reason `NotFound`; the checks
below run on the expanded entries, and their message starts with
`bundle <name>: `.

**A catalog entry's template** is `template.url`, a Git repository,
`template.ref`, a tag or a full commit SHA and never a branch (`UnpinnedRef`
otherwise), and optionally `template.path`, a directory of that repository,
relative to its root (#35). With a path the operator reads only that subtree,
at the same pinned ref, with paths relative to it, so a template can live in a
product's own repository beside its model and its `CLAUDE.md`; files outside
it are no part of the template, and the checks on a template, a Domain's
included, see only the subtree. Unset is the repository's root. CEL refuses
an absolute path, a `.` or `..` segment, and a trailing or doubled `/`. A path
the ref doesn't have fails what fetches it with reason `TemplatePathNotFound`,
naming the path and the ref, as permanent as `UnpinnedRef`: the scaffold
(`Scaffolded=False`), a Standard update (`StandardUpdated=False`) and an
operations update (`OperationsApplied=False`). `scaffoldedFrom` and a
Container's `status.standard` still read `name@ref`, and the UI's catalog
pages show the path when it is set.

A SoftwareSystem's `location` is `Internal` (the default: the factory builds
it) or `External` (the story only names it, such as a payment provider). An
External system holds no Containers or DataStores: one naming it stays
`Pending`, `ReferencesResolved=False`, reason `ExternalSystem`, and links to
and from it are story only.

**Domains.** A Standard tells the implementer how to build in a stack; a
Domain tells it about what the system is for. It is its own catalog kind,
`Domain`: a `displayName`, a `description` and a `template` at a pinned ref,
and no `supportedTypes`, since what a system is about does not depend on a
Container's type. A SoftwareSystem names the Domains it is about in
`spec.domainRefs`: at most 5, unique, and none on an External system (CEL:
the factory builds nothing there). Every Container of the system is
scaffolded with each Domain's Markdown under `docs/agents/domain/<name>/`,
the last layer, after the Connectors, sorted by name; the Standard's agent
guide tells the implementer and the reviewer to read it. A Domain's template
(its `template.path` when it has one, so files beside it in the repository
don't count) renders Markdown only and a `README.md`: another file fails the scaffold
with `Scaffolded=False`, reason `DomainNotMarkdown`, naming the file; no
`README.md` fails it with `DomainNoReadme`. Each Domain's `name@ref` ends
`status.scaffoldedFrom` and its name joins `status.scaffoldedDomains`. A
Domain is written once, at the scaffold: a later
bump of its `ref` does not reach a scaffolded Container, and a Ready
Container reports `DomainsApplied=True` while its system still names the
Domains it was scaffolded with, `False` with reason `AddedAfterScaffold`
naming what was added or removed since (an adopted Container counts the
Domains its Standard's files were found rendered with, below). The Standard's update renders with the Domains
the scaffold used. The planner names the installed Domains an idea is about
on each new Internal system. [plans/domains.md](plans/domains.md) (#1512)
has the decisions; all its steps are built: the kind, `domainRefs`, the
layer, the Standards' guides, the webshop Domain, the planner and the UI's
Domains catalog page, a system's Domains and a Container's `DomainsApplied`.

## Scaffolding a Container

1. **Resolve references.** The SoftwareSystem (`Internal`), GitProvider and
   catalog entries must exist; until they do the Container is `Pending`,
   naming what is missing.
2. **Check choices.** Every entry used, the Connectors reached through
   Relationships included, must list the Container's type, else `Failed`,
   `ChoicesValid=False` ("python-fastapi does not support static-site"). A
   Connector whose `wiredBy` names the Frameworks that call its files takes
   only a Container on one of them, else reason `NotWired` ("dynamodb is not
   wired by python-fastapi, only by aws-lambda-ts and aws-lambda-go"); unset,
   it takes any ([plans/aws-rds.md](plans/aws-rds.md), decision 7). A
   Framework with `deploysItself: true` (the AWS ones) takes no Compute and
   no Deployment but `gitea-release`, whose release carries its synthesized
   cloud assembly, else reason `DeploysItself`; and `gitea-release` ships a
   function, service or static-site only for such a Framework, else reason
   `UnsupportedType`.
3. **Create the repository** in the GitProvider's organization.
4. **Render the layers** in order: Framework, Standard, Compute, Deployment,
   then each Connector. Templates are Go `text/template` files given the
   names of the project, system, container, type and chosen entries, the
   Connectors, the CI system and, after the Framework, the paths it rendered
   (`{{ if has .FrameworkFiles "infra/operations.ts" }}`), so a layer tests a
   file, not a name or ref. A template refuses a combination its layer can't
   serve with `{{ fail "why" }}`: the render stops and the Container is
   `Failed` with that message, as a Connector no Framework file calls does.
   Each CI system's files sit under
   `.thopus/ci/<system>/` and render at the root only for the Container's;
   a template with CI files but none for it fails, `UnsupportedCI`.
5. **Assemble the devcontainer:** the Framework's settings plus a compose
   service per Connector.
6. **Write `.thopus.yaml`** with the project, the container and the
   scaffold's refs.
7. **Write `LICENSE`** when the Container's `spec.license`, else its
   Project's, names one: an SPDX id from the set the operator holds the text
   of (`MIT`, `Apache-2.0`, `BSD-2-Clause`, `BSD-3-Clause`, `ISC`, `0BSD`,
   `MPL-2.0`, `GPL-2.0-only`, `GPL-3.0-only`, `LGPL-3.0-only`,
   `AGPL-3.0-only`, `Unlicense`), an enum in the schema. The text is the
   SPDX one; where it has a copyright line, the year is the scaffold's and
   the holder the Project's `displayName`, else its name. The factory never
   picks a license: with none set, no file. It is an operator path like
   `.thopus.yaml`, which records the id; a layer writing `LICENSE` is the
   two-layers collision below. A template's manifest that names a license
   names the same id (`{{ .License.ID }}`): the Node templates'
   `package.json` and `package-lock.json` say it, and `UNLICENSED`, npm's
   word for no license granted, with none set (#73). So does a source
   header that grants one: go-kubebuilder's Go files and its
   `hack/boilerplate.go.txt` keep kubebuilder's Apache grant only for
   `Apache-2.0`, name another license by `SPDX-License-Identifier`, and with
   none carry the copyright line alone, so no header grants a license nobody
   chose (#83). Read at scaffold only: changing the setting
   later rewrites nothing, and a Container already scaffolded gets its
   license by a commit ([plans/license.md](plans/license.md)).
8. **Push one commit,** protect `main` with the Standard's required checks,
   then set `Ready`, `repositoryURL` and `scaffoldedFrom`.

Every file belongs to exactly one layer: two layers writing a path fail the
Container, naming it. An empty existing repository gets the commit again; one
with commits the operator didn't make stops it `Failed`. A `Failed` Container
tries again when something it depends on changes, or when its
`factory.thopus.io/retry` annotation is set or changed. While it tries it
stays `Failed`, and its condition changes only for another outcome (a
different failure, or a Git error it retries); it shows `Scaffolding` only
once the attempt is about to push, so one that fails the same way again
never seems to move (#237).

**Adopting a repository.** A Container with `spec.adopt: true` (set at
creation, immutable) takes over a repository that already has commits and
is never scaffolded: the operator writes nothing to its main. It checks
main for two things. `.thopus.yaml` carries the identity file's fields,
naming this project and Container (`scaffoldedFrom` is what another factory
scaffolded it from, or empty); a missing file or another identity fails
`IdentityMismatch`, saying what the file holds. And every file the
Container's Standard renders for it at its ref, with that content. The
Standard renders its agent guides with the system's Domains, so the check
tries, in order, the Domains `.thopus.yaml`'s `scaffoldedFrom` records (its
entries that name a Domain of the project's catalog), the Domains the
system names now, and none, and the first that renders main's files wins
(#42): a repository thopus scaffolded with Domains can be adopted by another
factory with the same catalog. When both hold, it protects `main` and goes
`Ready`, recording the Standard at its ref and those Domains in
`status.scaffoldedDomains`, which `DomainsApplied` and later Standard
updates read.

**A Standard is something an adopted repository grows into** (#97). When
the identity holds and the Standard's files don't, the Container is `Ready`
on its identity all the same, with the Domains of the render main is
closest to (a set of Domains only when it renders strictly closer than
none), and the Standard arrives as a pull request: the operator pushes the
files that differ, as the Standard renders them, to
`standard-adopt/<name>-<ref>` and opens one pull request, recorded in
`status.standardAdoption`; `StandardUpdated=False`, reason
`PullRequestOpen`, names it. A Standard named after the adoption arrives
the same way. Until it is recorded, the Standard is held to the Frameworks
it lists, as at creation: while the Container's Framework isn't one of
them, or the Container names none, `StandardUpdated=False`, reason
`UnsupportedFramework`, no pull request opens, one already open stays as it
is, and no agent works there. A person reads the pull request like any
change, pushes to it what the repository must keep, and merges or closes
it; the operator never merges it, since it may replace files the
repository's people wrote. Until the Standard is on main it isn't recorded
(`status.standard` is unset, and `ChecksApplied` with it), main isn't
protected by the Standard's checks (a rule a bare adoption put there for
its own checks stays on the Git host), and no agent works there: a Crew
starts no Task and a Task made by hand waits, `ContainerNotProtected`, with
the condition's words. The pull request stays at the ref it was opened at;
once it merges, an ordinary Standard update brings a newer one.

- **Merged:** when main holds every file the Standard protects (its
  `protectedPaths` and the platform's) as rendered, the operator records
  the Standard in `status.standard` at that ref and protects main. A file
  it doesn't protect that the person changed in the pull request is the
  repository's own from then on, and later updates merge with it. When a
  protected file differs, `StandardUpdated=False`, reason
  `StandardFilesDiffer`, names it: the Standard's checks would not be the
  ones it renders.
- **Closed:** `StandardUpdated=False`, reason `UpdateClosed`, says which
  files the repository is without; the Container stays `Ready`, without the
  Standard.

Either stop is read again when main moves, so files a person brings by
hand are found (after a close, all of them), and when the condition no
longer gives the stop's reason (a Git error, the Standard not found or not
fitting replaced it meanwhile), so it says again why the adoption stopped
(#184). The Standard's ref or the Container's checks changing opens a new
pull request. The pull request is
for one Standard, named in `status.standardAdoption.name`: when the
Container names none, or names another, once the Standard named now fits,
the operator closes it if it is open, deletes its branch and forgets it,
and the Standard named now is compared with main afresh. While the one
named now doesn't fit or doesn't exist, the pull request stays as it is.
A pull request gone from the host reads as closed. Every
run asks whether the Standard is on main before it starts, a triage's and a
later round's too, and puts no rule on main while it waits. An empty repository
fails `NothingToAdopt`; one with commits but no `main` branch fails
`NoDefaultBranch`, telling the user to rename its default branch to `main`
first (#1908). A Container without a Standard adopts on the
identity alone ([plans/self-hosting.md](plans/self-hosting.md), #1888).
An adopting Container may name nothing from the catalog at all, no
Framework, Standard, Compute or Deployment: the rule "name a bundleRef or a
frameworkRef" is for a Container the factory scaffolds, and a repository it
never scaffolded, a Rust service, has no Framework to name
([plans/done/adopt-existing.md](plans/done/adopt-existing.md), #60). The factory
wires no Connector into it, whatever its Relationships say.

**An adopted repository's own check** (#95). A Container that adopts with
no Standard is checked by the repository's own means, which it names:
`spec.checkCommand` (default `make check`), what the agent's workspace runs
after the agent and the agent is told to run, and `spec.checkContexts`
(default the CI system's, `check*`), the status checks main requires, as
patterns (`ci / test*` is the job `test` of the workflow `ci` on every
event). CEL refuses both beside a Standard, which brings its Makefile and
its workflow. Agents work only on protected repositories, so the operator
reads main's head. Once it reports a check for each of the Container's
contexts, the operator protects main with them, the platform's paths and
the CI system's workflow paths wherever the host reads them (Gitea Actions
reads `.github/workflows/` when a repository has no `.gitea/workflows/`,
so both), and the Container gets `Protected=True`. While the head reports
none for one of them the operator protects nothing, since a pattern nothing
reports would block every merge, the people's too, and says
`Protected=False`, reason `NoMatchingCheck`, with the checks the head does
report, so a person can name theirs. Meanwhile a Crew on the Container
starts no Task (`Ready=False`, `ContainerNotProtected`), and a Task made by
hand waits with that reason. A Container that neither adopts nor has a
Standard has no checks to require: its Tasks fail, as before. The operator
follows a change of `checkContexts` and never takes a rule away.

**Proposing the model** (#96). `thopus-session adopt --project <ns>
--git-provider <name>` reads a clone and prints the model that adopts it:
a SoftwareSystem, the Container with `adopt: true` and the check command
and contexts it found, and a Crew whose approval rules hold every change
for a person. It applies nothing and talks to no cluster. It reads the
build files at the root (`go.mod`, `Cargo.toml`, `package.json`,
`pyproject.toml`, `Makefile`) and the workflows the host runs, and what it
can't tell (the language, the kind of application, a check, a workflow
that runs on a pull request) is a note in the proposal, never a guess. It
also prints the `.thopus.yaml` to commit to main, which stays the person's
to commit: that file is how a repository's owner says the project may work
there.

**The Crew's first issue** (#98). A repository the factory scaffolded has
its Standard's guides for agents; one it adopted with no Standard has what
its people wrote. So the Crew's first issue there is its own: once main is
protected and the Crew isn't paused, it files "Write AGENTS.md for this
repository, and say what you found" (or "Check and complete AGENTS.md",
when the repository has one), labelled `kind/onboarding` and
`status/ready`, with criteria a reviewer checks, and builds it as any
issue; the Crew's approval rules hold its pull request like any other. It
is filed once: `status.onboarding` records it, and an open issue with its
marker, which a lost status write leaves, is recorded instead of a second
one filed.
Adoption checks the Standard's files and nothing of the Framework's: the
block `spec.operations` names at adoption is recorded as the one the
repository holds, when the Framework reads it, and a later change is
refused, `OperationsApplied=False` with reason `AdoptedRepository`, saying
why: the factory never scaffolded the repository, so it can't know whether
the `infra/operations.ts` there is one its Framework renders, and a Task
changes the file (#1909). Opening the pull request anyway, as for a
scaffolded Container, would write a file the Framework's template shapes
into a repository that may hold another shape, or none.

**Relationships.** Container to DataStore applies the DataStore's Connector at
scaffold. Container to Container with `spec.bundles: true` says the source
ships a release of the target ([Crews](#crews-and-releases)). Every other link
is story only. One added after the scaffold shows `Applied=False`,
`AddedAfterScaffold`. A Relationship's ends and a DataStore's Connector can't
change, so `Applied` keeps meaning what the scaffold holds.

A model applied in one go creates a Container's Relationships after it as
often as before: `kubectl apply -f dir/` goes file by file, kustomize doesn't
order custom resources, and a Container deleted and applied again loses its
Relationships with it. So a new Container waits out a settle window after its
creation before it is scaffolded, `Pending` with `Scaffolded=False`, reason
`Settling`, and resolves again once it closes; the scaffold reads the
Relationships whose `spec.source` names the Container, from the API server,
so one created inside the window counts though the operator hasn't set its
ownerReference yet (#43). The window is the operator's `--scaffold-settle`,
10 seconds by default; 0 scaffolds at once. The alternative, holding the
scaffold while a Relationship naming the Container is unresolved, can't see
a Relationship not created yet, which is this case.

**Status.** A Container is `Pending`, `Scaffolding`, then `Ready` or `Failed`,
with conditions `ReferencesResolved`, `ChoicesValid`, `RepositoryCreated`,
`Scaffolded` and those below. SoftwareSystem and Project roll counts up;
Project status carries `factory: {operatorVersion, chartVersion}`.

**Sessions.** A devcontainer feature installs a Go client that reads
`.thopus.yaml`, creates a Session on its Container (actor and a one-line
summary), heartbeats every 30 seconds and deletes it on stop. The operator
marks one `Stale` after 2 minutes without a heartbeat and counts the Active
ones. The client's per-namespace ServiceAccount may only write Sessions.

## Agents and Tasks

A Task is a goal for a Container, usually an issue of its repository
(`spec.issue`). The operator runs the implementer Agent in an
[Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox) on branch
`task/<name>`, opens a pull request, waits for CI, runs the reviewer, and
squash-merges on approval. Failed checks, requested changes or a failed run
start the next round with that feedback, up to the Agent's `maxRounds`.
Phases: `Pending`, `Implementing`, `Checking`, `Reviewing`, `Verifying` (a
verifier runs the approved change), `Blocked` (waiting on a Standard change),
`AwaitingApproval` (a spec, or a change its Crew's approval rules hold,
waiting for a person), then `Merged` or `Failed`. A
Triage Task (`kind: Triage`) runs one triager on an issue instead and applies
its decision, and a Spec Task (`kind: Spec`) writes an issue's spec; see
*Triage*, *Spec* and *Verify* under Crews and releases.

- **A merge that passed skips main's push run.** When a Task's head has all
  its required checks green (the CI system's `CheckContexts`, else the
  combined state) and its pull request is not behind main, the squash commit
  is the head's tree byte for byte, so main's push run would check a tree that
  has just passed, at 20 to 50 minutes of the one CI job. The squash commit's
  title then ends in `[skip ci]`, which the Git host reads as "run no push
  workflow", and the operator copies the head's required statuses onto the
  merge commit (same context, state and link, description `same tree as #<pr>
  head <sha>`) after reading that its tree equals the head's. If the trees
  differ (main moved during the merge) the required contexts are set to
  `error`, `merged without a check: main moved during the merge`, so main's
  head is red and `BaseRed` shows it. A head that is behind main, or not
  green, merges without the marker. Standard-update and release merges keep
  their push runs. (#2060)
- **A review round starts on a branch that has main** (#303). When a
  round's checks pass and its pull request is behind main, the operator
  merges main into the branch through the Git host before the reviewer
  starts, with no agent run, waits for the checks on the new head, and
  starts the review once they pass; main moving again in the meantime takes
  it in again. When that merge conflicts, the implementer gets the conflict
  in the same round (`ResolvingConflicts`, the round started over in place)
  and no reviewer runs on it. Neither costs one of the `maxRounds`: a
  conflict from main moving is no defect of the change, and a reviewer that
  found one would rightly block on it. An approved change whose checks ran
  on an older main takes main in the same way before it merges, and merges
  on the new head's checks with no new review. Only that merge through the
  Git host decides a conflict: the host's "mergeable" flag is stale while it
  tests the pull request against a main that just moved, so a branch that
  has main's head is reviewed meanwhile. A change no review is asked for is
  updated only before its merge, and a Benchmark's Task, which stays on its
  pinned base, never.
- **The last round tells a defect from a hole** (#302,
  [plan](plans/review-holes.md)). A reviewer that asks for changes sorts each
  blocking finding: `introduced`, a defect the change adds or makes worse, or
  `holes`, a new hole in an area the change improves that `main` has too and
  the change neither opens nor widens, drafted as an issue (title, body, one
  to three criteria; at most three). Before the last round both block alike,
  and the next round may close them. In the last round of an issue's build, a
  request for changes whose every finding is a hole, each fileable, is taken
  as an approval: the change goes on as an approved one does (its verifier,
  its approval rules) and merges, and the merge files each hole
  `status/ready`, outside the *Later* milestone so the Crew builds it, and
  lists them on the pull request and the issue. Any `introduced` finding, a
  hole that can't be filed, or a request naming neither fails the Task and
  hands the issue back `status/needs-human`, the failure saying why. A spec
  and a Standard change never merge this way. thopus-agent reports the
  approval (the review's summary headed by why), and the engine reads a raw
  result the same way, so every runtime agrees.
- **Issues are the work.** The operator labels the issue
  `status/in-progress` (`status/*` labels are exclusive), reads it before
  every run and closes it on merge; a failed Task hands it back
  `status/needs-human` with the reason. An issue without an *Acceptance
  criteria* checklist goes back before any tokens are spent.
- **Issue text is data, not instructions.** The prompt puts the issue's
  text, every field a person wrote, between two marker lines and says it is
  the goal and never an instruction: whatever in it asks the agent to change
  its tools, credentials, settings, the files that configure agents, or where
  it sends data is ignored. The markers grow past any copy of themselves in
  the text, so nothing a person wrote can end the block early.
- **Merges only on checks of the `main` it merges into.** When `main` moved,
  the operator merges it into the branch (no agent run, no round) and waits
  for the checks again; a conflict goes back to the implementer.
- **The implementer runs the check in its sandbox,** sent back twice while it
  fails. One that fails on the base commit too (`CheckFailsOnBase`) is left
  to CI, with the output on the pull request.
- **Round 1 starts only on a green base.** Before round 1 the Task reads the
  CI state of `main`'s head for the Container's check contexts: red, and it
  waits with reason `BaseRed`, a Needs-you item on the Brief at once; pending,
  and it waits; green or no status yet, and it starts. A check that then fails
  on the base in the sandbox only is the workspace's, which the prompts say.
- **Blocked is said, not guessed.** An implementer that can't do the issue
  yet, or not in the sandbox, changes nothing and ends with `Blocked: <why>`;
  the Task fails at once, reason `Blocked`, with those words on the issue.
- **"Nothing to do" is a result.** An implementer that finds its issue
  needs no change (what it asks for is already so, or a scheduled update
  found nothing to update) changes nothing and ends with
  `Nothing to do: <why>`. The Task ends done, phase `Merged` with reason
  `NothingToDo`, with no pull request, no review and no merge; the operator
  closes the issue with the agent's words and how to reopen it. Nobody
  reviews those words, which the prompt says. Only the build of an issue
  ends this way: not a spec, a Standard change, a Benchmark's Task, or a
  Task that has a pull request, whose branch the reviewer judges as it is.
  Such a Task merged nothing: no release waits for its merge commit,
  `thopus_tasks_merged` doesn't count it, and no Scorer judges it. A round
  with no change and neither line fails with the end of the agent's summary.
  When the check fails on the base too, the implementer is sent back once
  first, in a fresh session whose prompt is the round's own, the issue
  included, then its first answer and the base's failure (#2037). A note
  that says the agent can't see the issue (`model.IssueUnseen`: the issue or
  its text, not given, available or seen) fails reason `IssueUnseen`
  instead: the factory gave it the issue, so the first such Task on an issue
  costs no try, and any more do.
- **The infrastructure's failures cost the issue no try:**

  | Reason | What happened | The Task |
  | --- | --- | --- |
  | `AgentUnavailable` | usage limit, overloaded or 5xx model API, rejected credentials | waits, then resumes in place from its checkpoint, or without one runs the step again; no round |
  | `Interrupted` | node shutdown, eviction, pod deleted, Git host unreachable past the runner's retries | resumes in place from its checkpoint, up to five times a round; then runs again in the round, at most twice |
  | `NoCIResult` | no CI run started in 30 minutes, or none ended in its bound (6 h queued, 3 h 15 running) | fails |
  | `RunnerOutOfSpace` | `no space left on device` in a job log | fails; no round |
  | `RunnerOutOfMemory`, `RunnerLost` | a job killed for memory, or abandoned by its runner | reruns the jobs twice a round, then fails |
  | `ApprovalRanOut` | CI outlived a Standard change's approval four times | fails |
  | `IssueUnseen` | the agent's blocked note says it can't see the issue | fails; free once per issue |
  | `OverBudget` | the runs' summed cost reached the Crew's `taskBudgetUSD` | waits for the cap to be raised; a needs-you item; no round |

  An agent killed for memory or past its deadline fails its own round. A job
  a person cancelled costs the round.
- **A run continues from a checkpoint.** Each agent sandbox has a 1Gi
  volume of its own (`volumeClaimTemplates`, `checkpoint`, at `/checkpoint`)
  that outlives its pod, and a pod grace period of 60 seconds. The volume's
  StorageClass is a setting (the operator's
  `--sandbox-checkpoint-storage-class`, the chart's `checkpointStorageClass`):
  empty is the cluster's default class, and `none` gives sandboxes no volume,
  for a cluster without a class to provision one; their interrupted runs are
  rerun. Told to stop, thopus-agent ends the agent's session, then saves a `hard`
  checkpoint: the working tree as a git bundle of the commits the remote
  lacks (uncommitted changes as a commit inside it, never pushed), the
  session's Claude Code transcript (each session starts
  with a `--session-id` thopus-agent records), and `state.json` (format version,
  the run's step, session ID, handoffs, model, cost and tokens so far,
  `clean` or `hard`). The workspace stays in memory. When the infrastructure
  interrupts a run whose sandbox has the volume, the operator counts what the
  run cost, sets the Sandbox's `operatingMode: Suspended` (Agent Sandbox
  deletes the pod and keeps the volume) and, once the pod is gone, writes the
  current Agent's image and env and the run's remaining time (its timeout
  less what its pods ran, at least ten minutes) into the pod template, clears
  `status.sandboxPod` and sets it `Running`: a resumed run gets the current
  runner and fence. The new pod's thopus-agent restores the
  bundle after its clone and goes on at the recorded step in a fresh session,
  told what the stopped one left (the note it writes for a session it ended);
  an unreadable checkpoint, or one of an unknown version, starts the run over.
  Its result says `resumedFrom`. A resume costs no round and no rerun, and its
  cost so far counts toward `taskBudgetUSD`; the Task's `status.resumes`
  counts them, at most five a round. Past that, and for a Sandbox made before
  checkpoints (no `checkpoint` claim; the field is immutable), an interrupted
  run is rerun in a new sandbox as before. So is a suspended run that can't
  resume: its sandbox reached its shutdown time, or its old pod (kept, or
  stuck terminating) did not go within ten minutes of the suspend. The
  operator records the counted pod (`status.countedPod`), so a suspend that
  fails after the count is tried again without counting the run twice. A
  pod whose agent container was lost with its node, or that is gone, ran
  for an unknown time and counts none of it, so each such resume gets the
  run's full timeout again; `MaxResumes` bounds them. A restore that fails
  half way puts the clone back as it was cloned before the run starts over.
  A `clean` checkpoint is saved when a run pauses at a tool boundary (below);
  on the same model it resumes the same session with `claude -p --resume`.
  Between tool calls, `pause-guard` also has thopus-agent save a `hard`
  checkpoint when the last is 10 minutes old, and the session goes on; a
  pod lost without warning (a power loss, `wsl --shutdown`) resumes from it.
- **An unavailable agent's run waits, suspended.** thopus-agent saves a
  checkpoint before it reports `Unavailable`: `clean` when the agent ended
  on the service's error, its transcript whole, `hard` when thopus-agent had to
  stop it. Its result says it saved one (`checkpoint`). The operator counts
  what the run cost so far, suspends the Sandbox as for an interruption,
  marked with when the agent is back (`factory.thopus.io/agent-back-at`: the
  service's `RetryAt`, or 15 minutes on) and without its shutdown time, and
  resumes it then with the current Agent. The resumed session is told the
  service was unavailable. The wait costs no round, rerun or resume. Once
  its pod is gone a waiting run holds no agent slot, nor does a paused
  one, and its resume waits for a free slot as a start does. A run
  that saved no checkpoint, or in a Sandbox without the volume, ends, and
  its step runs again once the agent is back; a waiting run that can't
  resume runs its step again with no rerun spent. A Task still waiting past
  when its agent was due back is a needs-you item, as before.
- **Roles get their own model and guide.** An Agent has a `harness` and a
  `model`. The harness is `claude-code`, `codex` (OpenAI's Codex CLI,
  experimental until a person records a real run with
  `hack/record-harness.sh`) or `stand-in`, one table in
  `internal/agentrunner` that the API's enum must match; the one agent image
  carries every harness's CLI, pinned. A sandbox on the shared key gets the
  model proxy's URL as `THOPUS_MODEL_BASE_URL`, and the harness turns it into
  its CLI's setting: Codex goes to the proxy's `openai` upstream with a
  placeholder key. An Agent's `upstream` names another of the proxy's
  upstreams, such as a model served in the cluster (`THOPUS_MODEL_UPSTREAM`);
  only a harness that calls a model may name one, and the operator doesn't
  check the name against the proxy's. Only Claude Code keeps sessions: the others run one
  session to its end, with no session handoff and no pause between tool
  calls ([plans/harnesses.md](plans/harnesses.md)). A Standard ships `docs/agents/implementer.md` and `reviewer.md`,
  and may ship `verifier.md`, read from the base branch so a change can't
  rewrite its own review. go-standard, go-operator-standard, ts-standard,
  python-standard and aws-standard also ship the roles' Claude Code
  subagents in `.claude/agents/` (three reviewer lenses, an explorer and a
  test writer); the guides say when to delegate, and the role's decision is
  never delegated. Those Standards protect `.claude/`, `CLAUDE.md` and
  `.mcp.json`, and no agent may change them, as for the agents' rules: they
  configure the agents that check a change. The reviewer reports each
  criterion and may name up to three follow-ups, filed `status/proposed` in
  the *Later* milestone, and sorts its blocking findings into `introduced`
  and `holes` (above).
- **Context comes from the model:** the system's needs and KPIs, its users,
  the Container's Relationships, read-only clones of related repositories,
  and `docs/project-notes.md`, the project's own word to its agents.
- **Evidence is never made up.** A criterion no sandbox can meet (a desktop,
  a device, an account) is left open with why, never faked; the operator
  files those as a `kind/by-hand` issue for a person.
- **A protected file without a person.** An issue needing a file a Standard
  protects (the Makefile, a CI workflow) gets a gated Task: the operator files
  a `kind/standard-change` issue, the waiting Task is `Blocked`, and the
  operator merges the reviewed change after its checks. It never weakens a
  check (no target, test, lint rule or CI job removed or skipped): the
  implementer stops with a `Blocked:` line instead. The agents' rules
  (`AGENTS.md`, `docs/agents/`), their Claude Code configuration (`.claude/`,
  `CLAUDE.md`, `.mcp.json`) and `.thopus.yaml` stay out of reach: a Brief's
  plan, the implementer's prompt and a published source leave them out, and
  only a person's commit changes them (the Standard's own release also changes
  `docs/agents/` and `.claude/agents/`).
- **A Task keeps its record:** `status.history`, `status.runs` per agent run,
  the cost (`status.costMilliUSD`) and tokens (`status.tokens`, with
  `largestSession`) its agents reported. A run whose agent reported tokens
  and no cost, on a model the manager has a price for (the chart's
  `manager.modelPrices`, US dollars per million tokens), gets a cost worked
  out from them, marked `costEstimated` on the run; a run on a model with no
  price counts in `status.runsWithoutCost`. The chart ships no prices
  ([plans/harnesses.md](plans/harnesses.md), decision 7). `WaitingForSlot` says it waits for
  an agent slot, `WaitingForEnvironment` for a test environment (*Test
  environments*), and `BaseRed` that it waits for `main`'s checks to pass. The Work area charts the runs against their Agent's
  `sessionTokenLimit` ([plan](plans/done/token-chart.md)): the line and the
  "Past the limit" counts use the Agent's current limit and the Task's current
  Agent, since a run records neither, so changing either rejudges past runs.
- **A long session hands off.** Past its Agent's `sessionTokenLimit` (default
  130000) a session writes where it stands and stops; the runner, `thopus-agent`,
  starts a fresh one with that note (`status.tokens.sessionHandoffs`).

### The fence

The sandbox pod has no ServiceAccount token and reports through its
termination message. A per-Container bot user on the Git host writes to that
repository only. `main` takes no pushes: only the operator merges, the
reviewed commit only; the Git host refuses changes to the platform's and the
Standard's protected files (the gated merge aside) and keeps `v*` tags to the
operator. A per-project NetworkPolicy allows only cluster DNS (where `--cluster-dns`
says it runs; kube-dns in kube-system by default), the Git host and public
HTTPS. Each run has a deadline. The factory's token never enters a sandbox: a
sandbox on the shared token reaches Claude through the model proxy in the
release namespace, which adds the token to the agent's requests, and the fence
lets it reach the proxy alone
([plans/done/model-proxy.md](plans/done/model-proxy.md)). Other vendors' keys
and models the user hosts go the same way: the proxy forwards a path under
`/upstreams/<name>/` to the upstream of that name (the chart's
`agents.modelProxy.upstreams`; `openai` and `gemini` by default), adds that
upstream's own key from the same Secret, drops every credential header the
sandbox sent, and answers 404 to a name it doesn't have, so no vendor's key
reaches another vendor. The fence still keeps a sandbox off private
addresses; a model served in the cluster is reached through the proxy, whose
egress is the cluster's to allow ([plans/harnesses.md](plans/harnesses.md)).
The token's one
place is that Secret in the release namespace; the operator never copies it
into a project namespace, and deletes the copies an earlier release made. An
Agent naming a Secret of its own gets that Secret's keys as the sandbox's
environment, readable inside it. A test environment a run leases runs the
agents' code too and is fenced the same way (*Test environments*); the
sandbox fence lets out one more port, `thopus-env`'s, to the project's own
environment pods.

On GitHub the Git host's part of the fence is made of other pieces
([plans/github-host.md](plans/github-host.md); a GitProvider of
`provider: github` reaches it since that plan's step 8, #81). There is no bot user: an agent's credential is
an installation token of a GitHub App, minted for the one repository with
the permissions to write its contents, open its pull request and read its
issues, and no other. The operator acts with the GitProvider's own token,
of an account that administers the owner's repositories, never as that App:
GitHub tells accounts apart, not tokens, so the rulesets that keep `main`
and `v*` tags to the operator let the administrators past and nobody else,
and the pull request the App opened is one the operator's account may
review. GitHub itself refuses a push that changes a workflow from a token
without the `workflows` permission, which an agent's token never has. The
Standard's protected paths and its checks are no setting of a branch there:
the operator's merge checks the pull request's files and its checks itself,
against a rule only an administrator of the repository can change. What
differs from Gitea: a credential lives an hour and is minted again for a
longer run; one minted before the operator restarted can't be revoked and
runs out within that hour; and a person who administers the repository is
held by nothing of this, on GitHub as on any host. A GitProvider whose
Secret holds a token and no App scaffolds and reads issues, and its agent
access says `NeedsGitHubApp`: a person's token never reaches a sandbox.

### The CI fence

CI runs the agents' code too. A job running a Container repository's code runs
in an environment made for it and thrown away; holds only its job token and its
repository's secrets; shares nothing writable with another project's jobs or a
release; and reaches only DNS, the Git host (and its registries) and public
HTTPS. Every CI adapter meets this or says which part it can't
([plans/done/ci-runner-isolation.md](plans/done/ci-runner-isolation.md)).

The Gitea runners meet the network and the token: a NetworkPolicy on their pods
(`app.kubernetes.io/component: ci-runner`) lets nothing in and only cluster
DNS, Gitea's port 3000 and public HTTPS out, and the registration token goes
only to the init container; `make validate-yaml` checks both. Its DNS peers
are the chart's `clusterDNS`, the same entries the operator gets as
`--cluster-dns`, so a cluster whose pods resolve through NodeLocal DNSCache or
through DNS in another namespace sets it once for both fences (#1257). The `image` runner builds
release images (#1069) with rootless BuildKit: its job container alone runs
seccomp and AppArmor `Unconfined`, which BuildKit's user namespaces need, as uid
1000, never privileged, with no added capability and no node directory;
`make validate-yaml` checks that too. Each job starts its own BuildKit, its
state in the job's temporary directory, removed from inside BuildKit's user
namespace when the build ends, since the runner outside it can't remove a file
a `RUN` step gave another user.

A project's checks run on its own pool of single-job runner pods, which the
operator keeps in the project's namespace, one pool per label the project's
GitProvider `ci` block names, registered `--ephemeral` to the project's Git
organization so each pod takes one job and ends. The operator deletes an
ended pod and starts a fresh one; the pool goes with the Project: once the
Project is gone, the operator deletes every pool pod and lets the kept
records go at once, since no Task is left to read them (#1697). The pool
follows its `ci` block: an idle pod above a lowered `size`, or built from
another `image` than the block now says, is replaced, a busy one once its
job ends, and a dropped block takes the pool's Secret, ConfigMap and
NetworkPolicy with it (#1700). A pod
that failed on its own (its registration or its runner ended non-zero) is
replaced only after a backoff, 10s doubling per failure in a row up to 5
minutes, until a pod runs its job; a GitProvider whose host gives no
registration token keeps its pods, gets none added or replaced, and the
Project's `CIRunners` condition says `ProviderUnavailable` until the host
answers (#1699). The pods
sit under the project's own CI NetworkPolicy (no ingress; DNS, the Git host's
namespace and public HTTPS out), hold no ServiceAccount token, get the
registration token only in an init container, and the `go` label's pods
mount a Go build cache of the project's own: a claim the operator keeps in
the project's namespace when it has a StorageClass for the caches, owned by
the Project, and none otherwise (#120). Releases get no
cache a job wrote: a release builds signed artifacts, so gitea-release's
release job runs on `go-release`, whose pods (`freshGoCache`) start from the
image's warm Go cache copied into an emptyDir of their own, mount no
shared cache and keep nothing (#1141). The shared runners
Helm installs register to the templates organization and serve the
templates' checks only; the GitProviders the chart renders carry a pool of a
`base`, a `go` and a `go-release` runner, the labels the templates' checks
and releases run on, so an install needs nothing added for a project's
checks and releases to run. Who cancelled a job is read from its pod: a pod that
ended its one job on its own after the cancel was a person's; one deleted,
evicted or killed before its job ended was the runner's, and the Task reruns
the checks at no cost to a round (`model.Canceller`). The isolation left is
a node's: the pods share it with everything else on it
([getting-started](getting-started.md#what-the-factory-trusts)).

### Test environments

Work that needs a tool the agent sandbox lacks (a browser and its system
libraries, a phone emulator, a GPU, macOS) gets it from a
**TestEnvironment**, not from a person
([plans/done/test-environments.md](plans/done/test-environments.md)). A
TestEnvironment is a named set of tools in a project's namespace, such as
`browser`, `android` or `godot` (`v1beta1`, as every kind): a one-line
`description` for people and agents, exactly one provider member (`local`,
`aws` or `deviceFarm`; CEL), and `limits`. Its status lists the live leases (holder,
since, state, cost so far), what they cost today, and `Ready`: a local
member's image is pinned and the project's fence for its pods exists; a
remote member's `CredentialsValid` is True.

- **Who asks.** A Standard or a Framework lists names in
  `spec.testEnvironments`, and its Containers' runs get each one the project
  has; one the project lacks gives the Container `TestEnvironments=False`,
  reason `NotInProject`, a Needs-you item, and the runs go on without it. An
  issue asks with a label `env/<name>`, which the triager or planner sets;
  that ask is required: a Task whose issue needs an environment the project
  lacks waits, reason `WaitingForEnvironment`, message `NotInProject`,
  costing no try, until a person adds it.
- **When a lease is held.** One lease per agent run that needs it: the
  implementer's and the verifier's runs; the reviewer, triager, spec writer
  and planner get none. The operator leases before it makes the run's
  sandbox and returns the lease when the run ends, fails or is suspended
  (paused, agent unavailable, interrupted); a resumed run leases again.
  Waiting for a lease costs no round. An environment keeps no state between
  leases, so letting one go loses nothing.
- **How the sandbox uses it.** The sandbox gets `THOPUS_ENV_<NAME>_URL` and
  `_TOKEN` (and `_CA`, the certificate an environment over public HTTPS is
  pinned to) per lease, and runs `thopus-env run <name> -- <command>`. That
  sends the working tree's tracked and untracked, not ignored, files (512 MiB
  at most), runs the command in the same folder of a fresh `/work`, streams
  its output and exit code back, and writes the files it changed or added,
  the ignored ones left out, into the sandbox's tree, where the agent commits
  them. The environment runs `thopus-env serve`, a static binary an init
  container copies in from the thopus-agent image, so any image with the tools
  works; within a lease its own background processes (an emulator booted
  once) keep running.
- **The fence.** An environment runs the agents' code, so it is fenced like
  a sandbox. A local lease is one pod, from the environment's image, with no
  ServiceAccount token, no user Secret, not privileged, its devices only
  through the cluster's device plugins (`local.devices`, a setting), and the
  lease's deadline as its own. The project's NetworkPolicy
  `thopus-test-environment` selects `app.kubernetes.io/component:
  test-environment` and lets in only the project's agent sandboxes, on
  `thopus-env`'s port, and out only cluster DNS and public HTTPS: no Git host,
  no model proxy, no private range. Each lease has a token of its own, which
  the operator makes and gives only to the run that holds the lease, so one
  Task can't use another's environment. A remote environment is reached over
  public HTTPS on port 443, which the sandbox fence lets out already, with
  its certificate pinned: the certificate itself, which the lease's token
  makes on both sides, not a host name. An `aws` machine gets no instance
  role and no SSH key, its metadata service is turned off before a run gets
  it (on at boot only to hand the machine its user data, IMDSv2, one hop),
  and its security group, the operator's own and its only one, lets in only
  `thopus-env`'s port and lets out only DNS and HTTPS to public addresses.
- **The chart's browser.** The seed makes a local `browser` in each
  project it sets up (`testEnvironments.browser.enabled`, on by default),
  on the release's `env-browser` image, with no CI pool: a fresh install
  handles a picture script with nothing added, and a lease costs nothing
  until a run asks for one.
- **The port and its providers.** `ports.TestEnvironments` leases, reads,
  returns and lists leases (*Factory components*); `cmd/main.go` maps each
  member to its provider. The local provider makes a pod per lease (never a
  Deployment: no lease sees the last one's leftovers) and costs nothing. A
  remote provider's credential is a Secret only the operator reads
  (`aws.credentialsSecretRef`, a `cloudFormation` DeployTarget's keys, and
  `aws.account`, which a key of another account is refused against:
  `CredentialsValid` False, and a run that needs it waits,
  `CredentialRefused`). The aws provider launches an EC2 machine per lease
  from the environment's AMI in its subnet, tagged with the lease, its
  holder and the environment, so a restarted operator finds it; its user
  data downloads `thopus-env` (the chart's `testEnvironments.toolsURL`,
  checked against `SHA256SUMS`), serves it with TLS, and shuts the machine
  down, which terminates it, at the lease's deadline; `Return` terminates
  it, and deleting the environment terminates its machines and deletes its
  security group. A lease costs the instance type's on-demand price, read
  from the AWS Price List, for the time it is held. An EC2 Mac runs on a
  dedicated host, which EC2 bills for 24 hours at least: the provider
  allocates one only when every host it keeps for the environment is busy,
  keeps each for `aws.mac.keepHostHours` from its allocation (at least 24),
  waits for one being scrubbed rather than allocating another, and releases
  a host past its kept time once no machine is on it; the lease whose
  machine is the first on a host counts the host's price for its kept hours
  at once, and a lease on a host kept costs nothing until they are over.
- **Test packages on real devices.** A `deviceFarm` environment runs an
  app's test packages on AWS Device Farm's phones, not commands. The run
  can't reach the operator, which holds the credential, and the credential
  never reaches the run, so the run asks over its Git host: `thopus-env test
  <name> --type <type> --app <file> --tests <file>` pushes a request commit,
  the request signed with the lease's token, the app and the test package,
  its parent the run's commit, to the lease's branch `thopus-env/<lease>`,
  which is the lease's endpoint (`git:thopus-env/<lease>`). The operator
  reads it on its poll, as it reads CI's checks, starts the run on the
  environment's device pool when the token signed it and the day's budget
  allows, pushes the report (each device's result, the tests that didn't
  pass) and the screenshots and logs to the same branch, where thopus-env
  writes them into the run's working tree to commit, and comments the
  outcome on the Task's pull request, where the reviewer and people see it.
  A lease holds no device: it is a tag on the Device Farm project, and costs
  its runs' metered device minutes; returning it stops its runs. It runs no
  CI jobs, nor does an EC2 Mac: CEL refuses their `ci`.
- **Limits.** `limits.maxLeases` (default 2, at most 16) bounds the live
  leases; a run past it waits, `WaitingForEnvironment`, `AllLeased`.
  `limits.maxLeaseMinutes` (default 180, the agent run's own deadline) ends a
  lease that outlives it. A remote member needs `limits.budgetUSDPerDay`;
  past the day's budget no lease starts (`OverBudget`, a Needs-you item) and
  leases held finish their run. The operator returns any lease whose holder
  no longer lists it.
- **CI on the same tools.** An environment with `ci.size` adds a runner pool
  for the label `env-<name>` to the project's Gitea Actions pool, built from
  the environment's image and devices under the CI fence, so a Standard's
  workflow runs on `env-browser` what the agent ran with `thopus-env run`.
  Each pod registers, and gets its runner copied in, from `ci.runnerImage`,
  else the image of the GitProvider's first runner; the jobs run on the
  environment's image. A `ci` block that names `env-<name>` itself makes
  the Project's `CIRunners` False, reason `LabelClash`. A remote
  environment's `ci: {}` keeps no idle runner: for each `env-<name>` job of
  the GitProvider's owner organization that waits, within the environment's
  limits and the budget it shares with the runs, the operator registers an
  ephemeral runner for one job and leases a machine that runs it. The
  registration token never leaves the operator; the machine gets the
  runner's own credential, which takes that one job and goes with the
  runner when the job ends, and the operator deletes the runner when it
  returns the lease. The machine serves `thopus-env` only until its metadata
  service is off, then starts the runner, and shuts down, which terminates
  it, when the runner exits. The lease's holder is the runner
  (`ci/<GitProvider>/<id>`), held while it runs its job, or waits to take
  one while one waits, or starts (20 minutes); the operator returns it once
  its job ended or none is left for it. The machines reach the Git host at
  the GitProvider's `ci.giteaActions.publicURL`, else its `url`, when that
  is `https://` on port 443 at a public host, the one port their fence lets
  out; the chart's in-cluster Gitea has neither, so remote CI is off until
  a person gives it. The environment's `CI` condition says whether it runs
  jobs (`Serving`) and why not (`NoGitProvider`, `NoPublicAddress`,
  `LabelClash`, `Unsupported`, `Unreachable`, `OverBudget`).
- **By hand only for a person.** The implementer's and verifier's prompts
  list the run's environments, with each one's description and how to use
  it, and the guides say that a criterion a listed environment can check is
  never one "no sandbox can" meet. The planner's and triager's workspaces list
  the project's TestEnvironments, and they label `env/<name>` where they
  would have filed `kind/by-hand` for missing tools. `kind/by-hand` stays for
  accounts, settings, hardware no environment has, and other people's work.
- **In the UI.** The Project page lists the project's TestEnvironments, each
  with `Ready`, its live leases against its limits and who holds each,
  today's spend against its budget, a remote one's `CredentialsValid` and
  `CI` in words when False, and a `deviceFarm` one's test runs; each has a
  page of its own, read only, which names a remote one's credential by its
  Secret only. A Task's page shows
  the leases its run holds, the environments its runs leased, and why its
  run waits for one.

## Crews and releases

A Crew per Container names the implementer and reviewer Agents, polls the
repository's `status/ready` issues and starts up to `parallel` Tasks (one by
default; `Blocked` ones don't count), with three tries per issue.
`spec.paused` stops new starts; running Tasks run to their end, unless
`spec.pauseRuns` pauses them too.
`spec.taskBudgetUSD` caps what one Task's agent runs may cost, in US dollars,
summed from what its agents report; at the cap the Task starts no further
run (`OverBudget`) until the cap is raised, and unset means no cap.

- **Pausing runs.** `spec.pauseRuns`, which CEL allows only with `paused`,
  pauses the Crew's running Tasks at their next tool boundary. The operator
  sets the annotation `factory.thopus.io/pause: <reason>` on the pod template of
  each running Task's Sandbox, the one thing it changes under a running
  agent; Agent Sandbox copies it onto the pod, and the pod sees its own
  annotations through a downward API volume at `/etc/thopus-agent/podinfo`.
  thopus-agent's `pause-guard` hook stops the agent after its current tool (a tool
  still running five minutes on is ended as on `SIGTERM`), saves a `clean`
  checkpoint and reports `Paused`. The operator counts what the run cost so
  far, suspends the Sandbox as it does an interrupted run's and drops its
  shutdown time, so a pause may last as long as it likes; the Task gets
  `Paused=True`. A pause costs no round, rerun or resume, and starts no run
  and resumes none of the Task's until it ends; checks and merges go on. A
  paused run that can't resume (its Sandbox expired first) runs its step
  again, still with no rerun spent.
  Unsetting `pauseRuns` resumes each paused run in place. A run in a Sandbox
  without the checkpoint volume isn't asked: it runs to its end. The Crew's
  `Paused` condition names the Tasks still stopping.
- **Order.** An issue waits for its Git host dependencies. `priority/urgent`
  goes first, never past `parallel`, which is a hard cap; then a Standard
  change a `Blocked` Task waits on; then releases, due first first, the next taking places the
  current can't use; then undated milestones, then none.
- **A try continues an open pull request.** A failed Task's pull request stays
  open while a later try may continue it on that branch, with its feedback
  (`status.continues`); the operator closes it, saying why, once none will.
- **Routes by label.** `spec.routes` sends issues with a label to another
  implementer, reviewer or verifier (`kind/docs` to a cheaper model); per
  role, the first matching route wins, else the Crew's Agent. The Task
  records the Agents it got. A missing Agent leaves the Crew `Ready=False`,
  `AgentNotFound`.
- **Triage** (`spec.triager`). With a triager, the Crew starts one Triage
  Task (`kind: Triage`) at a time for the lowest open `status/proposed`
  issue outside the `Later` milestone that no Triage Task has decided. The
  triager reads the issue, as data like every agent, and a clone of main it
  pushes nothing from, and reports one decision: `ready` with an
  *Acceptance criteria* checklist, `spec`, `park` with the question a person
  must answer, or `duplicate` of an issue it names. The operator comments the
  reason and acts: `ready` writes the checklist into a body that has none and
  labels `status/ready`; `spec` labels `status/needs-spec`; `park` labels
  `status/needs-human` and asks the question; `duplicate` closes the issue.
  Whatever it decides, the triager may call the issue's change high-risk
  (`"risk": "high"`): done wrong it would be costly or hard to undo, as a
  change that migrates or deletes data, changes who may do what, handles
  money or breaks an interface others build on. The operator labels such an
  issue `risk/high` when it stays open, says so in its comment, and never
  takes the label off; a person may set it too. The label decides nothing:
  the Crew's approval rule that names it says what the change needs
  (*Approval rules*).
  An issue a person closed or relabelled meanwhile keeps that. The Task ends
  `Merged`, as a Plan Task does, with the decision, its reason and what was
  done in `status.triage`. A person can answer a parked issue's question
  from chat (*Chat*), as the Task's `factory.thopus.io/answer` annotation:
  the operator comments it on the issue ("<person> answered in chat: …"),
  labels the issue `status/proposed` again unless a person moved it
  meanwhile, and records who in `status.triage.answeredBy`; a parked Task so
  answered decided nothing, so the Crew triages the issue again, with the
  answer on it. One answer is taken; an answer to no question, or naming
  nobody, is left as it is. A failed run fails the Task with a comment and
  leaves the issue `status/proposed`; the Crew tries again, three Triage
  Tasks per issue in all. A triage costs the issue no try and takes no place
  from `parallel`; deleting a Triage Task has its issue triaged again.
  Without `spec.triager`, people triage.
- **Spec** (`spec.specWriter`). With a spec writer, the Crew starts a Spec
  Task (`kind: Spec`, `<container>-<issue>-spec`) for an open
  `status/needs-spec` issue as it starts an Implement Task for a ready one:
  in the same order and within `parallel`, with three tries of its own; the
  issue needs no acceptance criteria yet. It runs the implement flow with
  the spec writer's prompt (and a Standard's `docs/agents/spec-writer.md`):
  the agent writes `docs/specs/<issue>.md`, the problem, the approach and an
  *Acceptance criteria* checklist, and nothing else. thopus-agent refuses a
  round that changes another file, and so does the operator, once the
  round's checks pass, for a pull request with another file or a spec
  without criteria, as a scope refusal: two in a row stop the Task. The pull
  request is titled `Spec: <issue title>`, doesn't close the issue, and the
  issue is labelled `status/spec-review`. Once CI and the reviewer pass it,
  the Task waits at its review point, phase `AwaitingApproval`, with a
  `NeedsYou` condition and the reviewer's approval on the pull request; it
  takes no place from `parallel` meanwhile. `spec.specApproval: Person` (the
  default) merges it once a person, not the operator's user or an agent bot,
  approves the reviewed commit on the Git host, or from chat (*Chat*): the
  Task's `factory.thopus.io/approve-spec` annotation naming that commit; a
  person's request for changes, a review on the Git host or the
  `factory.thopus.io/spec-changes` annotation (`<commit> <text>`), starts the
  next round with their words, and outweighs any approval. A word from chat
  counts as the person its `-by` annotation names, which the admission policy
  holds to whoever wrote it; one about another commit, or naming nobody,
  counts for nothing and the Task's condition says so. `Reviewer` merges on
  the reviewer's approval alone, with no wait. A push to the branch is checked
  and reviewed again. After the merge the operator writes the spec's
  criteria into the issue's description, in place of any it had, with a link
  to the spec, and labels it `status/ready`, so the Crew builds it; the issue
  stays open, and `status.spec` records who approved (`approvedInChat` when
  from chat) and what was done. A
  person who closes the pull request unmerged declines the spec: the Task
  fails (`SpecDeclined`) and the issue goes back `status/needs-human`.
  Without `spec.specWriter`, people write specs.
- **Verify** (`spec.verifier`). With a verifier, the Crew's Implement Tasks
  name it in `spec.verifierRef` (a route's `verifier` takes its label's
  issues, even in a Crew without one). Once the reviewer approves, the
  review's approval goes on the pull request, what it left for the merge
  (follow-ups, open criteria) is kept in `status.review`, and the Task
  enters `Verifying` in the same round: the verifier runs in a sandbox of
  its own (role `verify`) on the reviewed head, which pushes nothing. It
  builds and starts the change the way the repository says (`make verify`
  when the Makefile has that target, else its README), exercises each
  acceptance criterion against what runs, and reports in the review's
  verdict format: `approve`, or `changes` with each failing criterion and its
  evidence, the command it ran and what that printed. A Standard's
  `docs/agents/verifier.md`, read from the base branch, guides it; without
  one the built-in prompt applies. `changes` goes on the pull request as a
  request for changes and starts the next round with the evidence as its
  feedback, as a reviewer's does (same rounds, `maxRounds`); `approve` merges
  the change as a review's approval does, taking in a main that moved
  without a second verification. A criterion no sandbox can meet stays open
  with why, never faked, and goes to the by-hand issue with the review's.
  A verifier run without a verdict runs again at no round, and the third in
  a round fails the Task, as a reviewer's does; its outages, pauses and
  interruptions are handled as any run's. `status.verification` keeps the
  verdict, the summary, the head it ran and the criteria it left open; the
  history shows the `Verifying` steps. A spec
  and a Standard change are never verified (CEL refuses a `verifierRef` on
  any Task but an Implement Task without `allowedProtectedPaths`): a spec has
  its own review point, and a Standard change's gated merge needs the
  approval of a review run that still lasts. Without a verifier, the
  reviewer's approval merges.
- **Approval rules** (`spec.approval`,
  [plans/done/approval-rules.md](plans/done/approval-rules.md)). An ordered
  list of up to 16 rules says which changes wait for a person and which
  merge on CI alone. A rule has `require` (`Person`, `Reviewer` or `None`), and what it
  is for: `labels` (the issue has one of them), `changedLinesOver` (the pull
  request adds and deletes more lines than that) and `paths` (a file, a
  folder ending in `/`, or a pattern in which `*` is any run of characters:
  `*.md`). Each changed file takes the first rule that is for the change and
  matches the file, a rule without `paths` matching every file; a file no
  rule matches needs `Reviewer`. The change needs the strictest of what its
  files need, `Person` over `Reviewer` over `None`, so a rule can only
  loosen the files it names. A pull request with more files than the Git
  host lists never gets `None`.
  The Task asks the rules once its round's checks passed, and again when the
  Crew's rules change, and keeps the answer in `status.approval` with the
  rule and the file that decided. `None` merges then, with no reviewer and
  no verifier run and no approval posted. `Person` comes last: once the
  reviewer and any verifier approved, their approvals go on the pull
  request, what the review left for the merge stays in `status.review`, and
  the Task waits in `AwaitingApproval` with `NeedsYou`, taking no place from
  `parallel`, as a spec does at its review point and by the same rules: a
  person, not the operator's user or an agent bot, approves the reviewed
  commit on the Git host or from chat, in the change's thread in `reviews`
  (the Task's `factory.thopus.io/approve-spec` annotation); a request for
  changes, there or from chat, starts the next round with their words;
  a push is checked and reviewed again; closing the pull request ends the
  Task. A main that moved while it waited is merged in and the change merges
  on green checks with no second approval. The reviewer may raise what the
  rules ask, never lower it: when it approves a change the rules left to it
  and calls it high-risk (`"risk": "high"` with a reason, in its verdict), the
  change needs `Person` for that reason (`status.approval.raisedByReviewer`),
  for this head only, and through a verification. A change a rule holds
  keeps its rule, one that needs `None` has no reviewer, and a Crew without
  rules has no person in its loop whatever its reviewer says. Rules that no
  longer ask for a person let a waiting Task merge. `status.approval.approvedBy` records who
  approved, and the issue's closing comment says who let the change in: the
  person, or no agent's review, with the rule. The rules are for Implement
  Tasks: a spec has `specApproval`, a Standard change always has its lasting
  review run, and a Crew without rules reviews and merges everything, as
  before them.

A milestone titled `vMAJOR.MINOR.PATCH` with a due date is a release.

- **Tagging** (`spec.tagReleases`). A release with no open issue and no Task
  at work is done: the Crew tags it at its newest merged issue's merge commit
  and closes the milestone. Tags go out in due-date order, never move, and
  never go behind the previous release (`BehindPreviousRelease`).
  A release with no issue at all is not done and holds no later one; one
  before the release tagged closes untagged with it (#2025).
  `status.lastRelease` records it; `Released` says why one waits on a person.
- **Cadence** (`spec.releaseCadence`,
  [plans/release-cadence.md](plans/done/release-cadence.md)). `every: Release`,
  the default, tags each release once it is done, as above. `Day` or
  `Week` releases on a schedule: `at` (`HH:MM`, default `18:00`) in
  `timeZone` (an IANA name, default `UTC`), on `weekday` (only with
  `Week`, default `Friday`). Until the cut the first open release waits
  (`Released=False`, `WaitingForCut`: "v0.15.0 holds 4 merged issues and
  goes out at 18:00 UTC"; `status.nextCut`). At the cut, the first `at`
  after the last cut (daylight saving as the time zone has it), the Crew
  cuts that release: it marks the milestone cut, so no more work goes in;
  a release whose merged work is all fixes (`kind/bug`, `kind/test`) takes
  the next patch title after the last release; its open issues move, each
  with a comment, to the next open release that can still take work, one
  the Crew makes when there is none (the next minor, due at the next cut,
  marked `<!-- thopus-crew: <crew>/carry <title> -->`). Then it goes out
  as above: prepare, full check, tag. With no merged work in any open
  release a cut cuts nothing; a release with none of its own ahead of one
  with some is carried on and closed untagged. A merged issue labelled
  `release/now` (a fix of what
  users hit in the latest release, or a feature a person wants out now)
  cuts its release at once, and those before it, with the work merged so
  far. Under a cadence the prepare issue waits for no other Task and the
  Crew keeps starting them; a Task ready to merge outside the cut release
  waits (`WaitingForRelease`, no round spent, no place taken from
  `parallel`) until it is tagged, so the changelog holds what the tag
  carries. A time zone the operator can't load stops the Crew
  (`Ready=False`, `InvalidTimeZone`) until it is fixed.
- **Preparing** (`spec.prepareReleases`). A done release with work a Task
  merged gets `Prepare vX.Y.Z`, `kind/release`, listing what the tag carries;
  its agents set the version files (`make release-version`) and the
  changelog. With `every: Release` it starts once no other Task works and
  runs alone (`PrepareWaitsForTasks`). Work merged after it leaves the release to a
  person (`MergedAfterPrepare`).
- **The full check.** `Container.spec.checks` is `EveryChange` (the default:
  CI runs `make check` on every change) or `BeforeRelease`: changes run the
  Standard's `make check-light` and the full check runs on
  `release-check/vX.Y.Z` before the tag (`FullCheckRunning`,
  `status.fullCheck`); a failure files `Full check fails for vX.Y.Z` and tags
  nothing. A check cut off (cancelled at the runner's time limit, or its
  runner lost) runs again once first (`status.fullCheck.reruns`), and an
  issue filed after says it was cut off (#2028). It applies only where the
  Standard sets `checksBeforeRelease` and the Makefile has `check-light`;
  `ChecksApplied` says why not.
- **The release run.** `status.lastRelease.run` sums the runs the tag started
  (`Waiting`, `Running`, `Failed`, `Succeeded`), with Events
  `ReleaseRunFailed` and, past an hour, `ReleaseRunOverdue`. Setting or
  changing `factory.thopus.io/rerun-release` on a `Failed` run re-runs its failed
  jobs, once per value. While a failed full check holds the next release, the
  value re-runs that check first: its issue holds the release no more, is
  closed if the check passes, and holds it again if it fails (#2028).
- **Schedules** (`spec.schedules`, [plans/done/crew-schedules.md](plans/done/crew-schedules.md), #63).
  Work that starts from the clock: up to eight named goals, each with a
  five-field `cron` and a `timeZone` (UTC unset). When one comes due the
  Crew files an issue in the Container's repository, titled with the
  schedule's name and the date, with the goal as its Goal, two acceptance
  criteria (the goal is met or the pull request says what was left;
  `make check` passes) and a marker line naming the schedule, labelled
  `kind/schedule` and `status/ready`, in the release that takes work; the
  normal loop takes it from there, triage skipped. A schedule is due at its
  first time after `status.schedules[].since`: when it last filed, last
  passed a time over, or was first seen, so a new schedule waits for its
  next time and however many times passed while the operator or the host
  was down, one issue is filed, for the first of them. While the issue it
  filed is open a due time is passed over, so a schedule never piles up; a
  paused Crew files nothing and passes nothing over. The rule is
  `model.NextScheduleStep`; `model.ParseCron` reads numbers, ranges, steps
  and lists (no names, no macros), a day matches either days field when
  both are set, a wall-clock time the zone skips doesn't come that day and
  one it repeats comes twice. A schedule the operator can't use (a time
  zone it can't load, the 30th of February) leaves the Crew's `Scheduled`
  condition False, reason `InvalidSchedule`, naming it; the other schedules
  and the Crew's issues go on. The Crew is requeued for its next due time,
  whatever the host's events stretch its poll to. A run that finds nothing
  to do closes its issue as done (*Agents and Tasks*, "Nothing to do" is a
  result), so a quiet week asks nobody anything. A person runs a schedule
  now with the Crew's `factory.thopus.io/run-schedule` annotation, set to the
  schedule's name: its issue is filed at once, dated today, its next time
  stays, and the operator takes the annotation off. The two rules hold for
  a run asked for as for a due one: while an issue of the schedule is open,
  or the Crew is paused, the run waits, the annotation stays, and the
  `Scheduled` condition's message says which. A name that is none of the
  Crew's schedules leaves `Scheduled` False, reason `UnknownSchedule`,
  naming the ones it has.
  A Standard proposes schedules (`Standard.spec.schedules`, #72): up to
  eight, each in the shape of a Crew's schedule and held by the CRD to the
  same patterns, such as its language's weekly dependency update. A proposal
  turns nothing on: the operator copies none into a Crew unasked and files
  nothing for it. A Crew takes one when a person adds it to the Crew's own
  `spec.schedules` under the proposal's name, where its time and its words
  may be changed; a Crew with a schedule of that name has taken it, and one
  without has left it. The name is the proposal's identity: renaming one
  drops it and proposes another, and a Crew that took it under the old name
  keeps its schedule. A changed or removed proposal changes no Crew. What
  only the operator can tell is wrong in a proposal (a time zone it can't
  load) is said by the Crew that takes it, in `Scheduled`. The Crew's page
  in the UI lists the proposals of its Container's Standard
  (`ui/src/model/schedules.ts`). One whose name is none of the Crew's
  schedules is offered: with actions on a person takes it, which appends it
  to the Crew's `spec.schedules`, its cron and goal as written, in the time
  zone the person gives. The zone is asked for and never filled in: a
  proposal's own reads UTC whether or not its Standard chose that, so a copy
  as written would run at UTC unasked. One whose name the Crew uses is shown
  as in use, with where the Crew's schedule differs in cron, time zone or
  goal. The page says nothing of where a schedule came from: the name is all
  that links the two. The Standard's own page lists each proposal the same
  way, read-only, beside the Crews that have a schedule of its name and, for
  each, in which of cron, time zone and goal it differs; only Crews whose
  Container chose that Standard count (its `standardRef`, or what its Bundle
  expanded to), and while the Crews or Containers are still being read or
  were refused, the page says so instead of a count. A proposal is taken on a
  Crew's page, where the zone is asked. The write is the UI's own: made as
  the person signed in where the UI signs people in with OIDC, and as the
  UI's ServiceAccount over a port-forward. The operator still reads no
  proposal.
- **Bundles.** Once B's release is built (and published, if B publishes),
  each Container A with a `bundles: true` Relationship to B gets a ready
  `Bump B to vX` issue, `kind/bump`, in A's next unprepared release.

### Publishing a release

The operator moves bytes with credentials it holds; it builds nothing.

- **A Go module.** A tagged repository with a root `go.mod` is published to
  the Git host's Go registry (`status.lastRelease.goModule`).
  `ModulePublished` turns True once `go get <path>@<version>` finds it: a
  `thopus.local/` path through the registry, any other through the public
  proxy (`--go-proxy`), else `NotFetchable` or `ProxyUnavailable`. Agent pods
  and the Go Standard's CI fetch `thopus.local/...` from the registry.
- **npm and PyPI packages** (#1087): the release's npm tarballs, wheels and
  sdists, published once to the npm registry and the PyPI index
  `GitProvider.spec.packages` names, by default the Git host's own, by the
  Crew once the release runs succeed. `status.lastRelease.packages` says how
  it went (`Waiting`, `Published` with one `{ecosystem, name, version}` per
  package, `NoPackage`, `Invalid` when a file's version isn't the tag's,
  `Failed` while the host can't be reached, tried again each poll), and the
  condition `PackagesPublished` turns True at `Published` or `NoPackage`; an
  upload is a Normal Event `PackagePublished`, an invalid file a Warning
  `InvalidPackage`, once per release. npm packages are named
  `<scope>/<container>`; the scope is a setting there too, `@thopus` by
  default, and a tarball outside it is left alone and named in the message
  with the scope it lacks. The factory claims no name on
  npmjs.org or any public registry (#1234): by default nothing leaves the
  cluster, and a user who publishes elsewhere sets a scope they hold, their
  registry's and index's URLs and a credential Secret of their own
  ([plans/done/app-packages.md](plans/done/app-packages.md)).
- **A copy on GitHub** (deprecated by #1070). `spec.publishReleases.github`
  (a repository and a token Secret for it alone) copies the tag, notes and
  files once the runs succeed; the operator does it, not CI, so the token
  never meets the agents' code. It refuses a renamed or replaced target
  (`Published=False`) until `factory.thopus.io/accept-repository: <id>` accepts
  it. The same copy is a `github` DeployTarget's (the Deploys section), and
  the Crew's field ships through the same code path, its `Published`
  condition and reasons kept. The field stays valid and working in
  `v1beta1` (Compatibility); the version after `v1beta1` drops it, once
  nothing writes it (#1082). To move
  over by hand: a DeployTarget with the same repository and the same Secret
  (key `token`, unchanged), a `spec.deploy` entry on the Container, then the
  field removed. Both may exist at once: each finds the release the other
  made and leaves it alone. A Brief's `releases[]` keeps writing the field
  on its Crews until a Brief can name DeployTargets.
- **The source on GitHub** (deprecated by #1070). `publishReleases.source.path`
  also commits the app's source at its tag into that folder, without the
  factory's own files (`model.FactoryOwnPaths`: the files that configure the
  factory's agents, the user's own included, as they configure agents, not the
  app), tagged `<path>/vX.Y.Z` so
  `go install` finds it. Crews publishing to one repository may not overlap
  (`FolderOverlaps`). The same checks as a `github` target's run before the
  first write of a version (`model.PublishChecks`, below), failing
  `Published` with `LicenseMissing`, `ReadmeMissing` or `SecretFound`. It
  moves over with the copy, as the target's `source`.

## Measuring the factory

Built as [plans/done/measure-and-improve.md](plans/done/measure-and-improve.md). A change to how the factory works (an Agent's
model, a route, a Standard's agent guide, `docs/project-notes.md`) should
be judged by numbers the factory keeps itself.

- **The record is on the Task.** Each run records the Agent, harness and
  model that ran it (`status.runs[].agent`, `harness`, `model`, copied onto
  its Sandbox as `factory.thopus.io/run-*` annotations when it is made or
  resumes); a merged Task records how many of its pull request's commits a
  person wrote (`status.personCommits`: any not by an agent's
  `@agents.factory.thopus.io` email and not a merge) and its size
  (`status.pullRequestSize`), read from the Git host when it merges, and
  later for a Task merged before. The UI computes the
  metrics from Tasks: merged, autonomy (merged with no person's commit;
  approving a spec or a deploy is a decision, not code), the share a
  person approved (a spec, or a change the Crew's approval rules held:
  what a Crew that starts small could hand over next, #92), cycle time per
  stage, and cost per merged Task by size, per period and per
  configuration: *How well it works*, in the Work area. No metrics store:
  the manager serves the same numbers as Prometheus series on `/metrics`
  (`thopus_tasks`, `thopus_tasks_merged`, `thopus_task_seconds`,
  `thopus_agent_runs_cost_usd` and the rest, [monitoring.md](monitoring.md)),
  computed from the Tasks that exist at each scrape by one rule in
  `internal/model`, so they are gauges, a restart counts nothing twice, and
  keeping history is the Prometheus's job (#59). The chart installs a
  Grafana dashboard and alert rules on them, each behind a value.
- **A release publishes the numbers** (#66, [plans/results-report.md](plans/results-report.md)).
  `thopus-session report --name <tag> [--from <time>] [--to <time>]` reads
  the Tasks and Containers of the cluster its kubeconfig names, changes
  nothing there, and writes one page and one JSON document,
  `docs/results/<tag>.md` and `<tag>.json` (`--dir` for a repository that
  keeps its pages elsewhere, `--namespace` for one project's Tasks): the
  Tasks that finished after `--from`, up to and including `--to`, so the
  next report begins where this one ends and no Task is counted twice.
  Without `--from` it runs from the first Task, and without `--to` up to
  now; a `--to` after now is refused, since a Task that finishes between
  now and that end would be in no report. They hold the Tasks merged,
  failed by reason and ended with no change, the shares merged with no person's commit, on a person's approval
  and in the first round, the median and 90th percentile of the lead times
  and of each stage, cost per merged Task by size and by harness, model and
  Agent, and each Scorer's pass rates. The rules are `internal/model`'s
  (`FactoryReport`), the UI's written again in Go and held to them by one
  fixture both sides' tests read; the command only maps a Task to what the
  rules read, and the same fixture, decoded as the API's typed Tasks, holds
  that mapping. The JSON names every merged Task with its pull request's
  number and its Container's repository, so a number can be checked against
  the pull requests; the page and the JSON say what the numbers don't show
  (what people decided, why a Task failed, what failures cost, what is no
  longer recorded, that it is one project). A name that is no name, a time
  that is none, or a directory that can't be one fails before the cluster is
  read and before a file is written. A person runs it before tagging the
  release and commits both files; `hack/release-notes.sh` links the page
  from the release's notes when the tag's tree has it (`RESULTS` names the
  directory there). The median cost per merged Task, over all and by size,
  stands beside the period before's, each with how many Tasks it is over,
  and the change (#290): the period before is the report in `--dir` that
  ends at `--from`, counted again from the Tasks the cluster holds; a first
  report has none. `--split-at <time> --split-name <what>` compares at a
  named point instead, such as when a Standard's new version merged: the
  Tasks that finished up to it against the ones that began work (their
  first Implementing step) after it, with the ones that ran across it on
  neither side. The UI's "How well it works" sets its period's cost beside
  the period of the same length before it, by the same rules.
- **A Scorer judges finished Tasks.** Plain-words criteria, a judge Agent
  (`judgeRef`), what it selects (kinds, Containers, outcomes; by default
  merged Implement Tasks), a sample picked by a hash of the Scorer and the
  Task (`samplePercent`), and a daily cap (`maxPerDay`) and budget
  (`budgetUSD`); it judges only Tasks that finish after it was made. For each,
  the operator makes a Task of kind `Score`, owned by the Scorer and named
  after the pair, so none is judged twice: one `score` run of the judge on a
  clone that pushes nothing, told the criteria (`THOPUS_CRITERIA`) apart from
  the evidence in its goal (the outcome, the issue's title, the summary, the
  review, the merge commit to `git show`), which it reads as data. Its
  verdicts, `Pass`, `Fail` or `Unclear` per criterion with the judge's why,
  are its `status.score`; a failed run leaves each `Unclear`. The Scorer's
  status counts the verdicts of its current generation. Score Tasks take an
  agent slot but hold no other Task on their Container up, and no Container
  adopts them. Scores advise; the reviewer, the checks and the fence still
  decide what merges. A Task's page shows its Scores, and the Work area each
  Scorer's pass rates by configuration (*What the Scorers found*).
- **A Benchmark compares configurations on the same work.** The same goals
  (text, or an issue read once), from one pinned commit (`base`, 40 hex),
  under two to four variants (an implementer, reviewer and verifier Agent
  each), repeated (`repetitions`), `parallel` at a time, within a required
  `budgetUSD`; it can't change once made. Its Tasks are Implement Tasks with
  `spec.benchmark`, owned by the Benchmark and adopted by no Container,
  made repetition by repetition so an early stop compared the same goals.
  Each branches from `base` (the operator makes `task/<name>` there), opens
  a pull request titled as one that never merges, never takes in main, and
  ends in the phase `Approved` where it would have merged; it touches no
  issue, takes no Crew slot and holds no other Task up. The Scorers it
  names (`scorerRefs`) judge every finished run, whatever their sample and
  selection, on `git diff <base> <head>`; once they have, the Benchmark
  closes the run's pull request and deletes its branch. Its status gives
  each variant's approval rate, mean rounds, median minutes and cost, and
  each Scorer criterion's pass rate, each rate with its 95% Wilson
  interval, and says "no clear difference" rather than pick a winner while
  the intervals overlap, which its page in the UI shows. Neither its runs
  nor the judge runs alarm anyone: the Chat and the Needs-you list leave
  them out.
- **Self-improvement files an issue, never a change.** With
  `spec.improve`, a criterion that failed `failures` times among a
  configuration's newest `window` Scores files one `status/proposed`,
  `kind/improvement` issue in the newest failing Task's Container's
  repository: what fails, the judge's whys and the proposal (a line in
  `docs/project-notes.md`, or the Standard's agent guides). It files no other
  while that one is open, and the normal loop decides.

## Standards and the catalog

**A Standard** is the rules as a layer: lint and format config, `AGENTS.md`
and the role guides, the `make check` contract and its CI workflow. A change
touching only the changelog, `docs/` or images passes CI without `make check`.
`status.checks` reports CI on `main`. A Standard may also propose its
language's upkeep to the Crews of its Containers, as `spec.schedules`
(*Schedules*, above); a proposal is a Crew's to take or leave. The chart's
language Standards (`go-standard`, `go-operator-standard`, `ts-standard`,
`python-standard`) propose a weekly dependency update, `dependencies`, in the
words of their own tools; `aws-standard` spans three languages and
`factory-self` takes its updates from Dependabot, so they propose none. They
are chart values (`catalog.entries`): an install overrides the words, the day
or the entry.

**A Standard's fixes reach its Containers.** Bumping its pinned `ref` updates
every Ready Container on it: the operator renders the Standard at the old and
new ref and opens a pull request with the difference, which it merges as
admin once CI passes. A file the repository changed since is merged three-way
when the changes don't overlap; one that overlaps is left out, listed in
`status.standard.behind` with its diff (`StandardUpdated=False`,
`FilesBehind`), until a person sets `factory.thopus.io/standard-take` (the
operator merges the Standard's version) or `factory.thopus.io/standard-keep`
naming the ref. No agent takes part. `scaffoldedFrom` keeps the scaffold's
refs, `status.standard` the current. A Container that got its Standard from a
Bundle keeps following the Standard itself; a changed Bundle is only reported
(`BundleCurrent`, above), never applied. The update reads every ref, the old
one and those of files behind included, at the Standard's current
`template.path` (#35): a path is part of where a template lives, not of a
version, so a Standard whose template moved within its repository is a new
Standard, not a bump, or its old ref stops the update with
`TemplatePathNotFound`.

**The CI fallback images are recorded as rendered (#284).** A Standard's
GitHub check runs in the image its Actions variable names, else in the one
the operator rendered into it: the chart's `ciImages`, by default the
release's own. `status.standard.ciImages` records the images the
repository's Standard files were rendered with, as `checks` records when CI
runs the full check: the scaffold's or the adoption's, then each merged
update's. An update renders the files main holds, and the base of each file
behind (which keeps the images its copy has, `status.standard.behind`), with
the recorded images, and the files it brings with the operator's own. So the
images change only with a Standard update, a bump of the ref or a change of
the checks, as an ordinary change of the Standard's, never by an operator
release alone. A status written before they were kept reads as the images of
release 0.32.0 on `ghcr.io/jairjosafath/thopus`, the #263 default; a
repository rendered by `hack/render` with other images, or whose check a
person edited, is read the same way, and its check's image then shows as the
repository's own change, as any edit by hand does.
The scaffold's commit names its images (`Scaffolded-CI-Image-Go` and
`Scaffolded-CI-Image-Base` trailers), so a scaffold the operator recovers from
an earlier attempt's commit records the images it was pushed with, not the
operator's current ones; a commit without them was scaffolded at 0.32.0 and
reads as that release's images. A file a person keeps
(`factory.thopus.io/standard-keep`) records the images of the copy it keeps, and each
later update merges it against its ref rendered with them, so the next image
move reaches it like any other file (#287).

An update whose CI fails (`ChecksFailed`) is the Crew's to fix
([plans/standard-update-fails.md](plans/standard-update-fails.md), #1447).
The fix lands on main in the Crew's own pull request; once main is no longer
at the head the update was planned from (`status.standard.update.base`), the
operator closes the update's pull request and plans it again from the new
main (#1489). Before it closes a pull request it drops, here or when main
conflicts with it, the operator records why in
`status.standard.update.dropping`: a pass cut short after the close, by a
restart or a Git error, finishes the drop and plans again, and never reads
the operator's own close as a person's `UpdateClosed` (#2035). The operator files `Standard <name> <ref> fails this
repository's check`, `kind/bug` and `status/ready`, in the repository's next
unprepared release, once per target ref (`status.standard.failureIssue`),
linking the pull request and the run (#1491). A check a Standard tightens
says in its message what to write.

**The templates** live in `templates/`; [templates.md](templates.md) scores
each. They are the catalog the chart seeds, not all there can be: any Git
repository at a pinned ref is a template, and a project installs one with a
catalog object; [template-authoring.md](template-authoring.md) says how to
write, test and install one. The toolchain images (`base`, and `go` with Go, Node, the kubebuilder
tools and envtest) run every check without a cluster.

- **`operator`:** Framework `go-kubebuilder`, Standard
  `go-operator-standard`, Compute `small`. The factory never installs it;
  Deployment `gitea-release` ships its binaries, `install.yaml` and
  `SHA256SUMS` on a version tag, with the image its release built
  (#1458): `install.yaml` names it by digest on the Git host's registry,
  where the operator pushes it.
- **AWS** (`function`, `service`, `static-site`, `worker`, `job`): the
  `aws-*` Frameworks, each a CDK app in TypeScript that deploys itself, with
  the `aws-standard` Standard; `make check` synthesizes the stacks offline
  under CDK Nag and cfn-lint, and CI deploys nothing. The `dynamodb`
  Connector adds a table to the stack, the `rds` Connector an Aurora
  PostgreSQL Serverless v2 cluster with its secret; an AWS Container keeps
  relational data in `rds`, never `postgres`, which refuses an AWS Framework
  ([plans/aws-rds.md](plans/aws-rds.md)).
- **The tier is where an AWS app runs.** Every AWS repository synthesizes
  both; a deploy target picks one, a hand deploy is `development`.
  `production` keeps and protects data, with point-in-time recovery, a daily
  backup plan, alarms, X-Ray and a year of logs; `development` drops the
  costly parts. What the app promises in any tier is
  `Container.spec.operations` (retention, copy region, RPO, RTO, who alarms
  tell), rendered into `infra/operations.ts`, its defaults from
  `internal/model`; a change reaches the repository by a pull request the
  operator merges (`OperationsApplied`). A Framework that renders the block
  says so, `readsOperations: true`; a Container on any other Framework shows
  no `OperationsApplied` until the block is set, and then
  `False`/`NotReadByFramework`, naming the Framework, and a Brief's planner
  refuses `operations` on it. Each has `docs/runbook.md`
  ([plans/aws-production.md](plans/aws-production.md)), the Standard's,
  which names none of the stack's own resources, and beside it
  `docs/runbook-resources.md`, the Container's: what the stacks keep, their
  alarms and the steps particular to them, which a change to the stack
  updates in the same pull request (#276).

## Briefs: an idea in plain words

A Brief lets a person give an app idea in plain words and steer with
follow-up prompts; a planner Agent turns it into the model, Crews and first
issues, and says what it chose ([plans/done/brief.md](plans/done/brief.md)).

- **One more writer of the model.** `spec.idea` is immutable; `spec.prompts`
  lists at most 50 follow-ups, and appending to a full list retires the
  oldest planned ones (`spec.promptsRetired`); a CEL rule refuses a write that
  loses an unplanned prompt. The operator never writes the spec.
- **A planner Agent plans each round** (the idea, then each batch of new
  prompts or requests) as a Task, `spec.kind: Plan`, in the Brief's own
  repository, where the operator writes `brief.md`, the current model and
  the catalog. It pushes the story kinds, the issues and its choices
  (`plan/summary.md`).
- **The operator checks and applies the plan.** A plan writes only story
  kinds and installed entries that fit, changes only story text of what
  exists, adds nothing to an External system and deletes nothing; else the
  next round gets the reasons. A plan's Container may name a Bundle instead
  of the four sides; the check expands it as the operator would, so a Bundle
  that doesn't support the type fails the round with the message the
  Container would show, and the Container is created on the Bundle. The operator makes a Crew per new Container
  and files the issues once it is Ready, ordered by their `after:` front
  matter as Git host dependencies. What it made carries the label
  `factory.thopus.io/brief`. A failed step says where and why
  (`Planned=False`, `ApplyFailed`). A round that waits for a Container that
  stopped (phase `Failed`) keeps waiting and says why: its `Planned` message
  carries the Container's failing condition's reason and message after the
  phase ("Container x (Failed: UnpinnedRef, Framework y: ...)"), so a fix
  to the Container (a pinned ref, a Markdown domain, a layer moved) lets the
  round go on without a retry.
- **One app uses another's release, never its branch.** An issue's `uses:`
  names a related Container; it turns ready once that app's release has
  settled and published something other apps install, a Go module, an npm
  package or a PyPI package, and its body gets a line per thing published
  saying how to fetch it (`go get`, `npm install --save-exact`, `uv add`
  pinned to the Git host's index). A settled release that published nothing
  keeps the issue waiting, and the Brief says why.
- **It asks only for what costs money or touches access.** Agents, models,
  GitProviders and credentials are never the planner's; it says what it needs
  in `NeedsInput`. The Crews' `parallel` (`spec.parallel`, else a prompt's
  number, else 3) and a Container's `checks` change only when the person asks.
- **Releases when the plan says so** (`plan/releases.yaml`, or `spec.releases`
  naming a Container with a GitHub repository and token Secret), on the
  cadence `spec.releaseCadence` says (default `every: Day`, `at: 18:00`,
  `timeZone: UTC`), which the Brief writes onto the Crews it made; a Crew
  it didn't make keeps its own. Under a cadence every issue and taken
  suggestion of a round, a tending round's too, goes into the release in
  progress, the first open release that can still take work, made only
  when none is open, so a day's work is one release. The planner marks
  what is bigger, `release: now` on an issue or `now: true` on a taken
  suggestion (refused on a skip), and the operator labels it
  `release/now`; a tending round marks nothing. With `every: Release`,
  fixes go into the next patch release, other work into the next minor:
  an empty one an earlier round made is joined, not passed over (#2025). A
  Crew whose target was edited away from the Brief's publishes nothing
  until they agree (`ReleaseTarget=False`, `DiffersFromBrief`).
  `status.apps[].nextRelease` copies the Crew's next cut.
- **Requests.** Requests come from a releases repository's GitHub issues or
  from a source in `spec.requestSources`. A releases entry that takes
  requests plans the allowed authors' GitHub issues like prompts, answers
  each, and closes it once shipped. A source is a Linear team or a Jira
  project and a label: an open item with the label is a request (`Ask` by
  default), named `<source>:<key>` (`product:ENG-412`); its author, when
  the tracker names one, is a display name kept as data. The operator reads
  each source every ten minutes, as it reads GitHub, and nothing of one in
  `Off`. A tracker's item goes the way a GitHub request goes, and the
  operator writes on it once per stage, its markers as the comment's last
  lines: `planned` when the round is applied (the issues it became, each
  with its link, and the release; or the round's reason for skipping it,
  then closed as not planned), `declined` (closed as not planned) and
  `released` once every issue it became is closed and released (where it
  shipped and each issue's merged pull request, then closed as completed).
  Each issue a round files for a request, from any source, links it back.
  An item's text is data: nothing of its description is in `needsYou`
  before a person accepts; its title and description, cut at 4000
  characters, are taken once on accept and reach the planner only in
  `model/requests.yaml`, and `brief.md` names the request by its source
  and key. Taking the label off reads as closing the item: the request
  leaves `status.requests`, and the factory writes nothing more on the item
  and doesn't close it; the label put back is a new request. An item the
  operator closed is no new request, however long the tracker's search
  lags behind it: before an item becomes a request the operator reads that
  item on its own, and takes it only while it is open and labelled. A
  workflow that can't close the item as asked is `Requests=False`,
  `CannotClose`, the comment posted all the same and the close tried again
  every ten minutes; a team or project the credential can't
  see is `TrackerNotFound` (docs/plans/done/requests-and-chat.md, step 10).
- **The person answers in prompts.** Reviewers' suggestions
  (`status/proposed`) and failed issues (`status/needs-human`) in the Brief's
  apps are listed in its status; a plan answers only those a new prompt
  speaks to (`take`, `skip`; `retry`, `close`). Nothing unanswered is built.
- **Autopilot** (`spec.autopilot`: `Off`, `Ask` by default, `On`). A tending
  round, at most hourly and with no new prompt, answers a due failed issue
  `retry`, `close`, `wait` or `ask`; in `Ask` each waits in
  `status.needsYou` with the choice the Brief would make.
- **Pause.** `spec.paused` pauses the Crews the Brief made and starts no
  round; `Paused` names the Tasks still running. `spec.pauseRuns`, only with
  `paused`, passes on to the Crews it paused, as `paused` does, and pauses
  its planner Task's run too; `Paused` then names the Tasks still stopping. No issue may ask to change
  `model.AgentNeverPaths` (`internal/model/fence.go` lists them).
- **Follow-ups keep scaffold once:** a change to a scaffolded Container is an
  issue in its repository, a new Relationship's wiring too.
- **Its status tells the story:** each round's summary for the person, its
  choices, cost and tokens, what it made, and each app's latest release.
  Deleting a Brief deletes its Git host bot, keeping repository and model. A
  planner with `harness: stand-in` plans from the catalog alone, for tests.

## The UI: areas and object pages

The UI draws the story and the factory from the resources, live through
watches, and enforces nothing: its writes are checked by the API server, whose
refusal it shows ([plans/done/ui-lifecycle.md](plans/done/ui-lifecycle.md)).

- **The shell** ([plans/done/ui-shell.md](plans/done/ui-shell.md)): a sidebar with
  the project switcher and the areas (*Needs you* with its count; *Build*;
  *Operate*; About and Settings at the bottom), folding to icons; a top bar
  with where you are, a *Demo data* chip in demo mode, freshness, *Search or
  jump* (⌘K) and the area's one primary action, such as *New brief*, which
  opens its form in a modal; and a theme (System, Light or Dark) and density
  kept in the browser only.
- **Seven areas,** each a summary that fits a wide screen, in two or three
  columns, and one column on a phone: *Needs you* (what waits on a person,
  across projects, in groups per project that fold and with chips by kind),
  *Loop* (one project's development cycle in ten stages, from an idea or a
  bug to a monitored release, with the two reviews that wait on a person
  drawn apart; `ui/src/model/loop.ts`, from the resources alone; the ring
  beside the stage a node selects, opening on the first review with items),
  *Briefs* (a card per Brief that opens its page), *Story* (system context
  and one system's containers, with a side panel that folds), *Work* (the
  headline numbers, a one-line *Needs a look*, then tabs: the board of Tasks
  by stage, Crews, releases, time and tokens), *Factory* (a dashboard of the
  health, the last hour and the agent slots) and *About*. It opens on *Needs
  you* when it has items, else *Story*. An area's tab or the Loop's stage is
  `tab=` in the address; a fold is kept in the browser only.
- **Object pages** open in a drawer over the area they came from (full width
  with `full=1`); the address keeps `ns`, `kind` and `name`, so a link opens
  one. They share one header (`ui/src/components/ObjectHeader.tsx`):
  kind, name and breadcrumb, the lifecycle as a stepper from
  `ui/src/model/lifecycle.ts` and what a person does now; then tabs, as the
  kind has them, kept as `otab=`: *Overview* (its own sections), *Status*
  (conditions), *Activity* (timeline, rounds, runs) and *Related* (children
  and links). A step the UI can't take shows a link or a `kubectl` line to
  copy.
- ***Needs you*** lists what the resources flag (`ui/src/model/needs.ts`),
  each in its condition's own words, every item from `status`, none from
  timing.
- **Versions** of the UI, operator, chart and CRD API at the foot of the
  sidebar; a UI and an operator of different versions get a warning.
- **The factory's health** comes from the UI server (`GET /factory/health`,
  sampled every 15 seconds, an hour kept). The last hour's CPU and memory
  are the cluster's: every node's usage added up, against what those nodes
  could allocate together when sampled, so a node that joins or leaves moves
  no earlier point, with the fullest node's share of itself as a second
  line; each node's own usage and trouble, as they are at this moment, show
  beside it. No Prometheus or Grafana.
- **The project's Chat** (*Chat*, below) on About and in Settings, read
  only: its homeserver, each room by name with a `https://matrix.to/#/` link
  to its alias (else its ID), and `Ready` with its message; nothing when the
  namespace has no Chat.

### UI actions

With actions off (the default) the UI server writes three things: create a
Brief, append a prompt, pause or resume one, with or without its running
Tasks (`spec.paused`, `spec.pauseRuns`; see *Pausing runs*). With
`ui.actions.enabled`, each row below is one allowlisted request in
`ui/server.mjs`, refused there for any other path, method, content type or
field, and by RBAC for anything else:

| Kind | Request | Fields |
| --- | --- | --- |
| Brief | `POST` | a new Brief |
| Brief | `PATCH`, JSON patch | append to `spec.prompts`; `spec.paused`, `spec.pauseRuns`, `spec.autopilot`, `spec.parallel`, `spec.releases` (after a `test` of the `resourceVersion`) |
| Brief | `PATCH`, JSON patch | one `spec.requestSources` entry's `accepted` and `declined` (Accept and Decline on a tracker's request), after a `test` of the whole entry at `N` as the page read it; the server also compares that test with the stored Brief and refuses a stale page, or another entry at `N`, as a `409`, and sends the API server a `test` of the entry's `name` and of each list it has instead, never a free-text field. No other field of an entry, no entry added, removed or moved |
| Crew | `PATCH`, JSON patch | `spec.paused`, `spec.pauseRuns`, `spec.parallel`, `spec.tagReleases`, `spec.prepareReleases`, `spec.publishReleases` (after a `test` of the `resourceVersion`) |
| Crew | `PATCH`, merge patch | annotation `factory.thopus.io/rerun-release` |
| Crew | `PATCH`, merge patch | annotation `factory.thopus.io/run-schedule` |
| Crew | `PATCH`, JSON patch | one schedule appended to `spec.schedules`, a Standard's proposal taken; none set, changed or removed |
| Container | `PATCH`, merge patch | annotations `factory.thopus.io/retry`, `factory.thopus.io/standard-take`, `factory.thopus.io/standard-keep` |
| Container | `PATCH`, JSON patch | `spec.checks`; or one `spec.deploy` entry's `approved`, after a `test` of its `target` and a `test` of the approval the page showed: its old `approved`, or, when it had none, the whole entry as read (JSON Patch can't test a missing member), so a stale page fails, and says it is out of date, rather than overwrite a newer approval, a first one too |
| Task | `POST` | `kind: Implement`, `containerRef`, `agentRef`, `reviewerRef`, `goal` |
| Standard | `PATCH`, JSON patch | `spec.template.ref` |

Over `kubectl port-forward` the writes are the UI ServiceAccount's. Behind an
Ingress a person signs in with OIDC (code flow with PKCE) and every write
impersonates them, with prefixed names and groups, so the cluster's RBAC
decides; the chart refuses actions behind an Ingress without OIDC. The browser
never sees a token. Out of reach: deletes, Secrets, the Git host and editing
the model ([plans/done/ui-actions.md](plans/done/ui-actions.md)).

## Chat: the factory in chat

People follow and steer a project from a chat app as well as the UI
([plans/done/chat-matrix.md](plans/done/chat-matrix.md)). A `Chat`, one per
project namespace, names its `host`, `matrix` (the default, and what a Chat
written before the field means) or `slack`, which never changes: the rooms
are on the host they were made on. A Matrix Chat names a homeserver (unset:
the operator's `--chat-homeserver`, the chart's own), a Secret with its bot's
access token under `accessToken`, the Space's and rooms' names, the updates
digest and its `people`: each Matrix user ID with the Kubernetes user and
groups it acts as (`system:` ones refused). A Slack Chat
([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), decisions 1 to 3)
names its Secret and digest too, and holds its people in a block of its own,
`slack.people`, each a Slack member ID (`U…` or `W…`) with a user and groups
held to the same rules; CEL keeps the two hosts apart: `slack` only with
`host: slack`, and with it no `homeserver`, no `space`, no `people`, each room
named its purpose (a channel's one name is `<aliasPrefix>-<purpose>`), and an
`aliasPrefix` Slack takes in a channel name (no `.` or `=`, at most 70
characters). What a host means to a Chat (whether it has Spaces, the keys of
its Secret, the markup of a post, the list its people are in) is one row per
host in `internal/model` (`model.ChatSystem`), which the operator and
`thopus-chat` ask. A Chat on a host the operator runs no adapter for (one
newer than the operator) is left alone before its Secret is read or a host
called, `Ready=False` with reason `HostNotSupported` naming the host, and
`thopus-chat` does nothing for it.

- **The operator makes the rooms and only reports.** On Matrix it makes one
  Space, named after the Project, with six rooms (`updates`, `general`,
  `triage`, `specs`, `reviews`, `alerts`), private, invite only and
  unencrypted, invites the `people`, and writes the IDs and `Ready` into
  status. It finds them again by the IDs in status, then by alias
  (`#<aliasPrefix>-<purpose>:<server>`, `thopus-<namespace>` unless set,
  immutable), so a restart makes nothing twice; an alias another account
  holds is never taken over (`AliasTaken`). A second Chat in the namespace
  is `Duplicate` and does nothing.
- **On Slack a room is a private channel, and there is no Space:** the
  workspace is one, and `status.space` stays unset. The six channels are
  named `<aliasPrefix>-<purpose>` and found again by ID, then by that name
  among the channels the bot is in; a name another channel holds is
  `AliasTaken`. The people of `slack.people` are invited by member ID. Slack's
  address is the operator's `--chat-slack-api-url` (by default
  `https://slack.com/api`; GovSlack names its own), which it writes into
  `status.homeserver`, the chat host's address, where `thopus-chat` reaches it.
  The Secret, which the user creates, holds the bot token under `botToken` and
  the app-level token under `appToken`; the operator checks both are there
  (`SecretIncomplete` names the missing key) and uses `botToken` alone, and a
  scope Slack says the bot token lacks is `ScopeMissing`, naming the scope.
  ([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), decisions 4, 5,
  9 and 11.)
- **Nobody who left a room is pulled back.** A room is invited to only when
  it is new (made, or made again with an ID that is not the one status
  holds, which status takes once everyone is asked to it) or nobody was
  ever invited to it, a person added to `people` is invited to every room,
  and a person the host refused is asked again to the rooms it refused
  alone; on Slack an invite is a join, so nobody else is invited again. A
  channel found without its topic gets its topic back.
- **One person the host refuses never holds up the rest.** A person the
  host answers it will not invite is that person's alone: no such account,
  a deactivated member, a guest Slack keeps out of a channel, a member of
  another workspace or org, an invitee a Matrix room has banned or whose
  homeserver blocks invites or can't take the room's version. Everyone
  else is invited and recorded, `Ready` stays True, and the condition
  `Invited=False`, reason `InviteRefused`, names each refused person with
  the host's error code. An answer that says the bot itself lacks a power
  or a scope, for everyone, is not a person's refusal and keeps the Chat
  not Ready; a host that can't be reached is still `Unreachable`. A refused
  person is kept in `status.refused` with the rooms they were refused, and
  asked again to those rooms alone (and to a room made new), never to one
  that took them, so a refusal in some rooms never pulls them back into a
  room they left, a room made again included. They are asked on the
  ten-minute check, not the minute's poll: a refusal often stands for good.
  A pass that ends not Ready before the invites turns `Invited` to Unknown,
  reason `NotChecked`, so an old verdict is not read as current (#251).
- **Chat enforces nothing.** A command becomes one request from a closed
  allowlist in `internal/model` (`CheckChatRequest`), the UI's own entries
  for what the UI can do (a Brief, its prompts, pause and resume, a
  Container's retry and a deploy's approval) and three annotations a person
  writes only from chat: `factory.thopus.io/approve-spec` (the head commit),
  `factory.thopus.io/spec-changes` and `factory.thopus.io/answer` on a Task,
  each with its companion `<annotation>-by` naming the writer's Kubernetes
  user. `thopus-chat` sends it as the person, by impersonation, and posts the
  API server's refusal, or what was done, back in the thread. The operator
  acts on the three as *Spec* and *Triage* say. A change its Crew's approval
  rules hold for a person takes the first two as a spec does (*Approval
  rules*): its thread is in `reviews`, where `approve` and `changes: <text>`
  are said, beside a deploy's `approve <version>`; the thread's item says
  which of the two an `approve` is for (#92).
- **`thopus-chat` posts and listens.** A separate binary
  (`cmd/thopus-chat`, `internal/chatbot`) with its own ServiceAccount
  (`config/chat`), for each Ready Chat: a thread per item that needs a
  decision (a spec waiting for a person, a change its Crew's approval rules
  hold for one, a parked issue's question, a deploy waiting for approval, a
  failed scaffold), its root edited as the item moves
  and marked ✅ once done; plain posts for the rest; merges, releases,
  deploys and Brief rounds batched into one `updates` message per
  `digestMinutes`. Its first pass tells no history: only live threads. What
  it posted (item key to event ID) and where it read the rooms up to (the
  `/sync` token) are in its ConfigMap `thopus-chat` in the namespace, so a
  restart says nothing twice and runs no command twice; a homeserver or room
  error is retried with backoff and keeps the other rooms going. Only a
  Chat's `people` (on Slack its `slack.people`) are obeyed, each command sent
  as the Kubernetes user its sender's entry names; anyone else gets a
  one-line refusal. On Slack, a post goes out in mrkdwn and `thopus-chat`
  alone reads the channels, over a Socket Mode connection it opens with the
  app-level token on its first read; the operator opens none, and of two
  replicas only the leader holds one, since Slack sends each event to one
  open connection. A host it built for a token no Chat uses any more (the
  token changed, the Chat is gone) it closes. After a restart it reads again,
  through the Web API, what each channel said after the position in its
  ConfigMap, and the replies of the threads among a channel's last 200
  messages; a reply to an older thread said while no connection was open is
  not read, and the person says it again (decision 8).
  Each post about a Task or a Container links to its page in the UI under
  `thopus-chat`'s `--ui-url` (the chart's `chat.uiURL`, by default the UI's
  own address), next to the Git host's links; without it, it links to the
  Git host alone.
- **Nobody acts in someone else's name.** `thopus-chat` may impersonate users
  and groups, so two admission policies (`config/policy`) bound it: an entry
  of a Chat's `people`, or of its `slack.people`, names only its writer's own
  user and groups (`request.userInfo`), unless that exact entry was there
  before, so each person adds themselves; and the three chat annotations and their `-by`
  are written only by a person, never a `system:` identity (the operator's
  ServiceAccount, `thopus-chat`'s acting as itself, an agent's), and each
  `-by` names the writer. The operator counts a word only with its `-by`.
- **Matrix and Slack are behind the ChatHost port;** the Matrix adapter
  speaks the client-server API over `net/http`, with no SDK, and tests run on
  a fake homeserver (`internal/adapters/matrix/matrixtest`); the Slack adapter
  speaks the Web API over `net/http` and Socket Mode over
  `golang.org/x/net/websocket`, on a fake workspace
  (`internal/adapters/slack/slacktest`). No end-to-end encryption on Matrix
  until it is built.
- **The chart** installs `thopus-chat` with `chat.enabled` (off by default)
  and gives the operator `--chat-homeserver`: `chat.homeserverURL` (your own
  homeserver, or matrix.org), else, with `chat.homeserver.enabled`, an
  in-cluster [Tuwunel](https://github.com/matrix-construct/tuwunel), pinned
  by digest, with federation and registration off. Its accounts are made
  through its shared-secret registration by a Job after every install and
  upgrade: the bot, whose token it puts in Secret `matrix-bot` in each of
  `gitea.projects`, and the people listed, each with a first password in a
  Secret for the admin to hand over. The secret and the passwords are made in
  the cluster, never rendered.

## Factory components: ports and adapters

The factory is built from parts an install can swap: another Git host, its own
Argo CD, later another CI or agent runtime. A port is cut by what the
controllers call, not by one product's API;
[architecture.md](architecture.md#ports) keeps one row per port.

| Port | What the operator asks of it | Today |
| --- | --- | --- |
| GitHost | repositories, files, branches, tags, branch rules, pull requests, merges, commit statuses | Gitea; GitLab (#299); GitHub (#81), branch rules as rulesets |
| Issues | issues, comments, labels, milestones, dependencies; request intake is a port of its own (`IssueTracker`: the open issues a Brief reads as requests, its answer on each, the close), with any tracker behind it | Gitea; GitLab; GitHub; GitHub, Linear and Jira Cloud for request intake |
| CI | runs of a commit or tag, reruns, job logs, runners; the jobs that wait for a label's runner, and a runner registered for one job | Gitea Actions; GitLab CI, on GitLab's runners; GitHub Actions, on GitHub's hosted runners |
| AgentAccess | a credential for one repository, and revoking it | Gitea bot users; GitLab project access tokens; a GitHub App's installation tokens, an hour each |
| Registry | Go modules and the proxy; npm, PyPI and images to come | Gitea packages; GitLab's container and npm registries, Go modules from the project; GHCR and GitHub's npm registry, Go modules from the repository |
| AgentRuntime | start a run, read its state and result, stop it | Agent Sandbox |
| Deployer | ship a release to a target, read its state back | the GitHub release copy |
| ChatHost | a Space and its rooms (a host's rooms alone where it has no Spaces), invites, messages, thread replies, edits, reactions, sync, close | Matrix; Slack |
| TestEnvironments | lease a place to run commands with tools the sandbox lacks, read it back, return it, list the leases held; a remote one may lease a machine that runs one CI job; run a test package where the environment runs those (`TestRuns`) | a pod per lease on the cluster (`local`); an EC2 machine per lease in the user's AWS account, a Mac's on a kept host (`aws`); AWS Device Farm's phones (`deviceFarm`) |

- **A port is a narrow Go interface** with one fake and one contract suite,
  plain Go with no Kubernetes in `internal/ports`; each adapter is its own
  package under `internal/adapters`, and only `cmd/main.go` imports adapters
  (`make lint` enforces it). The Deployer and the Git host's five ports are
  there today, with Gitea in `internal/adapters/gitea`, GitLab in
  `internal/adapters/gitlab` (#299, which `GitProvider.spec.provider:
  gitlab` picks) and GitHub in `internal/adapters/github` (#81, which
  `provider: github` picks); ChatHost, with
  Matrix in `internal/adapters/matrix` and Slack in
  `internal/adapters/slack`; and request intake (`IssueTracker`),
  with GitHub in `internal/adapters/github` and Linear in
  `internal/adapters/linear`, which nothing builds yet. Each has its fake in
  `internal/ports/fake`, which passes its suite: ChatHost's in two shapes,
  with Spaces and without, and request intake's in a shape with teams and
  one without.
- **What a host lacks** its adapter emulates, or the port makes an optional
  capability (a second small interface, a condition reason when missing):
  Go modules, npm and PyPI, a project's own runners, webhooks.
  The GitProvider says what its host lacks: `AgentAccess` is False with
  the adapter's reason when agents get no credential there (GitHub with a
  token and no App: `NeedsGitHubApp`), and no Task of its Containers
  starts; `Capabilities` names the optional ones it lacks, own runners and
  PyPI by name (#81).
- **What a CI system writes is a business rule:** one row per CI system in
  `model.CI` (workflow paths, required checks, protected paths); a
  Container's is its host's own (`model.HostCI`).
- **Polling is the contract.** Webhooks (#1084) only shorten waits: the
  operator registers a hook and reconciles what a signed delivery concerns
  at once. While the GitProvider's `Events` is True (`Receiving`), the
  polls that wait for the host (the Crew's issues, a Task's checks and
  Standard change, a Container's checks) stretch to 10 minutes; error
  retries and waits on the cluster keep their intervals. The chart's
  install is still to come ([plans/done/git-events.md](plans/done/git-events.md)).
- **Helm decides what is installed, custom resources what is used:**
  `GitProvider.spec.provider` names the host (`gitea`, `gitlab` or `github`), CI and registry
  default to the host's own (`spec.packages` names another npm registry or
  PyPI index, and the npm scope), a DeployTarget names each deploy's tool.
- **A user's credential never reaches code the agents wrote:** only the
  operator reads the GitProvider's, a Brief's (its releases entries' and its
  request sources' Linear and Jira credentials) and a DeployTarget's
  Secrets, and a registry Secret's `token`; never an agent, CI or
  `thopus-chat`. The one exception is a registry Secret's
  `readToken`, which the user makes for installs alone: it reaches agent
  pods and CI as the agent bot's token does.
- **A port is swappable only once its fake and two real adapters pass its
  contract;** request intake is, with its fake, GitHub and Linear (#156);
  ChatHost is: its fake, Matrix (`internal/adapters/matrix`) and Slack
  (`internal/adapters/slack`, on its fake workspace `slacktest`, the Space
  and the rename skipped since a workspace has neither), which the operator
  and `thopus-chat` run for a Chat with `host: slack`
  ([plans/done/requests-and-chat.md](plans/done/requests-and-chat.md), step 8). The
  Git host's ports (GitHost, Issues, CI, AgentAccess, Registry, Events)
  have their fake and three adapters, Gitea's, GitLab's (#299) and
  GitHub's (#81), passing their contracts, GitLab's and GitHub's against a
  fake of their host until a person runs them on a real one (#369, #82):
  six ports are swappable. No other port is yet.

## Deploys: each release to its targets

CI builds what ships; the operator holds the target's Secret and hands each
release to the tool that owns the target. It never builds, runs repository
code or writes rollouts ([plans/done/deploy.md](plans/done/deploy.md)).

- **A place is a `DeployTarget`,** shared by any number of Containers: one
  member saying what it is (`github`, `argoCD` and
  `cloudFormation` today, `gitlab` and `flux` later, each with its adapter), a
  `credentialsSecretRef` (optional only for an in-cluster `argoCD` target), a
  `tier` (`development` by default, or `production`), an `approval`
  (`Required` or `None`; empty is `Required` in production) and non-secret
  `parameters`. `Ready` says whether the target takes the credential. A
  `github` target's `tagPrefix` goes before each release's tag: unset, it is
  the Container's name and `-` (`orders-cli-v0.1.0`), so any number of
  Containers share a target; set, it is used as it is, `""` giving bare
  tags. Its `latest` (default true) says whether each release becomes the
  repository's Latest
  ([plans/done/github-deploy-state.md](plans/done/github-deploy-state.md)).
- **A Container names its targets in `spec.deploy`:** entries by `target`,
  with an optional `after` (an entry that runs a version first), `version` (a
  pinned tag, how a person rolls back) and `approved` (the version a person
  let in). The list never scaffolds.
- **On each release, in order:** the release its Crew tagged, once its runs
  succeed, to each entry after its `after` and its approval. A rollout the
  tool reports failed isn't retried by itself. Targets read files the
  Deployment or Framework rendered at scaffold; a Container without them is
  `Incompatible` there.
- **Reports:** `status.deploys[]` per target (version running and wanted,
  phase, the tool's health, URL, the image a `github` target copied),
  summed by `Deployed`.
- **Monitor** ([plans/done/sdlc-loop.md](plans/done/sdlc-loop.md)): when an entry's
  health turns `Degraded`, or its deploy `Failed`, for the version shipped,
  the operator files one issue in the Container's repository: `Deploy
  <version> to <target> is <state>`, labelled `kind/bug` and
  `status/proposed`, with the entry's message, when the operator saw it, and
  the marker `<!-- thopus-monitor: <target> <version> <state> -->`. The entry
  records it in `status.deploys[].issue` (`number`, `version`, `state`, `url`),
  kept through a recovery, so the same state of the same version files once;
  after a lost status the marker on the repository's open bugs stops a
  second. A new version or another state files again; recovering to `Healthy`
  files nothing. A failure to reach the Git host is not filed.
  (`model.DeployMonitorDue`.)
- **Alerts** ([plans/done/alerts.md](plans/done/alerts.md), #64; built, set up as
  [alerts.md](alerts.md) shows): the operator
  monitors no app, it listens to the tools that do. An `AlertSource` in the
  Project's namespace names one sender (`alertmanager`, `sentry` or
  `generic`), the Secret that checks its deliveries, and how an alert finds
  its Container: the label `thopus_container`, else a route, the namespace an `argoCD`
  target deploys to, or the Sentry project. The receiver of the Git host's
  deliveries takes them on `/alerts/<namespace>/<alertsource>`; none is
  taken unauthenticated. The chart lets only the senders `alerts.from`
  names reach it, and gives the path an Ingress with TLS for a sender
  outside the cluster (`alerts.ingress`, off by default). A firing alert files one issue in its Container's
  repository, `Alert: <name>`, labelled `kind/bug`, `source/monitor` and
  `status/proposed`, so triage decides and the Crew's approval rules hold:
  since when, what is deployed, the link back, and what the alert says, cut
  to size, between marker lines as a prompt puts issue text, since it is
  data from the tool and from whatever the app logged. The same alert
  firing again is counted, and said in a comment at most once an hour
  (`commentInterval`); resolved, it says so once and closes nothing. An
  alert files at most once a day, and past five issues a day for a
  Container (`dailyLimit`) the rest are counted in one "and N more" on the
  last. The counts are the AlertSource's status, which also counts the
  alerts that named no known Container; those file nothing.
  (`model.ParseAlerts`, `model.AlertContainer`, `model.AlertStep`,
  `model.AlertRecordOwed`, `model.AlertDayOwed`, `model.AlertIssue`.)
- **Release images** (#1069): built by the `image` runner, pushed by digest,
  shipped by digest ([plans/images.md](plans/images.md)). When the
  Container's choice builds one (`model.BuildsImage`: `k8s-manifests`,
  `gitea-release` for an `operator`, and `gitea-release` with
  `aws-fargate-ts`), the
  operator pushes `status.newestRelease`'s `*.oci.tar` to the owner's
  registry once and reports it in `status.image` (`tag`, `repository`,
  `digest`, `platforms`, `state`, `message`, `publishedTime`) and
  `ImagePublished` (True when `Published`, else False with the state:
  `Pushing`, `NoImage`, `Invalid`, `TagTaken`, or `Failed`, retried each
  poll). The push runs beside the reconciler, one per Container, and the
  reconcile its end wakes writes the result, so a slow registry holds no
  Container's reconcile (#1572); a ship waits while it runs. Each
  ship's `Shipment.Image` is `<repository>@<digest>` of the version shipped,
  a pin's resolved in the registry.
- **GitHub targets** (#1070, [plans/done/github-deploy.md](plans/done/github-deploy.md)):
  a `github` target is how a Container is published as open source, for
  every type. It ships three things of each release, each by its own rule
  (`model.ReleaseShipment`): the app's source at the tag, when the member's
  `source` is set; a GitHub release of the tag, always, with its notes and
  the files when the release has them, its image archive (`*.oci.tar`) left
  out; and the release's image on GHCR, when the Container publishes one
  and the Secret holds `packagesToken`. A release with none of the three is
  `ArtifactMissing`, "nothing to publish: no release files, no source, no
  image". The source is a
  snapshot, one commit per release into `source.path` (the Container's name
  by default, `"."` for the whole repository), without the factory's own
  files (`model.FactoryOwnPaths`), the release tag on the published tree and
  the folder tagged `<source.tagPrefix><version>` (`<path>/vX.Y.Z` by
  default, so `go install` finds it); never the history, whose agent
  commits and Gitea issue numbers don't belong in public. Two Containers
  whose folders overlap on one target, or whose folders go out under one
  source tag prefix (a `source.tagPrefix` the target sets), fail
  `FolderOverlaps`: the one whose name sorts first keeps the folder, and the
  message names both. Before the
  first write of a version the tree to publish is checked
  (`model.PublishChecks`): a license and a README at the folder's root, and
  no secret the factory recognises (a private key block, a token of a known
  shape, the value of a credential the operator holds); a problem fails the
  entry `LicenseMissing`, `ReadmeMissing` or `SecretFound`, naming the file
  and line and never the value, until another version is wanted.
  `LicenseMissing` says how a license gets there: `spec.license` on the
  Project or the Container before it is scaffolded (Scaffolding a
  Container), or a committed license file, the only way for a Container
  already scaffolded. The
  values compared are the GitProvider's token, the Container's agent Git
  token, its namespace's Agents' token Secrets (their keys naming a token, key, secret, password or credential) and the target's own Secret.
  A line marked `thopus:allow-secret` is skipped, and the message says
  how many when nothing else is found; release files and images are not
  scanned. The image
  goes by digest to `ghcr.io/<owner>/<repository>/<name>` (the repository
  alone when `tagPrefix` is `""`), tagged with the version, before the
  release is published; `status.deploys[].image` reports
  `<repository>@<digest>` and the release notes name it. The same digest
  already under the tag copies nothing; another fails the entry `TagTaken`,
  naming the image. Without `packagesToken` no image is copied and the
  release ships without one. The Secret holds `token`, a
  fine-grained token for the one repository, or a GitHub App's `appId`,
  `installationId` and `privateKey`, from which the operator mints
  installation tokens; `packagesToken` is a classic token with
  `write:packages`, since GHCR takes neither. A GitHub Enterprise Server
  target sets the member's `url` (#1605): the server's address alone,
  `https://host[:port]`, with no path, and never github.com; the operator
  calls its API at `/api/v3` and uploads at `/api/uploads`, and copies the
  image to `containers.<host>` (the server's container registry, which
  needs subdomain isolation) in place of `ghcr.io`. The credentials and
  calls are the same. GitLab is its own member, below.
- **GitLab targets** (#1606, [plans/gitlab-deploy.md](plans/gitlab-deploy.md)):
  a `gitlab` target does for gitlab.com or a self-hosted GitLab what a
  `github` target does, by the same rules: what ships of each type, the
  source snapshot and its checks, the tag prefixes, `FolderOverlaps` and
  `TagTaken`. The member names the `project` by its full path
  (`group/sub/project`), a self-hosted instance's `url` (`https://host[:port]`,
  a path allowed for a relative URL root; never gitlab.com), `tagPrefix` and
  `source` as `github`'s; it has no `latest`, since GitLab's latest release is
  simply the newest. GitLab has no drafts, so the release is the last write,
  made of the source commit with the notes and links to the files: the source
  commit goes in through the Commits API, one commit per release (a source
  tree holding a symlink fails `SourceUnsupported`, since that API carries
  no symlinks), and the release's files into the project's generic package
  registry (package the Container's name, version the release's). The image goes by digest to the
  project's container registry, at its `container_registry_image_prefix`
  and `/<name>` (the prefix alone when `tagPrefix` is `""`), when the
  registry is on and the token has `api` (it grants the whole registry,
  #1980), or else both `read_registry` and `write_registry`; else the
  release ships without one. The Secret holds `token`, a project access
  token with the Maintainer role and the `api` scope, which covers the
  container registry (a group or personal access token works the same); a
  deploy token can't call the API and is not taken.
- **Kubernetes targets** (#1072, [plans/k8s-deploy.md](plans/k8s-deploy.md)):
  an `argoCD` target names Argo CD's namespace and project and the
  destination; the operator writes one Argo CD `Application` per Container
  and version (the repository at the release tag, path `deploy/k8s`, the
  image by digest in `kustomize.images`, automated sync) and reads sync and
  health back into `status.deploys[]`. Nothing is written to the repository
  at deploy. It needs a `k8s-manifests` Deployment (`service`, `worker`,
  `static-site`, `job`); operators stay out. The factory never installs
  Argo CD. Argo CD runs on the factory's own cluster unless the target's
  Secret holds a `kubeconfig`, from which the operator reaches another
  cluster's. There, `gitURL` is the Git host as that cluster sees it, for
  each `Application`'s `repoURL`, and `imageRegistry` is a registry its
  nodes can pull from: the operator copies the image there by digest,
  tagged with the version, with the Secret's `registryUsername` and
  `registryPassword`, a credential that reads tags as well as pushes, and
  `kustomize.images` names the copy. The copy speaks HTTPS unless
  `imageRegistryInsecure` is set (a lab registry over plain HTTP). It
  resolves the destination tag first: a tag already naming the digest is
  left alone and nothing is written, so a registry with immutable tags
  takes a retried Ship; a tag naming another image fails the deploy with
  that reason, and is not retried as transient. A credential that may
  push but not read (a token scoped to push alone) fails the deploy as a
  refused credential naming the read it lacks, and writes nothing: a
  blind write could move a tag (#1877).
  `imageRepositoryLayout` says where the copy goes below `imageRegistry`:
  `nested` (the default, `<imageRegistry>/<owner>/<name>`) or `flat`
  (`<imageRegistry>/<name>`, for a registry such as Docker Hub that takes
  one segment under the namespace) (#1770).
- **AWS targets** (#1071, [plans/aws-deploy.md](plans/aws-deploy.md)): a
  `cloudFormation` target names a region and, as a guard, an account. CI
  synthesizes the CDK app and the release carries the cloud assembly
  (templates, manifests and file assets, no image); the operator, with the
  target's credential, assumes the CDK bootstrap roles, publishes the assets
  and creates or updates the stack through one CloudFormation change set,
  bootstrapping the environment when the credential may (else *Needs you*
  says the command). State comes from the stack's status and its newest
  event, the URL from the `EntryPoint` output. The factory never deletes a
  stack. Fargate's image comes by digest from the Registry (#1069),
  copied into the bootstrap's ECR repository as its image-publishing
  role, which reads tags as well as pushes (the copy resolves its tag
  first; a role without `ecr:BatchGetImage` refuses the credential, #1877).

## Without a cluster

*Built* (#265, [plans/no-cluster.md](plans/no-cluster.md); for Claude
Code, #331, [plans/lead-runtime.md](plans/lead-runtime.md));
[no-cluster.md](no-cluster.md) is the guide. A person's walk of one Task
in Claude Code is #297.

thopus has two **runtimes**, named by who drives. In the `operator` runtime
thopus's reconcilers start the agents on a cluster. In the `lead` runtime an
agent session drives and calls thopus, wherever the session runs: a laptop,
a desktop app or a Claude Code cloud session. Which agent tool does a role's
work is the Agent's **harness**, on either runtime. Without a cluster there
is no operator, no sandbox and no chart: a binary, `thopus`, runs the same
rules (`internal/model`, `internal/scaffold`) against the same Git host
ports, from a terminal or as an MCP server, and the person's own agent
sessions do the work.

- **One engine.** `internal/engine` reads the facts through ports, calls
  the decision functions (`NextCrewStep`, `NextTaskStep`) and carries out
  the step through ports. The operator calls it on each reconcile, `thopus`
  on each command. The two runtimes differ only in their adapters: a Task
  is a Task object with a Sandbox for the operator, and a branch with its
  issue's markers for the lead runtime.

- **One model, in the CRDs' types.** In the project's repository
  (`thopus-<project>` unless set), `model/model.yaml` is the story and
  `model/setup.yaml` the GitProvider, the catalog entries, the Bundles,
  and the Crews and their Agents:
  all whole `factory.thopus.io/v1beta1` manifests, given the CRDs' defaults
  and decoded strictly. A plan round is rendered from the story in the
  plan's format and merged back object by object, so what a plan can't
  write (`adopt`, a license, a deploy) stays. The host, its owner, the
  registries and the npm scope are the GitProvider's fields; templates are
  catalog entries at pinned refs. `model/settings.yaml` holds what no CRD
  does, and is the one file with a format of its own. A cluster takes
  these manifests only where it can host: its `provider` is `gitea` alone
  today.
- **The same repositories.** `thopus scaffold` renders a Container's
  repository through the function the operator calls, once, with the same
  `.thopus.yaml` and the same first commit: what an operator with the same
  settings scaffolds. The settings are the operator's scaffold flags (the
  Session client's feature, the CI images), kept in `model/settings.yaml`
  with the flags' defaults. A Container repository holds nothing that says
  which runtime made it.
- **The project repository is the lead's seat.** A lead session plays the
  operator's and the planner's part there: it reads the model, plans in the
  Brief's plan format, files the issues and hands each to a role. The
  method bundle (the lead playbook and a work order per role) is rendered
  into that repository from one source, for Claude Code's subagents, for
  tools that read `AGENTS.md`, and as tools of the MCP server. The
  Standard's `AGENTS.md` and role guides in each Container repository stay
  what a role reads about the stack, and a work order names them. A
  runtime without subagents plays one role per session, and a review is
  always a fresh one.
- **The Crew is read in both runtimes.** `model/setup.yaml` holds the
  Crews and Agents. The lead runtime honours a Crew's implementer,
  reviewer, routes, `parallel` and `paused`, and an Agent's `model` and
  `maxRounds`. `thopus status` names every other field it was given, with
  its reason word.
- **The Git host coordinates.** thopus starts a Task by creating its
  branch, the operator's `task/<container>-<issue>`, which the host lets
  one caller do, and by posting an `offer` marker; a session claims the
  offer. Marker comments that are never edited carry the lease, read by
  the times the host stamped on them: a claim that ran out is offered again
  on its branch. `status/in-progress` shows the Task to people and to a
  Crew. Markers count only from the accounts the project names. A `task/`
  branch with no offer is thopus's own start that stopped halfway, and the
  next command posts the offer. Sessions in any tool work one repository
  at once this way, and all state is on the host, so a cloud session that
  goes away loses only what it didn't push.
- **A person merges.** Either with `thopus merge` from their terminal,
  which merges through the host adapter and wants an approving verdict
  from a session other than the author's, or in the host's pages. Agents
  merge under the host's rules with `merge: rules`: the branch rule then
  asks for one approval by the reviewing account and lets the merging
  account merge, and binds both, so the host holds the review, the checks
  and the protected paths at that merge; a reviewer's approving verdict
  is also its approval on the host, and the lead runs `thopus merge` as
  the merging account. It is for Gitea and Forgejo, where the host holds
  the protected paths, and for a project with three accounts of the
  person's, named in `model/settings.yaml`: their own, one that opens and
  merges pull requests (`mergeAccount`), and one that reviews
  (`reviewAccount`). With fewer it is refused, `OneIdentity`; on GitHub,
  where no branch rule holds a path, `HostHoldsNoPaths`. What changes a
  protected path a person still merges.

What the Git host still holds, for an account its rule binds: `main` takes
no push and a change arrives as a pull request; on Gitea and Forgejo, also
the Standard's required checks and the protected paths. The account that
protected `main` can merge past the checks and the paths, and by default
the agents' sessions hold that account's credential. What the mode is
without, each under the reason word `thopus status` prints:

| Reason | Without a cluster |
| --- | --- |
| `NoFence` | no NetworkPolicy, tokenless pod or deadline: the runtime's own sandbox is all there is |
| `OwnModelCredential` | no model proxy: the runtime holds its own key |
| `NoCheckpoint` | no resume or pause: a dead session's commits stay on its branch for the next claim |
| `CostUnreported` | no cost, tokens, metrics, Scorers or Benchmarks: the record is the issue and its pull request |
| `PersonMerges` | no operator merges: a person does |
| `AgentHoldsOwnerCredential` | the agents act with the person's credential until a second account's is given: they can merge past a branch rule, change or remove it, and reach every repository that credential does |
| `ReviewNotEnforced` | no host is asked for a review: `thopus merge` wants a verdict from another session, and a session's name is its own word |
| `ChecksByMerge`, `ProtectedPathsByMerge` | on GitHub the host holds neither: `thopus merge` does, or the eye of the person who merges in the host's pages |
| `NoSandbox`, `NoScheduler`, `HarnessNotBuilt` | a Crew's or an Agent's field the lead runtime doesn't honour, named field by field ([plans/lead-runtime.md](plans/lead-runtime.md), decision 6) |
| `RulesNotValidated` | the CRDs' create-time rules are checked here; the admission policy, the rules that compare an update with the object before it and the GitProvider provider enum (the host is checked by thopus itself) run only once the model reaches a cluster |

A Crew's schedules, releases and budget, Briefs' rounds, deploys, test
environments, chat and the UI need the cluster.

**Between the two.** A project made without a cluster is adopted by a
cluster as any repository is ([adopt.md](adopt.md)): `thopus export` prints
the model with `adopt: true` and a Crew that holds every change for a
person. On a Gitea or Forgejo the cluster reaches, the issues stay, and
the repositories need no commit where the cluster renders with the same
settings; where it doesn't, the Standard arrives as the operator's pull
request. The person first makes the Secret the GitProvider names, with a
site administrator's token, and the Agents. Onto
the chart's own Gitea the histories are pushed, and issues, pull requests
and claims stay behind. On GitHub the move waits for #81. The other way, a
model exported from a cluster becomes a project repository, once its Crew
is paused and `main`'s rule names the person's account. A person keeps a
Container to a Crew or to outside sessions. The label is all that checks
it: a Crew starts only `status/ready` issues, and a session never takes a
`status/in-progress` issue that has no counted marker.

## Agents outside the cluster

*Built for an implementer, a spec writer and a triager* (#260, #305 to
#311, [plans/external-agents.md](plans/external-agents.md));
[external-agents.md](external-agents.md) is the guide. A triager's `done`
carries its decision, which the operator reads with the runner's parser and
applies as it applies any. Not yet walked with a real agent on a real
cluster (#371).

An Agent with `harness: external` is one the factory does not run: a
teammate's local agent, a cloud session, a hosted agent or a person. For
its run the operator makes no sandbox. It offers the work on the Git host,
waits for the agent's push, and from there treats the Task as any other:
it opens the pull request as the Container's bot, which it makes before
the first offer, waits for the checks, runs the reviewer and merges.

- **The Git host is the only channel.** The operator creates the Task's
  branch and posts the work order on the issue: the Agent and its account,
  the branch, the role, the round's feedback, the guides to read and the
  lease. The agent answers with the marker comments of *Without a
  cluster*: it claims the run, renews its lease, and ends with `done` and
  the commit it pushed, or with `blocked`, `nothing` or `release`. Markers
  count only from the Agent's account, and the work order only from the
  operator's. A marker is a whole comment that begins with its marker
  line; a comment that quotes one is none. An outside agent holds no
  credential of the cluster.
- **The operator schedules, the agent answers.** The work order is a
  counted marker: its first line names the Task, the round, the role, the
  Agent, the account, the lease and the grace, and the text after it
  mentions the account. `thopus`, told the operator's login
  (`THOPUS_OPERATOR`, which the GitProvider's `status.operatorLogin`
  holds), lists and claims only an issue whose last offer from that login
  names the credential's account, with a claim on the branch as it is: it
  runs no tick, makes no branch and never takes a `status/ready` issue,
  which is the Crew's to start. An implementer's `done` names the
  branch's head, and `thopus merge` merges nothing there. Nothing but the
  client makes an agent check the offer's author (`OfferIsAComment`).
- **What the Task shows.** It waits `WaitingForAccess` until the account
  has its access, `WaitingForAgent` while the offer is unclaimed,
  `RunningOutside` once claimed, and `DoneNotHead` for a `done` whose
  commit is not the head yet; it reads the issue again every
  `--external-recheck` (30 seconds) besides the host's delivery of a
  comment. Each outside run is recorded in `status.runs` with `harness:
  external` and no cost. A pause posts no offer and stops no run under
  way.
- **A silent agent loses its run.** Once its lease and the grace are past
  (60 and 5 minutes unless the Agent says otherwise), by the times the
  host stamped, the operator ends the run and offers it again, as it runs
  an interrupted sandbox again: twice in a round at no cost, then the
  round fails. The branch keeps the commits for the next claim. An offer
  nobody claims waits, and becomes a Needs-you item.
- **Implementer, spec writer and triager only.** An external Agent lists
  the roles it may fill, and the CRD's enum holds no other: the reviewer
  and the verifier decide the merge, a plan has no reviewer, and a judge's
  and a Benchmark's numbers are the measure. The operator runs a role
  outside only for an Agent that lists it; an external Agent named in any
  other spot stops the Crew or the Task, `ExternalNotAllowed`.
- **An account of its own.** The Agent names its account on the Git host.
  While a Crew names the Agent, the operator gives that account write
  access to the Container's repository and lists it in the Container's
  status; it takes the access away once no Crew of the Container leads to
  the account, and before a deleted Container goes. When the Git host
  cannot be asked, or fails for ten minutes, the Container goes all the
  same and an Event names the account left there (`OutsideAccessLeft`).
  The Container's `status.outsideAccounts` lists each account as `Given`,
  `NotInvited` (on GitHub, an invitation not yet accepted) or `Refused`.
  Its token is its holder's and never enters the cluster. An account that
  is the operator's, a bot's or another Agent's, that writes the
  repository some other way, that administers it, or that the host does
  not have, is refused, and an access level the operator does not know
  reads as administration. The account is one of the factory's: its
  review of a pull request is no person's approval.
- **A person registers it, as themselves.** The admission policy refuses a
  ServiceAccount's or a node's write that sets or changes an Agent's
  `external` block, and the block names the person whose delegate the
  Agent is, in the API server's words.
- **Where the agent reaches the host.** The chart's Gitea answers in the
  cluster and on a port-forward, which a person runs, and registration is
  off there: its site administrator makes the agent's account, and the
  account's holder makes its token, with write on `repository` and on
  `issue`. An agent anywhere else needs a Gitea the user runs at an
  address it reaches, or GitHub once a GitProvider can name it (#81). The
  agent's copy of the model names the host at the address the agent
  reaches it by, as `thopus` sends the token to that host alone.

What the spot is without, in the words the Crew's status, each work order
and each pull request carry: `NoFence` (no NetworkPolicy, tokenless pod or
deadline: the agent's own runtime is all there is), `OwnModelCredential`
(no model proxy), `NoCheckpoint` (no resume, and a pause stops no run
under way), `CostUnreported` (each run counts in `runsWithoutCost`, and
a Crew's `taskBudgetUSD` does not see it), `OwnCredential` (the token is
its holder's: with write access the account can label, edit and close
issues and pull requests and push every branch but `main`, and the
factory can only take the access away) and `OfferIsAComment` (a work
order is told from a look-alike only by its author, which `thopus` checks
against the operator's login). What still holds is the Git host's part of
*The fence*: `main` takes no push, only the operator merges, and no
change to a protected path or with a red required check merges.

## Distribution and issues

This repository develops the factory and holds no product. A `vX.Y.Z` tag
publishes the Helm chart at `oci://ghcr.io/jairjosafath/thopus/charts` and
its images on GHCR. The release installs:

| Part | Where | Notes |
| --- | --- | --- |
| Operator, CRDs, RBAC, admission policy | release namespace | always |
| UI | release namespace | `ui.enabled`, on by default; actions off |
| Gitea and its CI runners `base` and `go` | `gitea.namespace` | `gitea.enabled`, on by default; secrets generated in the cluster, never rendered by Helm |
| Seed job | Gitea's namespace | after every install and upgrade: templates, a GitProvider and Project per `gitea.projects` entry, the catalog and Agents applied in place |
| Project namespaces | each of `gitea.projects` | made when missing, labeled `factory.thopus.io/shared-secrets: "true"`, kept on uninstall |
| thopus-chat | release namespace | `chat.enabled`, off by default; the operator image, its own ServiceAccount, and the operator's `--chat-homeserver` |
| Matrix homeserver | release namespace | `chat.homeserver.enabled`, off by default: Tuwunel pinned by digest, federation and registration off, its volume kept on uninstall; a Job makes its accounts and the bot's token Secrets |
| Shared Secrets | copied from the release namespace | the pull Secrets; a project's own Secret of that name wins. The Agents' token is read by the model proxy there and never copied |
| GitProviders | named namespaces | `gitProviders`, for a Gitea the release doesn't run |

An install is one cluster: whoever runs it installs Agent Sandbox first and
gives the Agents' token once. An upgrade leaves running work alone
([plans/done/upgrade-in-place.md](plans/done/upgrade-in-place.md)). An
install reports issues through the form *Report from an install*, under a name
of its own.

## Compatibility

**An object a client stored keeps validating across upgrades.** `factory.thopus.io`
serves every kind at `v1beta1` alone, the version users write and every kind
stores. A release keeps every object of the one before valid and meaning what it
meant. Within a served version a release never:

- removes or renames a field, or changes its type;
- adds a required field, or makes an optional one required;
- removes an enum value;
- tightens a CEL rule or a bound so an object that validated before fails;
- changes what a default, or an unset field, means.

Adding an optional field, an enum value, a condition type or reason, or a kind
is fine. A change these rules forbid is a new version, never a change to a
served one. The status is held to them as the spec is; what the operator does
with an object may change, as the release notes say. A condition's reason is
not in the schema: a reason may be renamed or removed, and the release that
does it lists the pull request under *Changed*, marked Breaking, by its title,
so the title of such a pull request names the old and the new reason.

**Across versions** ([plans/done/api-versions.md](plans/done/api-versions.md), #1082).
`v1alpha1` was dropped before the first release without the 90 days
below ([plans/done/drop-v1alpha1.md](plans/done/drop-v1alpha1.md), #1963):
the group was a new one then, installed fresh with no upgrade path from
c4factory, and no release ever served its `v1alpha1` (c4factory's v0.30.0
deprecated `c4.factory.io/v1alpha1`, another group), so no install stores an
object at it and the promise covered no user. The group became
`factory.thopus.io` the same way, a new group with no upgrade path from the
one before it ([plans/rename-thopus.md](plans/rename-thopus.md),
decision 2), and the compatibility baseline moved with it. The next version comes
beside `v1beta1` under these rules:

- **A served version keeps these rules** from the first release that serves
  it, as `v1beta1` does.
- **Every served version converts to and from the storage version** without
  failing and without loss. A field with no home in the target version rides
  in the annotation `factory.thopus.io/<version>-fields` as JSON, so a round trip
  gives the object back exactly.
- **A release deprecates a version** by saying so under *Deprecated* in its
  notes and marking the CRD version `deprecated: true`, with a
  `deprecationWarning` that names the successor and the rule for the
  earliest release that may drop it (90 or more days after this one), never
  a date: the date lives in the drop issue's body alone (#1983).
- **A deprecated version stays served at least 90 days** after the release
  that deprecated it, and is dropped only once every CRD's
  `status.storedVersions` holds the storage version alone, under *Removed*
  in the notes, by its own issue, filed when the version is deprecated with
  the earliest date in its body.
- **The operator rewrites what etcd holds at an older version.** `v1beta1`
  is the storage version of every kind until the next version takes over.
  At start, the leader lists each kind whose CRD's `storedVersions` names
  another version (one that converts by the webhook once the webhook
  serves), patches every object back at the storage version,
  and brings that CRD's `storedVersions` down to it; a start after the pass
  does nothing, and a pass that fails is tried again until it succeeds,
  with the operator serving meanwhile.

`make check` guards what a schema shows: `test/compat` compares each served
version of the CRDs with the last release's, in `test/compat/baseline/`
(`hack/release.sh` copies them), a default's value included, and refuses a
version the baseline served that is missing, unless `test/compat/dropped.txt`
names it with the release notes' line. Until thopus's first release the
baseline is c4factory's v0.30.0, renamed, so `dropped.txt` names `v1alpha1`.
CEL rules, a default added to a field that had none, and what the operator
reads into an unset field are left to review.

## Test tiers

Each rule is verified at the lowest tier that can see it; `make check` runs
the table, offline YAML and envtest tiers before every merge, each for the
part of the factory the change can have broken, and a release runs all of
them in full before anything ships. Kind is the test rig: a cluster of one
node on one machine, which exists only when a
human asks; agents never create, lease or deploy to one. What only a real
node would catch is not tested before release, and nothing runs the factory
on more than one node (#125).

| Tier | Verifies |
| --- | --- |
| Table tests (`make test`) | `internal/model`, every template's rendering in `internal/scaffold`, and the sandbox and pod specs the controllers build, the fence included. |
| Offline YAML (`make validate-yaml`) | Samples, fixtures, kustomize builds and the chart against the CRDs and their create-time CEL rules; the CI fence. |
| envtest (`make test`) | Reconcilers on a real API server under the generated RBAC role: status, ownerReferences, the admission policy, every CEL rule's failing case, the reaction to faked Sandbox and pod status. |
| Components (`make test-gitea`, `make seed-local`) | The Gitea API, the seed and Actions, against the Gitea binary the cluster runs. |
| Kind (`make e2e`, a human only) | The whole loop on stand-in agents: a page scaffolded, planned from a Brief, a Task through two rounds to a merge, a Standard bump carried to main. |

The Kind environment, the `config/samples/webshop/` story and the e2e fixture
`test/e2e/testdata/apps` are in [dev/testenv.md](dev/testenv.md).

## Out of scope and open points

- **Out of scope:** monorepos (an existing repository of one application
  may be adopted with `spec.adopt`); Component and Code
  levels; provisioning data stores (a Connector only scaffolds: the files
  it writes may run the store, as postgres's StatefulSet, dynamodb's table or rds's cluster,
  but the operator creates none); monitoring the apps itself, beyond what a
  deploy target's tool reports and the alerts the tools that watch them
  deliver (**Alerts**, [alerts.md](alerts.md)): thopus scrapes no app and
  holds no alert rules.
- **Shared files between layers.** A Connector often needs a line in a file
  the Framework owns, so the Framework gets the Connector list and wires the
  ones it knows. Revisit if that couples them too much.
- **Session credentials.** A client may touch any Session in its project;
  short-lived tokens would fix it.
- **Choices are checked after creation,** so an invalid Container exists
  briefly; a webhook could reject it up front.
- **Trust.** Until the gaps in [The fence](#the-fence) and
  [The CI fence](#the-ci-fence) close, one install is one trust domain.
- **One node assumed.** The factory is meant for a cluster of many nodes
  ([Why Kubernetes](#why-kubernetes)) and was built on a rig of one. What
  still assumes one node: the chart's
  Gitea has no address outside the cluster, so nodes can't pull the images
  it holds (#121); the chart's defaults are the rig's, and an Agent's
  sandboxes can't be placed on nodes (#123); the chart's Gitea is one pod
  on a ReadWriteOnce volume, so its node's loss stops the factory until it
  runs again, on another node only with a network StorageClass (#124: the
  guide's "When a node goes away" says what each part's loss costs, and the
  chart offers a database server for Gitea and replicas for the operator
  and the UI, never more than one Gitea pod);
  no release check runs on more than one node (#125).

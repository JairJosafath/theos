# thopus in Claude Code, with no cluster

This guide works a project from a Claude Code session, on a laptop or as a
cloud session on the web, with no Kubernetes anywhere. The session is the
lead: thopus tells it what is next, Claude Code subagents play the
implementer and the reviewer, and the triager, spec writer and verifier
when the Crew names them, and a person merges. The model files, the
branches, the markers and the labels are the same ones a Crew uses on a
cluster, so the project moves to one unchanged.

[plans/lead-runtime.md](plans/lead-runtime.md) has the design and why; this
page is how to use it.

**Status.** Built and tested at tier 1 on the ports' fake host and GitHub's
fake: the engine, the lead runtime on the Git host, `thopus agents`,
`thopus mcp`, `thopus merge`, `thopus plan`, and `thopus update`, `thopus export` and `thopus
import` ([section 8](#8-a-standards-new-ref-thopus-update) and [9](#9-move-to-a-cluster-and-back)). Not yet walked by a person in a real Claude
Code session, on a laptop or on the web: [What is not tested
yet](#what-is-not-tested-yet) lists what that walk settles.

## 1. Get thopus and its credential

Download `thopus-<os>-<arch>` (Linux or macOS, amd64 or arm64) from the
[releases page](https://github.com/JairJosafath/thopus/releases), check it
against the release's `SHA256SUMS`, and put it on your `PATH`:

```sh
VERSION=X.Y.Z    # a release that has the thopus binary (#318)
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/thopus-linux-amd64"
curl -fsSLO "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/SHA256SUMS"
sha256sum --ignore-missing -c SHA256SUMS
install -m 0755 thopus-linux-amd64 ~/.local/bin/thopus
```

Or build it at a release's tag with Go:

```sh
go install github.com/JairJosafath/thopus/cmd/thopus@v$VERSION
```

A binary built from a checkout with `go build` names no release, so
`thopus init` then needs `-ref`.

The credential is yours: `THOPUS_GIT_TOKEN`, with `THOPUS_GIT_HOST` naming
the one host it is for, else whatever `git credential fill` gives for the
host of the project repository's `origin`. thopus never stores or prints
it, sends it to that host alone, and hands git none: a claim's clone asks
git's own credential helper.

## 2. The project repository and its model

The project repository holds the model; each Container gets a repository
of its own. In a new, empty project repository whose `origin` is on your
Git host:

```sh
thopus init -project shop            # model/model.yaml, model/setup.yaml, model/settings.yaml
```

`model/model.yaml` is the story: write the SoftwareSystem, its Containers,
DataStores and Relationships there, as on a cluster
([design.md](design.md)), or have a session plan it from an idea with
`thopus plan` ([section 7](#7-plan-from-an-idea-thopus-plan)). `model/setup.yaml` has the GitProvider, the
catalog at the release, and two Agents, `implementer` and `reviewer`, on
`claude-code`. At its end is a Crew left as a comment: once the story has
a Container, uncomment it and name the Container.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Crew
metadata:
  name: orders-api
spec:
  containerRef:
    name: orders-api
  implementer:
    name: implementer
  reviewer:
    name: reviewer
  parallel: 1
```

Then:

```sh
thopus scaffold     # each Container's repository, its first commit as an operator renders it
thopus protect      # main takes changes through pull requests that pass the Standard's checks
thopus agents       # CLAUDE.md, AGENTS.md, .claude/agents/thopus-*.md and .mcp.json
thopus status       # what is scaffolded, what this runtime doesn't honour, the losses
git add . && git commit -m "The model and the lead's files" && git push
```

`thopus agents` writes the lead's files for Claude Code (`thopus agents
-harness codex` writes Codex's instead, [harness-authoring.md](harness-authoring.md)): `CLAUDE.md`
imports `AGENTS.md`, the lead's playbook; each Agent a Crew names gets a
subagent in `.claude/agents/thopus-<agent>.md` on its Agent's `model`, with
its role's tools: no role gets `Agent`; the reviewer and the verifier get
no `Edit` or `Write`, and the triager no `Bash` either; an Agent that is
both the implementer and the spec writer keeps both roles' rules in its one
subagent, and any other pair of roles needs two Agents. `.mcp.json` starts
`thopus mcp`. Run it again after a change to the Crews or Agents; `thopus
status` names a file that changed by hand. A claim clones a Task's branch
into `work/<task>`, which ignores itself.

When the Git host answers 401 or 403 for a Container's repository, `status`
prints `<container>: the host refused the credential for <url>` and goes on
to the next one: the token is wrong, expired, or may not read that
repository. A repository the host answers 404 for reads as not scaffolded.

## 3. One Task in Claude Code on a laptop

File an issue on the Container's repository with an "Acceptance criteria"
checklist and label it `status/ready`. Open Claude Code in the project
repository and approve the `thopus` MCP server it asks about. Then ask the
session to work the project: its `AGENTS.md` is the loop.

1. The lead calls `thopus_next`. thopus runs the Crew's tick, which creates
   the branch `task/orders-api-<issue>`, labels the issue
   `status/in-progress` and posts its progress, then the Task's tick, which
   posts the offer. `thopus_next` returns it: the subagent to start,
   `thopus-implementer`, and the work order, word for word.
2. The lead starts the subagent with the work order. The subagent calls
   `thopus_claim` with its own session name, works in `work/<task>`, runs
   the Container's checks, pushes, and calls `thopus_done` with the commit.
3. The lead calls `thopus_next`: thopus opens the pull request and waits for
   its checks; once they pass, it offers the review to `thopus-reviewer`,
   which claims it and gives its verdict with `thopus_done`. Checks the
   runner failed (a job killed for lack of memory) or failed at a commit
   the agent pushed again have their failed jobs run again once the
   commit's CI runs end. With no failed run to run again, a commit pushed
   again has its failure read as it stands, and a runner's failure fails
   the Task `NoCIResult`, at no try, as does a rerun the host refuses.
   An implementer whose turn ends with a `nothing` marker (the issue needs
   no change, and why; no `thopus_*` tool posts one yet) ends the Task
   Merged, `NothingToDo`, as on a cluster: thopus closes the issue with its
   words and how to reopen it. On a branch whose pull request is open, it
   fails the round, as any round that changed nothing.
4. Changes asked for start round 2, the reviewer's words in the
   implementer's next work order. An approval makes `thopus_next` say the
   Task waits for a person, `PersonMerges`. If main moved since the
   change's checks ran, thopus first merges main into the branch and waits
   for the checks on the new head, their time limits counted from that
   merge, each time main moves again.
5. You merge, from your terminal:

   ```sh
   thopus merge -task orders-api-<issue>
   ```

   or on the host's pages. The next `thopus_next` ends the Task Merged and
   closes its issue.

### With a triager, a spec writer and a verifier

A Crew's `triager`, `specWriter`, `specApproval` and `verifier` play in a
session as on a cluster (#337), each through its own subagent:

- **Triage.** With a `triager`, `thopus_next` also starts one Triage Task at
  a time for the lowest issue labelled `status/proposed`, named
  `orders-api-<issue>-triage`. It makes no branch and leaves the label as it
  is; its offer goes to `thopus-<triager>` on `main`, which it reads and
  never writes. The triager ends with `thopus_done`, its summary's last line
  one JSON object, as the operator's triager answers: `{"decision": "ready",
  "spec", "park" or "duplicate", "reason": ..., "criteria": [...],
  "question": ..., "duplicate": <issue>}`. The next `thopus_next` applies
  it as the operator does: a ready issue gets its criteria and
  `status/ready`, a spec `status/needs-spec`, a park `status/needs-human`
  and the question, a duplicate is closed. A done with no decision fails
  the try, said on the issue, which stays proposed, and the next tick tries
  again, three times. To have a decided issue triaged again, label it
  `status/proposed`.
- **A spec.** With a `specWriter`, an issue labelled `status/needs-spec`
  starts a Spec Task, `orders-api-<issue>-spec`: its round writes
  `docs/specs/<issue>.md` alone, and its pull request goes through the
  checks and the reviewer. Then it waits for a person (`specApproval`
  `Person`, the default): an approving review from an account other than
  thopus's own and the sessions', or your merge, approves it. You merge it
  as any approved pull request; thopus copies its criteria into the issue,
  which stays open and is `status/ready`, and the Crew builds it. A request
  for changes on the pull request starts the next round; closing it
  declines the spec (`SpecDeclined`), also when you close it just as thopus
  would merge it. With `Reviewer`, the reviewer's approval is enough,
  and it waits for your merge only.
- **Verify.** With a `verifier`, an approved change goes to `thopus-<verifier>`
  before it waits for your merge: it builds and starts the change at the
  branch's head (`make verify`, else the README), checks each criterion
  against what runs, and pushes nothing. A request for changes starts the
  next round with its evidence. Once you merge, thopus files what the round
  left: the reviewer's follow-ups as `status/proposed` issues, and the
  criteria the reviewer or the verifier accepted as open, as one
  `kind/by-hand` issue for a person, both in the `Later` milestone.

A reviewer or a verifier gives those in its summary's last line, as the
operator's runner reads them: `{"verdict": ..., "summary": ...,
"followUps": [{"title": ..., "criteria": [...]}], "open": [{"criterion":
..., "why": ...}]}`.

`thopus merge` runs only at a terminal, and `thopus mcp` has no merge tool.
It merges only a pull request a session other than its author's approved
on its head, whose checks main requires passed on that head, and which
changes no protected path: thopus holds these itself, on every host.

Each tool is also a command, for a person or a runtime without MCP:
`thopus next`, `thopus claim|heartbeat|release -task T -session S` and
`thopus done -task T -session S (-commit SHA | -verdict approve|changes)
-summary TEXT`.

## 4. The same in a Claude Code cloud session

A cloud session is the same runtime: nothing lives on its machine, so a
session that goes away loses only what it didn't push, and the next one
picks up from the host.

- **The token.** Set `THOPUS_GIT_TOKEN` and `THOPUS_GIT_HOST` in the
  environment, the token as a secret where the environment keeps them,
  never in the repository: thopus reads the variable, and a token the
  session's network adds to requests unseen is no credential thopus can
  name a host for.
- **The binary.** The environment's setup script installs it:

  ```sh
  curl -fsSL -o /usr/local/bin/thopus \
    "https://github.com/JairJosafath/thopus/releases/download/v$VERSION/thopus-linux-amd64"
  chmod 0755 /usr/local/bin/thopus
  ```

- **The repositories.** Add the project repository and every Container
  repository to the session: the subagents clone and push the Containers'.
- **Pushing.** The implementer pushes `task/<task>` branches. Push after
  each green check: work that isn't pushed is gone with the container. A
  session that dies runs out its lease, thopus posts `ended`, and the Task is
  offered again on its branch.

## 5. One lead per project

Run one lead per project. A second lead is safe: the host lets one creation
of a `task/` branch through, so it can't start a Task twice, and the claims
keep two sessions off one turn. Between one lead's list of the Tasks and
its start of one, the other may start one too, so the Crew can run one Task
over its `parallel`.

The lease, its grace and the accounts whose markers count are
`model/settings.yaml`'s `lease` (60m), `grace` (5m) and `claimants` (the
credential's own login). A session renews its claim with
`thopus_heartbeat` when half an hour passes without a thopus call.

## 6. What a session without a cluster loses

`thopus status` prints, for each Crew, what this runtime does not honour of
it and its Agents, and, for the host, what working without a cluster
loses. Nothing is dropped silently.

| Reason word | What it says |
| --- | --- |
| `PersonMerges` | thopus merges nothing: a person merges each approved pull request (`thopus merge`, or the host's pages). A Crew's `approval` rules are not read. |
| `NoSandbox` | no sandbox is made: an Agent's `image`, `resources`, `env`, `credentialsSecretRef` and `timeoutMinutes`, and a Crew's `pauseRuns`, are not read. `image` stays, so the file moves to a cluster unchanged. |
| `NoScheduler` | nothing keeps a clock between commands: a Crew's `schedules`, `tagReleases`, `prepareReleases`, `releaseCadence` and `publishReleases` are not read. |
| `CostUnreported` | no cost or tokens are recorded: a Crew's `taskBudgetUSD` and an Agent's `sessionTokenLimit` are not read. |
| `HarnessNotBuilt` | only `claude-code` has its files written; any other harness gets the work tools over MCP alone. |
| `NoFence` | no NetworkPolicy, ServiceAccount or deadline holds a session: only its runtime's own sandbox. |
| `OwnModelCredential` | each session holds its own model subscription or key. |
| `NoCheckpoint` | a session that dies leaves its commits on its branch; the next claim continues there. |
| `AgentHoldsOwnerCredential` | see below. |
| `ReviewNotEnforced` | no host is asked for a review, and a session's name is its own word. |
| `ChecksByMerge`, `ProtectedPathsByMerge` | on GitHub, the host does not hold the required checks or the protected paths at a merge in its pages; `thopus merge` does. |
| `RulesNotValidated` | the CRDs' create-time rules are checked; the admission policy and the rules that compare an update with the object before it run only when the model reaches a cluster. |

**The credential the sessions hold.** By default the sessions hold your own
credential, so a session can do on the host what that token can: merge any
pull request past the checks, the protected paths and the review, change or
remove the rule itself, and write to every other repository the token
reaches, with no expiry thopus sets. `thopus status` says so. A second
account's token, given to the sessions and named in `claimants`, narrows it.

## 7. Plan from an idea: `thopus plan`

`thopus plan` turns an idea into the model and filed issues, with a Brief's
plan format and its checks and no Brief, no Crew and no cluster. Tell a
session the idea and have it play the designer:

```sh
thopus plan         # round 1: writes plan/model.yaml, the story of model/model.yaml
# the session writes the round in plan/:
#   plan/model.yaml                     the whole story the round leaves
#   plan/choices.md                     one line per choice it made
#   plan/issues/<nn>-<container>.md     front matter (title, labels, after), then the body
#   plan/summary.md                     what the round does, in a sentence or two
thopus plan         # checks the round, writes model/model.yaml, files the issues
thopus scaffold     # makes the repositories of the round's new Containers
thopus plan         # files the issues that waited for them
git add model plan && git commit -m "Round 1" && git push
thopus plan -new    # once every issue is filed: the next round starts
```

The format is the one a Brief's planner writes: *What you write* in [the
planner's guide](../internal/model/planner.md). Where the guide names a
Brief's files, the designer reads `model/setup.yaml` for the catalog and
the Bundles, and the Containers' repositories for their open issues; an
issue's body needs an `## Acceptance criteria` checklist. Run again,
`thopus plan`:

- refuses a plan with every reason the Brief would give it, prints each as
  `refused: <object or file>: <reason>`, and writes and files nothing;
- stops, and files nothing, while `plan/needs-input.md` asks the person
  something;
- merges the plan into `model/model.yaml` object by object: an object the
  plan leaves alone stays as written, comments included; one it changes
  gets only its new `displayName`, `description`, `needs`, `kpis` or
  `checks`, so `adopt`, `license`, `checkCommand`, `deploy` and
  `operations` stay; one it makes is added at the end;
- files the issues blockers first (`after:`), each into its Container's
  repository once that has its first commit, and records each in
  `plan/filed.yaml`, so a second run files none twice;
- prints `plan/releases.yaml` and `plan/parallel.yaml`. Nothing acts on
  them: a release is a tag a person pushes, and how many Tasks a Crew runs
  at once is its `parallel` in `model/setup.yaml`.

With no cluster, the round is checked as a Brief's round that takes a new
prompt, where a session can always play the designer: a `status/design`
issue is allowed for every Container, and every existing Container counts
as released, so `uses:` of one is not checked for a tag. An existing
Container's `checks` stays the person's edit. A new Container goes on the
GitProvider of `model/setup.yaml`; a model with several, which its
Containers split between, is refused.

## 8. A Standard's new ref: `thopus update`

When `model/setup.yaml` pins a Standard at a newer ref, say from a new
thopus release's catalog, bring each Container's files of it there:

```sh
thopus update                         # every Container whose Standard moved
thopus update -container orders-api   # one
```

For each Container on a Standard, thopus reads the ref its files are at from
`main`'s history: the first commit's `Scaffolded-From` trailer, then each
later commit's `Standard-Update: <standard>@<from>..<to>`. It renders the
Standard at both refs and plans the change against `main` with the
operator's own function: a file the repository changed in other lines is
merged, and one it changed in the same lines is left out and shown in the
pull request with the Standard's diff. It pushes the operator's branch,
`standard-update/<standard>-<ref>`, with the operator's commit, and opens
the pull request.

**You merge it** on the host's pages once its checks pass: `thopus merge`
merges Tasks only. The commit ends with the trailers, and so does the pull
request's description, so a merge commit, a rebase, or a squash that keeps
either one reads back, and the next `thopus update` starts from the new ref.
A squash message you rewrite loses them. Then name the ref yourself:

```sh
thopus update -container orders-api -from v1.8.0
```

What a cluster keeps in status and thopus does not:

- A file an update left out is not tracked. Bring in by hand what you want
  of it; the next update plans it again from the ref the history names.
- Nothing is opened when a change of `checks` would leave out a file it
  writes (`ChecksLeftOut`), or would leave a Makefile with no
  `check-light` target (`NoLightCheck`). thopus says which.
- The files render with `model/settings.yaml`'s CI images on both sides,
  and with the Container's `operations` as the model has them now.

## 9. Move to a cluster and back

A project made here is what an operator with the same settings makes, so
a cluster takes it over unchanged, and the other way around. Run one or the
other, never both: a Crew and outside sessions on one Container are two
schedulers on one queue, and only the `status/` labels keep them apart.

**To a cluster on a Gitea or Forgejo it reaches:**

1. Have the sessions release their claims, and stop the lead. A Crew
   starts `status/ready` issues only: label any issue left
   `status/in-progress` as `status/ready` again.
2. On the cluster, make the namespace, named as the project, and in it the
   Secret the GitProvider names, with a site administrator's token.
3. Export the model and apply it:

   ```sh
   thopus export > project.yaml   # what it changed goes to standard error
   kubectl apply -f project.yaml
   ```

`thopus export` prints `model/model.yaml` and `model/setup.yaml` as one
stream, comments kept, with three changes:

- every object is in the project's namespace;
- every Container whose repository has commits gets `adopt: true`, so the
  operator takes it as it is and scaffolds nothing. `adopt` can't change
  once the Container is on the cluster, which is why export sets it;
- every Crew holds every change for a person, `approval: [{require:
  Person}]`, as [adopt.md](adopt.md) starts, and a Container with a
  repository and no Crew gets one on the Agents `implementer` and
  `reviewer`. Loosen it rule by rule once the cluster works.

The operator then adopts each repository: `Ready`, with no commit and no
pull request, where its four flags equal `model/settings.yaml`'s
`operator`; where they differ, the Standard's files arrive as its pull
request, as for any adopted repository. A Container with no repository yet
is scaffolded there. [config/samples/no-cluster-export/webshop.yaml](../config/samples/no-cluster-export/webshop.yaml)
is the webshop's stream. Issues, pull requests and reviews stay where they
are. On GitHub the move waits for #81: a cluster refuses `provider:
github` until then.

**From a cluster:**

1. Pause the Crew, so no Task starts:

   ```sh
   kubectl -n shop patch crew orders-api --type merge -p '{"spec":{"paused":true}}'
   ```

2. Export the project's objects and import them into the project
   repository:

   ```sh
   g=factory.thopus.io   # each kind by its group: deployments alone are another group's
   kubectl -n shop get projects.$g,people.$g,softwaresystems.$g,containers.$g,datastores.$g,\
   relationships.$g,gitproviders.$g,frameworks.$g,standards.$g,computes.$g,deployments.$g,\
   connectors.$g,domains.$g,bundles.$g,agents.$g,crews.$g -o yaml > cluster.yaml
   thopus import -f cluster.yaml     # -force replaces model files already there
   thopus protect                    # main's rule names your account
   ```

3. Label each issue a Task left `status/in-progress` as `status/ready`.

`thopus import` reads a `List` or a stream of objects, all of one namespace,
and writes the story's kinds to `model/model.yaml` and the rest, Crews and
Agents included, to `model/setup.yaml`. It drops what a cluster adds:
`status`, the metadata but the name, labels and annotations, and kubectl's
and thopus's own annotations. It drops a Crew's `paused` and `pauseRuns`:
the lead honours `paused`, and the pause was for the move. Any other kind,
a Task or a Secret, is left out and named. The files are decoded before
they are written, so a model that doesn't read writes nothing.
`model/settings.yaml` stays as it is: set its `operator` to the cluster's
four flags if they differ from the defaults. What stays behind is every
status, and the Tasks.

## What is not tested yet

These are the plan's open items; a person's walk of one Task on a laptop
and one in a cloud session settles them, with the host's pages as the
evidence in [screenshots/](screenshots/):

- that a Claude Code subagent started in the background can call the
  tools the main session's `.mcp.json` registers, and run its own `Bash`
  in `work/<task>`;
- that a Claude Code cloud session may push a `task/` branch, or what the
  person allows for it;
- that the host takes `THOPUS_GIT_TOKEN` from a cloud session's environment
  as it does on a laptop;
- that a real Gitea's and GitHub's squash merge of `thopus update`'s pull
  request keeps its trailers, and a move to a real cluster and back. The
  fake host's squash keeps the description, and envtest adopts a
  repository `thopus scaffold` made on it with no pull request opened.

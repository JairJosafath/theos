# thopus without a cluster

GitHub issue #265, written 2026-11-14. The plan, not the build: every step
below is an issue to file or reshape.

## Goal

One developer or a small team gets what thopus knows (the C4 model, the
pinned templates and Standards, the role guides, and the loop from issue to
branch to pull request to review to merge) inside the agent tool they
already use, on the Git host their code already lives on, with no cluster,
no chart and no operator. What such a project makes is what a cluster with
the same settings makes, so a Crew can take it over later, and a project a
cluster made can be worked without one.

## Read this first

- **For Claude Code, [lead-runtime.md](lead-runtime.md) (#331) replaces
  decisions 4 to 8.** One engine runs the loop for both runtimes, the
  engine (not a session) creates a Task's branch, and Crews and Agents are
  read from `model/setup.yaml`. Its *What this changes* table lists each
  change; the rest of this plan stands.
- **A person merges every pull request unless `merge: rules`.** Step 11
  (#298) built `rules` for Gitea and Forgejo alone, for a person who makes
  three accounts there: with fewer it is refused, `OneIdentity`, and on
  GitHub, `HostHoldsNoPaths` (decision 10; *Step 11 as built*).
- **A claim is written on the issue:** a claim comment, about one renewal comment per half hour of work,
  and a release. A session that dies between its branch and its first comment leaves a lock a person
  clears (`LockWithoutClaim`, decision 8).
- **By default the agents hold the person's own credential.** A session can then do on the host what that
  token can: merge any pull request past the checks, the protected paths and the review, change or remove
  the rule itself, and write to every other repository the token reaches, with no expiry thopus sets.
  `thopus status` says so, and a second account's token narrows it (decision 9).
- Every choice that depends on where a person runs thopus is a setting whose
  default needs no cluster (decision 12).

## The related issues, and where the plan departs from them

| Issue | What becomes of it | The departure, and the decision with its reason |
| --- | --- | --- |
| #266 the lead's strategy | step 2; its guide is step 10 | the bundle lives in the project repository, not in each Container's (3, 5) |
| #267 several sessions | step 3 | the lock is the Task's branch under the operator's name, not an assignment or `task/<issue>-<slug>`; the lease is marker comments never edited, not one edited comment or a push; the label is `status/in-progress`, not `status/claimed` (8) |
| #268 the CLI and MCP server | step 1; `agents` is step 2, claims step 3, `plan` step 5, `mcp` step 6 | the model is three files under `model/` in a project repository, not `.thopus.yaml` (2); ChatGPT is not a listed MCP client (6) |
| #269 any Git provider | step 8; GitLab without a cluster is step 9 | the credential is `THOPUS_GIT_TOKEN` or `git credential fill`, not each host's CLI (9); GitLab as a cluster's host gets an issue of its own (#299, built), and Bitbucket is not planned (11) |
| #270 Containers in one repository | out of scope | it changes the model for the cluster too and needs its own plan |
| #260 an agent outside the cluster | kept | its plan, [external-agents.md](external-agents.md), reuses the markers, lease and work order of steps 2 and 3 |
| #259 subagents per role | kept as filed | step 2 writes role subagents in the project repository and changes none of its files |
| #57 GitHub as a host, #58 more harnesses | kept | no-cluster uses #57's adapter as it is, and only a move to a cluster on GitHub needs #81; #58 is about a sandbox, and shares the rule that `AGENTS.md` is the one guide |

## Decisions, and why

Code is cited as it is on main at fa3c409.

1. **No-cluster mode is a second runtime of the same method, not a second
   product.** The types, templates, labels, branch names, plan format and
   rules in `internal/model` and `internal/scaffold` are the operator's; a
   `thopus` binary runs them where the cluster has reconcilers. Why: two
   sets of rules would drift, and a project must be able to move between
   the two.
2. **The model is the CRDs' manifests in two files, plus one file of
   settings,** in the project repository. `model/model.yaml` is the story:
   the six kinds a plan writes, as whole `factory.thopus.io/v1beta1`
   manifests, fields a plan can't write included (`adopt`, `license`,
   `checkCommand`, `checkContexts`, `deploy`). `model/setup.yaml` is what
   a person makes and no plan may write: the GitProvider, the catalog
   entries and the Bundles. `model/settings.yaml` holds what no CRD does
   (decision 12). Not `.thopus.yaml`, as #268 says: that is a repository's
   identity (`internal/scaffold/identity.go:32`). The manifests are read
   through `api/v1beta1`'s types and get their defaults from the CRD
   schemas, embedded in the binary and applied by the API server's own
   defaulting package: a list kept by hand would drift, and `go list
   -deps` of that package and of `api/v1beta1` lists no client-go and no
   controller-runtime. They are never read by the plan's parser, which is
   strict on a subset and would refuse those fields
   (`internal/model/brief.go:395-407`, `:516-522`). So
   a round is never a copy of `model/model.yaml`: `thopus plan` renders
   `plan/model.yaml` from it and merges an accepted plan back object by
   object, which keeps what a plan can't write. The decoder applies the CRDs'
   create-time rules (OpenAPI patterns, enums, formats, lengths and
   bounds, list types, CEL rules with no old object, object metadata, a
   name once per kind; step 1, #268) to each object as the API server
   reads a create: a field written as null reads as left out, then
   defaults are set and a status subresource's `status` is dropped. A
   cluster does not take every such file as it is: the admission policy,
   the rules that compare an update with the object before it and the
   GitProvider provider enum don't run locally
   (`RulesNotValidated`), and it refuses `provider:
   github` until #81 and `gitlab` until GitLab is its host
   (`api/v1beta1/gitprovider_types.go:27`). The enum is the cluster's word
   that it can host there, so this plan does not widen it.
3. **A project has a project repository, the lead's seat,** named
   `thopus-<project>` unless set. It holds `model/`, the plan rounds and
   the method bundle. Container repositories hold nothing new: each is
   what an operator with the same settings scaffolds, the settings being
   the four flags it renders with (`cmd/main.go:188-249`), kept in
   `model/settings.yaml`. Why: the method's files are the same for every
   Container, and a repository with no extra file needs no change to be
   adopted.
4. **A binary, `cmd/thopus`, with an MCP server in it, over three new
   packages.** `internal/method` is the bundle of decision 5, pure.
   `internal/modelfacts` is the model's API objects as the plain values the
   rules take: the step to `scaffold.Input` and its layers, and a plan's
   objects there and back. It moves out of the Container and Brief
   reconcilers so that the operator and the tool call one function: a
   golden test can compare two outputs, but only one function can't drift.
   A reconciler collects the objects and hands them over; the function
   reads no cluster. `internal/nocluster` is the commands' logic and the
   MCP server, on ports. None imports controller-runtime, client-go or an
   adapter.
5. **The method bundle has one source, split by what varies.** What depends
   on the stack stays the Standard's, in each Container repository:
   `AGENTS.md` and `docs/agents/`. What is the same everywhere is new, in
   `internal/method`: the lead playbook, the roles and their boundaries,
   and a work order per role. `thopus agents` renders it into the project
   repository; nobody keeps a copy by hand. The runner's prompts and a
   Brief's workspace are not reused: they speak to a sandbox run.
6. **Runtimes are first-class by mechanism, not by vendor.**

   | Mechanism | Runtimes | What the project repository gets |
   | --- | --- | --- |
   | Subagents | Claude Code | `AGENTS.md` (the lead playbook), `CLAUDE.md` (one line that imports it), `.claude/agents/<role>.md` per role |
   | An `AGENTS.md` reader | Codex, and any tool that reads `AGENTS.md` | `AGENTS.md`, `roles/<role>.md` |
   | An MCP client | any client that starts a local server over stdio or reaches HTTP on localhost | nothing: `thopus mcp` serves the commands as tools, and the playbook and each work order as tool results, and as prompts where a client shows them |

   `thopus agents` writes both sets of files every time: a team with a
   Claude Code session and a Codex one needs both. From each runtime's
   documentation:
   - Claude Code reads `AGENTS.md` by itself only with no `CLAUDE.md` in
     the working directory or above, so `CLAUDE.md` stays, as an import
     (decision 8 of [harnesses.md](harnesses.md)), and the work order
     names a Container worktree's `AGENTS.md`.
   - It finds project subagents by walking up from the working directory,
     and a subagent may spawn its own: a Standard's lens subagents (#259)
     are found only from a session opened in the Container's worktree, and
     the project's reviewer file lists its tools without `Agent`.
   - Codex reads `AGENTS.md` from the Git root down to the working
     directory. ChatGPT is not listed: OpenAI's developer-mode page names
     a server URL over "SSE and streaming HTTP" and does not say it reaches localhost, and a
     hosted endpoint is out of scope.
7. **A runtime without subagents plays one role per session.** `thopus next`
   hands out one work order for one role; the session does it, says `thopus
   done` and ends. A review is a fresh session, and `next` never offers a
   session the review of a change it built. The session's name is its own
   word (`THOPUS_SESSION`), so this is the method, not a fence.
8. **The Git host is the coordination point, and a claim is three things
   on it.**
   - *The Task's branch is the lock:* a Crew's Task's name,
     `task/<container>-<issue>` (`model.TaskBranch` of
     `model.IssueTaskName`), which `CreateBranch` makes once: it fails on
     a branch that exists (`internal/ports/githost.go:403-405`).
   - *Marker comments are the lease, never edited.* `claim`, `renew` and
     `release` are each a new comment, ordered by the host's creation
     time, then ID: every time compared is the host's stamp, never a
     session's clock. A claim holds from its comment's time for its lease.
     The holder's `renew` before that extends it; a later one counts for
     nothing. Another session's `claim` counts once the lease and a grace
     period are past; the old holder's own needs no grace. Why not one
     edited comment, as #267 offers: an edit moves a stamp after others
     read it, so a slow holder would beat the session that took over.
   - *`status/in-progress` is what people and a Crew read,* not a new
     `status/claimed`: a Crew and a session must read one state.

   Markers count only from the accounts in `claimants`, by default the
   credential's own: anyone may comment on a public repository. Who works
   is one rule over what `thopus claim` finds, in three cases that don't
   overlap:
   - *Another session's counted claim, alive:* taken. The session posts
     nothing and takes another issue.
   - *Counted markers, none alive* (run out, released, or an operator's
     work order nobody claimed yet:
     [external-agents.md](external-agents.md), decision 14): a takeover.
     The session posts a `claim`, reads the issue until its own comment
     shows, and works only if the markers name it, on the branch as it is.
   - *No counted marker:* no comment has a time to compare, so the branch
     decides. With no branch and no `status/in-progress`, the session
     creates the branch: the one the host lets through posts the first
     `claim` and works, the one it refuses takes another issue. With a
     branch or the label, the issue is never taken: it is a claimer's
     first seconds, a session that died in them, a Crew's Task, a claim
     from outside `claimants` or a person's work, and nothing on the host
     tells these apart or ages them. `claim` and `next` refuse it,
     `status` lists it (`LockWithoutClaim`), and a person frees it: they delete the branch and set the label back to `status/ready`.

   So a first claimer need not read back: nobody may take its issue before
   its marker shows, nor while its lease runs. The price: a session that
   dies between its branch and its first comment leaves a lock for a
   person. The lease is 60 minutes, the grace 5; `thopus` renews when a
   call finds under half the lease left, and a role calls `thopus
   heartbeat` after half an hour without one. One git worktree per claim.
9. **The agents' credential decides how far the host's rule binds them.**
   `thopus` reads it from `THOPUS_GIT_TOKEN`, else from `git credential
   fill`, and never stores one. By default the sessions run with the
   person's own, the one that ran `thopus protect`: it can merge past the
   rule, so no rule binds them (`AgentHoldsOwnerCredential`). It also reaches what the token reaches beyond this project, and only the runtime's own sandbox keeps it on the machine. The narrower
   credential is the token of a second account of the person's, with
   write access and no administration: then the host keeps the sessions
   off `main` and off the merge. The AgentAccess port is not used: on
   Gitea it needs a site administrator's token (`gitea_agents.go:207`), on
   GitHub an App.
10. **A person merges. `merge: rules` is refused, `RulesMergeNotBuilt`,
    until step 11 builds it, for Gitea and Forgejo** (built: *Step 11 as
    built*, #298). Why not now:
    `ports.BranchRule` holds checks, protected paths and whether the
    protecting account may push, and cannot ask a host for a review
    (`internal/ports/githost.go:143-152`). The account that may merge is
    the protecting one on Gitea (`gitea_agents.go:69-70`) and an
    administrator on GitHub (`github_host_rules.go:274`), and no rule
    binds it: `ForceMergePullRequest` passes the rule on both. A person
    merges with `thopus merge` from their terminal, or in the host's pages.
    On GitHub nothing checks for them there: checks and paths are held by
    the adapter's merge (`github_host_pulls.go:228-240`). `thopus merge`
    calls that merge, and first refuses a pull request with no approving
    verdict on its head from a session other than its author's; a verdict
    is a marker, counted under `claimants`. `thopus
    mcp` has no merge tool and `thopus merge` refuses away from a terminal:
    a speed bump for an agent, not a fence. Why a person first: where the
    platform can't tell the agent from its owner it enforces no review,
    and thopus's quality rests on what is enforced.

    Step 11 makes `rules` real: `BranchRule` gains required approvals and
    the accounts that may merge, and Gitea's adapter sets them beside the
    checks and paths its host already holds at the merge. The lead's
    `thopus merge` then merges what the rule passes; a person still merges
    what touches a protected path, a Standard's update and an adoption.
    - *Three accounts.* Both hosts refuse an approval by a pull request's
      author, and no rule binds the protecting account. So `rules` needs
      the person's account, one that opens and merges pull requests, and
      one that reviews. `model/settings.yaml` names the last two; they are
      the person's own to make, and thopus holds no account for anyone.
      With fewer, `rules` is refused, `OneIdentity`.
    - *Not GitHub.* No branch ruleset there holds protected paths
      (`github_host_rules.go:39-42`; GitHub's documentation gives path
      rules to push rulesets, for a private or internal repository), so an
      account the ruleset lets merge could merge a changed workflow
      without `thopus merge`. `rules` stays refused there,
      `HostHoldsNoPaths`.
11. **Hosts: Gitea and Forgejo, and GitHub, now; GitLab without a cluster
    next; Bitbucket not.** The first two have adapters that pass the
    contracts; GitLab is a new adapter for the subset below (step 9).
    GitLab as a cluster's host leaves #269 for an issue of its own: a
    cluster's host must pass every port's contract, which took #57 nine
    steps that are not all done, and #269 itself puts it "after #57
    lands". It is built (#299, below), so a GitLab project moves to a
    cluster in place. Bitbucket waits for someone who needs it. The host is never
    guessed: `thopus init` reads `github.com` and `gitlab.com` from the
    remote, asks for any other, and always writes `provider`.
12. **What can be configured is configured, in the model where a field
    exists** (AGENTS.md). The provider, its URL and owner, the registries
    and the npm scope are the GitProvider's fields, with today's defaults;
    templates are catalog entries at pinned refs, and any entry may name
    another URL. `model/settings.yaml` holds the rest, each with a default
    that needs no cluster: the project repository's name; `lease`, `grace`
    and `claimants`; `merge` (`person`) and, for `rules`, the two agent
    accounts; and the operator's four flags.

**What no-cluster needs of a host** is a subset of the ports, a named
contract, `contract.NoCluster`: repositories and the first commit, files,
branches, the branch rule, pull requests with their files, merges and
statuses (GitHost); labels, issues, dependencies and comments (Issues);
and three things the ports lack today (`internal/ports/issues.go:106`): an
issue's comments listed with each one's ID, author and creation time, the
comment back from a write, and the credential's own login, which Gitea's
rule names and a token alone does not carry (`gitea_agents.go:70`). Not needed: editing a comment,
AgentAccess, CI runs and runners, the Registry, Events, tags and releases.

## What no-cluster mode loses, and how each loss is said

Each loss has a reason word. `thopus status` prints the ones that apply, the
lead playbook opens with them, the guide has this table, and every pull
request a session opens ends with a line naming them.

| The cluster gives | Without it | Said as |
| --- | --- | --- |
| The fence: a NetworkPolicy, a pod with no ServiceAccount token, a deadline | the runtime's own sandbox and permissions, whatever they are; thopus adds none | `NoFence` |
| The model proxy: no model credential in a sandbox | the runtime holds its own subscription or key | `OwnModelCredential` |
| Checkpoints, resume and pause | a session that dies leaves its commits on the branch; the next claim continues there | `NoCheckpoint` |
| Recorded cost and tokens, the metrics, Scorers and Benchmarks | nothing is recorded; the record of the work is the host's: the issue, the pull request, its reviews | `CostUnreported` |
| The operator's merge | a person merges, with `thopus merge` or in the host's pages | `PersonMerges` |
| A credential per agent that writes one repository, expires, and can neither push to `main` nor merge | the person's own, unless a second account's is given (decision 9): it merges past the rule, can change or remove the rule, and reaches every repository its token does | `AgentHoldsOwnerCredential` |
| A review no merge skips | no host is asked for one; `thopus merge` wants a verdict from another session, and a session's name is its own word | `ReviewNotEnforced` |
| Required checks and protected paths on GitHub, held by the operator's merge | held by `thopus merge`; by the person's eye in the host's pages | `ChecksByMerge`, `ProtectedPathsByMerge` |
| The admission policy, the rules that compare an update with the object before it, the GitProvider provider enum | a strict decode, the CRDs' defaults and create-time rules (step 1, #268) and `internal/model`'s checks (`model.HostCI` checks the provider); these three run when the model reaches a cluster | `RulesNotValidated` |

**What the Git host still holds,** for an account its rule binds: `main`
takes no push, and a change arrives as a pull request. On Gitea and Forgejo
the host also refuses a merge with a red check or a changed protected
path; on GitHub those two are `thopus merge`'s. The protecting account can
merge past both on either host.

## One source of truth with the cluster

`thopus export` prints the two model files as one stream, with `adopt: true`
on every Container that has a repository (`adopt` is immutable) and a Crew
that holds every change for a person, as [adopt.md](../adopt.md)'s model
does. `thopus import` reads a model exported with `kubectl get -o yaml` and
writes the project repository.

| The move | What the person does | What stays behind |
| --- | --- | --- |
| To a cluster, in place on a Gitea or Forgejo it reaches | has the sessions release their claims (a Crew starts `status/ready` issues only); makes the Secret the GitProvider names, with a site administrator's token, and the Agents; applies the stream | nothing: issues, pull requests and reviews stay. The repositories need no commit where the cluster's four flags equal `model/settings.yaml`; where they differ, the Standard arrives as the operator's pull request, as for any adopted repository |
| To a cluster, onto the chart's own Gitea | follows adopt.md from its step 3 and pushes each history | issues, pull requests, reviews and claims; open issues are filed again or finished first |
| From a cluster | pauses the Crew, runs `thopus import`, then `thopus protect` so the rule names their account, and labels what a Task left `status/in-progress` as `status/ready` | the Crew, the Agents and every status |

On GitHub in place the move to a cluster waits for #81; on GitLab it is
built (#299): `provider: gitlab`, and the Container adopts its project. **Not both at once:** a Crew and outside
sessions on one Container would be two schedulers on one queue. A person
keeps them apart, and the label is all that checks it: a Crew starts only
`status/ready` issues, and a session never takes a `status/in-progress`
issue without a counted marker. Between a session's lock and its label
there is a moment a Crew sees neither. An outside agent joins a Crew
through #260.

## Steps

Each is an issue; "tier" is AGENTS.md's. No step needs Kind or `make e2e`.

| Step | Issue | Needs | Tests it brings |
| --- | --- | --- | --- |
| 1. `cmd/thopus`: `init`, `scaffold`, `protect`, `status` | #268, reshaped | | tier 1: `modelfacts` gives the webshop sample's tree and branch rule, and the reconciler's envtest specs pass on it (tier 4); a model that leaves a defaulted field out renders the tree of one that spells it; an unknown field and an unknown `provider` are refused; with a token alone the rule names the token's account; a second `scaffold` pushes nothing; a test like `taskfacts`'s `TestImports` keeps controller-runtime and client-go out |
| 2. The method bundle and `thopus agents` | #266, reshaped | 1 | tier 1: both sets of files render every role and the playbook; the reviewer's subagent file lists no `Agent` tool and its verdict is never delegated; an implementer never merges; every work order names the Container's `AGENTS.md`; every reason word of the loss table is in the playbook |
| 3. Claims: `next`, `claim`, `heartbeat`, `release`, `done` | #267, reshaped | 1 | tier 1: `model`'s claim table has a row for each sentence of decision 8's lease and each case of its rule, a refused `claim` posting nothing; on the fake and `githubtest`, of two claims of a free issue one `CreateBranch` goes through, and the comment contract holds; tier 3: the same on Gitea |
| 4. `review` and `merge` by a person | new: "A person merges without the operator" | 2, 3 | tier 1: `model`'s merge table (no verdict, the author's own session's, one on an older head and one from outside `claimants` are refused; `rules` read `RulesMergeNotBuilt` until #298); `merge` away from a terminal is refused; on the fake and `githubtest`, a pull request merged, one with a red check and one that touches a protected path refused; tier 3 on Gitea |
| 5. `thopus plan` | new: "Plan from an idea without a Brief" | 1 | tier 1: a refused plan files nothing and prints `CheckPlan`'s refusals; an applied one writes `model/model.yaml`, keeps `adopt`, `license`, `checkCommand` and `deploy`, and files its issues in `FilingOrder`; a model that carries those fields still plans; tier 4: the Brief's envtest specs pass on the moved mappings |
| 6. `thopus mcp` | new: "The local tool as an MCP server" | 2 to 5 | tier 1: an in-process client lists and calls every tool on the ports' fake, over stdio and over HTTP on localhost; there is no merge tool; the playbook and a work order come back as tool results; every result fences issue text and none carries the credential |
| 7. `update`, `export`, `import` | new: "Move a project to a cluster and back" | 1 | tier 1: `update` plans what the operator's update plans for the same trees; `export` puts `adopt: true` on every Container that has a repository; tier 2: an exported Gitea project under `config/samples/` passes `make validate-yaml`; tier 4: envtest adopts a repository the tool scaffolded on the fake host, with no pull request opened, and `thopus scaffold` pushes, for each of the webshop sample's Containers, the tree, first-commit message and rule on main the Container reconciler does on a fake of its own (#317) |
| 8. Hosts: detection and `contract.NoCluster` | #269, reshaped | 1, 3, 4 | tier 1: the remote's host is read or asked for, never guessed; a `github.com` or `gitlab.com` address under another `provider` is refused; the ports' fake and `githubtest` pass `contract.NoCluster`; no catalog entry `init` writes ends in `UnsupportedCIError`; tier 3: Gitea passes the contract in `make test-gitea` |
| 9. GitLab without a cluster | #296, built (#388) | 8 | tier 1: a GitLab adapter passes `contract.NoCluster` on a fake GitLab; `model.CI`'s new row has its table test; a GitLab Container renders with its Standard's new CI file; tier 2: `make validate-yaml` with the new pins |
| 10. The guide, `docs/no-cluster.md` | new | 2 to 4, 6, 8 | `make doc-links`; a person walks one Task in Claude Code and one in a single-role runtime, with the host's pages as evidence |
| 11. The host's rules merge | #298, built (#378) | 4 | tier 1: the GitHost contract's new subtests on the fake (no merge without another account's approval; with it the authoring account merges, and can neither push to `main` nor merge a changed protected path), and `githubtest` refuses the rule; `model`'s merge table gains `rules`, `OneIdentity` and `HostHoldsNoPaths`; tier 3 on Gitea; tier 4: the operator's own merge is unchanged |

**Step 5 as built** (`internal/modelfacts/story.go`, `internal/nocluster/plan.go`,
`planmerge.go`, #293). Choices the plan left open:
- One command, `thopus plan`, whose step is read from `plan/`: with no
  `plan/model.yaml` it starts a round and writes it from
  `model.RenderWorkspaceModel`; with one it checks and applies the round.
  `thopus plan -new` starts the next round only once the plan is in
  `model/model.yaml` and every issue is filed, and removes the round's
  files (the person's Git history keeps them). A round's files left with
  no `plan/model.yaml` start no round. The round's files are a Brief's, at
  the same paths, so `model.ParsePlan` reads them as they are.
- A round has a number, kept in `plan/filed.yaml` with the issues it
  filed (owner/name, number, title, URL), written after each one. Its
  issues carry `model.IssueMarker` with the Project's name and that
  number, so an issue filed by a run that stopped before recording it is
  found among the open ones; a closed one is found by the record. Filing
  twice files once.
- `model/model.yaml` is merged document by document (`MergePlan`): a
  document the plan leaves alone is kept byte for byte; for one it
  changes, `modelfacts.CopyStoryText` runs on the decoded object and only
  the spec fields that differ are written into the document's YAML, which
  keeps its other fields and comments; a created object is
  `modelfacts.StoryObject`'s, appended with the fields it sets in the API
  type's order. The merged file is decoded again and must hold the plan
  (`PlanDiff` empty) before it is written.
- An issue is filed into its Container's repository once that has a first
  commit; until then it waits, as a Brief's waits for its Container to be
  Ready, and so does every issue after it. thopus plan does not scaffold:
  `thopus scaffold` does, and the next `thopus plan` files the rest. Labels,
  the body with its "Builds on" lines, the dependencies and readying are
  the Brief's (`modelfacts.PlanIssueLabels`, `model.BriefIssueBodyFor`).
  No milestone is made, and a `uses:` issue is filed with no version in
  it: the tool reads no release.
- New Containers go on the setup file's one GitProvider, or on the one
  every Container names; several the Containers split between are
  refused.
- Also moved: the catalog and Bundles as the rules take them
  (`modelfacts.Catalog`, `Bundles`), the factory's issue labels
  (`IssueLabels`) and a plan's (`PlanIssueLabels`); the reconcilers'
  names forward to them.
- Not here: `plan/model.yaml`'s rendering keeps the Brief's 4-space
  indent; the playbook does not name `thopus plan` and `thopus mcp` has no
  plan tool, so a session is told to run it, as the guide says; the
  designer reads the planner's guide, whose Brief-only files it does not
  get. Evidence: [no-cluster-plan-293.txt](../screenshots/no-cluster-plan-293.txt).

**Step 7 as built** (`internal/scaffold/standardplan.go`,
`standardhistory.go`, `internal/nocluster/update.go`, `export.go`,
`import.go`, #295). Choices the plan left open:
- *The ref reads back, once it is settled.* Checked first: the
  operator's update commit ends with `Standard-Update:
  <standard>@<from>..<to>` (and `Checks: <from>..<to>` when the checks
  change), and its own squash merge keeps that message, but
  `scaffold.ParseCommitMessage` read none of it, and a person's squash on
  the host's pages writes a message thopus doesn't choose. Settled:
  `scaffold.StandardAt` reads the version from `main`'s messages, oldest
  first: the scaffold's `Scaffolded-From` and `Checks`, then each
  `Standard-Update` and `Standard-Adoption` for the Standard, on any line,
  a squash list's `* ` left off; a `Standard-Take` moves nothing. The
  trailers are written by one function, `scaffold.UpdateTrailers`, which
  ends the commit and also the description of the pull request `thopus
  update` opens, so a merge commit, a rebase, or a squash that keeps the
  commit's message or the description (Gitea's default) reads back. A
  squash message a person rewrites does not: `thopus update -container C
  -from REF` names the ref then. The newest 1000 commits are read.
- *One function plans both.* The operator's renders and plan moved to
  `scaffold.RenderStandardUpdate` and `StandardRenders.Plan` (with
  `ChecksLeftOut` and `NoLightCheck`) and `.LeftOut`; the reconciler
  calls them, and `thopus update` calls them with what the history
  records: the scaffold's Connectors and Domains, `.thopus.yaml`'s
  license, the Framework's paths at its scaffolded ref, the settings' CI
  images on both sides, the model's `operations`. Not tracked without
  status: the files behind; each update plans them from the ref the
  history names. The branch, commit message and title are the operator's;
  the description is `model.PersonStandardUpdateBody`, which names no
  take or keep command and says a person merges.
- *Export.* Both files' documents, comments kept, each given the
  Project's namespace; `adopt: true` on a Container whose repository has
  a commit (History's first), never set back; every Crew's `approval`
  replaced by `require: Person`, and `specApproval: Person` where it has
  a spec writer; a Crew for each scaffolded Container with none, on
  init's `implementer` and `reviewer`, said when the setup lacks them. A
  document of comments alone is left out. The stream goes to standard
  output and what changed to standard error.
- *Import.* A `List` or a stream, one namespace, the Project in it; the
  story's kinds to `model/model.yaml`, the setup's, Crews and Agents
  included (the lead runtime reads them there, #331), to
  `model/setup.yaml`, by kind then name. Kept of metadata: the name, the
  labels and the annotations but kubectl's and `factory.thopus.io/`'s.
  Dropped: `status`, a Crew's `paused` and `pauseRuns`. Other kinds are
  named and left out. The files are decoded with the project's
  `model/settings.yaml` before anything is written, and `thopus import`
  replaces existing files only with `-force`.
- Tier 2's sample, `config/samples/no-cluster-export/webshop.yaml`, is
  `TestExportSample295`'s output (`-update` writes it), so
  `make validate-yaml` checks what export prints.
- Not here: a GitHub sample, which waits for #81. Found on the way and
  left for an issue of its own: `thopus scaffold` and `thopus status` read
  a repository with more than its first commit as one thopus didn't make
  (they ask `model.ScaffoldHistory`, the operator's rule before its first
  scaffold), so after a merge the first refuses that Container. Evidence: [no-cluster-move-295.txt](../screenshots/no-cluster-move-295.txt).
- Fixed since: `thopus scaffold`, `status` and `update` read main's history
  as #295 does (`readMain`: up to 1000 commits) and find the Container's
  scaffold commit by its trailers (`scaffold.ScaffoldCommit`), not by
  being the newest; `model.ScaffoldedHistory` reads a history holding it
  as scaffolded however many commits followed. The operator keeps
  `model.ScaffoldHistory`: it reads the history only until its status
  records the scaffold. The trailers find the commit, not the log's last
  entry, because a log lists a merged branch's commits after the first
  commit. A repository with more than 1000 commits on main, its scaffold
  older than all of them, reads as one thopus didn't make. `thopus lead`,
  `plan` and `export` ask only whether main has a commit, which a merge
  doesn't change. Tests: `TestScaffoldAfterAMerge`,
  `TestScaffoldedHistoryAfterAMerge`, `TestScaffoldCommitAfterAMerge`.

**Step 8 as built** (`internal/model/githosts.go`,
`internal/ports/contract/nocluster.go`, `internal/nocluster/init.go`,
#269). Choices the plan left open:
- *The addresses that name a provider* are a table in `internal/model`
  (`AddressProvider`): `github.com` is `github` and `gitlab.com` is
  `gitlab`, by the host's name in lower case with its port left out, so
  `https://GitHub.COM:443` reads as GitHub and `gist.github.com` or
  `github.example.com` do not. Every other address is asked for (or
  named with `-provider`), never guessed: a GitHub Enterprise Server, a
  self-managed GitLab, a Forgejo look alike from outside.
  `model.CheckAddressProvider` refuses another provider under either
  address, and `gitlab.com` under `gitlab` while the factory knows no
  GitLab CI (step 9, #296), saying so instead of asking. `thopus init`
  and `Decode` both ask it, so a hand-edited `model/setup.yaml` that puts
  `github.com` under another provider is refused before any request.
- *`contract.NoCluster`* runs, by name, the subtests of the GitHost,
  Issues and IssueComments suites that the binary and the lead runtime
  call, and adds one of its own: of four creations of a claim's branch at
  once exactly one goes through, the branch at the commit it was created
  from. It honours no `Cannot`: a host that cannot run one of them cannot
  hold a project without a cluster. Left out, as no-cluster calls none of
  them: pushing the default branch, tags, updating a pull request, a
  merge past the rule, releases, the source at a tag and milestones. A
  name the suites lose fails the contract (`only`), so a renamed subtest
  is not dropped in silence. The file is product-neutral and in
  `TestProductNeutral`'s list. The ports' fake, `githubtest` (the GitHub
  adapter's `Host` now states `ports.IssueComments`, which it already
  served) and Gitea in `make test-gitea` pass it.
- *Catalog entries without the host's CI.* Every entry `init` writes
  passes `scaffold.CheckCI` on every host the factory knows, the rule the
  scaffold itself applies, exported for the test
  (`TestInitWritesNoEntryWithoutTheHostsCI269`, reading this checkout's
  chart and templates). Built first as `init` leaving out an entry whose
  template kept other systems' CI files only; #300 merged first and gave
  the four such entries GitHub Actions' files, with a test that builds
  every combo on every CI system, so the filter could no longer fire on the
  chart's catalog and was dropped rather than cost every `init` a second
  clone of the thopus repository.
- Not here: GitLab (#296 without a cluster, #299 for a cluster),
  Bitbucket (decision 11), and the guide's page per host (step 10).
  Evidence: [no-cluster-hosts-269.txt](../screenshots/no-cluster-hosts-269.txt).

**Step 9 as built** (`internal/adapters/gitlab/gitlab_host*.go`,
`internal/adapters/gitlab/gitlabtest/host*.go`, `internal/model/ci.go`,
`internal/scaffold/scaffold.go`, the templates' `.thopus/ci/gitlabCI/`, #296).
Choices the plan left open:
- *The adapter* is `gitlab.Client.Host` beside the deploy target's
  GitLab client, and serves GitHost, Issues and IssueComments. The
  instance is the GitProvider's `url` (gitlab.com when empty, any address
  and a path under it otherwise, `model.GitLabHostsOf`, the deploy target's
  own rule); the owner is a group, a subgroup or the token's user. Files and
  branches go over Git as on GitHub (`internal/adapters/git`, user `oauth2`
  with the token), the rest through `/api/v4` with the token as a bearer.
  Pull requests are merge requests, numbered by their iid; issues by
  theirs. `thopus` builds it for `provider: gitlab` (`cmd/thopus`, behind the
  same redirect rule as GitHub's, `TestRedirectToAnotherHost268`).
  What no project without a cluster calls answered an error naming #299
  (accounts' access, `CommitTree`, releases and the source at a tag); #299
  serves them.
- *Merges.* `EnsureRepository` makes the project private and empty, with
  squash always on, merge method `merge` and the source branch removed on
  merge, so a branch behind main merges without a rebase, as GitHub's
  squash does; main's new head is the merge commit (`MergeCommit`). A merge
  passes the head it was decided on (`sha`), which GitLab refuses once the
  branch moved.
- *The rule.* A protected branch nobody pushes to (maintainers when the
  rule lets the operator push), maintainers merge, no force push; a rule
  with checks also turns on "pipelines must succeed". GitLab's free tier
  holds no paths at a merge and lets no other account merge, so a rule with
  mergers or approvals is refused, `ErrRuleNotHeld`, and `merge: rules` is
  `HostHoldsNoPaths` on GitLab as on GitHub (`model.noRulesHosts`).
  `thopus merge` holds the checks and paths of a person's merge
  (`DecidePersonMerge`), and `thopus status` names
  `ProtectedPathsByMerge` on GitLab but not `ChecksByMerge`, since GitLab
  holds the pipeline at a merge in its pages. The rule's file,
  `gitlab_host_rules.go`, joins factory-self's `protectedPaths`, as
  GitHub's did (#298).
- *Free tier only.* Two things GitLab sells are done as GitHub's adapter
  does them: an exclusive scoped label is a description ending in
  "(one per issue)", and a dependency is a marker at the end of the
  issue's description, `<!-- thopus:blocked-by group/project#3 -->`, which
  GitLab renders as nothing; the adapter reads the markers off every issue
  it returns, keeps them through `EditIssueBody`, and `CloseIssue` refuses
  an issue one of whose dependencies is open, `ErrOpenDependencies`.
  GitLab's own "blocks" links are a paid tier's, so a project on the free
  tier would have none.
- *GitLab CI.* `model.CI`'s row `gitlabCI`: contexts `check*` (GitLab
  reports each job under its name), protected paths `.gitlab/` and
  `.gitlab-ci.yml`. GitLab reads one file, which two templates of one
  Container (a Standard and k8s-manifests, say) can't both write, so the
  row names it as its `Entry` and the scaffold writes it, a layer that
  writes it conflicting with the operator: a pipeline per merge request and
  per push to a branch with none open or of a tag, taking in
  `.gitlab/workflows/*.yaml`, where each template keeps its workflow. The
  Standards' guides say `{{ .CI.Dir }}workflows/check.yaml` and that holds
  on GitLab too; their pull request template is now
  `{{ .CI.PullRequestTemplate }}`, GitLab's default merge request template
  there and what it was elsewhere. A job may not be named `image` (a
  top-level `image` is GitLab's default image), so the image job is
  `build-image`. Without a cluster no operator pushes an image, so on
  GitLab the job pushes it to the project's own registry
  (`$CI_REGISTRY_IMAGE:<tag>`) and an operator's release names
  `$CI_REGISTRY_IMAGE@<digest>`; #299 left the push in the job.
  Release files go to the generic package registry and are linked from the
  tag's release. The pins: aws-standard v1.27.0, factory-self v1.2.0,
  gitea-release v1.11.0, go-standard and go-operator-standard v1.9.0,
  hello-html v1.3.0, hello-standard v1.4.0, k8s-manifests v1.11.0,
  python-standard v1.12.0, ts-standard v1.12.0. What every template renders
  for Gitea Actions and GitHub Actions is unchanged but aws-standard's
  `SOURCES.md`, which names the new Standards' versions.
- *`gitlab.com`* reads as GitLab in `thopus init` now, and
  `model.CheckAddressProvider` no longer refuses it.
- Tests (tier 1): `TestNoClusterContract296` runs `contract.NoCluster` on
  the fake GitLab (`gitlabtest.Host`: git-http-backend for Git, the REST
  calls GitLab documents, real squash merges), at an instance's root and
  under `/gitlab`; `TestIssuesContract296` the whole Issues and
  IssueComments contracts; `TestProtectBranchHoldsWhatGitLabCan296`,
  `TestDependenciesOutliveAnEditedBody296`, `TestHostAddress296`;
  `TestHostCI`'s GitLab row; `TestGitLabContainersTakeInEveryWorkflow296`,
  `TestGitLabReleaseNamesTheImageItPushed296`,
  `TestCatalogPinsCarryTheirGitLabCI296`, and #300's
  `TestEveryComboBuildsOnEveryCISystem300` and
  `TestStandardsRenderForEveryCISystem` on the new row. Tier 2: `make
  validate-yaml` with the new pins. Not tested before release: a real
  GitLab, its pipelines and its job token's reach to the release and
  package APIs, #369 under #361. Evidence:
  [no-cluster-gitlab-296.txt](../screenshots/no-cluster-gitlab-296.txt).

**Step 11 as built** (`internal/ports/githost.go`, `internal/adapters/gitea/gitea_agents.go`,
`internal/adapters/github/github_host_rules.go`, `internal/model/person_merge.go`,
`internal/nocluster/commands.go`, `lead.go`, `merge.go`, #298). Choices the plan left open:
- *The rule.* `ports.BranchRule` gained `RequiredApprovals`, `Approvers`
  and `Mergers`. Gitea's adapter sends them as `required_approvals`, the
  approvals allowlist (on when `Approvers` names any), the merge allowlist
  (the protecting account and `Mergers`) and `dismiss_stale_approvals`
  (on with any required approval, so an approval of an older head counts
  for nothing), beside the checks and protected file patterns it sent
  already. The operator's rule names none of them, so its protection
  (`internal/controller/protection.go`, unchanged) and merge are as before.
- *GitHub refuses, in the adapter.* Its `ProtectBranch` returns the new
  `ports.ErrRuleNotHeld` for a rule with mergers or approvals and changes
  nothing; `thopus protect` says it as `HostHoldsNoPaths`. The model names
  GitHub as the host that holds no paths, not Gitea as the one that does
  (`internal/model` may not name Gitea), so a future host passes the model
  and is stopped by its adapter until it holds the rule.
- *Settings.* `model/settings.yaml` takes `mergeAccount` and
  `reviewAccount`, logins of the person's own making. `thopus protect`
  under `rules` refuses unless they are named and differ from each other
  and from the protecting account (`OneIdentity`), and puts one required
  approval by `reviewAccount` and `mergeAccount` as the merger into the
  rule. Gitea leaves an account without write access out of an allowlist
  without a word, so `protect` says each needs write access; giving it is
  the person's (or #306's ports'), not this step's.
- *Who approves, who merges.* A reviewer's `done -verdict approve` under
  `rules` first approves the pull request's head on the host as the
  session's account, the reviewing one; a refused approval fails `done`
  and posts no marker, so the verdict and the host's review never
  disagree. `thopus merge` under `rules` runs away from a terminal too: the
  lead runs it as the merging account. It still wants a counted verdict,
  green checks and no protected path, as for a person, and calls the
  host's ordinary merge, never a forced one, so the host holds the
  approval, the checks and the paths besides. What touches a protected
  path stays a person's.
- *Status.* Under `rules` on a host that holds it, `thopus status` drops
  the losses `PersonMerges` and `ReviewNotEnforced` and says who merges
  once whom approved; on GitHub it prints `HostHoldsNoPaths` instead. The
  Crew note `PersonMerges` (the runtime itself merges nothing) and the
  playbook's loss list are unchanged.
- *The fake host* now knows who acts: a pull request's author, a review's
  user and the protecting account are the credential's login. An account
  the rule binds (a known one other than the protecting one) can't push to
  `main`, can't force a merge, and merges only as a merger, with the
  approvals and the required checks; the protecting account's merges are
  as before.
- *Read first, and found:* on Gitea 1.27.3 (`make test-gitea`) an
  allowlisted account with write access and no administration is refused
  a merge with too few approvals, with a red required check, and of a
  changed protected file, forced or not, and its push to `main`; and it
  merges once another account approved. Each refusal's message is in the
  evidence. Not read: what a hosted Gitea's or Forgejo's terms say of one
  person holding three accounts; codeberg.org and about.gitea.com were not
  reachable from the session that built this, so it is a manual check,
  #377 under #361. Evidence: [rules-merge-298.txt](../screenshots/rules-merge-298.txt).

**CI files for the catalog entries that shipped Gitea's alone, as built**
(#300; `templates/*/.thopus/ci/githubActions/`,
`internal/scaffold/ci_catalog_test.go`). `hello-html` v1.2.0,
`k8s-manifests` v1.10.0, `gitea-release` v1.10.0 and `factory-self`
v1.1.0 keep GitHub Actions' files beside Gitea's, and what they render for
Gitea Actions is byte for byte what it was (every combo of
`templateCombos`, compared with main's). Choices the issue left open:
- *The image and the release go where Gitea's go: the tag's release.* On
  GitHub the operator already pushes a release's `*.oci.tar` to GHCR (or
  an Enterprise Server's `containers.<host>`), and the design leaves the
  link to the repository to whatever builds the image. So the GitHub
  workflows build the same OCI archive and attach it to the tag's GitHub
  release; nothing pushes to a registry from CI, and without a cluster the
  archive waits on the release for a person. The image carries
  `org.opencontainers.image.source` (a label and an index annotation).
- *The runner's Docker builds the image.* GitHub's runners have Docker with
  buildx, and a builder of the job's own (`docker-container` driver) gives
  BuildKit's multi-platform OCI export, SBOM and provenance with the same
  pinned scanner as the Gitea runner's rootless BuildKit. No third-party
  action: only `actions/checkout`, pinned to the commit the Standards use.
  The image job runs on `THOPUS_CI_RUNS_ON` or `ubuntu-latest`, outside a
  toolchain image; the check and release jobs run in the toolchain image
  of #263, `base` for `hello-html` and `go` for the rest.
- *The release API, not `gh`.* The Go toolchain image has curl and jq and
  no `gh`, and the release's own `upload_url` works on github.com and an
  Enterprise Server alike, so the jobs speak the API as the Gitea ones do.
- *An operator's release asks the registry for the tag with a bearer token
  the job's token gets.* GHCR answers alike for an image that is not there
  and one the token may not read (not linked yet), so 401, 403 and 404 name
  the digest just built; 200 names the held one (#1583), anything else
  fails. Were the tag another image's, the operator's push reports
  `TagTaken`.
- *`gitea-release` keeps its name* on GitHub: renaming a catalog entry
  would break every pin of it. `RELEASING.md` and k8s-manifests'
  `deploy/k8s/README.md` name `{{ .CI.Dir }}`, the host and its runners.
- *factory-self renders for GitHub too*, reversing github-host.md's "keeps
  one system": `thopus init` writes the chart's catalog, which lists it, so a
  Container that picks it on GitHub would end in `UnsupportedCIError`. The
  factory's own home on GitHub still adopts its repository and names its
  own workflows' checks.
- Tests (tier 1): `TestEveryComboBuildsOnEveryCISystem300` builds every
  combo on every CI system `model.CINames` knows, so when GitLab CI joins
  (#296) the test asks every entry that keeps CI files for GitLab's;
  `TestCatalogEntriesShipGitHubActions300` per entry;
  `TestGitHubReleaseFindsTheOwnersPackages300`;
  `TestCatalogPinsCarryTheirGitHubActions300` for the bumps; factory-self
  joined `standardsWithCI`. Tier 2: `make validate-yaml` with the chart's
  new pins. Not tested before release: a run on GitHub's runners, #375
  under #361. Evidence: [300-github-ci.txt](../screenshots/300-github-ci.txt).

**#299, as built** (`internal/adapters/gitlab/gitlab_host_*.go`,
`internal/adapters/gitlab/gitlabtest/host_cluster.go`, `cmd/main.go`,
`api/v1beta1/gitprovider_types.go`, the chart's `gitproviders.yaml`,
#299). GitLab as a cluster's Git host: the adapter #296 built for a project
without a cluster serves every port now, and `provider: gitlab` picks it.
Choices the issue left open:
- *One adapter.* `gitlab.Client.Host` serves both modes; `Client.Provider`
  is what `cmd/main.go` builds for a GitProvider whose `spec.provider` is
  `gitlab` (`gitClient.Provider` picks by `ports.Config.Kind`). The
  controllers learned nothing: they already passed the kind.
- *The operator's token* is of a maintainer of the owner's projects, with
  the `api` scope, and `write_registry` for images. The instance is the
  GitProvider's `url` (gitlab.com, or a self-managed address with a path
  under it); the owner is a group, a subgroup or the token's user.
- *The agents' credential is a project access token* of the one project:
  role developer, scopes `write_repository` and `read_api`, expiring two
  days on (GitLab's expiry is a date; the controller mints again before).
  A developer pushes branches but neither pushes to nor merges into a
  protected branch, and never reads or writes the project's variables.
  The operator opens and merges merge requests, so the agent needs no
  `api`. `RemoveAgentAccess` lists the project's tokens by name
  (`thopus-agent-<user>`), so a token minted before the operator restarted
  is revoked too; `RevokeOldAgentTokens`, which names no repository, walks
  the projects this operator minted on. Project access tokens are on every
  tier of a self-managed GitLab and on gitlab.com from Premium: where
  GitLab refuses one, the error is `AgentAccessUnavailable` with reason
  `NeedsProjectAccessTokens`. A bot user per agent, as on Gitea, needs an
  instance administrator, which gitlab.com gives nobody. The file,
  `gitlab_host_agents.go`, joins factory-self's `protectedPaths` beside
  GitHub's (this pull request, by the owner's leave).
- *The rule a merge is held to* is kept in the project's CI/CD variable
  `THOPUS_BRANCH_RULES`, written before the protected branch, and
  `MergePullRequest` checks it, as GitHub's adapter does: no file under a
  protected path, every check it names passed on the head
  (`model.UnpassedChecks`). `ForceMergePullRequest` skips it. Only a
  maintainer reads or writes a variable, so unlike GitHub's no digest is
  needed. A variable that isn't a rule refuses every merge. Without a
  cluster the same check now runs in the adapter; `thopus merge` already
  held the same rule.
- *Accounts' access* (#306) is project membership: write is the developer
  role, a guest, planner or reporter reads, a maintainer, an owner or a
  role the adapter doesn't know administers. GitLab adds a member with no
  invitation, so `AccountsEnv.Accept` is nil.
- *Releases.* A release's files are its links (the release job points
  them at the generic package registry, #296); a file's size is what a
  `HEAD` of its link answers, and the token goes only to links on the
  instance. GitLab's releases carry no ID, so a release's ID is a hash of
  its tag (FNV-1a), which `SetReleaseBody` finds again. The source at a tag
  is GitLab's `archive.zip`, read by `git.ReadArchive`. `CommitTree` reads
  over Git (`git.CommitTree`, new), fetching `refs/merge-requests/*/head`
  too, since a merged head's branch is gone.
- *CI* is GitLab CI's pipelines: a run's `Ref` is `refs/heads/<branch>`,
  `refs/tags/<tag>`, or GitLab's own `refs/merge-requests/<iid>/head`, and
  a merge request's pipeline is a `pull_request` event. GitLab's or the
  owner's runners take the jobs, so the adapter is no `JobRunners` or
  `OwnerRunners` (their contract subtests are in `Cannot`) and doesn't
  know how many runners are online; a GitLab GitProvider that names
  `ci.giteaActions` gets no pool, and its Project says it can't register
  (`reasonCannotRegister`, as before). A CEL rule refusing the pool was
  tried and dropped: a no-cluster setup carries the chart's pool under
  any provider (`TestDecodeAppliesTheCRDsCreateRules268`). The chart
  renders no pool for a `provider: gitlab` entry.
- *Registry.* Images go to the project's container registry where GitLab
  says it is (`container_registry_image_prefix`); `Repository` names it
  without asking, `registry.gitlab.com` on gitlab.com and
  `registry.<host>` elsewhere, and a publication answers GitLab's own.
  #296's image job still pushes the image itself; the operator publishes
  one where a release links an `*.oci.tar`, as on GitHub. npm packages are
  published at the project's npm endpoint and installed from the
  instance's; PyPI only where `spec.packages` names an index. A Go module
  is served from its project (`?go-get=1`), so nothing is uploaded and the
  path must be the project's; the check is shared with GitHub's adapter
  (`packages.UnfetchableModule`).
- *Events.* The group's webhook (one for every project, later ones too)
  where GitLab gives a group webhooks, which is Premium's; where it answers
  404 or 403 (a user's namespace, the free tier), each repository in
  `EventHook.Repositories` gets its own. A delivery is signed as Standard
  Webhooks sign, GitLab's signing token (`webhook-signature: v1,<base64
  HMAC-SHA256 of id.timestamp.body>`), the token derived from the
  GitProvider's secret; the plain `X-Gitlab-Token` proves no body and is
  not set. GitLab shows no token it holds, so the hook's URL carries the
  secret's fingerprint, as on the other hosts.
- *The API* takes `provider: gitlab` (`Enum=gitea;gitlab`); `github` stays
  #81's. The sample is `config/samples/webshop-gitlab/gitprovider.yaml`.
- Tests (tier 1, on the fake GitLab): `TestGitHostContract299` (the whole
  GitHost contract, accounts and releases included, a rule with mergers
  `ErrRuleNotHeld`), `TestAgentAccessContract299`, `TestCIContract299`,
  `TestRegistryContract299` (at an instance's root and under `/gitlab`),
  `TestEventsContract299`, with #296's `TestIssuesContract296` and
  `TestNoClusterContract296`; `TestNoProjectAccessTokens299`,
  `TestAgentTokenExpires299`, `TestCommitTreeOfAMergedHead299`,
  `TestPipelinesAreRuns299`, `TestImagesOnGitLab299`,
  `TestImageRegistryOf299`, `TestEventsWithoutGroupHooks299`,
  `TestParseEvent299`; `TestFactorySelfProtectedPathsAreTheFence` with the
  new path. Tier 4 (envtest, the real adapter on the fake GitLab): a
  Container scaffolded as a project of the group with GitLab CI's files
  and a protected main; a project `thopus scaffold` made exported and
  adopted in place, nothing pushed and no merge request opened; the CRD
  taking `gitlab` and refusing another kind. The chart:
  `TestGitLabProviderHasNoRunnerPool299`. Tier 2: `make validate-yaml`
  builds the sample. Not tested here: a real GitLab, #369 under #361
  (above all the webhook's `signing_token` field, which docs.gitlab.com,
  unreachable from the session that built this, should confirm, and the
  free tier's answers to a group webhook and a project access token);
  the npm publish at the project's endpoint, on no fake yet; a Crew taking
  an issue to a merged merge request on GitLab, which needs no more of the
  adapter than the contracts hold. Evidence:
  [no-cluster-gitlab-cluster-299.txt](../screenshots/no-cluster-gitlab-cluster-299.txt).

**To file.** Steps 4, 5, 6, 7, 9, 10 and 11, and one issue beside them:
"GitLab as a Git host for the cluster" (#299, built), to follow #57 ("CI files for the
catalog entries that ship Gitea's alone" is #300, built; step 11 is #298, built). What each issue is filed
with beyond its row (the package rows, the code that moves, the settings
and what a step checks first) is in
[no-cluster/to-file.md](no-cluster/to-file.md).

**Protected paths,** the owner's session's; a Crew's agent given the step
says so and stops (AGENTS.md). Steps 1 and 2: the depguard rules for the
new packages, in `.golangci.yml`; step 2 also `internal/agentrunner/`.
Step 9: the chart's template pins, in `dist/chart/`, and factory-self's `protectedPaths` there, which gained `internal/adapters/gitlab/gitlab_host_rules.go` (built, #296). Step 11: `internal/adapters/gitea/gitea_agents.go`, `internal/adapters/github/github_host_rules.go` (its `ProtectBranch` refuses a rule with mergers), and `internal/controller/protection.go` if the operator's rule changes. #299: `dist/chart/` (the CRD's copy, `gitproviders.yaml`, and factory-self's `protectedPaths`, which gained `internal/adapters/gitlab/gitlab_host_agents.go`). Any
step that adds a make target: `Makefile`.

## Cluster-only, and not covered

- Cluster-only, and staying so: Agent Sandbox and the fence, the model
  proxy, Sessions, checkpoints, Crews with their schedules, routes and
  budgets, Briefs' rounds and autopilot, releases and deploys, test
  environments, the CI runner pools, alerts, cost, chat and the UI.
  Without a cluster a release is a tag a person pushes.
- Not covered: a hosted MCP endpoint, which would hold a person's Git
  credential on the internet; Bitbucket;
  `merge: rules` on GitHub; Containers sharing a repository (#270); a
  signed release file of the binary, which touches `.github/` and `hack/`, both protected.

## Done when

- This plan and design.md's *Without a cluster* are merged, and the steps
  are filed or reshaped as the Steps section says.
- After step 4, one person takes an issue to a merged pull request on Gitea
  and on GitHub with no cluster, and `thopus status` names every loss that
  applies. After step 7, envtest adopts a tool-scaffolded repository with
  no change to it.

## Not tested, and who can

Nothing here was run against a runtime or a host. What is said of them is
their public documentation as read on 2026-11-14.

- Claude Code (code.claude.com/docs/en/memory and /sub-agents) and Codex
  (learn.chatgpt.com/docs/agent-configuration/agents-md): the render tests
  hold the files, and step 10's walk holds that a runtime follows them.
- That ChatGPT reaches `thopus mcp` on localhost, and that Cursor, Kimi or
  Gemini show MCP prompts: unverified. Step 6 serves everything as tool
  results so that nothing rests on prompts.
- GitHub lists an issue's comments "ordered by ascending ID"
  (docs.github.com/en/rest/issues/comments). Gitea's order was not read,
  so the rules sort by creation time and ID themselves. That a host which
  lists a session's own comment lists every earlier one too is assumed,
  not shown: a takeover rests on it, and a first claim, which rests on
  the branch, does not. Step 3 reads the hosts' documentation on it first,
  and has a taker read once more before its first push.
- That of two creations of one branch in the same moment a host lets one through: the contract and step 3
  hold it on the fake, `githubtest` and a real Gitea. For github.com it is not shown: its REST page for
  creating a reference lists 201, 409 and 422 and does not say which an existing one gets. A first claim
  rests on it, so step 10's walk has two sessions claim one issue there.
- An author's own approval is refused on GitHub by its page on approving a
  pull request with required reviews, and on Gitea by its API's code
  (`routers/api/v1/repo/pull_review.go`); no page of Gitea's was read that
  says so. Gitea's branch protection is from
  docs.gitea.com/usage/access-control/protected-branches.
- What a host's terms say of one person holding several accounts. github.com's allow one free machine
  account beside a personal one, which covers decision 9's second account there. A hosted Gitea's or
  Forgejo's were not read: step 11's session could not reach them, so it is a manual check, #377 under #361.
- GitLab (#296) was read from docs.gitlab.com on 2026-11-30 and run against
  a fake only: that a wildcard `include: local` takes in
  `.gitlab/workflows/*.yaml`, that the job token may create a release, link
  its assets and upload generic packages, that a merge request's `sha`
  refuses a moved head, and which tier sells blocking links and scoped
  labels. A person checks them on a real GitLab group in #369.
- Rulesets and the administrator's bypass on a personal GitHub account,
  which is what one developer has, and #269's "required check runs green
  on GitHub Actions and on GitLab CI": runs on the real host, a person's,
  in step 10's walk. Forgejo runs on Gitea's adapter untried, until a
  person points `make test-gitea` at its binary.

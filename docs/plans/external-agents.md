# An agent outside the cluster fills a Crew spot

GitHub issue #260, written 2026-11-14. The plan, not the build: every step
below is an issue to file. Code is cited as it is on main at 13bf6f6.

**Status (2026-11-30):** steps 1 (#305), 2 (#306), 3 (#307), 4 (#308),
5 (#309), 6 (#310), 7 (#311), 8 (#312) and 9 (#313) are built: all nine
steps; see their *as built* sections. What is left is a person's walk of
one Task with a real agent on a real cluster, #371.

## Goal

A Crew spot is filled by an agent the factory does not run: a teammate's
local Claude Code, a cloud session, a hosted agent, or a person. The Crew
hands it a Task, waits for its push, and from there does what it does for
any Task: the pull request, the checks, the review and the merge.

## Read this first

- **The agent needs an account of its own on the Git host,** one that
  does not administer the repository. The factory gives it write access
  to the one repository and takes it away again; its token is made by its
  holder and never enters the cluster. An account that administers the
  repository, or is the operator's, is refused: no rule of the host would
  bind it (decision 7). Its reviews stop counting as a person's (decision
  8): give the agent an account nobody approves with.
- **The agent must reach the Git host, and by default only one on the
  cluster's machine does.** The chart's Gitea answers inside the cluster
  and on a port-forward, and registration is off there
  (`dist/chart/templates/gitea/configmap.yaml:25`). So on the default
  install a person does three things first: runs the port-forward where
  the agent works (it takes a kubeconfig, and there only the agent's own
  runtime keeps the agent from that file), makes the agent's account as
  Gitea's site administrator, whose own account will not do, and hands
  the agent that account's token. An agent anywhere else needs the
  GitProvider's `url` set to a Gitea the user runs at an address it
  reaches, or the chart's Gitea once it has an address (#121), or
  GitHub, which no GitProvider can name before #81 (decision 6).
- **Six things the sandbox gave are gone for that spot:** the fence, the
  model proxy, checkpoints with pause, recorded cost, a credential the
  factory mints and narrows, and a work order nobody else can write. A
  Crew's `taskBudgetUSD` counts nothing of its runs, and the account can
  do on its repository what the host lets any writer do (the loss table).
- **A reviewer and a verifier never run outside,** nor a planner, a judge
  or a Benchmark's Agent (decisions 4 and 5).
- **A silent agent loses its run after an hour.** Twice in a round the
  work is offered again at no cost; then the round fails (decision 3).
- The operator offers an implementer's, a spec writer's (step 4, #308)
  and a triager's (step 7, #311) turns outside.

## The related issues

| Issue | What becomes of it |
| --- | --- |
| #266 the method bundle | kept: the operator posts its work order for the role (no-cluster decision 5) |
| #267 claims | kept, as no-cluster's step 3 reshapes it: its markers, lease and claim table in `internal/model` are the ones used here; step 3 adds rows and five markers in that form, not a protocol |
| #268 `cmd/thopus`, #294 `thopus mcp` | kept: step 6 teaches `next`, `claim`, `heartbeat`, `done` and `release` to answer an operator's offer (decision 14) |
| #269 hosts, #292, #293, #295 to #300 | kept as filed; nothing here changes them |
| #121 the chart's Gitea has no address outside the cluster | kept: once it has one, an agent anywhere reaches the chart's Gitea; nothing here waits for it |
| #57, #58, #259 | kept: an agent on GitHub waits for #81 (`provider: github`); #58's harnesses run in the sandbox and are entries of the runner's table, where `external` is in the enum and not in that table (step 1); #259, closed since by #301, ships the Standards' `.claude/agents/`, which an outside Claude Code session opened in the Container's worktree finds (no-cluster decision 6) |

## Decisions, and why

1. **`harness: external` means the operator starts nothing and reads the
   run from the Git host.** An Agent with it carries `spec.external`
   (decision 10 lists its fields) and no image, model, credentials Secret,
   resources or env. For its run the operator makes no Sandbox, no pod and
   no Secret of a model credential, leases no test environment and holds
   no agent slot (`MaxSandboxes` caps sandboxes,
   `task_controller.go:123-125`). Why it fits: the next step is decided
   from a `RunState` (started, done, a result, interrupted;
   `internal/model/task.go:196-233`, `:1315`), which today is read from
   the sandbox (`task_controller.go:386`, `task_actions.go:255`). An
   outside run fills the same value from the issue's comments and the
   branch, so the phases, rounds, checks, review and merge after it are
   the ones that exist.
2. **The Git host is the only channel. An outside agent holds nothing of
   the cluster.** Not a Session: a Session's heartbeat is written to the
   API server by a client with a ServiceAccount (design.md, *Sessions*),
   which a cloud session cannot reach, and a cluster credential outside
   the cluster is more than a spot needs. The lease is no-cluster's
   ([no-cluster.md](no-cluster.md), decision 8): marker comments on the
   issue, never edited, ordered by the host's own stamps. The operator
   reads them through the comment contract #267 adds: on main the Issues
   port only writes a comment (`internal/ports/issues.go:105-106`).
3. **A run is an offer, a claim, renewals and an end.**

   | Marker | Whose | What it says |
   | --- | --- | --- |
   | `offer` | the operator's | the work order: the Agent and its account, issue, branch, role, round, the round's feedback, the guides to read, the lease, how to answer |
   | `claim`, `renew`, `release` | the agent's | #267's, unchanged: a session took the run, still holds it, or gives it up |
   | `done` | the agent's | the commit it pushed and a summary; a triager's decision in place of a commit |
   | `blocked`, `nothing` | the agent's | the `Blocked:` and `Nothing to do:` notes of design.md, *Agents and Tasks*, with the same ends |
   | `ended` | the operator's | this run is over; its later markers count for nothing |

   - *The offer.* The operator creates the Task's branch if it is missing
     (`CreateBranch`, `internal/ports/githost.go:403-405`), so the lock is
     the operator's, and posts the work order, rendered from
     `internal/method`. It holds only what the host already shows: the
     model's context is not published. It names the repository by owner
     and name, never by address: the agent's address for the host is its
     own. It mentions the account (decision 14).
   - *Counted markers.* An agent's marker counts only from the Agent's
     account, after the offer and before the run's `ended`. An offer and
     an `ended` count only from the operator's account. A marker is a
     whole comment that begins with its marker line; a comment that
     quotes one is none. The operator never begins a comment with
     another's words: an agent's note or summary goes inside the fence
     issue text gets (`issueBlock`, which #266 moves to `internal/model`).
   - *Unclaimed.* An offer waits, `WaitingForAgent`, at no cost; after one
     lease's length it is a Needs-you item and goes on waiting.
   - *Done.* `done` counts once the commit it names is the branch's head.
     The operator then opens the pull request as it does today, as the
     Container's bot (`task_actions.go:248-262`; decision 12).
   - *Silent.* When the lease and the grace look past, the operator posts
     an `ended` that says so. It counts only if the host's stamp on it is
     later than the last counted `claim` or `renew` by the lease and the
     grace; one that came too early counts for nothing, and the operator
     posts again later. So every time compared is the host's, as in
     no-cluster's decision 8, and the operator's clock only decides when
     it tries. The run is then an interrupted one with no checkpoint:
     `AfterInterruption` offers it again, twice in a round (`MaxReruns`,
     `task.go:296`, `:320-330`), and past that the round fails
     (`task.go:1670-1673`). A `release` ends the run the same way without
     the wait. The branch keeps its commits for the next claim.
   - *Rounds.* Failed checks or requested changes start the next round
     with a new offer that carries the feedback, up to the Agent's
     `maxRounds`.
4. **Implementer, spec writer and triager may be external; no other role.**
   Each is judged after it: CI and the reviewer judge a change and a
   spec, and a triager's decision is checked by `TriageProblem` and
   applied by the operator. Not the reviewer or the verifier: they decide
   the merge. Not the planner: a Plan Task has no reviewer
   (`api/v1beta1/task_types.go:56`). Not a Scorer's judge or a
   Benchmark's Agent: their numbers are the measure, and an outside run
   reports no cost. The designer joins the list in the step that gives a
   Crew one: none has it yet (`brief_round.go:376-377`).
5. **The CRD refuses the role, and the operator has no way to run one
   outside.** A spot names its Agent by name, and a CRD's rule reads its
   own object alone, so no rule on a Crew can read an Agent's harness. The
   rule therefore sits where the fact is:
   - *CEL, on the Agent.* `external.roles` is required and is a set from
     the enum `implementer`, `specWriter`, `triager`. An Agent has
     `external` exactly when its harness is `external`, then has no
     `image`, `model`, `credentialsSecretRef`, `resources` or `env`, and
     its harness never changes to or from `external`. So no manifest can
     register an outside reviewer.
   - *The operator.* One function in `internal/model` says, for a role and
     its Agent, whether the run is outside. It is outside only for a role
     the Agent lists, on a Task with an issue. An external Agent named
     anywhere else (a reviewer, verifier, planner, judge or Benchmark
     spot, a role it does not list, a Task with a goal and no issue) stops
     the Crew or the Task with `ExternalNotAllowed`, as `AgentNotFound`
     stops them today (`crew_controller.go:186`, `task_controller.go:257`),
     and nothing runs.

   Why not an admission policy that reads Agents when a Crew is written:
   it would miss an Agent written after the Crew, so the operator's check
   would be needed all the same.
6. **The agent comes to the Crew's Git host; the factory opens no door.**
   The work order is on the host, so whoever reads it has reached it.

   | Where the agent runs | The host | What a person does |
   | --- | --- | --- |
   | on the cluster's machine | the chart's Gitea | the three things of *Read this first* ([getting-started.md](../getting-started.md) has the port-forward); the repository is then at the forwarded address, not the in-cluster one Gitea's pages show (`dist/chart/templates/gitea/configmap.yaml:17`) |
   | anywhere | a Gitea the user runs, whose site administrator's token the operator holds (`gitea_agents.go:207`): not a hosted one where the user is no site administrator | sets the GitProvider's `url` to it; in the chart, `gitProviders[].url` with `gitea.enabled: false` (`dist/chart/values.yaml:512-516`, `:574-578`) |
   | anywhere, a Claude Code cloud session on Anthropic's machines included | GitHub | waits for #81; such a session works with the GitHub access its person connected, so that account is the Agent's, must not administer the repository, and its reviews stop counting |

   **On the chart's own Gitea the default works after those three
   things, which only a person can do.** No setting does them: an outside
   agent holds no kubeconfig (decision 2), an account the operator made
   would leave its token in a cluster Secret that someone carries out by
   hand, and an address for the chart's Gitea is #121's: its root URL is
   the in-cluster one, which CI jobs clone from
   (`api/v1beta1/gitprovider_types.go:156-158`).
7. **One account per external Agent, named in its spec; the factory gives
   and takes its access.** `external.account` is a login on the Git host.
   While a Crew names the Agent, the operator makes that account a
   collaborator with write access to the Container's repository, and
   takes it away after (decision 13): that is how one agent is revoked,
   on one repository. The token is the account's own, made and revoked on
   the host by its holder. The factory bounds the account, not the token
   (`OwnCredential`). Refused, and no work offered: an account that is
   the operator's (`AccountIsOperators`), a Container's bot or another
   Agent's (`AccountInUse`), one that writes the repository some other
   way, as through a team (`AccountAlreadyWrites`: only what the
   operator gave is its to take), or one whose access is administration
   (`AccountAdministers`). A level the adapter does not know, or any
   above write, reads as administration, so a miss refuses an account
   and never admits one. Why not `EnsureAgentAccess`: it makes a bot and
   its token (`gitea_agents.go:181-185`), and on GitHub mints an
   hour-long token of the one App (`github_host_agents.go:198-201`),
   which names no agent and would need a way out of the cluster every
   hour. The ports have no call for a named account, so step 2 adds three.
8. **Told apart by account, and never counted as a person.** The operator
   acts as the GitProvider's account, an in-cluster agent as the
   Container's bot (`model.AgentUsername`; on GitHub, the App), an outside
   agent as its own: the host stamps each comment with it. The operator
   takes as a round's change only the commit a counted `done` names. The
   pull request's description names the Agent, its account and
   `external`, and the Task records the run with `harness: external`
   (`task_types.go:422-450`). A commit's author line is what its writer
   typed, and nothing rests on it. An external Agent's account is one of
   the factory's accounts (`model.FactoryAccount`,
   `internal/model/spec.go:198-205`): its review of a pull request is no
   person's approval.
9. **A person registers an external Agent, as themselves.** An admission
   policy refuses a write that sets or changes an Agent's `external`
   block from a ServiceAccount or a node (`system:serviceaccount:`,
   `system:node:`): not the operator, the UI acting as itself, the
   Session client, an agent or a GitOps controller, so an external Agent
   is applied by hand. Not every `system:` name, as the chat annotations'
   policy has it (`config/policy/task_chat_annotations_policy.yaml:40`):
   k3s's administrator is `system:admin`. On such a write
   `external.delegateOf` must equal the API server's name for the
   writer, so the Agent says whose delegate it is. A write that leaves
   the block as it was is anyone's whom RBAC lets, the operator's
   ownerReference included. Which person: the cluster's RBAC on Agents
   in the project's namespace.
10. **What can be configured is configured.** `spec.external` holds
    `account`, `roles`, `delegateOf`, and `leaseMinutes` (60, from 10 to
    1440) and `graceMinutes` (5, from 1 to 60), no-cluster's defaults, so
    one client serves both. The host is the GitProvider's, as today. How
    often a waiting run's issue is read when no delivery wakes the Task
    is the operator's `--external-recheck` (30 seconds).
11. **Cost is unreported, never the agent's word.** An outside run adds
    one to `runsWithoutCost` and nothing to `costMilliUSD`
    (`RunState.Cost`, `task.go:248-257`), so `taskBudgetUSD`, which sums
    reported cost (`task.go:1327`), never stops it. Why not a number in
    the `done` marker: nobody can check it, and the same series feed the
    metrics and the Benchmarks.
12. **An outside run is prepared as a sandbox run is, less the model
    credential: the Container's bot and its Git Secret exist before the
    first offer.** Only a sandbox run's preparation makes them today
    (`ensureAgentGit`, `task_actions.go:424`, `:537-549`), and `openPR`
    signs in with that Secret (`:251`, `:1349`): a Container whose first
    Task ran outside would have no bot to open its pull request. Why the
    bot still opens it: the host refuses a review of one's own pull
    request, and the operator's account reviews (`:1337-1340`). The
    bot's token stays in the cluster.
13. **The Container records the access, and its reconciler takes it
    away.** That reconciler gives the access, lists the accounts in
    `status.outsideAccounts`, which it alone writes
    (`container_controller.go:384`), and removes each one no Crew of the
    Container leads to any more: the spot names another Agent, the Agent
    is deleted or names another account, or the Crew is deleted. A
    finalizer holds the Container while one is listed, so deleting the
    Container removes the access first. It never strands the deletion,
    by the rule a Brief's bot has (`deleteBot`,
    `brief_workspace.go:195-233`): with the GitProvider or its Secret
    gone there is no host to ask, and the access is left; a host that
    fails is asked again every 30 seconds until the namespace is
    terminating or ten minutes have passed since the deletion (the
    Brief's `BotDeleteTimeout`, `brief_controller.go:120`), and then the
    access is left too. What is left is said in an Event that names the
    account and the repository, `OutsideAccessLeft`: that account writes
    the repository until a person removes it on the host. Why not the
    Agent or the Crew: an Agent has no status and no reconciler
    (`agent_types.go:116-128`), and a Crew has no finalizer and stops at
    `AgentNotFound` first (`crew_controller.go:182-187`). A Task made by
    hand runs outside only while a Crew of its Container names its Agent
    in that role, as the Crew is what gives the access; otherwise it
    stops, `ExternalNotAllowed`.
14. **The operator schedules; an outside agent only answers.** The offer
    mentions the account, so the host tells its holder, and an agent asks
    `thopus next`: with the operator's login set (`THOPUS_OPERATOR`) it
    lists the offers that name the account, that no counted `done`,
    `blocked`, `nothing` or `ended` has closed, and that no live claim
    holds.
    There `next` and `claim` take nothing else and create no branch:
    never a `status/ready` issue, which is the Crew's to start, or the
    client would be the second scheduler no-cluster rules out. An offered
    issue is `status/in-progress` (`task_issue.go:59`) with no claim,
    which design.md's *Without a cluster* said a session never takes:
    that sentence now says "no counted marker" where it said "no counted
    claim marker", as no-cluster's decision 8 does, and the work order
    is a counted marker. Why change that sentence and not write an
    exception here: one rule then reads the same in both sections, and a
    session takes an offered issue as decision 8's second case, with a
    `claim` on the branch as it is.

## What the spot loses, and how each loss is shown

Shown in four places: the Crew's `OutsideAgents` condition, which lists
the spots and the words below; the last line of every work order and of
the pull request's description; and the UI's mark on the spot and its runs.

| The sandbox gives | An outside spot | Said as |
| --- | --- | --- |
| The fence: a NetworkPolicy, a pod with no ServiceAccount token, a deadline | whatever the agent's own runtime has; the factory adds none; a run that keeps renewing has no end the factory sets | `NoFence` |
| The model proxy: no model credential near the agent | the agent brings its own | `OwnModelCredential` |
| Checkpoints, resume and pause | a run that dies leaves its commits on the branch for the next claim; a pause offers nothing new and stops no run under way | `NoCheckpoint` |
| Recorded cost and tokens, and the Crew's budget | each run counts in `runsWithoutCost`; the budget does not see it | `CostUnreported` |
| A credential the factory mints and narrows: it pushes code and reads packages, can write no issue, and on GitHub is refused a push that changes a workflow | the account's own token, with the scopes and the life its holder gives it. With write access the account does on that one repository what the host lets a writer do: push every branch but `main`, and label, edit, assign and close issues and pull requests, so the labels that queue work and the text a reviewer judges against are within its reach. On GitHub nothing refuses its push of a changed workflow; *The CI fence* is what holds there, as on Gitea. The factory takes the access away; it cannot narrow or end the token | `OwnCredential` |
| A work order that only the operator can give: the sandbox's prompt | a comment on the issue, told from a look-alike only by its author. `thopus` checks the author against the operator's login (the GitProvider's status has it, step 2); an agent that reads the issue without `thopus` must do so itself, and nothing makes it | `OfferIsAComment` |

Also not given: the model's context and the related repositories' clones,
a test environment, and the check run before the push. CI still runs the
check.

**What still holds, all on the Git host,** for an account that passed
decision 7: `main` takes no push and only the operator merges; a merge
that changes a protected path or has a red required check is refused, by
the host on Gitea and by the operator's merge on GitHub; `v*` tags are
the operator's (design.md, *The fence*). The in-cluster reviewer, the
verifier and the Crew's approval rules judge the change as they judge any.

## Steps

Each is a new issue; "tier" is AGENTS.md's. No step needs Kind or e2e.

| Step | Scope | Needs | Tests it brings |
| --- | --- | --- | --- |
| 1. The `external` harness in the API, and where it may stand | the enum value, `spec.external`, decision 5's rules and function; an allowed spot waits, `ExternalNotBuilt`, until step 4 | | tier 4: each CEL rule's failing case (a role outside the enum; an empty `roles`; `external` without the harness and the reverse; each of `image`, `model`, `credentialsSecretRef`, `resources` and `env` beside it; a sandbox Agent without an `image`; a harness changed in place; a lease or a grace outside its bounds); a Crew whose reviewer is external waits `ExternalNotAllowed` and starts no Task, and so do a hand-made Task and one whose external `agentRef` has no `reviewerRef`, where the Agent would review its own work; tier 1: the function's table, a row per role; `TestTheHarnessEnumIsTheRunnersTable` reads the runner's table plus `external`; tier 2: a sample Agent passes `make validate-yaml`; `test/compat` passes |
| 2. Ports: a named account's access to a repository | GitHost gains reading an account's access (none, read, write, administration; what a host reports above write, Gitea's `owner` included, or in a word the adapter does not know, reads as administration), giving write and removing it; the fake, Gitea and GitHub; the GitProvider's status gains the operator's login | | tier 1: the GitHost contract's new subtests on the fake and `githubtest` (given, read back, removed; an administrator read as one; a level the adapter does not know read as administration; an account that does not exist is an error that names it); tier 3: the same on Gitea, a site administrator included |
| 3. The markers of an offered run | `internal/model`: a `RunState` from an issue's comments, the branch's head, the two accounts, the lease and a time; and the offer's text, from `internal/method`'s work order | #266, #267 | tier 1: a table row for each sentence of decision 3, a marker from any other account changing nothing, a comment that quotes a marker after other text counting as none, and the `ended` that came too early; the offer holds every part decision 3 names and the loss line, fences the round's feedback as issue text is fenced, and holds nothing of the model's context |
| 4. The operator offers, waits and ends a run | the controller's outside path for an implementer and a spec writer; the preparation (12); access given, recorded in the Container's `status.outsideAccounts` and removed, with the Container's finalizer (7, 13); `FactoryAccount` and the pull request's line (8); the run's record (11); the condition and the two last lines; `--external-recheck` | 1, 2, 3 | tier 4, on the fake host with a test posting the agent's markers: a Task from offer to merge with no Sandbox made; the first Task of a Container, its implementer outside, gets its pull request opened as the Container's bot; a silent run offered twice more, then a failed round; `done` for a commit that is not the head waits; an outside account's approval leaves a spec waiting for a person; access removed when the Crew stops naming the Agent, when the Agent is deleted, when its account changes, when the Crew is deleted and when the Container is; a Container deleted while the host fails the removal is held and then let go after the timeout, and one whose GitProvider is gone goes at once, each with an `OutsideAccessLeft` Event that names the account; an account that already writes the repository refused, and each other refused account of decision 7; a hand-made Task with no Crew naming its Agent stops |
| 5. Who registers | the admission policy of decision 9, in `config/policy` and the chart | 1 | tier 4: a ServiceAccount's write refused, a person's taken, a `delegateOf` naming someone else refused; the operator's write of an ownerReference on an external Agent taken; a writer named `system:admin` taken; tier 2: `make validate-yaml` and the chart's test render it |
| 6. `thopus` answers an offer | `next`, `claim`, `heartbeat`, `done`, `release` and their MCP tools, for an account that works a Crew's repository (decision 14) | #268, #267, 3; the tools with #294 | tier 1, on the ports' fake, with the operator's login set: `next` lists an unclaimed offer that names the account; a `status/ready` issue is neither listed nor claimed, and no branch is made; a claim on the operator's offer posts one marker; an offer from any other account is refused and posts nothing; `done` names the pushed head |
| 7. A triager outside | a Triage Task's run from a `done` that carries the decision | 4 | tier 1: the decision parsed by the parser the runner uses, moved to `internal/model`; tier 4: an outside triage applied, and a malformed one refused as today |
| 8. The UI shows an outside spot | the mark and the words on the Crew's spot, the Agent and each run | 4 | `make ui-test` |
| 9. The guide and the design | `docs/external-agents.md`: registering, the account, reaching the host, the loss table; design.md's sections follow what main does | 4, 5, 6 | `make doc-links`. A person's walk of one Task with a local Claude Code, on a cluster of theirs, is asked of the owner and no step waits for it |

**To file.** The nine steps. What each issue is filed with beyond its row
and the protected paths each step touches, which are the owner's
session's (AGENTS.md), are in
[external-agents/to-file.md](external-agents/to-file.md).

## Step 1, as built

#305. What it settled, which steps 4, 5 and 7 build on
(`docs/screenshots/305-external-harness.txt` has the evidence):

- **The API.** `harness` gains `external`; `spec.external` holds `account`
  (a login: a letter or digit, then letters, digits, `.`, `_` and `-`, at
  most 40, the longer of Gitea's and GitHub's limits), `roles` (a set of 1
  to 3 from `implementer`, `specWriter`, `triager`), `delegateOf` (required,
  so step 5's policy only compares it), and `leaseMinutes` and
  `graceMinutes` with decision 10's defaults and bounds. `image` is
  optional with `omitempty`. Four CEL rules sit on `AgentSpec`, as each
  reads more than one field: `external` exactly when the harness is
  `external`; `image` unless the harness is `external`; no `image`,
  `model`, `credentialsSecretRef`, `env` or any of `resources`' `limits`,
  `requests` and `claims` beside it; and the harness never changes to or
  from `external`. `maxRounds` stays, as a round is the operator's;
  `timeoutMinutes` and `sessionTokenLimit` keep their defaults and are not
  read. `roles` may change in place: the Crew and the Task wake on a
  change to `spec.external` as on an Agent's creation.
- **The function.** `model.ExternalRun(spot, agent, hasIssue)` is decision
  5's; `model.TaskSpots` names the spots a Task fills, so the rule reads
  one table: an Implement Task's `agentRef` is the implementer (a
  Benchmark's Agent for a Benchmark's Task), a Spec Task's the spec
  writer, a Plan's the planner, a Triage's the triager, a Score's the
  judge, and the `agentRef` of an Implement or Spec Task with no
  `reviewerRef` stands in the reviewer's spot too, as it reviews its own
  work. The spots are named `model.Spot`, not the CRD's `ExternalRole`,
  as five of them are none an Agent can list.
- **Where it stops.** The Crew checks every spot it names, its routes'
  included, after `AgentNotFound`, and waits `ExternalNotAllowed` with the
  function's sentence; it starts no Task and hands nothing back. A Task of
  any kind checks its spots after it reads its Agents, before the tick, so
  nothing runs: `ExternalNotAllowed` where it may not stand, and
  `ExternalNotBuilt` where it may, until step 4 replaces that wait with
  the outside path. Both are the `Progressing` condition, the phase stays
  `Pending`, and the Task wakes on the Agent's change (its watch also
  reads `verifierRef` now). Neither the Brief, the Scorer nor the
  Benchmark checks: each runs its Agent only through a Task, which stops.
- **The harness test.** `TestTheHarnessEnumIsTheRunnersTable` reads the
  enum as the runner's table plus `external`, and fails if the runner ever
  lists `external`.
- **The sample.** `config/samples/webshop/agent-external.yaml`, outside
  the sample's kustomization: a person registers an external Agent by
  hand (decision 9).

## Step 2, as built

Built in #306. The GitHost port (`internal/ports/githost.go`) gains three
calls, beside the credential's own `Login`, which #268 had already added
and step 2 uses:

- `AccountAccess(repo, account)` reads `ports.Access`: `none`, `read`,
  `write` or `admin`, through `ports.AccessOf`, which reads every word but
  none, read and write as `admin`. GitHub's adapter reads the role
  (`role_name`), not the legacy permission, which says `write` of maintain
  and of a custom role; it reads triage as read. An invitation not yet
  accepted gives nothing, so the read says what the account had without
  it; that is what step 4 waits on (`AccountNotInvited`).
- `GiveWriteAccess(repo, account)`: a collaborator with write (Gitea), an
  invitation with push (GitHub). Safe to repeat.
- `RemoveAccountAccess(repo, account)`: removes the collaborator and, on
  GitHub, takes back an invitation still waiting, which removing the
  collaborator leaves standing. Access the account has some other way
  stays. An account the host lacks, or one that is no collaborator, is no
  error, so a finalizer never sticks on an account deleted on the host.

An account the host does not have is `ports.ErrNoSuchAccount`, wrapped in
an error that names it, from the read and the give; the adapters tell it
from a missing repository by the account's own `GET /users/{login}`. The
code is in new files (`gitea_accounts.go`, `github_host_accounts.go`,
`fake/accounts.go`, `githubtest/accounts.go`); `EnsureAgentAccess` is not
touched. The GitProvider's status gains `operatorLogin`, the credential's
login as `Login` reads it, set on every reconcile; a failed read keeps the
last one and reconciles again after the ensure interval.

Checked first on Gitea 1.27.3, the chart's pin, with `make gitea-local`
(`docs/screenshots/306-gitea-account-access.txt`): the call answers a site
administrator, an administrator of the repository and the account about
itself, and 403 to anyone else, so the operator, a site administrator,
asks of anyone. A site administrator reads `owner`, so `admin`; any
account reads `read` on a public repository, which the Container
repositories are, and `none` on a private one. A missing account is 404 to
the read and 422 to the give and the removal.

Tests: the GitHost contract's four new subtests (given, read back and
removed, with GitHub's invitation waiting and taken back; an administrator;
a word no adapter knows; a missing account) pass on the fake, on
`githubtest` and, in `make test-gitea`, on Gitea with a site administrator.
Gitea sends no word it does not know, so that subtest is skipped there and
`TestAccountAccessReadsAnUnknownWordAsAdministration306` sends one.
`TestAccountAccessReadsTheRole306` holds GitHub's roles, and an envtest
spec the GitProvider's `operatorLogin`. Evidence is in
`docs/screenshots/306-account-access-tests.txt`.

## Step 4, as built

#308. The operator's outside path for an implementer and a spec writer
(`docs/screenshots/308-outside-path.txt` has the evidence). Choices the
plan left open, and why:

- **The outside turn is a second Workers.** A Task whose `agentRef` stands
  outside gets `taskWorkers`, which sends the implementer's role (a spec
  writer's turn is the implementer's role of a Spec Task) to
  `outsideWorkers` and every other role to the Sandboxes as before; the
  engine's tick is unchanged. `outsideWorkers` makes the branch at main's
  head when it is missing, posts the offer (`model.OutsideTurnMarker`,
  then `method.OutsideWorkOrder`), reads the run with
  `model.RunFromMarkers` and posts an `ended` for a silent or released run.
  An outside turn is never suspended, resumed or paused in place, and
  leases no test environment.
- **Each turn names itself in the offer.** The offer's line gains `turn=`,
  the name a Sandbox of that turn would have (round, restarts, review
  attempts, reruns). A turn offered again after an `ended` is then a run
  of its own, read back not started until its offer counts, as a new
  Sandbox is; without it the next tick would read the ended run again and
  count a second rerun. `thopus` (#310) reads the line as before: the key is
  one more word.
- **The gate, before the tick.** A Task with an outside spot goes on only
  when a Crew of its Container names the Agent in that spot (else
  `ExternalNotAllowed`, which a hand-made Task meets), and the Container
  lists the account as `Given`; until then it waits `WaitingForAccess`,
  `AccountNotInvited`, or the refusal's own reason. It wakes on a change to
  the Container's `outsideAccounts`.
- **The record.** `status.outsideAccounts` is keyed by Agent, each with its
  account and a state: `Given`, `NotInvited` (given, the host reads none:
  an invitation on GitHub, and the record written just before the give)
  or `Refused` (a reason of decision 7, or `AccountNotFound` for an
  account the host does not have). A refused account was given nothing and
  is never removed on the host. The finalizer `factory.thopus.io/outside-access`
  is on while a `Given` or `NotInvited` entry is listed. Two external
  Agents naming one account are both refused, unless one was given first.
  Access is given only to a Ready Container's repository, and a Crew that
  stops `ExternalNotAllowed` gives none. The Container's reconciler now
  watches Agents and hears of a Crew's spec change.
- **The run's record and cost.** An outside run is recorded in
  `status.runs` with `harness: external`, the Agent, its role and no cost,
  and adds one to `runsWithoutCost`, when its turn ends for good (not at an
  `ended` for its claim, whose rerun's end records it).
- **Waits.** `WaitingForAgent` (offered, unclaimed), `RunningOutside`
  (claimed) and `DoneNotHead` (a `done` whose commit is not the head);
  each reads the issue again at `--external-recheck` (30 seconds; the
  chart's `externalAgents.recheck`). An offer unclaimed for one lease is
  the Task's `NeedsYou`, reason `WaitingForAgent`. A pause posts no offer
  (the model's rule) and stops no run under way.
- **The two last lines.** The work order ends with
  `model.OutsideLossLine()`; the pull request's description gains
  `model.OutsidePullLine` (the Agent, its account, harness `external`) and
  then that line. The Crew's `OutsideAgents` condition lists the spots and
  the same words.
- **The operator's login** is the GitProvider's `status.operatorLogin`
  (#306), else its credential's username.
- **#336's leftover.** `slotHolders` no longer counts a Sandbox marked
  `ended-run`; `Agent slots` holds a #308 case for it.

Tests: `TestOutsideAccountRefusals308`, `TestFactoryAccountOutside308`,
`TestOutsideTurnMarker308` and `TestOutsideWords308` in `internal/model`,
`TestOutsideWorkOrder308` in `internal/method`; in envtest, `A Task outside
the cluster` (offer to merge with no Sandbox and the bot's pull request, a
`done` that waits for the head, a silent run offered twice more then a
failed round, an outside approval of a spec counting for no person,
access taken away for each of the five causes, a deletion held while the
host fails and let go after the timeout, one whose GitProvider is gone let
go at once, and each refused account), step 1's hand-made Task now stopped
for want of a Crew, and `Agent slots`. Protected path changed:
`dist/chart/` (the Container CRD's copy, `values.yaml`'s
`externalAgents.recheck`, and the manager's `--external-recheck`).

## Step 5, as built

#309. `config/policy/external_agent_policy.yaml`, the admission policy
`external-agents-by-a-person`, and its chart copy,
`dist/chart/templates/extras/external-agents-by-a-person.yaml` with its
binding. Choices the plan left open, and why:

- **What "sets or changes the block" means.** The policy compares
  `spec.external` whole, old against new: present on one side only, or
  any field different (CEL's equality of the two objects). The defaults
  of `leaseMinutes` and `graceMinutes` are applied before admission, so a
  write that only leaves them out changes nothing. A write that leaves
  the block as it was passes whoever makes it: the Project reconciler's
  adoption (ownerReference and labels), a label from a GitOps controller.
- **Who is a machine.** A username that starts `system:serviceaccount:`
  or `system:node:`, as decision 9 says, and nothing else: groups are not
  read, so `system:admin` (k3s) and any person in `system:masters` pass.
  The two refusals are separate rules with their own messages, so a
  ServiceAccount that names itself in `delegateOf` hears it may not write
  the block at all, not that it named the wrong person.
- **A takeover is a registration.** A person who changes the block must
  name themselves in `delegateOf`, even when the change is only to the
  roles; so another person may take an Agent over by naming themselves,
  and the delegate they replaced may then no longer change it. RBAC on
  Agents decides who may try (decision 9).
- **Deletion is not matched.** Removing an external Agent ends its access
  (decision 13) and needs no person.
- **The chart's copy is compared, not read side by side.**
  `test/chart`'s `TestAdmissionPoliciesAreConfigs` renders the chart and
  requires every policy and binding in `config/policy/*_policy.yaml` to
  render, named after the release, with the same spec; it covers the
  three policies before this one too. `config/policy/` is not added to the
  factory-self Standard's protectedPaths: an agent that changes a policy
  there fails that test unless it also changes `dist/chart/`, which is
  protected.
- **The specs' admin is a person.** envtest's admin is not a `system:`
  user, so the specs that write external Agents as `k8sClient` name it,
  read from a `SelfSubjectReview`, as `delegateOf` (`envtestAdmin()`).

Tests: tier 4, `Who registers an external Agent` in
`internal/controller/agent_policy_test.go`: a person's registration of
their own delegate taken, and the Project reconciler's adoption of it, as
the operator's ServiceAccount, and a later write of a label by it;
`system:admin` taken; a GitOps controller's ServiceAccount and a kubelet
refused, each naming itself; a `delegateOf` naming someone else refused;
a change to the block refused from a ServiceAccount, from the operator's
and from a person who leaves someone else in `delegateOf`, and taken from
one who names themselves; an Agent the factory runs written by a
ServiceAccount. Tier 2: `make validate-yaml` renders the chart with the
policy, and `TestAdmissionPoliciesAreConfigs` compares it. Output in
[docs/screenshots/external-agents-step5-309.txt](../screenshots/external-agents-step5-309.txt).
Protected path changed: `dist/chart/` (the policy's two new templates).

## Step 6, as built

#310. `thopus next`, `claim`, `heartbeat`, `release` and `done`, and their
MCP tools, answer an operator's offer once `THOPUS_OPERATOR` names the
operator's login; without it they are the lead runtime's, unchanged.
Choices the plan left open, and why:

- **The offer names the account and the lease in its marker line.**
  `model.OutsideOfferMarker` adds `account=`, `lease=` and `grace=` (whole
  minutes, decision 10's bounds) to #307's offer line; step 4 posts it,
  with a mention of the account in the text after it so the host tells
  its holder. The client reads only the line: a mention can be typed by
  anyone, the line counts only from the operator. A lease or a grace out
  of bounds reads as the default, so a damaged offer still has a lease.
  `model.ReadOutsideOffer` finds the last offer counted from the operator,
  then replays the markers with that offer's lease and grace, as the
  operator will.
- **Which repositories.** The client reads the project repository's
  model files, as no-cluster's does, and looks at the Containers its Crews
  name: the outside agent's person keeps the model (`thopus import` writes
  it from a cluster). On each it reads only the `status/in-progress`
  issues, which the operator labels the Tasks it started; a
  `status/ready` issue is never read, listed or claimed.
- **next runs no tick.** It lists the offers that name the credential's
  account, that no counted `done`, `blocked`, `nothing` or `ended`
  closed, and that no claim holds within its lease and grace; `tasks` is
  empty. It writes nothing on the host.
- **claim, heartbeat, release, done.** Each first checks that the last
  operator's offer on the Task's issue names the account and the Task;
  otherwise it posts nothing and says so. Then they are the lead
  runtime's steps with the offer's rules, sharing one path in
  `internal/nocluster/lead.go`. A claim never makes the branch: with none
  there it is not offered.
- **done names the head.** For an implementer's (and a spec writer's,
  whose offer's role is the implementer's) turn, `done` reads the head of
  the Task's branch and names it; `-commit` may be left out, and one that
  is not the head is refused with nothing posted, as the operator would
  only wait on it (decision 3, *Done*). A triager's names no commit.
- **thopus merge refuses.** With `THOPUS_OPERATOR` set the operator merges;
  thopus merge says so and merges nothing.
- **The login is a variable, not read from the cluster.** Step 2 puts the
  operator's login in the GitProvider's status; an outside agent holds
  nothing of the cluster (decision 2), so its person copies it into
  `THOPUS_OPERATOR`.

Tests: `TestReadOutsideOffer310` and `TestOutsideOfferBounds310` in
`internal/model`; `TestOutsideClient310` and `TestOutsideTools310` in
`cmd/thopus`, on the ports' fake with the operator's login set. Output in
[docs/screenshots/external-agents-step6-310.txt](../screenshots/external-agents-step6-310.txt).
No protected path is changed.

## Step 7, as built

#311. A Triage Task whose triager is external is offered on its issue and
read back from the triager's `done`, which carries the decision
(`docs/screenshots/311-outside-triager.txt` has the evidence). Choices
the plan left open, and why:

- **The parser was already moved.** #337 had put the runner's parser,
  `model.ParseTriage`, in `internal/model`, and `model.RunFromMarkers`
  already read a triager's `done` with it; `internal/agentrunner/` calls the
  same function and keeps no parser of its own. So this step changes no
  protected path: what was left was the operator's half.
  `TestOutsideTriage311` holds that an outside triager's `done`, counted
  by the operator's rules for the Agent's account, gives the decision
  `ParseTriage` gives for the same text, or its error.
- **`ExternalNotBuilt` is gone.** Nothing stops at it any more, so the
  reason left `internal/model` with the stop. A Triage Task with an
  outside triager passes the same gate as an implementer's (a Crew of its
  Container names it as its triager, the Container lists its account as
  `Given`), as a Crew gives every outside spot it names access, its
  triager's included.
- **The triager's turn is the outside Workers' too.** `outsideRole` takes
  the triager's role besides the implementer's; only a Task whose Agent
  stands outside has the two-way Workers at all, so no other Task changes.
  The triage reconcile calls `outsideOrStop` and `goOutside` as the
  Implement reconcile does.
- **Readied as a sandbox triage, offered on main, no branch.** The turn is
  readied by `prepareKind`, a sandbox triage's: the issue open, the
  Standard on main, and the project's test environments, which it leases
  none of. The offer names `main` (the engine's order for a triage) and
  makes no branch, as a triage pushes nothing; its `done` names no
  commit, so it counts once posted.
- **The offer names the project's test environments.** A sandbox
  triager's prompt lists them, as a ready issue may name some
  (`environments`) for the operator to label `env/<name>`.
  `method.OutsideWorkOrder` takes their names, which only a triager's
  turn is given, and says them in one line; `model.WorkOrder` stays as it
  was, comparable, as the engine's tests compare offers. The descriptions are
  left out: they are the cluster's, and an outside run reads the repository.
- **Applied, or refused, as any triage.** The engine's triage steps are
  unchanged: a decision `TriageProblem` passes is applied to the issue, and
  a `done` with none, or one that cannot be applied, fails the Triage Task
  with the issue's comment, and the Crew tries again, up to three. A
  silent triager is ended and offered again, twice, as an implementer is.
- **`thopus next` reads proposed issues too.** Step 6's client read only
  `status/in-progress` issues, but a Triage Task's issue stays
  `status/proposed` while it is triaged, so an outside triager never saw
  its offer. `next` now reads both labels; a `status/ready` issue is
  still never read. Claim and done already worked: a Triage Task's work
  branch is `main`, and a triager's `done` names no commit.
  `TestOutsideTriage311` in `cmd/thopus` failed before the change.
- **The guide.** [docs/external-agents.md](../external-agents.md) says how
  a triager answers, merged with step 9's guide.
- **Needs you.** A Triage Task whose offer waits a lease unclaimed is a
  Needs-you item, `WaitingForAgent`, as an Implement Task's; the Triage
  reconcile drops it once the offer is claimed, as it has no other
  Needs-you item to keep.

Tests: tier 1, `TestOutsideTriage311` in `internal/model` and in
`cmd/thopus`, and `TestOutsideTriageWorkOrder311` in `internal/method`; tier 4, `A triager
outside the cluster` in `internal/controller/task_outside_test.go`: a
Crew's triage offered on main with no Sandbox and no branch, a `done`
with no decision failing the Triage Task with the issue's comment as
today, and the Crew's next try's decision applied to the issue (labels,
criteria, comment), each run recorded external with no cost. No protected
path is changed.

## Step 8, as built

#312. The UI marks an outside spot; it decides nothing, and shows what the
Crew, the Container and the Task say. Screenshots, rendered from the UI's
test fixtures: [312-outside-crew.png](../screenshots/312-outside-crew.png)
and [312-outside-task.png](../screenshots/312-outside-task.png). Choices
the plan left open, and why:

- **The mark is on `AgentName`.** The UI has no Agent page; an Agent is
  shown wherever a Crew, a route, a Task or the factory view names it, all
  through `AgentName`. So the mark on the Agent is there: the word
  `outside`, with its account and the loss line on hover and to a screen
  reader. An Agent is outside when its harness is `external`, read from
  its spec, as the model badge is.
- **The Crew's spot.** The Crew page's "Who works" lists the spec writer
  and the triager too, the two other spots an external Agent fills, and a
  panel *Outside the cluster* says the `OutsideAgents` condition's message
  as the operator wrote it, each spot with its Agent and account, where
  the account's access stands from the Container's `status.outsideAccounts`
  (given, waiting on its invitation, or refused with the operator's
  message), and the loss table. Before the operator sets the condition the
  panel says so rather than inventing the words.
- **The words have one source.** The UI's loss table (`OUTSIDE_LOSSES` in
  `ui/src/model/outside.ts`) and `model.OutsideLosses` are both held to
  `ui/src/model/testdata/outside/losses.json`: `TestOutsideLossesAreTheUIs312`
  in Go and `outside.test.ts` in the UI, as the report's money is held
  (#66). A word changed on one side alone fails the other's test.
- **Each run.** A run recorded with harness `external` gets the mark and
  "no cost recorded". The turn under way has no Sandbox, so the Task's
  `Progressing` reason names it: `WaitingForAgent`, `RunningOutside` and
  `DoneNotHead` show as a current run with its words and the condition's
  time, and the Task's *What you do now* says where the turn is and links
  the issue instead of "in a sandbox". From the history alone,
  `WaitingForAgent`, `WaitingForAccess` and `AccountNotInvited` start no
  run, as a wait for a slot does not.

Tests: `ui/src/components/objects/outside.test.ts` (the mark on an Agent,
the Crew's spot with each access state, the spec writer, the triager and a
route, a recorded run, each of the three turns under way, the history's
waits) and `TestOutsideLossesAreTheUIs312`; `make ui-test` passes. Output
in [312-outside-ui-tests.txt](../screenshots/312-outside-ui-tests.txt). No
protected path is changed. The guide's *What the spot loses* says what
the UI shows.

## Step 9, as built

#313. [docs/external-agents.md](../external-agents.md) is the guide, and
design.md's *Agents outside the cluster* and *Without a cluster* follow
main. Choices the plan left open, and why:

- **The guide's order is the person's.** The account, then the three
  things on the chart's Gitea, then the Agent, then the client: an Agent
  registered before its account exists is refused `AccountNotFound` and
  offered nothing.
- **A third token scope, `read:user`.** The plan named `repository` and
  `issue`, both to write. `thopus` also reads which account its token is of
  (`GET /api/v1/user`, the Gitea adapter's `Login`), and the Gitea
  contract test's collaborator token, in `make test-gitea`, holds
  `write:repository`, `write:issue` and `read:user`; the guide names the
  three and says where they come from. The walk (#371) checks they are
  enough.
- **The agent's model is a copy, with the forwarded address.** `thopus`
  reads the Crews and Containers from model files, and sends the token
  only to the host it is for (`THOPUS_GIT_HOST`), refusing a GitProvider
  on another. On the chart's Gitea the GitProvider's `url` is the
  in-cluster one, so the guide has the person import the namespace with
  `thopus import` and set the copy's `url` to the forwarded address.
  Nothing applies the copy to the cluster. Not changed in code: a setting
  that told `thopus` the address the agent reaches the host by would be a
  second name for one host, and #121 gives the chart's Gitea an address
  of its own.
- **The guide says of a host only what the code and its tests do.** No
  walk has been made (#371); its *What is not tested yet* lists what the
  walk settles. The sample's comment no longer says the operator offers no
  run.

Tests: `make doc-links`. No protected path is changed.

## Not covered

- Stopping an outside run that is under way, and an account the operator
  makes for the agent (decision 6).
- A grant narrower than write access, such as a Gitea team's: not tried,
  and the loss is stated instead (`OwnCredential`).

## Done when

This plan and design.md's *Agents outside the cluster* are merged, and
the nine steps are filed. A step is done when its row's tests pass.

## Not tested, and who can

Nothing here was run against a host or an agent. What is said of them is
their public documentation and Gitea's source, as read on 2026-11-14;
[to-file.md](external-agents/to-file.md) has each page, and what is
unverified with the step that checks it.

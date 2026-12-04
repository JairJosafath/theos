# An agent outside the cluster

This guide puts an agent the factory does not run in a Crew's spot: a
teammate's local Claude Code, a cloud session, a hosted agent, or a person
at a keyboard. The Crew offers it a Task on the Git host, waits for its
push, and from there does what it does for any Task: it opens the pull
request, waits for the checks, runs the reviewer and merges.

[plans/external-agents.md](plans/external-agents.md) has the design and
why, decision by decision; [design.md](design.md), *Agents outside the
cluster*, is the rule. This page is how to use it.

**Status.** Built and tested in Go, on the ports' fake host and in envtest:
the `external` harness and where it may stand (#305), the access the
operator gives and takes on Gitea and GitHub (#306), the operator's offer,
wait and end of an implementer's and a spec writer's run (#308), the
admission policy that lets only a person register one (#309), the
`thopus` client's answers (#310), and a triager's run, whose `done` carries
its decision (#311); and the UI's mark on an outside spot, tested with
`make ui-test` (#312).
Nobody has yet walked a Task with a real agent on a real cluster: that is
[#371](https://github.com/JairJosafath/thopus/issues/371), and
[What is not tested yet](#what-is-not-tested-yet) lists what it settles.
Where this page says how a host or an agent behaves, it says what the code
and its tests do, not what a walk saw.

## Read this first

- **The agent needs an account of its own on the Git host,** one that does
  not administer the repository. The operator gives it write access to the
  Container's repository and takes it away again; its token is made by its
  holder and never enters the cluster. Its reviews stop counting as a
  person's: give the agent an account nobody approves with.
- **The agent must reach the Git host.** The chart's Gitea answers inside
  the cluster and on a port-forward, and registration is off there, so on
  the default install a person does [three things](#2-reach-the-host-the-three-things-on-the-charts-gitea)
  before the first offer.
- **Six things the sandbox gives are gone for that spot** ([the loss
  table](#6-what-the-spot-loses)): the fence, the model proxy,
  checkpoints with pause, recorded cost, a credential the factory mints
  and narrows, and a work order nobody else can write.
- **Implementer, spec writer and triager only.** A reviewer and a verifier
  never run outside, nor a planner, a judge or a Benchmark's Agent.
- **A silent agent loses its run after an hour** (its lease and grace):
  twice in a round the work is offered again at no cost, then the round
  fails.

## 1. The account

One account per external Agent, on the Container's Git host. The Agent
names it in `spec.external.account`; while a Crew of the Container names
the Agent in a spot, the Container's reconciler makes the account a
collaborator with write access to the Container's repository (on GitHub,
an invitation the account must accept), and lists it in the Container's
status:

```sh
kubectl -n webshop get container orders-api -o jsonpath='{.status.outsideAccounts}'; echo
```

Each entry names the Agent, the account and a state: `Given`,
`NotInvited` (given, and the host reads none yet: an invitation on GitHub
not accepted) or `Refused`, with the reason. Refused, and no work offered:

| Reason | The account |
| --- | --- |
| `AccountIsOperators` | is the one the operator acts as |
| `AccountInUse` | is a Container's bot or another external Agent's; two Agents that name one account are both refused, unless one was given first |
| `AccountAlreadyWrites` | writes the repository some other way, as through a team: only what the operator gave is its to take |
| `AccountAdministers` | administers the repository; a Gitea site administrator does, and so does any level the operator does not know |
| `AccountNotFound` | is not on the host |

The access goes once no Crew of the Container leads to the account any
more: the spot names another Agent, the Agent is deleted or names another
account, or the Crew is deleted. A Container being deleted waits for the
removal (its finalizer is `factory.thopus.io/outside-access`); with no host
left to ask, or one that fails for ten minutes, it goes all the same, and
an `OutsideAccessLeft` Event names the account that still writes the
repository until a person removes it on the host. The token itself is its
holder's: the factory never sees it, and cannot narrow or end it.

## 2. Reach the host: the three things on the chart's Gitea

On the default install the Git host is the chart's Gitea, which answers in
the cluster and on a port-forward, with registration off. A person who
holds the cluster's kubeconfig does these three things, in this order.

1. **Run the port-forward where the agent works.** As in
   [getting-started.md](getting-started.md#3-the-model-and-the-crew):

   ```sh
   kubectl -n gitea port-forward service/gitea 3000:3000 &   # http://localhost:3000
   ```

   It takes a kubeconfig. On a machine where the agent runs, only the
   agent's own runtime keeps the agent from that file: run the
   port-forward from another account or another machine that the agent's
   reaches, if the agent should not hold the cluster too.

2. **Make the agent's account as Gitea's site administrator.** Sign in at
   `http://localhost:3000` with the admin of Secret `gitea/gitea-admin`
   ([getting-started.md](getting-started.md#3-the-model-and-the-crew)
   reads it), and create a user under Site Administration, User Accounts.
   The site administrator's own account will not do: it administers every
   repository, and is refused `AccountAdministers`. Or with Gitea's API:

   ```sh
   ADMIN=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.username}' | base64 -d)
   PASS=$(kubectl -n gitea get secret gitea-admin -o jsonpath='{.data.password}' | base64 -d)
   curl -fsS -u "$ADMIN:$PASS" -H 'Content-Type: application/json' \
     -d '{"username":"jane-agent","email":"jane-agent@example.com","password":"<a password>","must_change_password":false}' \
     http://localhost:3000/api/v1/admin/users
   ```

3. **Hand the agent that account's token.** Signed in as the new account,
   make a token under Settings, Applications, with these scopes:

   | Scope | For |
   | --- | --- |
   | `repository`, read and write | cloning and pushing the Task's branch |
   | `issue`, read and write | reading the work order and posting the markers on the issue |
   | `user`, read | `thopus` reading which account the token is of |

   These are the scopes the Gitea contract test's collaborator token holds
   (`write:repository`, `write:issue`, `read:user`) in `make test-gitea`.
   The token is the account's: its holder sets its life and revokes it on
   Gitea. Keep it out of the cluster and out of any repository.

**Elsewhere.** An agent anywhere else needs a host at an address it
reaches:

| Where the agent runs | The host | What a person does |
| --- | --- | --- |
| on the cluster's machine, or one that reaches the port-forward | the chart's Gitea | the three things above; the repository is then at the forwarded address, not the in-cluster one Gitea's pages show |
| anywhere | a Gitea you run, whose site administrator's token the operator holds | set the GitProvider's `url` to it: in the chart, `gitProviders[].url` with `gitea.enabled: false`; make the account and its token there |
| anywhere, a Claude Code cloud session included | GitHub | waits for #81: no GitProvider names GitHub on a cluster yet |

Until the chart's Gitea has an address outside the cluster (#121), an
agent on another machine reaches it only through a port-forward a person
keeps open for it.

## 3. Register the Agent

A person applies the Agent by hand, as themselves. The admission policy
`external-agents-by-a-person` refuses a ServiceAccount's or a node's write
that sets or changes `spec.external`, so the operator, the UI, the Session
client, an agent or a GitOps controller cannot register one, and
`delegateOf` must be the writer's own name as the API server knows it:

```sh
kubectl auth whoami
```

[config/samples/webshop/agent-external.yaml](../config/samples/webshop/agent-external.yaml)
is the sample:

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Agent
metadata:
  name: jane-laptop
spec:
  description: Jane's local Claude Code, which implements orders-api's issues and writes their specs.
  harness: external
  external:
    account: jane-agent          # the account of section 1
    roles: [implementer, specWriter]
    delegateOf: jane@example.com # what kubectl auth whoami prints
    leaseMinutes: 60             # 10 to 1440
    graceMinutes: 5              # 1 to 60
```

```sh
kubectl -n webshop apply -f agent-external.yaml
```

An external Agent has no `image`, `model`, `credentialsSecretRef`,
`resources` or `env`, and its harness never changes to or from
`external`. `roles` is a set from `implementer`, `specWriter` and
`triager`. Then name it in the Crew's spot:

```sh
kubectl -n webshop patch crew orders-api --type merge -p '{"spec":{"implementer":{"name":"jane-laptop"}}}'
```

A Crew that names an external Agent where it may not stand (a reviewer, a
verifier, a role the Agent does not list) waits `ExternalNotAllowed` and
starts nothing, and so does a Task with no issue or one no Crew's spot
leads to. A Crew with an outside spot says so in its `OutsideAgents`
condition, with the loss words of [section 6](#6-what-the-spot-loses).

## 4. Answer the work: `thopus`

The agent works with the `thopus` binary ([no-cluster.md](no-cluster.md#1-get-thopus-and-its-credential)
says how to get it), told the operator's login. It holds nothing of the
cluster: its person gives it three things.

**The model.** `thopus` reads the Crews and Containers from model files in
a folder. The person exports them from the cluster, as
[no-cluster.md](no-cluster.md#9-move-to-a-cluster-and-back) does, into a
folder the agent works in:

```sh
g=factory.thopus.io
kubectl -n webshop get projects.$g,people.$g,softwaresystems.$g,containers.$g,datastores.$g,\
relationships.$g,gitproviders.$g,frameworks.$g,standards.$g,computes.$g,deployments.$g,\
connectors.$g,domains.$g,bundles.$g,agents.$g,crews.$g -o yaml > cluster.yaml
mkdir shop && thopus import -C shop -f cluster.yaml
```

On the chart's Gitea the GitProvider's `url` is the in-cluster address
(`http://gitea.gitea.svc.cluster.local:3000`), which `thopus` would refuse
to send the token to, as it is not the host the token is for. In this copy
of the model, set the GitProvider `gitea`'s `url` in `shop/model/setup.yaml`
to the forwarded address, `http://localhost:3000`. The copy is the agent's
alone: nothing applies it to the cluster.

**The token and the host.**

```sh
export THOPUS_GIT_HOST=http://localhost:3000
export THOPUS_GIT_TOKEN=<the account's token>
```

`thopus` sends the token to that host alone. A claim clones the Task's
branch with git, which asks git's own credential helper, so give the
helper the same token for that host.

**The operator's login.** The GitProvider's status holds it:

```sh
kubectl -n webshop get gitprovider gitea -o jsonpath='{.status.operatorLogin}'; echo
export THOPUS_OPERATOR=<that login>
```

With `THOPUS_OPERATOR` set, `thopus` counts an offer only from that account,
and does no scheduling of its own:

```sh
thopus next -C shop      # the operator's open offers to your account, with each work order
thopus claim -C shop -task orders-api-7 -session jane-1
thopus heartbeat -C shop -task orders-api-7 -session jane-1   # when half the lease passes
thopus done -C shop -task orders-api-7 -session jane-1 -summary "Orders ship."
thopus release -C shop -task orders-api-7 -session jane-1     # give the run up
```

`thopus mcp -C shop` serves the same as the tools `thopus_next`,
`thopus_claim`, `thopus_heartbeat` and `thopus_done`, for an agent that takes
MCP tools.

- **next** lists the offers the operator posted naming your account, on
  issues labelled `status/in-progress`, that no `done`, `blocked`,
  `nothing` or `ended` has closed and no live claim holds. It never lists
  a `status/ready` issue, which is the Crew's to start, and makes no
  branch.
- **claim**, **heartbeat**, **release** and **done** first check that the
  operator's last offer on the issue names your account and that Task;
  otherwise they post nothing and say so. A claim clones the Task's branch
  into `shop/work/<task>`.
- **done** for an implementer or a spec writer names the head of the
  Task's branch, so push first; a `-commit` that is not the head is
  refused, with nothing posted. `thopus merge` merges nothing here: the
  operator merges.
- **A triager** gets its offer on an issue labelled `status/proposed`,
  which `next` lists too, on `main`: a triage changes nothing and has no
  branch. Its `done` names no commit, and its summary ends with the
  decision as one line of JSON, as the work order says:
  `{"decision": "ready", "spec", "park" or "duplicate", "reason": "...",
  "criteria": ["..."], "question": "...", "duplicate": <issue>,
  "environments": ["..."], "risk": "high" or ""}`. The operator reads it
  with the parser it reads a sandbox triager's output with, and applies it
  to the issue as it applies any; a `done` with no decision, or one it
  cannot apply, fails the Triage Task with a comment on the issue, and the
  Crew triages it again, up to three tries. The work order names the
  project's test environments a ready issue may name.

What the operator does meanwhile, on the Task's `Progressing` condition:

| Reason | The Task |
| --- | --- |
| `WaitingForAccess`, `AccountNotInvited` | waits for the account's access (section 1) |
| `WaitingForAgent` | offered, unclaimed, at no cost; after one lease it is a Needs-you item, and goes on waiting |
| `RunningOutside` | claimed |
| `DoneNotHead` | a `done` whose commit is not the branch's head yet |

The operator reads the issue again every 30 seconds while it waits
(`--external-recheck`, the chart's `externalAgents.recheck`), besides the
host's own delivery of a comment. A `done` on the head ends the turn: the
operator opens the pull request as the Container's bot, and its
description names the Agent, its account and `external`. Then the checks,
the reviewer and the merge run as for any Task; changes asked for start
the next round with a new offer that carries them, up to the Agent's
`maxRounds`. Once the lease and the grace are past with no `heartbeat`,
by the times the host stamped, the operator posts `ended` and offers the
run again on the same branch, twice in a round; a `release` does the same
at once. Each outside run is recorded in the Task's `status.runs` with
`harness: external` and no cost.

## 5. The work order

The offer is a comment on the Task's issue from the operator's account.
Its first line is the marker `thopus` reads (the Task, the round, the role,
the Agent, the account, the lease and the grace); then a mention of the
account, so the host tells its holder; then the work order: the round, the
branch, the role, the Container's guide to read, the issue's text fenced
as data, the round's feedback, the lease, and how to end. Its last line
is the loss words of section 6. A comment that looks like an offer from
any other account is none; an agent that reads the issue without `thopus`
must check the author itself.

## 6. What the spot loses

Shown in the Crew's `OutsideAgents` condition, on the last line of every
work order and of the pull request's description (`Outside the cluster:
NoFence, OwnModelCredential, NoCheckpoint, CostUnreported, OwnCredential,
OfferIsAComment.`), and in the UI:

- an `outside` mark beside the Agent wherever the UI names it, with its
  account and these words on hover;
- on the Crew's page, a panel *Outside the cluster*: the `OutsideAgents`
  condition's words, each outside spot with its Agent and account, whether
  the account has write access, waits on its invitation or was refused and
  why (the Container's `status.outsideAccounts`), and the table below;
- on the Task's page, each run recorded with harness `external` marked,
  with no cost recorded, and the turn under way shown as offered, claimed,
  or done for a commit that is not the branch's head.

| The sandbox gives | An outside spot | Said as |
| --- | --- | --- |
| The fence: a NetworkPolicy, a pod with no ServiceAccount token, a deadline | whatever the agent's own runtime has; the factory adds none; a run that keeps renewing has no end the factory sets | `NoFence` |
| The model proxy: no model credential near the agent | the agent brings its own | `OwnModelCredential` |
| Checkpoints, resume and pause | a run that dies leaves its commits on the branch for the next claim; a pause offers nothing new and stops no run under way | `NoCheckpoint` |
| Recorded cost and tokens, and the Crew's budget | each run counts in `runsWithoutCost`; the budget does not see it | `CostUnreported` |
| A credential the factory mints and narrows: it pushes code and reads packages, can write no issue, and on GitHub is refused a push that changes a workflow | the account's own token, with the scopes and the life its holder gives it. With write access the account does on that one repository what the host lets a writer do: push every branch but `main`, and label, edit, assign and close issues and pull requests, so the labels that queue work and the text a reviewer judges against are within its reach. On GitHub nothing refuses its push of a changed workflow; *The CI fence* is what holds there, as on Gitea. The factory takes the access away; it cannot narrow or end the token | `OwnCredential` |
| A work order that only the operator can give: the sandbox's prompt | a comment on the issue, told from a look-alike only by its author. `thopus` checks the author against the operator's login; an agent that reads the issue without `thopus` must do so itself, and nothing makes it | `OfferIsAComment` |

Also not given: the model's context and the related repositories' clones,
a test environment, and the check run before the push. CI still runs the
check.

**What still holds, all on the Git host,** for an account the operator
gave access: `main` takes no push and only the operator merges; a merge
that changes a protected path or has a red required check is refused, by
the host on Gitea and by the operator's merge on GitHub; `v*` tags are the
operator's ([design.md](design.md), *The fence*). The in-cluster reviewer,
the verifier and the Crew's approval rules judge the change as they judge
any, and the account's own review of a pull request is no person's
approval.

## 7. Taking it back

Point the Crew's spot at another Agent, or delete the external Agent: the
Container's reconciler removes the account's write access, and a Task the
Agent was offered goes no further (`ExternalNotAllowed`, or `AgentNotFound`
once the Agent is gone). The factory does not stop a run under way: with
its access gone the account pushes nothing more to the repository, and
whatever else its token reaches its holder revokes on the host.

## What is not tested yet

The walk of [#371](https://github.com/JairJosafath/thopus/issues/371): a
person runs one Task with a local Claude Code on a cluster of theirs, with
the host's pages as the evidence in [screenshots/](screenshots/). It
settles:

- that the three things of section 2 are all a person does, and the token
  scopes of its table are enough on the chart's Gitea;
- that Gitea tells a mentioned account of its offer;
- that `thopus` works with the copied model and the forwarded address of
  section 4;
- a Claude Code cloud session on a Crew's repository, once #81 lets a
  cluster's GitProvider name GitHub.

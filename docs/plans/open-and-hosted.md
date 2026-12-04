# theos becomes thopus, stays open, is paid for hosted, and the ontology comes first

Written 2026-12-01 in a session the owner ran, with their words for it: "I
want to keep theos open and offer paid saas solutions", "I want to make a
fundamental change to a part of theos and then offer that version as a
saas", asked for the order, "ontology first, write the plan", and, for the
name, "thopus it is, add the rename to the plan". The model
the owner named is Elie Steinbock's two projects, Rakazo and Inbox Zero. No
issue is filed yet; each step gets its issue when it is taken up.

This plan holds the order of the work and where the open project ends and
the paid one starts. It does not design the ontology engine, tenancy or
billing: each has its own plan, named in the steps.

## Goal

Three outcomes, in this order, after theos is renamed thopus:

1. **The ontology engine replaces the C4 layer on main.** It is the change
   the owner means by "a fundamental change", and it lands in the open.
2. **A stranger gets from the README to a running theos in five minutes,**
   on that engine. Without it nobody tries theos, and nobody who hasn't
   tried it pays to have it run for them.
3. **The owner sells a hosted thopus:** first a cluster run for one customer,
   later a shared service a person signs up for. It runs what main is, with
   nothing held back from the open project.

## Where we stand (2026-12-01, main at 6a393f6)

- The repository is public since 2026-11-10 under Apache-2.0, with a DCO
  sign-off and no contributor agreement
  ([open-source-launch.md](open-source-launch.md), decision 1). It has no
  stars and no forks, and nobody outside the project runs it.
- Decision 8 of that plan says theos does not become a hosted product. This
  plan reverses it, by the owner's word of 2026-12-01; the note is on that
  decision.
- One install has one owner. The design has no tenant: a Project is a
  namespace, and agents run a customer's code in sandboxes on the install's
  own nodes. Two customers on one install is not something theos does today.
- A first run takes a cluster, or the no-cluster path from a Claude Code
  session ([no-cluster.md](no-cluster.md)). `hack/quickstart.sh` is in; the
  ten-minute first run of the launch plan is not measured yet.
- The ontology engine is discussed and not planned. What is decided: it
  replaces C4 directly, with no C4 objects generated as a step between, and
  how a unit of work maps to a repository or a directory is chosen per
  project. Crews, Tasks, Agents, the scaffold, the catalog, CI and releases
  stay, and do not learn what sits above them. An early draft of a plan was
  discarded as too hasty; the owner's rule for it is to discuss first and
  draft after, and that discussion is not finished.

### The model the owner named

Read on 2026-12-01 from rakazo.com, getinboxzero.com, elie.tech and the two
repositories:

- The whole product is open in one public repository, the web application
  and the public site included. Running it yourself is free and has every
  feature.
- What is paid is "hosted by us": Rakazo's plans run from $15 to $199 a
  month. The customer brings a model key, or buys credits at the provider's
  price; each plan includes an allowance of time on the bot's computer, and
  more is metered.
- A team that wants its own server pays $300 a month for one that Rakazo
  sets up and keeps running, with single sign-on and an audit log. Inbox
  Zero sells single sign-on, SCIM and an on-premise install through sales.
- Rakazo is Apache-2.0 with no extra terms. Inbox Zero is AGPL-3.0 with
  added terms that forbid selling it as a service and ask an organization
  of five or more for a paid license; it has a contributor agreement.
- People find the projects as "the open source alternative to" a named
  product, try them with one command, and hear of them through GitHub
  Trending, Product Hunt and the founder's YouTube channel.

## Decisions, and why

Licensing and money are the owner's ([GOVERNANCE.md](../../GOVERNANCE.md),
"Reserved to the owner"). This session proposed these decisions to the
owner on 2026-12-01 and the owner answered "ontology first, write the plan";
they stand when the owner merges this plan.

1. **Everything is open, and what is paid is running it.** The ontology
   engine, the operator, the UI and the code of the hosted service are all
   in this repository under the same license. Nobody knows theos yet, so a
   project nobody can see is a bigger risk than one somebody copies. One
   owner cannot keep two top layers alive, a C4 one in the open and an
   ontology one behind a login. Keeping the engine closed was the other
   way; it was not chosen for those two reasons.
2. **The license stays Apache-2.0 with the DCO.** The reasons of #47 hold,
   and Rakazo, the newer of the two model projects, made the same choice.
   Inbox Zero's way, AGPL with terms against reselling, needs a contributor
   agreement before the first outside contribution it should cover, and it
   makes a company's lawyer read the license before anyone installs. What
   this costs: anyone may host theos for money. What protects the owner is
   the name, as a trade mark, and being the people who build it.
3. **The ontology comes first, and the hosted service runs what main is.**
   Hosting the C4 version would build onboarding, docs and a first run for
   a model that is about to be deleted. There is no fork and no version
   that only the service has.
4. **theos is renamed thopus, first and on its own.** The owner chose
   the name on 2026-12-01: "theos" is already used for software by others,
   and a name the owner can register is the protection decision 2 leans on.
   The rename comes before the ontology engine, not with it. It is
   mechanical, and `make check` alone shows it is whole; inside the
   engine's change it would hide the design in two thousand files of noise.
   With no users, a second break of the API costs nothing, and the engine's
   plan and code are then written once, with the new names. History is not
   renamed: `docs/plans/done/`, `docs/design-history.md` and
   `docs/screenshots/` say what was true when they were written, and the
   commits keep the old name.
5. **The hosted service's code lives in this repository, off by default.**
   Sign-up, metering and billing are a component a self-hosted install
   never turns on, and an install without it behaves as today. Only what is
   the owner's alone stays outside, in a private repository: the AWS
   accounts' configuration, the customers and the secrets. Where the
   component sits in the tree is its plan's to decide, within
   [docs/architecture.md](../architecture.md).
6. **The first paid offer is a cluster for one customer alone, run by the
   owner.** One cluster for one customer, in an AWS account of the owner's
   organization that holds nothing else, at a flat price a month. It is
   what theos already is, one owner on one install, so it needs no tenant
   in the design; the cluster's edge keeps one customer's agents away from
   another's code, and the account makes what a customer costs a number.
   The install is the chart as anyone installs it. That the owner's
   clusters are EKS is the owner's choice for their service, and nothing in
   the chart or the operator learns it. The customer brings the model key
   and says which Git host: the chart's default stays its in-cluster Gitea,
   and a customer whose code is on GitHub sets that
   ([github-host.md](github-host.md)). A cluster in the customer's own AWS
   account is not this offer; it is asked for by a customer before it is
   planned.
7. **A shared service a person signs up for comes after, on its own plan.**
   It needs what theos lacks: tenants kept apart on shared nodes, sign-up,
   metering and billing. The unit that is metered is sandbox time, as
   Rakazo meters a bot's computer; model use is on the customer's key, or
   on credits at the provider's price. It is not designed here.
8. **Agents build the hosted service and never run it.** "Agents never
   touch a cluster" holds for a customer's cluster as for any other: the
   chart, the infrastructure code and the service's code are built and
   tested as everything else is, and applying them to an AWS account is a
   person's act.
9. **thopus is "the open source alternative to Warp's factory".**
   [docs/comparison.md](../comparison.md) already holds the comparison with
   its sources; it is rechecked against the ontology engine before the
   launch, and the README's first screen says the line.

## Steps

In order. A step that names a plan is planned there, with its own issues;
this table holds what this plan needs from it.

| Step | Needs | Done when |
| --- | --- | --- |
| 1. This plan, and the note on the launch plan's decision 8 | | merged |
| 2. The rename to thopus, plan [rename-thopus.md](rename-thopus.md), #394 (built: steps 1 to 7, #405, #434 to #437 and #STEP7PR; the owner's step 8, #402, moves the running factory) | the owner's steps 1 and 2: the domain the API group goes under, and where the repository lives | see *The rename* below |
| 3. The ontology engine | step 2; its own plan, after the discussion the owner asked for | the C4 kinds are gone from main, the webshop, the reference app, is built through the engine, and several units of one system can share a repository (#270, below) |
| 4. A first run in five minutes | step 3; the launch plan's steps for the owner that a stranger's install waits on (the release tag, the public packages) | one command on a machine with Docker that never ran thopus ends, within five minutes, in a running thopus that has taken an idea to a merged change on the stand-in agent, with no key; the same command with a model key does it with a real agent. It takes over what is open of #53, whose ten minutes it replaces; see below |
| 5. What is open and what is paid, written down | step 2 | README and GOVERNANCE.md say decisions 1 and 2 in a few lines, and `TRADEMARK.md` says who may use the name thopus for what; an owner's session writes them (licensing, trade marks and governance are reserved) |
| 6. A cluster for one customer, plan `hosted-dedicated.md` | steps 3 and 4; the owner's steps 1 to 3 | one command and a values file make a customer's install; an upgrade, a backup and a restore are written procedures; single sign-on works with the customer's provider; what one customer costs a month is measured |
| 7. The launch | steps 4 and 5 | the comparison rechecked, a recorded run of an idea becoming an application, a public page that names the hosted offer and takes a request for it (the price joins it when step 6 has measured the cost), the posts out |
| 8. The shared service, its own plan | step 6 has a paying customer | that plan's |

### Issues the steps take over

Closed into this plan on 2026-12-04, by the owner's word; what they ask
for is kept here so the steps' plans start from it.

- **#270, a small system's units in one repository, into step 3.** Found
  building MCP Customs: three Containers (a durable function, a MicroVM
  sandbox, a web function) that the owner wanted in one repository, one
  CDK app deploying all three, the contracts between them in one place,
  and no issue waiting on another repository. The model had no way to say
  it, so two of the three lived only in the diagram. The issue offered a
  system setting that puts its units each in a folder of one repository,
  under one Standard and one check, or a unit type for "several functions
  in one CDK app" that still names each one. Step 3 already decides that
  a unit's repository or directory is chosen per project; its plan says
  how and why, a table test renders a repository holding several units,
  and envtest shows each unit's status.
- **#53, a first run in ten minutes, into step 4.** In: `hack/quickstart.sh`
  (Docker only, pinned `kind`, `kubectl` and `helm` with checksums, the
  stand-in Brief, the UI forwarded, `--down`) and README's first screen.
  Open, and step 4's to finish: `docs/getting-started.md` cut into pages
  (quickstart, a first real app with a model, Briefs, deploys, chat,
  operations, troubleshooting) with `hack/release.sh` checking the version
  where it moves; *Verify Release* running the script for each minor; the
  time from the command to the UI measured on a hosted runner and stated
  in README; the script working on Linux, macOS and WSL with 8 GiB free,
  and the second command that swaps the stand-in for a real agent. The
  run on a real machine stays a person's check, #365.

### The rename

Its own plan, `rename-thopus.md`, lists the pieces and the order; this is
what it must cover and when it is done. An owner's session does it, since
it changes the fence and the governance files, which are the owner's
([AGENTS.md](../../AGENTS.md), "You Are an Agent in a Crew").

What changes, counted on main at 6a393f6:

- **The API group,** `theos.factory.io` (about 930 places, the annotation
  and label keys among them, such as `theos.factory.io/retry`). The project
  does not hold `factory.io`; the new group is under the domain the owner
  registers, so this step waits for it. The kinds and `v1beta1` stay.
  `PROJECT` and the generated files change through `kubebuilder` and `make
  manifests generate`, never by hand.
- **The Go module path,** `github.com/JairJosafath/theos`, which follows
  the repository to its new home; GitHub's redirect keeps the old URL
  working for clones.
- **The commands,** `cmd/theos`, `theos-agent`, `theos-chat`, `theos-env`
  and `theos-session`, and the `theos-system` namespace.
- **The chart** (`dist/chart`, name `theos`, its helpers such as
  `theos.name`), **the images** (`ghcr.io/JairJosafath/theos/...`), and the
  UI.
- **What the scaffold writes into an application's repository:**
  `.theos.yaml`, and the names in the templates under `templates/`,
  `factory-self` included.
- **The docs, README first,** but for the history above.

Done when: no `theos` is left outside the history and a list of
exceptions the plan keeps (a test greps for it in `make check`), `make
check` passes with `FORCE=1`, `make test-gitea` and `make seed-local`
pass, and the plan says what a person does to move the running factory on
the owner's cluster to the new group: the CRDs of a new group are new
kinds, so its objects are made again, not upgraded. No agent does that
part.

## For the owner

Only the owner can do these
([GOVERNANCE.md](../../GOVERNANCE.md), "Reserved to the owner"). In order:

1. **The name's registrations,** before step 2 starts: the domain the
   API group goes under, the GitHub organization (or the repository's new
   name, if it stays in the owner's account), the package scopes and
   registries, and a trade mark application for thopus in classes 9 and 42
   where the service is sold. Rename the repository on GitHub when step 2
   is ready to land; that is a repository setting, the owner's.
2. **A company.** It holds the copyright in what the owner writes, the
   trade mark, the AWS accounts and the contracts with customers. The trade
   mark can be filed in the owner's name and moved to the company later.
3. **The accounts the service runs on:** an AWS organization apart from any
   personal account, and a payment provider.
4. **The prices.** A cluster has a cost before any work is done, its
   control plane and its nodes, so the flat price starts above that; step 6
   measures the number.
5. **The terms a customer signs:** terms of service, a privacy policy and a
   data processing agreement, since a customer's code runs on the owner's
   accounts. A lawyer writes them.
6. **Being heard of.** The model's founder has an audience and thopus has
   none: a recorded run, a post where developers read, and a page that
   takes an email address can all start before step 3 is done.

## Not in this plan

- The ontology engine's design, and the unit that replaces the Container.
- How tenants are kept apart on shared nodes.
- The prices, and what a plan includes.

## Done when

The steps above are merged or decided, a stranger gets from the README to a
running thopus on the ontology engine in five minutes, and one customer pays
for a cluster the owner runs. The evidence is each step's own: test output
and the timed first run, saved in `docs/screenshots/` when its plan is done.

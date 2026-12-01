# theos stays open, a hosted theos is paid for, and the ontology comes first

Written 2026-12-01 in a session the owner ran, with their words for it: "I
want to keep theos open and offer paid saas solutions", "I want to make a
fundamental change to a part of theos and then offer that version as a
saas", and, asked for the order, "ontology first, write the plan". The model
the owner named is Elie Steinbock's two projects, Rakazo and Inbox Zero. No
issue is filed yet; each step gets its issue when it is taken up.

This plan holds the order of the work and where the open project ends and
the paid one starts. It does not design the ontology engine, tenancy or
billing: each has its own plan, named in the steps.

## Goal

Three outcomes, in this order:

1. **The ontology engine replaces the C4 layer on main.** It is the change
   the owner means by "a fundamental change", and it lands in the open.
2. **A stranger gets from the README to a running theos in five minutes,**
   on that engine. Without it nobody tries theos, and nobody who hasn't
   tried it pays to have it run for them.
3. **The owner sells a hosted theos:** first a cluster run for one customer,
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
4. **The hosted service's code lives in this repository, off by default.**
   Sign-up, metering and billing are a component a self-hosted install
   never turns on, and an install without it behaves as today. Only what is
   the owner's alone stays outside, in a private repository: the AWS
   accounts' configuration, the customers and the secrets. Where the
   component sits in the tree is its plan's to decide, within
   [docs/architecture.md](../architecture.md).
5. **The first paid offer is a cluster for one customer alone, run by the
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
6. **A shared service a person signs up for comes after, on its own plan.**
   It needs what theos lacks: tenants kept apart on shared nodes, sign-up,
   metering and billing. The unit that is metered is sandbox time, as
   Rakazo meters a bot's computer; model use is on the customer's key, or
   on credits at the provider's price. It is not designed here.
7. **Agents build the hosted service and never run it.** "Agents never
   touch a cluster" holds for a customer's cluster as for any other: the
   chart, the infrastructure code and the service's code are built and
   tested as everything else is, and applying them to an AWS account is a
   person's act.
8. **theos is "the open source alternative to Warp's factory".**
   [docs/comparison.md](../comparison.md) already holds the comparison with
   its sources; it is rechecked against the ontology engine before the
   launch, and the README's first screen says the line.

## Steps

In order. A step that names a plan is planned there, with its own issues;
this table holds what this plan needs from it.

| Step | Needs | Done when |
| --- | --- | --- |
| 1. This plan, and the note on the launch plan's decision 8 | | merged |
| 2. The ontology engine | its own plan, after the discussion the owner asked for | the C4 kinds are gone from main, and the webshop, the reference app, is built through the engine |
| 3. A first run in five minutes | step 2; the launch plan's steps for the owner that a stranger's install waits on (the release tag, the public packages) | one command on a machine with Docker that never ran theos ends, within five minutes, in a running theos that has taken an idea to a merged change on the stand-in agent, with no key; the same command with a model key does it with a real agent. It takes over what is open of #53, whose ten minutes it replaces |
| 4. What is open and what is paid, written down | | README and GOVERNANCE.md say decisions 1 and 2 in a few lines, and `TRADEMARK.md` says who may use the name for what; an owner's session writes them (licensing, trade marks and governance are reserved) |
| 5. A cluster for one customer, plan `hosted-dedicated.md` | steps 2 and 3; the owner's steps 1 to 3 | one command and a values file make a customer's install; an upgrade, a backup and a restore are written procedures; single sign-on works with the customer's provider; what one customer costs a month is measured |
| 6. The launch | steps 3 and 4 | the comparison rechecked, a recorded run of an idea becoming an application, a public page that names the hosted offer and takes a request for it (the price joins it when step 5 has measured the cost), the posts out |
| 7. The shared service, its own plan | step 5 has a paying customer | that plan's |

## For the owner

Only the owner can do these
([GOVERNANCE.md](../../GOVERNANCE.md), "Reserved to the owner"). In order:

1. **A company.** It holds the copyright in what the owner writes, the
   trade mark, the AWS accounts and the contracts with customers.
2. **The name's registrations:** the domain, the GitHub organization, the
   package scopes and registries, and a trade mark application where the
   service is sold. If the name is to change, it changes with step 2: the
   engine breaks the API once, and a rename done with it is the same break.
3. **The accounts the service runs on:** an AWS organization apart from any
   personal account, and a payment provider.
4. **The prices.** A cluster has a cost before any work is done, its
   control plane and its nodes, so the flat price starts above that; step 5
   measures the number.
5. **The terms a customer signs:** terms of service, a privacy policy and a
   data processing agreement, since a customer's code runs on the owner's
   accounts. A lawyer writes them.
6. **Being heard of.** The model's founder has an audience and theos has
   none: a recorded run, a post where developers read, and a page that
   takes an email address can all start before step 2 is done.

## Not in this plan

- The ontology engine's design, and the unit that replaces the Container.
- How tenants are kept apart on shared nodes.
- The prices, and what a plan includes.

## Done when

The steps above are merged or decided, a stranger gets from the README to a
running theos on the ontology engine in five minutes, and one customer pays
for a cluster the owner runs. The evidence is each step's own: test output
and the timed first run, saved in `docs/screenshots/` when its plan is done.

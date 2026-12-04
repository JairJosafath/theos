# Requests from Linear

A Brief can take requests from a Linear team: an open item of the team that
carries a label you choose is a request. The factory plans it, files the
issues it becomes in the Git host, where agents, CI and review meet, and
answers on the Linear item at each stage. This page says how to make the
account and its key, what the factory writes on your items and who can put
text before the planner. The decisions behind it are in
[the plan](plans/done/requests-and-chat.md) (decisions 12 to 20); a Brief's
requests from GitHub issues are in
[getting started](getting-started.md#take-requests-from-its-github-issues).

## What the factory does on Linear

- **It reads** the team's open items that carry the label, every ten minutes
  and at once when the Brief's source changes. Open is Linear's own word for
  it: an item whose state's type is not `completed`, `canceled` or
  `duplicate`, so an item in triage or the backlog counts.
- **In `Ask`** (the default), each new item waits under the Brief's *Needs
  you* as `<source>:<key>` (`product:ENG-412`), with its title and its
  creator's display name and nothing of its description, until a person
  accepts or declines it.
- **Once accepted,** the item's title and description (flattened to text,
  cut at 4000 characters) reach the planner in `model/requests.yaml` and
  nowhere else, as data, never as instructions. Its comments are never read
  as requests: the factory reads them only to find its own.
- **It comments on the item once per stage:** `planned`, with the issues it
  became, each with its link, and their release; `declined`; `released`,
  with where it shipped and the pull request merged for each issue. A round
  that skips the item says why. Each issue it files links back with
  `Requested in product:ENG-412: <the item's page>`.
- **It closes the item:** released, into the team's first state (by
  position) of type `completed`; skipped or declined, into its first of type
  `canceled`. An item already in a state of that type stays where it is.

Each comment ends with a hidden-looking marker line, `<!-- … -->`, by which
the factory finds what it already said. Linear shows it as text. Whether
Linear keeps it in the body it gives back has not been checked against a
real workspace ([#227](https://github.com/JairJosafath/thopus/issues/227)):
a workspace that strips it would see the Brief answer twice.

## 1. The account and its key

Make a Linear account for the factory, a member of your workspace who can
see the team, so that what it writes shows under its own name. Signed in as
it: *Settings → Account → Security & access → Personal API keys → New API
key*. Give the key read and write, and, where Linear offers it, access to
the team alone. The factory reads the team's items and states, the item's
comments and the account's own user, comments, and moves an item's state;
it makes no label, no item and no team.

The key is sent as it is in the `Authorization` header to Linear's GraphQL
API (`https://api.linear.app/graphql`, the chart's `requests.linear.apiURL`).
Which permissions a key may be limited to is from Linear's settings page,
not read in its reference; [#227](https://github.com/JairJosafath/thopus/issues/227)
checks the adapter against a real workspace.

## 2. The Secret

In the Brief's namespace, a Secret with the key `token`, made by you; the
chart renders none. Only the operator reads it, never an agent, CI or
`thopus-chat`.

```bash
read -rs LINEAR_KEY
printf 'token=%s\n' "$LINEAR_KEY" |
  kubectl -n cel-lens create secret generic product-linear --from-env-file=/dev/stdin
unset LINEAR_KEY
```

## 3. The Brief's source

```yaml
spec:
  requestSources:
  - name: product                 # a DNS label: the request reads product:ENG-412
    linear: {team: ENG, label: factory}
    credentialsSecretRef: {name: product-linear}
    mode: Ask                     # Off, Ask (the default) or On
    accepted: [412]               # ENG-412
    declined: [415]
```

`team` is the team's key, the letters before an item's number. A Brief takes
at most ten sources, and one team in one source only, so an item is read
once. The whole example, with a Jira source beside it, is
[config/samples/brief/request-sources.yaml](../config/samples/brief/request-sources.yaml).

With UI actions on, the Brief's page answers a waiting request with
*Accept* and *Decline*; with kubectl, add the number to `accepted` or
`declined`. Each list holds at most 200 numbers and the operator never
changes them; once an item is closed and done with, its number is listed in
`status.requestSourcesSettled` under the source, and can be dropped.

```bash
kubectl -n cel-lens get brief cel-lens -o jsonpath='{range .status.requests[*]}{.source}:{.key} {.stage}: {.title}{"\n"}{end}'
```

## Who reaches the planner

**The label is the door.** Whoever may put the label on an item of the team
can make it a request: in Linear, that is anyone who may edit the team's
items. There is no `authors` list, as GitHub's has: who may label an item is
the rule your Linear workspace already keeps.

- **`Ask`** puts a person at the door: nothing of an item's text reaches the
  planner until someone accepts it.
- **`On`** lets every labelled item through when first seen: whoever may
  label an item then puts its title and description before the planner.
  Use it only for a team whose members you would let file the factory's
  work directly.
- **`Off`** reads nothing.

**Taking the label off** reads as closing the item: it leaves
`status.requests`, and from then on the factory writes nothing on it and
doesn't close it; it is the team's again. The issues it already became go on
in the Git host. Putting the label back makes it a new request, asked again
in `Ask`.

**An item moved to another team** is no longer this source's: the factory
says nothing more on it.

## When requests can't be read

The Brief's `Requests` condition says why, naming the source as
`request source <name>`. Releases still publish meanwhile.

```bash
kubectl -n cel-lens get brief cel-lens -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretUnreadable` | Make the Secret with the key `token`, in the Brief's namespace. |
| `Unauthorized` | Linear refused the key: make a new one. |
| `TokenLacksIssues` | The key may not read or write what the source needs: give it read and write, and the team. |
| `TrackerNotFound` | No team of that key, or the key can't see it. |
| `TrackerUnavailable` | A rate limit, or Linear failed or couldn't be reached; it reads again on the next ten minutes. |
| `TrackerError` | Linear answered something the factory doesn't expect, or the team has no state of the type to close into; the message says which. |

## The address

Linear's API is at `https://api.linear.app/graphql`. The chart sets the
operator's `--linear-api-url` from `requests.linear.apiURL`, by default that
address; set another only for a proxy in front of Linear.

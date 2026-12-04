# Requests from Jira

A Brief can take requests from a Jira Cloud project: an open item of the
project that carries a label you choose is a request. The factory plans it,
files the issues it becomes in the Git host, where agents, CI and review
meet, and answers on the Jira item at each stage. This page says how to make
the account and its scoped API token, how to find the site's cloud ID, how
to name the way an item is closed on your site, and who can put text before
the planner. The decisions behind it are in
[the plan](plans/done/requests-and-chat.md) (decisions 12 to 20); a Brief's
requests from GitHub issues are in
[getting started](getting-started.md#take-requests-from-its-github-issues).

Jira Cloud only, by its REST API version 3. Jira Data Center has other auth
and other search calls, and is not supported.

## What the factory does on Jira

- **It reads** the project's open items that carry the label, every ten
  minutes and at once when the Brief's source changes: the search
  `project = "SHOP" AND labels = "factory" AND statusCategory != Done`.
- **In `Ask`** (the default), each new item waits under the Brief's *Needs
  you* as `<source>:<key>` (`support:SHOP-88`), with its title and its
  reporter's display name and nothing of its description, until a person
  accepts or declines it.
- **Once accepted,** the item's summary and description (Atlassian's
  document format flattened to text, cut at 4000 characters) reach the
  planner in `model/requests.yaml` and nowhere else, as data, never as
  instructions. Its comments are never read as requests: the factory reads
  them only to find its own.
- **It comments on the item once per stage:** `planned`, with the issues it
  became, each with its link, and their release; `declined`; `released`,
  with where it shipped and the pull request merged for each issue. A round
  that skips the item says why. Each issue it files links back with
  `Requested in support:SHOP-88: <the item's page on the site>`. Each
  comment's last line is the factory's marker, `<!-- … -->`, shown as text,
  by which it finds what it already said.
- **It closes the item** through a transition into a status of category
  Done, with a resolution where the transition's screen takes one
  ([below](#how-an-item-is-closed)). An item that is already Done stays as
  it is: the factory doesn't reopen it to close it again, which would run
  the team's automations twice, and its comment says which it was.

**Jira's search lags.** An update shows in search within seconds and
sometimes after minutes, so an item the factory just closed may still be
listed. The Brief reads the one item (`GET /issue/{key}`, which doesn't lag)
before it becomes a request, so a closed item a lagging list still shows is
no new request. What remains: a person who reopens or relabels an item the
Brief closed waits up to the Brief's next suggestions recheck before it is a
request again.

## 1. The account and its token

Make an Atlassian account for the factory, so that what it writes shows
under its own name, and give it these project permissions on the project:
*Browse Projects*, *Add Comments*, *Transition Issues*, and *Resolve
Issues* where your close transition sets a resolution.

Signed in as it, at
[id.atlassian.com → Security → API tokens](https://id.atlassian.com/manage-profile/security/api-tokens):
*Create API token with scopes*, pick Jira and exactly these scopes:

| Scope | What the factory calls with it |
| --- | --- |
| `read:jira-work` | the search (`GET /rest/api/3/search/jql`), one item, its comments, its transitions |
| `write:jira-work` | a comment, a transition |
| `read:jira-user` | `GET /rest/api/3/myself`, once, for the account's own ID, to tell its comments from anyone else's |

These are the scopes the adapter's fake site asks each call for (`ScopeRead`,
`ScopeWrite` and `ScopeUser` in `internal/adapters/jira/jiratest`), so a
token with them passes every call the tests make. Not the finer "beta"
scopes, and not a token without scopes, which can do all its account can:
the adapter is not built for one. A scoped token has an expiry date; make a
new one before it, or the source says `Unauthorized`.

A scoped token doesn't call the site's own address. It calls Atlassian's
gateway, `https://api.atlassian.com/ex/jira/<cloudID>/rest/api/3/…`, with
basic auth of the account's e-mail address and the token. The gateway is the
chart's `requests.jira.apiURL`, https only: the token never goes over http.

## 2. The site's cloud ID

The source names the site twice: `site`, the address people open, which the
factory's links point to, and `cloudID`, the site's ID at Atlassian, which
the gateway's address needs. Atlassian's support page
[*Retrieve my Atlassian site's Cloud ID*](https://support.atlassian.com/jira/kb/retrieve-my-atlassian-sites-cloud-id/)
gives two ways:

- signed in to the site, open `https://<your-site>.atlassian.net/_edge/tenant_info`
  in a browser: it answers `{"cloudId": "…"}`;
- or in [admin.atlassian.com](https://admin.atlassian.com), pick the site:
  the ID is in the address bar after `/s/`.

## 3. The Secret

In the Brief's namespace, a Secret with the keys `email` and `token`, made
by you; the chart renders none. Only the operator reads it, never an agent,
CI or `thopus-chat`.

```bash
read -r JIRA_EMAIL    # the factory account's e-mail address
read -rs JIRA_TOKEN   # the scoped API token
printf 'email=%s\ntoken=%s\n' "$JIRA_EMAIL" "$JIRA_TOKEN" |
  kubectl -n cel-lens create secret generic acme-jira --from-env-file=/dev/stdin
unset JIRA_EMAIL JIRA_TOKEN
```

## 4. The Brief's source

```yaml
spec:
  requestSources:
  - name: support                 # a DNS label: the request reads support:SHOP-88
    jira:
      site: https://acme.atlassian.net
      cloudID: 00000000-0000-4000-8000-000000000000
      project: SHOP               # the project's key
      label: factory              # one word: a Jira label has no space
    credentialsSecretRef: {name: acme-jira}
    mode: Ask                     # Off, Ask (the default) or On
    accepted: [88]                # SHOP-88
```

A Brief takes at most ten sources, and one project of one site in one source
only, so an item is read once. The whole example, with a Linear source
beside it, is
[config/samples/brief/request-sources.yaml](../config/samples/brief/request-sources.yaml).

With UI actions on, the Brief's page answers a waiting request with
*Accept* and *Decline*; with kubectl, add the number to `accepted` or
`declined`. Each list holds at most 200 numbers and the operator never
changes them; once an item is closed and done with, its number is listed in
`status.requestSourcesSettled` under the source, and can be dropped.

```bash
kubectl -n cel-lens get brief cel-lens -o jsonpath='{range .status.requests[*]}{.source}:{.key} {.stage}: {.title}{"\n"}{end}'
```

## How an item is closed

Which status and which resolution close an item are names your site holds:
a Jira admin writes the workflow and the resolutions, older and translated
sites say `Fixed` and `Won't Fix`, and a team-managed project has no
resolution to send. By default the factory takes:

- **the status:** the first transition the item offers into a status of
  category Done;
- **the resolution:** `Done` for a released item and `Won't Do` for a
  skipped or declined one, sent only when that transition's screen asks for
  a resolution.

Where your site differs, name them on the source, either or both, for each
of the two ways to close (a status's name is compared without case):

```yaml
    jira:
      # ...
      close:
        completed: {status: Resolved, resolution: Fixed}
        notPlanned: {resolution: "Won't Fix"}
```

A workflow that offers no transition into Done, a `status` the item can't
reach, a `resolution` the site doesn't have, or a screen with a required
field the factory can't fill, is `CannotClose` on the Brief's `Requests`
condition, with the names the site does offer in the message. The comment is
still posted; the factory tries the close again at the next suggestions
recheck.

## Who reaches the planner

**The label is the door.** Whoever may put the label on an item of the
project can make it a request. On Jira a label is free text that anyone who
may edit the item can add, and an item can come in by e-mail or through a
service desk. There is no `authors` list, as GitHub's has: who may label an
item is the rule your Jira site already keeps.

- **`Ask`** puts a person at the door: nothing of an item's text reaches the
  planner until someone accepts it.
- **`On`** lets every labelled item through when first seen: whoever may
  edit an item, a customer's e-mail turned into an item included, then puts
  its summary and description before the planner. Use it only for a project
  whose items only people you trust can edit.
- **`Off`** reads nothing.

**Taking the label off** reads as closing the item: it leaves
`status.requests`, and from then on the factory writes nothing on it and
doesn't close it; it is the team's again. The issues it already became go on
in the Git host. Putting the label back makes it a new request, asked again
in `Ask`.

**An item moved to another project** is no longer this source's: Jira
answers its old key with the new item, and the factory sees the other
project and says nothing more on it.

## When requests can't be read

The Brief's `Requests` condition says why, naming the source as
`request source <name>`. Releases still publish meanwhile.

```bash
kubectl -n cel-lens get brief cel-lens -o jsonpath='{.status.conditions[?(@.type=="Requests")]}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretUnreadable` | Make the Secret with the keys `email` and `token`, in the Brief's namespace. |
| `Unauthorized` | Atlassian refused the e-mail and token: a typo, a token expired or revoked, or a `cloudID` of another site. |
| `TokenLacksIssues` | The token lacks a scope: make one with the three above. |
| `TrackerNotFound` | No such project, or the account may not browse it. |
| `CannotClose` | The item can't be closed as asked: name `close` as above, or ask your Jira admin for a transition into Done the account may make. |
| `TrackerUnavailable` | A rate limit, or Atlassian failed or couldn't be reached; it reads again on the next ten minutes. |
| `TrackerError` | Jira answered something the factory doesn't expect; the message says what. |

## The address

The gateway is `https://api.atlassian.com`. The chart sets the operator's
`--jira-api-url` from `requests.jira.apiURL`, by default that address; set
another only for a proxy in front of Atlassian's gateway, over https.

## Not checked against a real site

The adapter passes the IssueTracker contract and its own tests on a fake
site (`make test`); no test runs against Jira itself. What only a real site
shows (a workflow with conditions, a screen with fields the factory can't
fill, what the gateway answers to a token without a scope, how long search
lags) is untested before release.

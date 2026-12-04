# Chat on Slack

A project's Chat can live in your Slack workspace instead of on a Matrix
homeserver: the same six rooms, the same threads and the same commands, each
sent as the person who typed it, so the cluster's RBAC still decides. This
page says how to make the Slack app, which scopes each token needs, what the
factory writes in your workspace, and what to know about the network.
The design is in [design.md](design.md#chat-the-factory-in-chat) and the
decisions behind it in
[the plan](plans/done/requests-and-chat.md) (decisions 1 to 11).

## What the factory does in your workspace

- **Six private channels per project,** made by the bot and named
  `<aliasPrefix>-<purpose>`: `updates`, `general`, `triage`, `specs`,
  `reviews` and `alerts`. The prefix is the Chat's `aliasPrefix`, else
  `thopus-<namespace>`. Each channel's topic says what it is for. A Slack
  channel has one name, so the factory never renames one; there is no Space,
  since the workspace is one.
- **It invites the people of `spec.slack.people`** to each channel, once. On
  Slack an invite is a join, so a person who leaves a channel is not pulled
  back in. Slack's refusal of one person (a deactivated member, a guest kept
  out of private channels) holds back no one else: the Chat's `Invited`
  condition names them.
- **It posts** in mrkdwn, a thread per item that needs a decision, edits a
  thread's first message as the item moves, and puts ✅ on a finished one.
- **It reads what people type** in those channels over
  [Socket Mode](https://docs.slack.dev/apis/events-api/using-socket-mode),
  and obeys the commands of the people listed, each sent to the cluster as
  their own Kubernetes user and groups. Anyone else gets a one-line refusal.
  The commands are the Matrix Chat's ([README](../README.md#chat)).

## 1. Make the Slack app

At [api.slack.com/apps](https://api.slack.com/apps): *Create New App → From
scratch*, give it a name (the bot's, such as `thopus`) and pick the
workspace.

1. **Socket Mode.** *Settings → Socket Mode → Enable Socket Mode.* Slack asks
   for an app-level token: name it and give it the one scope
   `connections:write`. Keep the token it shows (it starts with `xapp-`): this
   is `appToken`. Leave token rotation off (*OAuth & Permissions → Advanced
   token security*): the factory doesn't refresh a rotating token, which
   expires after twelve hours.
2. **The bot's scopes.** *Features → OAuth & Permissions → Scopes → Bot Token
   Scopes*, add exactly these:

   | Scope | What the factory calls with it |
   | --- | --- |
   | `groups:write` | `conversations.create` (a private channel), `conversations.setTopic`, `conversations.invite` |
   | `groups:read` | `users.conversations` (find its channels again), `conversations.members` |
   | `groups:history` | `conversations.history`, `conversations.replies` (what was said while no socket was open), and the `message.groups` event |
   | `chat:write` | `chat.postMessage`, `chat.update` |
   | `reactions:write` | `reactions.add` |

   `auth.test`, which tells the bot who it is, needs none. These are the
   scopes the adapter's fake workspace asks each call for
   (`slacktest.Scopes` in `internal/adapters/slack/slacktest`), so a token
   with them passes every call the tests make. The factory reads no public
   channel, no direct message and no e-mail address.
3. **The event.** *Features → Event Subscriptions → Enable Events*, then
   *Subscribe to bot events* → `message.groups`. With Socket Mode on, Slack
   asks for no request URL.
4. **Install it.** *OAuth & Permissions → Install to Workspace*, and keep the
   *Bot User OAuth Token* (it starts with `xoxb-`): this is `botToken`. A
   scope added later takes a reinstall; the Chat says `ScopeMissing`, naming
   the scope, until then, and picks the new scope up within a minute of it.

## 2. The Secret

In the project's namespace, one Secret with both tokens, made by you; the
chart renders none. The operator reads `botToken` (and checks that `appToken`
is there); `thopus-chat` reads both. No agent and no CI job ever sees them.

```bash
read -rs BOT_TOKEN   # the Bot User OAuth Token
read -rs APP_TOKEN   # the app-level token with connections:write
printf 'botToken=%s\nappToken=%s\n' "$BOT_TOKEN" "$APP_TOKEN" |
  kubectl -n webshop create secret generic slack-bot --from-env-file=/dev/stdin
unset BOT_TOKEN APP_TOKEN
```

`printf` is the shell's own, so the tokens are in no process's arguments.

## 3. The chart and the Chat

`thopus-chat`, which reads the channels and runs the commands, comes with
`chat.enabled`; Slack's address is `chat.slack.apiURL`, by default
`https://slack.com/api` (GovSlack names its own):

```bash
helm upgrade ... --set chat.enabled=true
```

Then the project's Chat, with `host: slack`
([config/samples/webshop/chat-slack.yaml](../config/samples/webshop/chat-slack.yaml)).
A namespace has one Chat, and `host` can't change once it exists: the
channels are on the host they were made on.

```yaml
apiVersion: factory.thopus.io/v1beta1
kind: Chat
metadata:
  name: webshop
  namespace: webshop
spec:
  host: slack
  credentialsSecretRef: {name: slack-bot}
  aliasPrefix: webshop        # lowercase letters, digits, - and _, at most 70
  slack:
    people:
      - slackID: U0123ABCD    # your member ID
        user: ada@example.com # who you are to the cluster: kubectl auth whoami
```

Your member ID is in Slack under your profile, *⋮ → Copy member ID* (`U…`
or `W…`). Each person adds their own entry: the admission policy takes one
only with the writer's own user and groups, so nobody can map their Slack ID
to someone else's user. A Slack Chat names no `homeserver`, no `space` and no
Matrix `people`, and keeps each room's name; the API server refuses the rest.

```bash
kubectl -n webshop get chat webshop   # READY True once the six channels exist
```

## The network

The operator and `thopus-chat` call Slack's Web API over HTTPS, and
`thopus-chat` holds one WebSocket open to the address Slack's
`apps.connections.open` gives it. Nothing calls into the cluster: no
Ingress, no Service. The chart puts no NetworkPolicy on either; a cluster
with egress rules of its own lets them reach the hosts
[Slack lists](https://docs.slack.dev/admins/slack-domains-and-ips) for the
Web API and Socket Mode.

**The socket needs a direct route to Slack.** The Web API calls go through
`net/http`, which reads `HTTPS_PROXY`; the WebSocket client
(`golang.org/x/net/websocket`) reads no proxy setting. A cluster that reaches
Slack only through an HTTPS proxy gets its channels and posts, and no
commands. A dial through the proxy is added when someone needs it.

**The clocks.** `thopus-chat` compares the cluster's clock with Slack's
message times when it starts reading, so keep the nodes on NTP: with the two
apart, a message said in that moment may be missed or answered twice.

## What a restart or an outage doesn't read again

Slack sends each message once, to one open socket. When the socket drops
(Slack closes it on purpose every few hours, and `thopus-chat` dials again)
or `thopus-chat` restarts, it reads each channel's history, and the replies
of the threads among a channel's last 200 messages, to catch up on what was
said meanwhile. Two things are not read again; say them again:

- a reply in an older thread (past a channel's last 200 messages) said while
  no socket was open;
- after a restart, a message Slack still held that is older than one
  already answered.

## When it isn't Ready

```bash
kubectl -n webshop get chat webshop -o jsonpath='{.status.conditions}{"\n"}'
```

| Reason | What to do |
| --- | --- |
| `SecretMissing`, `SecretIncomplete` | Make the Secret with both keys, `botToken` and `appToken`. |
| `ScopeMissing` | Add the scope the message names to *Bot Token Scopes* and reinstall the app. |
| `CredentialRefused` | Slack refused `botToken`: copy it again, or reinstall the app. |
| `Unreachable` | Slack couldn't be reached, or failed: check the egress above. It tries again. |
| `AliasTaken` | A channel of that name exists and the bot isn't in it (or was removed): invite the bot, rename the other channel, or set another `aliasPrefix`. |
| `Duplicate` | The namespace has another Chat: keep one. |
| `HostNotSupported` | The operator runs no Slack adapter: upgrade it. |
| `HomeserverUnset` | The operator's `--chat-slack-api-url` is empty: set `chat.slack.apiURL`. |

`Invited=False`, reason `InviteRefused`, names each person Slack wouldn't
invite and why (`user_not_found`, `cant_invite`, …): fix their `slackID`, or
their account, and the next pass asks them again.

## Not checked against a real workspace

The adapter passes the ChatHost contract and its own tests on a fake Slack
(`make test`); no test runs against Slack itself. What only a real workspace
shows is tracked: invite error codes in
[#254](https://github.com/JairJosafath/thopus/issues/254) and `chat.update`
with and without blocks in
[#368](https://github.com/JairJosafath/thopus/issues/368).

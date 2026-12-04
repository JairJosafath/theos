# thopus next to Warp's software factory

Last checked: 2026-11-09 (#65). Recheck at each minor release
([ROADMAP.md](../ROADMAP.md)); a cell about Warp is only what Warp's own
pages, or the coverage linked under [Sources](#sources), said on that date.

## What a software factory is

The term now means an automated development loop: agents carry a change
through triage, spec, implementation, review, verification, shipping and
monitoring, and a person steps in only where a person should decide. Warp's
chief executive describes the path there as "agents in the cloud, then agents
in the cloud on a timer, then a full loop".

thopus runs that loop, and one stage before it: it builds the repositories
themselves from a model of the software and pinned templates, and keeps them
current. [README.md](../README.md#the-loop) draws the loop,
[design.md](design.md) is the specification.

## The short answer

- **Pick thopus** when the code, the model credentials and the agents must
  stay on machines you run, when you want to read and change every part of
  the factory, or when you are starting new software and want it scaffolded
  to a standard and kept there.
- **Pick Warp** when your code is on GitHub, you want a first agent pull
  request this afternoon without running a cluster, and a hosted service is
  fine.

## Side by side

| | thopus | Warp (Oz, `oz-for-oss`, Warp Factories) |
| --- | --- | --- |
| What it is | a Kubernetes operator, a UI and a Helm chart you install | a hosted agent platform (Oz), GitHub Actions workflows that call it (`oz-for-oss`), and a managed factory on top (Warp Factories) |
| Source | all of it in this repository, under the Apache License 2.0 | the Warp client is open source; the factory's workflows and skills are public; Oz and Warp Factories are a service |
| Availability | install the release | Oz: all plans. Warp Factories: closed early access, on request |
| Where agents run | in sandboxes on your Kubernetes cluster ([Agent Sandbox](https://github.com/kubernetes-sigs/agent-sandbox)): each run is a pod, which the scheduler places on any node with room | in Warp's cloud environments; the workflow steps on GitHub's runners |
| Where the model key lives | in a Secret only a proxy reads; it never enters a sandbox | a `WARP_API_KEY` secret in the repository; Warp reports zero-data-retention options and bring-your-own hosting for Factories |
| Git host | the Gitea the chart installs. **GitHub: not yet (#57)** | GitHub |
| Loop: triage, spec, implement, review | yes, each an Agent a Crew names | yes, each a label-triggered job |
| Loop: verify | a verifier Agent runs the change against each acceptance criterion before the merge | listed as a stage of Warp Factories |
| Loop: ship | releases, and deploys through GitHub, CloudFormation, Argo CD or Flux, with your approval | not described in the public workflows |
| Loop: monitor | a failed or degraded deploy files a bug, and so does an alert from Alertmanager, Sentry or any tool that posts JSON, counted on its issue when it fires again and folded past a daily limit ([alerts.md](alerts.md)) | listed as a stage of Warp Factories |
| Who merges | the factory, once CI, the reviewer and the verifier pass; a person approves specs and deploys, and the changes a Crew's `approval` rules hold for one: by path, label and size, with documentation on CI alone if you say so. The triager labels an issue `risk/high` for those rules, and the reviewer can hold a change for you that no rule names, never let one past a rule | a person merges each pull request in the documented workflow; setup asks where people enter, such as high-risk changes |
| New software | describe a C4-style model or a Brief in plain words; the operator scaffolds each repository from pinned templates, with CI, a devcontainer and agent guides | starts from a repository that exists |
| Existing software | `spec.adopt` takes over a repository as it is, with no template: its own check command and CI, `thopus-session adopt` to propose the model, and a page that walks it ([adopt.md](adopt.md)). **On the factory's own Git host only, until GitHub is one (#57)** | built for it, on GitHub in place |
| Keeping repositories to a standard | Standards: a version bump arrives in every Container as a pull request the operator opens and merges | skills shared across repositories |
| Agent harness | Claude Code and OpenAI's Codex CLI, picked per Agent on one image, and a scripted stand-in for demos and tests; a Benchmark compares two on the same goals. **Codex is experimental until a real run is recorded; OpenCode and the Gemini CLI: not yet** | Warp Agent, Claude Code, Codex |
| Models | Claude's and OpenAI's, and a model you host (Ollama, vLLM, LiteLLM) as an upstream of the model proxy; no key enters a sandbox whatever the vendor, and a cost is worked out from tokens where you give a model a price | any, per Warp, open-weight ones included |
| The fence | no service account token and no model key in the sandbox, egress limited by NetworkPolicy, protected paths the agent's credential can't change, issue text handled as data | isolated cloud sandboxes |
| Requests come from | Gitea issues, GitHub issues, Linear and Jira items for a Brief ([Linear](requests-linear.md), [Jira](requests-jira.md)), a Matrix room or a Slack channel. **Teams: not yet** | GitHub, Linear, Jira, Slack, Teams |
| Chat | Matrix or [Slack](chat-slack.md): a room per kind of work, a thread per decision. **Teams: not yet** | Slack and Teams |
| Work on a timer | a Crew's `schedules`: a cron expression and a goal file an issue the loop works | yes |
| Numbers | the UI's *How well it works*: merged, share with no person's code, time per stage, cost per merged Task by size, Agent and model; the same as Prometheus series, with a Grafana dashboard and alerts the chart installs ([monitoring.md](monitoring.md)) | cost, throughput and code quality in the factory app |
| Comparing configurations | Benchmarks run the same goals under two to four Agent setups and report each rate with its 95% interval; Scorers judge finished work against criteria you write | evaluation and benchmarking tools in Warp Factories |
| First run | `hack/quickstart.sh`: one command to a local cluster where a token-free stand-in runs the whole loop; real agents and your own cluster take the guide | a workflow file and an API key |
| Price | the software is free of charge; you pay your cluster and your model use | usage-based; early-access credits were reported |

## Where thopus is behind

Each has an issue under #46, and the order is in
[plans/open-source-launch.md](plans/open-source-launch.md):

1. It works only against the Gitea it installs, so a team must move its work
   to try it (#57).
2. Beyond Claude Code it runs only Codex, and that one experimental until a
   real run is recorded; OpenCode and the Gemini CLI wait for theirs (#58).
3. A repository you already have must move to the factory's Git host to
   be adopted (#57 again), and the one-command first run is a local demo,
   not yet your own code.
4. Requests and chat reach it from fewer places: Slack, Linear and Jira are
   in (#61), Teams is not, and none of the three is yet checked against the
   real service (#227, #254, #368).
5. It publishes no numbers about itself (#66). Warp runs its open-source repository with its own factory in
   public and quotes the share of pull requests merged with no person.

## Where thopus leads

1. **It is yours.** Every part, the agents' sandboxes and the Git host
   included, runs where you install it, and the code that decides what an
   agent may do is in this repository to read.
2. **The fence is part of the design,** not a setting: what an agent can
   reach, change and spend is enforced by the cluster
   ([design.md](design.md#the-fence)).
3. **It builds, not only maintains.** A model and a catalog of templates
   give repositories that pass their own checks on the first commit, and
   Standards keep every one of them current.
4. **It merges.** The default is a change that lands with no person once
   the checks, the reviewer and the verifier agree, with honest evidence
   rules for what agents report.
5. **It measures with intervals.** A Benchmark says "no clear difference"
   when the data doesn't separate two setups.

## What we couldn't verify

- Whether any part of Oz or Warp Factories can be self-hosted. Warp says
  teams can bring their own compute and keep conversations and memory on
  infrastructure they control; we found no way to run the orchestration
  yourself.
- Warp Factories' features beyond its announcement: it is in closed early
  access, and we have not used it.
- Prices after early access.

A correction is welcome as an issue, with the source.

## Sources

Read on 2026-11-09:

- Warp, [Introducing Oz: the orchestration platform for cloud agents](https://www.warp.dev/blog/oz-orchestration-platform-cloud-agents)
- Warp's documentation, [Set up your software factory](https://docs.warp.dev/guides/agent-workflows/set-up-a-software-factory/)
- Warp, [Warp is now open-source](https://www.warp.dev/blog/warp-is-now-open-source)
- It's FOSS, [Warp Factories launched](https://itsfoss.com/news/warp-factories-launched/)
- swyx, [Warp CEO Zach Lloyd on why software factories are the next phase of coding](https://swyx.substack.com/p/software-factories)

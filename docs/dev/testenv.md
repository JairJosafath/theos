# Tests, the Kind cluster and deploying

"The test environment" here is the Kind cluster a human tests the factory in, not a
`TestEnvironment`, the tools agents lease ([plans/done/test-environments.md](../plans/done/test-environments.md)).

How to test and run the factory. Go tests are the gate: `make check` for
every change. A Kind cluster exists only when a human asks to run tests in it;
agents never create, lease or deploy to one, and never run `make e2e`. The
human runs it against the dedicated Kind clusters of the device's pool
(`thopus`, `thopus-2`, ...; `make cluster`), never a real cluster.
Every make target works on `KIND_CLUSTER`, by default the pool cluster this
checkout leased, else `thopus`; kubectl calls name it with `--context
kind-<name>`.

## Test tiers

Test a rule at the lowest tier that can see it ([design](../design.md#test-tiers)):

| Tier | Runs | Verifies |
| --- | --- | --- |
| 1. Table tests | `make test`, no API server | `internal/model` decisions, `internal/scaffold` rendering of every template, the Agent Sandbox and pod specs and the fence's NetworkPolicy (`sandbox_fence_unit_test.go`), the generated RBAC role naming only CRD plurals and subresources they have (`rbac_unit_test.go`) |
| 2. Offline YAML | `make validate-yaml`, in `make check` | samples, e2e fixtures, kustomize builds, the chart, rendered manifests, against the CRDs: valid YAML passes their create-time CEL rules |
| 3. Local Gitea | `make test-gitea`, `make seed-local` | the Gitea API's real behaviour, the seed, template tags |
| 4. envtest | `make test` | reconcilers, status, ownerReferences, the admission policy, every CEL rule's failing case (create-time and on `oldSelf`), the reaction to faked Sandbox and pod status, the generated RBAC, for the calls the specs make: the reconcilers run as the operator's ServiceAccount bound to `config/rbac/role.yaml`, so a call no spec makes is not checked |
| 5. Kind | `make e2e`, factory-ops, only when a human asks | the whole loop on stand-in agents: four specs on the `hello-html` app in `test/e2e/testdata/apps` |

Tiers 1 to 4 run on any device, lite ones included, with no lease; `make
check` runs 1, 2 and 4, and they are the gate. Tier 5 is a human's: no issue
needs it, no agent runs it, and no workflow starts Kind except on
`workflow_dispatch`. What only a real node would catch (Agent Sandbox pods
running, the fence enforced by a CNI, node and kubelet behaviour, the Gitea
Actions runner itself) is not tested before release; a customer's issue
reports it. Test output is the evidence.

The e2e suite runs only stand-in agents and needs no model keys: its
`BeforeSuite` fails if any Agent's harness isn't `stand-in` or any Agent
references a model credential Secret, and a unit test (no build tag) shows
that guard failing. `go vet -tags=e2e ./test/e2e/...` checks the suite
compiles without a cluster.

The scripts in `hack/` (the heavy-job slots, the check cache, the cluster
pool, the seed) have shell tests of their own, `hack/**/*_test.sh`.
Each fakes what it calls (docker, kind, kubectl, gh, claude, curl), so none
needs a cluster or the network; `make test-hack` runs them all at once
(`hack/test-hack.sh`), and `make check` runs that. A new `*_test.sh` under
`hack/` joins it by its name alone; keep it free of a real cluster and the
network.

## Testing & Development

```bash
make test                # Unit and envtest tests of the packages the change affects (real K8s API + etcd, no cluster needed)
make test TEST_ALL=1     # The same, every package
make check               # manifests, generate, fmt, vet, lint, validate-yaml, test-hack, ui-test and test, each only when the change can have broken it
make check FORCE=1       # The same, every step, past every cache: what a release runs, and nothing else does
make check CHECK_STEPS="lint validate-yaml"  # A part of the steps, selected the same way: what a workflow's job runs
make validate-yaml       # The YAML against the built-in schemas and our CRDs, offline
make test-hack           # The shell tests of hack/ (hack/**/*_test.sh), all at once, about a minute
make test-templates-operator  # The operator combo's make check before and after kubebuilder create api, then its make dist; not in make check
make test-templates           # The webshop's, go cli's, vscode extension's and AWS template combos' make check, kustomize build and make dist (COMBO=... for one); fetches from npm, PyPI and the Go proxy, never calls AWS; not in make check
make cluster gitea seed  # Kind cluster, Gitea, and the seeded templates
make deploy sample       # Build and deploy the operator into Kind, apply the webshop sample
make session             # Run the test Session pod; make session-kill kills its client
make gitea-local seed-local  # A Gitea of this checkout's own, seeded like Kind's (no kubectl)
make test-gitea          # the Gitea adapter against a local Gitea (make gitea-local), or THOPUS_GITEA_URL if set
make test-gitea-kind     # the Gitea adapter against the seeded Gitea of the Kind cluster
make toolchain-base runner-base agent-sandbox agent-image-base  # Minimal toolchain (with uv), CI runner (label base), Agent Sandbox, agent image
make argocd              # Argo CD core (config/argocd), where the webshop's Containers deploy to
make e2e-apps            # The e2e fixture project apps: one hello-world Container (test/e2e/testdata/apps)
make toolchain-go runner-go agent-image-go  # Go, Node, uv and kubebuilder toolchain, CI runner (label go) and agent image
make runner-image        # CI runner (label image): rootless BuildKit, which builds release images
make claude-secret       # The real agent's token, once for every project, from .dev/secrets/claude-token (devices.md) or CLAUDE_TOKEN=...
make e2e                 # Only when the user asks: all of the above but the Go images, then check the whole loop in Kind
make down / make up       # Stop the factory to free the machine; bring it back healthy
make doctor              # Check every part of the factory and say what is wrong
```

Controller tests use **Ginkgo + Gomega** (BDD style) with the real manager and every
reconciler; see `internal/controller/suite_test.go`. A fake Git host serves the real
`templates/`, so envtest also proves some templates render together. Business-rule tests
use the standard `testing` package with table tests; `internal/scaffold/templates_test.go`
renders every folder in `templates/` in a realistic combination, without envtest, and
fails on a render error, a path two layers write, or YAML that doesn't parse. A new
template needs a row there. In tests, write with merge patches
(`patch(obj, func(){...})`), not `Update`: the operator may adopt the object meanwhile.

`make check` runs each of its steps only when the change since `origin/main`
(its merge base, with uncommitted and untracked files) can have broken it
(`hack/check.sh`, #127; [the plan](../plans/done/selective-check.md)):

| Step | Runs when |
| --- | --- |
| `manifests`, `generate` | a Go file under `api/`, `cmd/` or `internal/` changed, `go.mod`, `go.sum`, a file they write (`config/crd`, `config/rbac`, the chart's copies) or a script they run |
| `fmt`, `vet`, `lint` | on the packages [gta](https://github.com/digitalocean/gta) says the change affects: those a changed file lies in and those that depend on them. On none after a change to `go.mod` or `go.sum` alone, which lie in no package. `lint` on every package after a change to `.golangci.yml` or `.custom-gcl.yml` |
| `validate-yaml`, `test-hack`, `ui-test` | a file among the tier's inputs changed ([devices.md](devices.md#memory-on-the-cluster-device) lists them), unless those inputs already passed on this device |
| `doc-links`, `license-headers`, `readers` | three scans of the whole repository that the shell tests make, each by itself when a file it reads changed and the shell tests don't run: a Markdown file, or a file that is gone, which a link may name (`hack/check-doc-links.sh`); a Go file (`hack/check-license-headers.sh`); a Go test or the readers table (`hack/check-readers.sh`). They take seconds |
| `names` | the rename's ratchet (`hack/check-names.sh`, #395, [the plan](../plans/rename-thopus.md)): any file changed. The old name, in any case and as a whole word, in a file's text or path outside the prefixes of `hack/names-allowlist.txt` fails, and so does a line of the list that no longer names a file with it: each step of the rename removes the lines of the files it cleared. It takes a second; the shell tests run it too, and *Secrets*, the one workflow every change starts, runs `make names` |
| `test` | on the packages `make test` selects, below |

So a docs-only change runs the link check, the names and nothing else, in two seconds,
on a device that never ran `make
check` too, and takes no heavy-job slot; a UI-only change runs the UI's check
and nothing of Go; a change to one Go package runs `vet`, `lint` and the tests
on that package and its dependents. The shell tests' own inputs leave out the
Go and docs trees, which those three scans read: without the scans a docs-only
change with a dead link, or a Go file with no license header, passed. What `make
manifests` writes counts for the steps after it: a regenerated CRD selects
`validate-yaml` and the tests that load it.

**Every check is partial, against main; only a release runs every step**
(#127). That holds on a device, on the branch `main` too (there the change is
what main holds that `origin/main` doesn't), on a pull request and on a push
to main ([the workflows](#deployment-workflow) below). A release is the one
place everything runs: the *Release* workflow's first job is `make check
FORCE=1`, and nothing is built or published unless it passes. Apart from
that, every step runs only when someone asks by hand (`TEST_ALL=1` selects
every step; `FORCE=1` also passes by every cache) or when the change can't
be known (no merge base: a shallow clone, a base that was never fetched).

No file selects every step. The Makefile selects the steps whose tools it
pins or whose flags it holds (`manifests`, `generate`, and `vet` and `lint`
on every package) and the three tiers,
whose inputs list it, and no Go test: none reads it. A `*.mk` selects `vet`
and `lint` on every package too. A `*.mk` and
`hack/check-cache.sh` select the tiers; the other scripts that select the
steps (`hack/check.sh`, `hack/test-packages.sh`, `hack/lib/change.sh`) the
shell tests, which test them; `hack/gta/` its own package besides.
`go.mod` and `go.sum` select `manifests` and `generate` and the two tiers
whose inputs list them, and no Go package.

`CHECK_STEPS` takes a part of the check, by the steps' names: `generate`
(`manifests` and `generate`), `fmt`, `vet`, `lint`, `validate-yaml`,
`test-hack`, `doc-links`, `license-headers`, `readers`, `names`, `ui-test`,
`test`, and `test-gitea`, which runs only when named:
the Gitea adapter against a local Gitea, when `make test` tests
`internal/adapters/gitea` or `hack/seed/` or `hack/gitea-local.sh` changed.
A workflow's job runs its part that way; such a run records no pass of the
tree. The run ends with one block, which is what a pull request pastes:

```
make check: passed. 1 file changed since origin/main (fc9adcb1d2e3); the steps that change selects:
  manifests generate  skipped  no Go file under api/, cmd/ or internal/ changed, nor go.mod, go.sum or a generated file
  fmt                 skipped  no changed file lies in a Go package
  vet                 skipped  no changed file lies in a Go package
  lint                skipped  no changed file lies in a Go package, and no linter configuration changed
  validate-yaml       skipped  none of its inputs changed: the YAML, api/, templates/ and hack/render
  test-hack           skipped  none of its inputs changed: hack/ and the rest outside the Go, UI and docs trees
  doc-links           skipped  none of its inputs changed: the Markdown
  license-headers     skipped  none of its inputs changed: the Go files
  readers             skipped  none of its inputs changed: the Go tests and the readers table
  names               ran      1s; ui/src/model/loop.ts changed
  ui-test             ran      42s; ui/src/model/loop.ts changed
  test                skipped  no Go package changed since origin/main (fc9adcb1d2e3)
```

A step is `ran`, `skipped`, `cached` (selected, and answered from this
device's cache), `FAILED` or `not run` (a step before it failed, which ends
the check). `make vet`, `make lint` and `make fmt` by themselves read every
package; `make check` names the affected ones (`GO_PACKAGES`,
`LINT_PACKAGES`). `hack/check_test.sh` tests the selection on a throwaway
module.

`make test` tests only the packages the change since `origin/main` (its merge
base, with uncommitted and untracked files) can affect, as gta selects them
(`hack/gta`, our command on its library): a package with a changed file (its
directory or one below it, so embedded files and fixtures count) and every
package that depends on one, through its tests too (`hack/test-packages.sh`,
#1295, #127). A package whose `_test.go` files alone changed is tested alone,
since no other package links them. It
prints which ran and why: `make test: testing 2 of 21 packages, ...; changed:
internal/model`, or `testing every package (21): <reason>`. A changed non-Go
file in a package, or a changed `//go:embed` line, also tests `cmd`: its
`TestDockerContextHasEmbeddedFiles` checks the embeds of every package a
Dockerfile builds without linking them (#1321). A file directly under
`test/e2e/` (the e2e suite) tests nothing; one in `test/e2e/standin/` tests
that package. A file below a package's `testdata` tests that package alone.
On the branch `main` it selects as anywhere else, against
`origin/main` (#127; it used to test every package there). It tests every
package only without a merge base, with `TEST_ALL=1` or `FORCE=1`.

A change to `go.mod` or `go.sum` alone tests no package
([the plan](../plans/done/go-mod-tests-nothing.md)): gta places the two files
in none, and that is how
[mcvs-golang-action](https://github.com/schubergphilis/mcvs-golang-action)
runs gta for its partial testing. They used to test every package, which
made a run of twenty minutes of a bump of one module or of the toolchain,
the controller suite alone being a quarter of an hour. What such a bump
breaks shows at the next release, whose full check tests every package;
before that, the *Vulnerabilities* and *CodeQL* workflows, which start for
`go.mod` and build the module, show a bump it no longer compiles with.

A file some Go tests read without importing it tests the packages whose
tests read it, the readers table in `hack/test-packages.sh`: `templates/`,
`config/` (the CRDs and RBAC envtest loads), `api/`, `dist/`, `test/crds/`,
`test/e2e/testdata/`, the CloudFormation adapter's `testdata/`, the report
fixture the UI's tests share with `internal/model`'s
(`ui/src/model/testdata/`, #66), the workflows
and `docs/getting-started.md` (`test/chart`), every Dockerfile and
`.dockerignore` (`cmd`), every Go file (`internal/ports`, whose
`TestHostNeutral` reads them all), and the `hack/` files Go tests read
(`hack/seed/`, `hack/boilerplate.go.txt`, `hack/setup.sh`, `hack/release.sh`,
`hack/new.sh`, `hack/go-test.sh`). The table is what the tests really open:
it was checked against Go's own test log of every package (#127; the
[plan](../plans/done/selective-check.md) says how). A change to a file no Go
test reads tests no package: `docs/`, `.claude/`, `.vscode/`, `ui/`, the rest
of `.github/`, a top-level `*.md`, the Makefile, the rest of `hack/` outside
its Go packages, and a file in no listed path. Before #127 the Makefile, a
workflow, a Dockerfile, `README.md`, any `testdata/` and a file in no listed
path tested every package, in case a test read them; `make test-hack` gates
the shell scripts (#1318). A Go test
that names a new `hack/` path, or climbs to a path of the table from a
package the table doesn't list for it, fails `hack/test-packages_test.sh`
until the table has it. In the factory's own CI (`.gitea/workflows/check.yaml`,
#2058) the checkout has `origin/main` and the commit's history without blobs, so
a pull request selects against `origin/main` as on a device; a push to main
sets `TEST_BASE` to main's previous head (`TEST_ALL=1` when that head is zeros
or can't be fetched), since its detached HEAD is no branch. The workflow also
sets `LINT_CHANGED_ONLY=1`, which nothing reads any more: every `make check`
now selects `lint`, and each other step, by the change since the same base
(#127). `land`'s `make check` selects
the same way, and so do the workflows on GitHub, each job with its part of
`make check`: *Tests* runs `CHECK_STEPS="generate fmt vet test"` and then
`CHECK_STEPS=test-gitea`, *Lint* `CHECK_STEPS="generate lint validate-yaml"`
and, in its *Shell tests* job, `CHECK_STEPS="test-hack doc-links
license-headers readers names"`. *Lint* starts for a push to main or a pull request
that changes one of its `paths`: Go, the linter's configuration, the YAML,
the chart, templates, `hack/`, and every Markdown file and `docs/**`, so a
change to documents alone starts it too: its *Lint* job's `make check` steps
select nothing (its `lint-config` and `check-generated` steps still run), and
*Shell tests* selects `doc-links` alone and fails on a dead link
(#148; `hack/check-workflows.sh` requires both patterns). They set `TEST_BASE`:
a pull request is compared with its base branch, a push to main with main's
head before the push (`github.event.before`), a manual run with main. Each
push to main gets its own run, none cancelled or dropped for a newer one,
since a run now covers only its own push (`hack/check-workflows.sh` holds
the workflows to all of this). *Tests*' `paths` filter skips a pull request
that changes only
`*.md`, `docs/`, `ui/` (but `ui/src/model/testdata/`, the fixtures the UI's
tests share with Go's, #66), `config/ui/`, `config/samples/`, `test/e2e/`, the
linter configs, `hack/` (but the files it names: what Go tests read, and the
scripts that select and run them), `dev`, `.vscode/` or
`.github/` (but its own workflow) files. Main's run is the one that shows a
red main while yolo mode merges a pull request unchecked (#1556). No workflow
tests every package but *Release*: its first job runs every step, and what a
selection missed since the last release shows there, before anything ships
(it replaces the run of every package *Tests* made on a tag, #1522). With `COVER=1`,
`cover.out` covers the packages that ran (`mode: set` and nothing else when none
did); run `make test TEST_ALL=1 COVER=1` for the whole module's coverage.
`make test TEST_PACKAGES=./internal/model` tests the packages it names
instead; `make check` passes the selection its last block reports.

gta's own command can't run here: it loads every package of every module in
the build list (`...`), which this module's `go.mod` can't (`go: updates to
go.mod needed`), and its git differ reads commits only. `hack/gta` uses its
library on this module's packages alone, with the changed files the scripts
list (`hack/lib/change.sh`), and adds what gta v0.2.0 leaves out: a package
owns every file in its directory and below, down to the next package, and a
package of tests alone (`test/chart`) that imports an affected package is
selected too. `hack/gta/main_test.go` holds it to that. When gta fails, every
package is tested.

`make test` bounds each package at `TEST_TIMEOUT` (20m; the Makefile says why;
the *Tests* workflow gives its loaded self-hosted runners 60m, #1504). The
controller suite ends itself 30 s before that, failing the spec that was running by
name. With `THOPUS_SLOWEST_SPECS=FILE` it writes its 10 slowest specs to FILE; the
*Tests* workflow prints them, so a slow run's log says which specs to speed up.

The controller suite runs its specs one after another, so `make test` runs it
as `THOPUS_TEST_PROCS` go tests at once (default 2), beside one go test of the
other packages (`hack/go-test.sh`, #1283). Each part gets
`THOPUS_TEST_SHARD=i/n` and runs its share of the suite's top-level containers
against its own control plane and manager; a container is never split, since
Ginkgo already runs them in random order but the specs inside one may share
state. The split is the same in every part, and a part that ran another
number of specs than its containers hold fails. Go's test cache answers each
part on its own, and their profiles (`COVER=1`) and slowest specs
(`THOPUS_SLOWEST_SPECS`) are merged into one. With `THOPUS_TEST_PROCS` unset and less
than `THOPUS_TEST_MIN_MEM_GIB` (default 4) of `MemAvailable`, the suite runs in
one process; `THOPUS_TEST_PROCS=1` always does. The *Tests* workflow sets 8
on GitHub's runners, which have 4 CPUs and 16 GiB to themselves; a
self-hosted runner shares its device and keeps the default. Before the parts
start, one go test that runs no test builds the suite for them: go commands
that run at once don't share what they compile. A spec run outside `make test`
(an IDE, `go test` by hand) runs the whole suite in one process, as before.
What it costs is under [Memory on the cluster device](devices.md#memory-on-the-cluster-device).

`make validate-yaml` checks the YAML without a cluster or a network, with
`kubectl-validate` and `helm` from the device's tool directory: the samples, the e2e fixtures, the
`kustomize build` of `config/default`, `config/gitea` and `config/ui`,
`config/runner`, `hack/seed/job.yaml`, `hack/session/pod.yaml`, the chart
(`make helm-lint`, Gitea on and off) and the webshop's `orders-api` repository
rendered with `hack/render`. Built-in kinds are checked against the schemas of
the envtest Kubernetes release, downloaded once next to the tools (`k8s-openapi-*`); our
kinds against `config/crd/bases` and `test/crds/agent-sandbox`, create-time CEL
rules included, so it shows that valid YAML passes them; it holds no YAML that
breaks a rule. Rules on `oldSelf` need an update, so envtest covers them.
It also fails when a CRD in `dist/chart/templates/crd` differs from
`config/crd/bases` beyond the chart's `crd.enabled` and `crd.keep` guard
(`hack/chart-crds.sh`), or when the chart's manager role's rules differ from
`config/rbac/role.yaml` (`hack/chart-role.sh`): `make manifests` writes both
copies, and an API change commits them. The chart's `catalog.bundles` are
checked too (`hack/chart-bundles.sh`): each Bundle names entries the chart
installs in its namespace that share a Container type, with a Standard that
supports the Framework. In CI, *Lint* runs `make check-generated`
after it: a generated file that differs from what is committed fails the job (#1689).
Every CEL rule has an envtest spec that expects its message: a create-time rule's
spec creates an object that breaks it, a rule on `oldSelf` creates, patches and
expects the message. A new rule adds one.
`config/agent-sandbox`, `config/argocd` and `config/metrics-server` fetch remote
URLs and are skipped. What it rendered is in `bin/yaml/`.

How `make test` reuses the build and test caches every checkout on a device
shares, and the agents' Claude token `make claude-secret` stores, are in
[devices.md](devices.md#caches-every-checkout-shares).

`make run` runs the operator on your machine, but it can't reach Gitea's in-cluster
address; use `make deploy` for anything that scaffolds.

## Local Gitea

`make gitea-local` runs a Gitea of this checkout's own, with no Kubernetes or
Docker, so the Gitea tests run on any device, lite ones included:

- It downloads the Gitea binary `config/gitea` runs (`GITEA_VERSION`, linux
  amd64 or arm64) into `bin/` and checks its sha256.
- It starts it from `.gitea-local/` (gitignored): SQLite, `INSTALL_LOCK`,
  offline, listening on 127.0.0.1 only, with mail, SSH and LFS off, and Actions on
  with no runner, so a pushed workflow's run stays queued.
- The first start picks a free port in 13000-13999 near one derived from the
  checkout's path, so worktrees don't collide, and keeps it in
  `.gitea-local/app.ini`. There is no lease.
- It also creates admin `c4admin` with a random password and an access token
  (the seed's scopes) and writes them to `.gitea-local/credentials.env`
  (mode 0600; `THOPUS_GITEA_URL`, `THOPUS_GITEA_USERNAME`, `THOPUS_GITEA_PASSWORD`,
  `THOPUS_GITEA_TOKEN`). Nothing prints them; source the file to use them.
- Starting again while it runs is a no-op. `make gitea-local-stop` stops it
  and keeps its data; after a stop, `rm -rf .gitea-local` starts over with a
  new port and new credentials.

`make test-gitea` starts it, seeds the templates (`hack/gitea-local.sh
fixtures`: `hack/seed/seed.sh` with no projects, so no Secrets, plus the
`webshop` organization) and runs the `Integration` tests in
`internal/adapters/gitea`. A first run takes about three minutes, mostly
pushing the templates; later runs take about half a minute. The packages
test (`TestGiteaPackagesIntegration`) installs what it publishes with the
real tools, so it wants `npm` and `uv` on PATH, and skips, saying which one
is missing, when either isn't. With
`THOPUS_GITEA_URL` set (and `THOPUS_GITEA_USERNAME`, `THOPUS_GITEA_TOKEN`) it tests that
Gitea instead, for example the Kind one behind `make gitea-forward`;
`make test-gitea-kind` does that forward and reads the token from the cluster.
Sourcing `credentials.env` into your shell exports `THOPUS_GITEA_URL` too, so
`make test-gitea` then skips starting the local Gitea; unset it after a stop.

`make seed-local` starts it and seeds it as `make seed` seeds Kind's, with no
kubectl: the `templates` organization with every tag in
`templates/versions.txt`, and the `webshop` organization. The seed's file mode
(`CREDENTIALS_DIR` in `hack/seed/seed.sh`) writes webshop's token to
`.gitea-local/webshop.env` (mode 0600; `THOPUS_GITEA_URL`, `THOPUS_GITEA_USERNAME`,
`THOPUS_GITEA_TOKEN`) instead of Secret `gitea-credentials`, and skips the runner
token. Use it to check template work on any device: a wording fix, a new tag in
`versions.txt`, or how the seed pushes and tags. A second run changes nothing,
and warns when a template no longer matches its tag. `hack/seed_test.sh`
covers the file mode against a stand-in Gitea.

The Tests workflow runs `make test-gitea` on pull requests to main and on
main, with node and uv set up in its job, so the tests that install the
packages they publish run there in full; run it yourself while you change
`internal/adapters/gitea` or the seed. Without `npm` or `uv` on PATH only the
install subtests skip, and say so; the publish still runs (#1702).

## Deployment Workflow

```bash
# 1. Regenerate manifests
make manifests generate

# 2. Build, load into Kind, deploy
make deploy            # builds thopus/operator:dev-<checkout>, kind-loads it as :dev, applies config/default, restarts

# 3. Try it (kubectl names the cluster: kind-thopus, or the one you leased)
make sample            # the webshop story
kubectl --context kind-thopus get thopus -n webshop

# 4. Debug
kubectl --context kind-thopus logs -n thopus-system deployment/thopus-controller-manager -c manager -f
make gitea-forward     # then open http://localhost:3000
```

The Kind test environment installs with kustomize. Devices install the Helm
chart in `dist/chart/` instead ([its README](../../dist/chart/README.md)).
After a change under `config/` or `api/`, `make chart` regenerates it from the kustomize
output (`make manifests` alone keeps its CRDs and manager role in step) and `make
helm-lint` checks it, offline, in `make validate-yaml` and so in `make check`. `make chart` keeps `templates/manager/manager.yaml`, which the plugin would
regenerate without the `/tmp` mount, `POD_NAMESPACE` and the shared Secrets; it
writes what the plugin would change to `bin/chart/manager.plugin.diff`, outside the
`bin/yaml/` that `make validate-yaml` parses, to port by hand,
and `hack/chart-manager.sh` fails `make validate-yaml` when the render lacks them; the *Test Chart* workflow, dispatched by hand, installs it into a
fresh Kind cluster on GitHub. Don't `helm install` it into the shared
`thopus` cluster: `make deploy` owns the CRDs there.

A pushed `vX.Y.Z` tag runs the *Release* workflow. Its first job, *Full
check*, runs `make check FORCE=1` (every step, on every package, past every
cache), `make check-generated` and `make test-gitea`: a release is the one
place the whole check runs (#127), and a tag whose full check fails is not a
release. Then it builds the operator,
UI, toolchain, agent and runner images, pushes them and the chart to GHCR and
creates the GitHub release ([plan](../plans/done/release-workflow.md)), its
notes drafted by `hack/release-notes.sh` from the pull requests merged since
the previous release. The previous release is the highest published release
below the tag (`hack/previous-release.sh`; drafts and prereleases don't
count): a tag whose *Release* failed has no release, so the next notes carry
what it did. The tag must be the `version` of `dist/chart/Chart.yaml`, or
*Release* stops; the commit that bumps it bumps `VERSION` in
[getting-started](../getting-started.md) too, so the guide at a tag installs
that release (`make check` holds the two together).

A release builds on the self-hosted runners' Docker, whose build cache a rerun
reuses, so a step that leaves a broken layer fails every rerun too. Every
image it builds starts from bases pinned by version and digest
(`hack/check-pinned-images.sh`, in `make check`, #919), except the agent and
runner images' `${BASE}`, our own toolchain image built in the same run; to
take a newer base, bump the tag and its digest together (`docker buildx
imagetools inspect IMAGE:TAG` prints the digest). The UI's `npm ci` step fails unless every native binding the
lockfile lists for the platform is installed (`ui/scripts/check-native.mjs`):
npm skips an optional package it fails to fetch without failing, which broke
v0.19.0 (#912). Every download in those Dockerfiles retries, since the
runners share a busy device and one TLS handshake timeout failed v0.28.1
(#1494): curl takes `--retry 5 --retry-all-errors` and writes to a file, as
a retried transfer piped to `tar` would arrive twice; `go install`, `go get`,
`go mod download`, `setup-envtest use` and `apk add` run under a `retry`
shell function that the same `RUN` defines; apt-get sets `Acquire::Retries`
and npm `--fetch-retries` (`hack/check-download-retries.sh`, in `make
check`).

Lint, Tests, UI and Vulnerabilities run on pull requests to main and after a
merge to main, each only when its paths change, or on demand; the jobs a pull
request waits for are listed in `.github/required-checks`. No
workflow starts a Kind cluster on its own: *Test Chart* and *E2E Tests* run
only when a human dispatches them, and *Verify Release* when a human does or
*Release* has published a minor. A pushed tag runs *Release*, which runs
every step of `make check` and then builds and publishes. Lint and Tests are
partial, each run its part of `make check` against main; `make check` on a
device is the gate before a merge; it runs
`make ui-test` (the UI workflow's `npm run check`: typecheck, eslint, Prettier
and its tests) too, so a UI change can't merge with what would turn *UI* red
(#1006). *UI* then runs `npm run test:e2e` as well, the built UI in Chromium
against a fake API, which `make check` leaves out as a device may have no
Chromium (thopus#31): run `cd ui && npm run test:e2e` for a change to the UI's
pages, its fixture or its server, and for an update of its packages: the
accessibility rules the pages are held to come with axe-core, so a bump can
turn *UI* red with no page changed (#109).

## Work on the factory: GitHub issues by hand

The relay is retired, and its scripts are gone: the factory works
its own issues in Gitea, through the Crew `thopus`. How that runs is in
[docs/plans/self-hosting.md](../plans/self-hosting.md).

A human who works an issue by hand still finds it on GitHub
(`JairJosafath/thopus`), and `hack/lib/github.sh` does every GitHub call,
with the token from the git credential helper. Sessions hand off through issue
comments (the `handoff` skill).

```bash
hack/lib/github.sh pick            # the issue to work next
hack/lib/github.sh show 14         # an issue, its newest handoff comment and what came after
hack/lib/github.sh take 14         # claim it for this checkout; prints the agent's name and branch
hack/lib/github.sh claims          # who holds which issue, with heartbeat age and branch
THOPUS_HUMAN_CLUSTER=1 hack/lib/github.sh cluster acquire # a human only: lease a pool cluster; prints its name (waits up to 30m; exit 4 names the holders, exit 5 without the opt-in)
hack/lib/github.sh cluster acquire --fresh # the same, on a clean cluster: deletes and recreates the one it leased
hack/lib/github.sh cluster acquire --fresh --bare # the same, with nothing installed: for a release install (getting-started)
hack/lib/github.sh cluster name    # the cluster make uses in this checkout: its lease's, else thopus
hack/lib/github.sh cluster release # drop it once verification is done
hack/lib/github.sh cluster holder  # who holds which cluster
hack/lib/github.sh cluster pool    # each pool cluster: leased, free or not created yet
hack/lib/github.sh labels          # create the status/priority/kind/source labels (safe to repeat)
hack/lib/github.sh yolo on|off|status  # yolo mode: a pull request merges once made (no make check, review or merge turn) until only the Maintainer report is open
```

`pick` chooses by `priority/N`, 1 first: an issue with no priority label counts
as 5, and of several labels the lowest counts. 1 is something broken now, 3 what
makes development itself faster
([docs/plans/done/velocity.md](../plans/done/velocity.md)), 10 last. Within a
number, the oldest `status/in-progress` issue nobody holds goes first, else the
oldest `status/ready` one, skipping issues with a live claim or an open
`Depends on #M`.

`hack/lib/github.sh create --next TITLE FILE kind/<bug|chore|docs>` outside a
worker's session files the issue `status/ready` and reserves nothing. Follow-ups
that need a decision are filed `status/proposed`.

A claim whose heartbeat stays live but whose work shows no progress for
`THOPUS_CLAIM_STALE` (2h; `0` turns it off) is stale: `hack/lib/github.sh stale`
lists such claims, and `stale --apply` sets the issue to
`status/needs-maintainer` with one comment naming the last progress, the holder
and the branch. The claim is left alone, since the live heartbeat says it may
still be worked.

Yolo mode (#1534) is the owner's switch: while it is on, a pull request merges
once it is made, with no `make check`, no review pass, no merge turn and no
bug-fix-test gate; only the closing-keyword refusals stay, since they guard the
issues' state, not the code. `hack/lib/github.sh yolo on` puts the `mode/yolo`
label on the pinned Maintainer report issue, so every device sees the same
answer, and `yolo off` takes it off; `land` and `merge` ask `yolo status` first
and, while it is on, merge at once from any checkout (a branch behind main gets
main merged in by GitHub first). `yolo status` turns the mode off itself when
the Maintainer report is the only open issue.

The simple path (#1524) needs no switch: a pull request that changes only files
nothing but the docs read (`docs/` but `docs/getting-started.md`,
`.claude/skills/`, and `*.md` anywhere but the root README.md and under
`templates/`, `dist/` or `ui/`), under 200 lines in all, merges through `land`
without a heavy-job slot or the merge turn, with `make test-hack` only when one
of them is `docs/dev/testenv.md` or under `.claude/skills/`; `land` says it took
the simple path, and a move of main by such files under the turn is merged in
unchecked the same way.

### Sharing the Kind clusters between checkouts

A human who runs Kind leases a cluster of the device's pool around the steps
that touch it (`THOPUS_HUMAN_CLUSTER=1 hack/lib/github.sh cluster acquire`, then
`cluster release`); agents never do. The pool and its leases are in
[devices.md](devices.md#sharing-the-kind-clusters-between-checkouts).

### Checking a release

The maintainer cuts a release from a sweep with one command:
`hack/release.sh minor`, `patch` or `X.Y.Z`. From origin/main, in a worktree
of its own, it names the version in `dist/chart/Chart.yaml` and in
`docs/getting-started.md` (its `VERSION` and the release its prose names),
merges that bump as a pull request of its own with a merge commit, and pushes
the tag `vX.Y.Z` on the merge commit, so the guide at a tag installs that
tag's release (#370). It refuses a version that isn't above the chart's, or
whose tag already exists. The tag starts *Release*, which first runs
`hack/release.sh --check vX.Y.Z` and builds nothing when the chart or the
guide names another version; `hack/release_test.sh` holds both to that, and
`test/chart/guide_version_test.go` keeps main's guide on the chart's version.

A release that deprecates a version gives its drop issue the date: once the
release is published, the maintainer writes the earliest drop date (the
release's date plus 90 days) into that issue's body. The CRDs' warnings,
the guide and the chart's README name the rule ("a release 90 or more days
after vX.Y.Z"), never the date (#1983). No version is deprecated today:
every kind is served at `v1beta1` alone, `v1alpha1` dropped before thopus's
first release (#1963).

No agent can pull a release (the GHCR packages are private and no device's
gh token has `read:packages`), so a workflow does. Once *Release* has
published `vX.Y.Z`, *Verify Release* (`.github/workflows/verify-release.yml`)
checks it twice, each on a Kind cluster of its own, building nothing.
*Release* dispatches it on main, with `from` empty, for every minor it
publishes (`vX.Y.0`, #1105); `hack/check-workflows.sh` keeps that step and its
condition, and the last step of each workflow, under `if: always()`, that
removes the images it built or pulled from the device's Docker ("Disk space
on WSL"). A patch isn't checked: it ships a fix within the hour on the
upgrade path its minor checked. A human checks any other release by hand:
Actions → Verify Release → Run workflow, or `gh workflow run
verify-release.yml -f tag=vX.Y.Z`. Agents never dispatch it. A failed run on
main files (or comments on) `Release vX.Y.Z fails its check`, ready and
`priority/1`, as for a red main.

The install check installs the published chart and images on a fresh cluster,
waits for the seed's repositories, the runners, the manager and the UI, and
scaffolds the release's `orders-api` sample. Then it follows
[getting-started](../getting-started.md) for the first app: the `ghcr` pull
Secret on `webshop`'s `default` ServiceAccount (it pulls `agent-go` through
it) and `config/samples/first-app/`, set to the release's agent tag and
template refs, until `orders-cli` is scaffolded and its Crew is `Idle`; no
Claude Agent runs, as CI has no Claude token. A tag without `first-app` skips that
part and says so. Then it follows the guide's *Without a token* command for
command: a Brief on the chart's Agent `stand-in` plans, its Crew's stand-in
Tasks merge the issue and "Prepare v0.1.0", the Crew tags `v0.1.0` and the
release run puts the binaries and `SHA256SUMS` on the Gitea release, in up to
75 minutes (#1083). `test/chart/verify_release_guide_test.go` holds that step
to the guide's commands. A tag before v0.24.0, whose stand-in releases
nothing, stops at the Crew's first Task; from v0.24.0 on a Crew without
`tagReleases` fails the step (#1240). Publishing to GitHub isn't checked: it
needs a repository and token of the owner's (#1216).

The upgrade check takes the path a device takes: `helm upgrade` from the
release it already runs. It installs the previous release (the highest
published release below this one; the summary names any tag it skipped for
having none) the same way, with its own `orders-api` sample and its
`first-app` (else the guide's) until `orders-cli`'s Crew is `Idle`, notes what
is there,
and `helm upgrade`s to the new release with the same values. Then it checks
that the CRDs are the new chart's (`kubectl diff` against the CRDs it
renders), that every earlier `c4` and `c4catalog` object is still
there with its phase and its `Ready` condition, that the new manager logs no
`Reconciler error` in its first two minutes (optimistic-lock conflicts
aside), that Secrets `gitea-admin` and `gitea-runner` are unchanged (one
exception: a `gitea-runner` that held an instance token before, with no
`factory.thopus.io/token-owner` annotation, is replaced once by the templates
organization's token the seed stores, and the check wants that one to be
there after), and that
every Gitea repository is still there with its earlier head commit (the seed
may add template tags). The chart up to v0.12.0 recreated its GitProviders,
catalog and Agents as hooks on every upgrade; later ones have the seed apply
them in place, keeping their uid, but objects are still matched by kind,
namespace and name, not uid. On the first release there is no previous one, and the
check is skipped and says so. A release whose chart has no catalog (v0.3.0 and
older) has no `first-app` of its own that works on it, so either check takes
the newest samples that made their own catalog and Agents, from history.

Their results are the run's job summaries and the artifacts
`release-vX.Y.Z-install` and `release-vX.Y.Z-upgrade` (Actions → Verify
Release). When a dispatch on main fails it files `Release vX.Y.Z fails its check` (`status/ready`, `priority/1`), or
comments on the open one; the issue says which check
failed and if the runner ran short of memory or disk. A dispatch on another
branch only reports in its run. Any published release can be checked; add
`--ref <branch>` to try a branch's workflow, and `-f from=vA.B.C` to upgrade
from another release than the one below (the same tag upgrades it to itself,
which tries the check's own steps). The install check takes the `first-app` samples from the ref it runs on, so on main it checks
the guide's current samples against that release.

An upgrade from v0.2.0 is one Verify Release no longer takes: from v0.4.0
on it upgrades from the release just below. What that upgrade alone runs is
the chart's pre-upgrade hook `templates/gitea/keep-secrets.yaml`, which marks
the Secrets `gitea-admin` and `gitea-runner` that a chart up to 0.2.0 rendered
`helm.sh/resource-policy: keep`, so the upgrade keeps Gitea's admin password
and runner token. It renders only on an upgrade whose `lookup` finds those
Secrets owned by the release, so no `helm template` shows it. `make test`
covers it in `test/chart`: `helm template --is-upgrade --dry-run=server`
against envtest's API server, holding such Secrets, must render the hook for
the release's own Secrets alone and nothing on an install; the test creates
what it renders and, as the hook's ServiceAccount, does what its Job's
`kubectl annotate` does; and the seed image the Job runs must still install
kubectl. What it leaves to a node, the Job's pod running, was checked by hand
on Kind in #329; `gh workflow run verify-release.yml -f tag=vX.Y.Z -f
from=v0.2.0` runs the whole upgrade again.

#### The GHCR packages

*Release* pushes each image to `ghcr.io/<owner>/<repository>/<name>` and the
chart to `.../charts/thopus` with the workflow's `GITHUB_TOKEN`, through
`hack/push-release.sh`. A push GHCR refuses fails with `error from registry:
denied`, after the layers went up, when GHCR denies the manifest.

**A first release may hit it once.** v0.32.0 was denied twice: on
`operator` in its first attempt, on `gitea-runner-base` in its second. The
package list showed `gitea-runner-base` created at the second its push was
denied, linked to this repository, by that push itself; six other new
packages pushed fine in the same run, and `operator`, which the first
attempt created, pushed in the second. GHCR can deny the first push of a
package it is creating that moment. So each push that fails is tried again,
up to 4 times, 15, 30 and 60 seconds apart (`PUSH_TRIES`, `PUSH_WAIT`); a
retry is a `::warning::`, and a push that passes on one is a release like
any other.

**What the error says.** `hack/push-release.sh` pushes every image and the
chart whatever happens to the others, then fails the step with one
`::error::` per package still denied after every try, naming the package
and its settings page,
`https://github.com/users/<owner>/packages/container/<repository>%2F<name>/settings`
(`orgs/` for an organization). On that page, *Manage Actions access*:

- If this repository isn't listed with the *Write* role, add it (*Add
  repository*, role *Write*). That is a package that existed before this
  repository pushed to it, under the owner and not connected to it: the
  token may create a package but not write to such a one, and no workflow can
  grant itself the access, so it is the owner's step, once per package.
  *Release* holds no long-lived token to get around it.
- If it is listed with *Write*, as a package this repository created is, the
  denial was GHCR's, and longer than the retries.

Either way, re-run the failed jobs: what pushed pushes again to the same
digest. A push that failed another way (the network, a timeout) gets its own
`::error::` without a settings page.

**Packages stay connected.** Every Dockerfile *Release* builds labels its
image `org.opencontainers.image.source` with the repository (`ARG
IMAGE_SOURCE`, defaulting to `https://github.com/JairJosafath/thopus`;
*Release* passes its own repository, so a fork's images name the fork, and
checks each image's label before it pushes), and GHCR connects a new package
to the repository its label names, whoever pushes it first. The chart's
first `sources` entry is its label: `helm push` writes it as the same
annotation, and *Release* sets it to its own repository before packaging.
`hack/check-image-source.sh` (in `make check`) fails on a Dockerfile
*Release* builds that lacks the label.

GHCR reads the label only from a single image's config, never from inside an
index. The owner pushed a labelled image with `docker buildx` and its default
attestations, which push an index, and the packages came out unconnected. So
*Release* builds with `--provenance=false --sbom=false` and pushes one
manifest per image (its SBOMs and provenance are attested separately, after
the push), and `make docker-buildx`, which pushes a multi-platform index,
sets the source as an annotation on the index and on each manifest too
(`--annotation "index,manifest:org.opencontainers.image.source=..."`). Do the
same in any push of your own: a single-platform `docker build
--provenance=false` and `docker push`, or that annotation.

**A package made by hand needs the access granted.** A package someone
creates outside *Release* (a person's push with their own token, or a push
whose label GHCR didn't read) is not writable by this repository's
`GITHUB_TOKEN` until its *Manage Actions access* lists this repository with
the *Write* role. Add it there before the next release, or *Release* is
denied the package and names it.

**Why there is no preflight.** A check before the hour-long build would have
to tell, for each package, whether this run's token may write to it, and
leave nothing behind. GHCR's token endpoint doesn't tell: it granted push to
`gitea-runner-base`, and its layers went up, before the manifest was denied.
Only a manifest `PUT` asks the question that fails, and one that succeeds
leaves a version in the package; a `PUT` of a manifest whose blobs don't
exist might be refused for either reason, in an order GHCR doesn't document.
And a transient denial of a package that doesn't exist yet is no preflight's
to see. So *Release* retries at the push, and names in one run every package
that still fails.

## Devices

The device's limits (memory, workers, `HEAVY_JOBS`, disk, CPU) and the
self-hosted GitHub runners are in [devices.md](devices.md).

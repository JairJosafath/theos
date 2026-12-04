# The code scanning alerts of 2026-12-04

Goal: answer every open alert in the repository's Security tab (CodeQL and
Scorecard), each fixed in code or dismissed with the reason below.
Done when a local CodeQL run of the default suites finds nothing, and the
dismissed alerts carry the reasons here.

The session's token can't read or dismiss code scanning alerts (403), so the
list came from a screenshot of the Security tab, and the owner dismisses.

CodeQL is verified by the repository's own CodeQL workflow on the pull
request: the session that fixed alert 27 couldn't run a downloaded CodeQL
bundle locally. The evidence is in
[docs/screenshots/security-alerts-27.txt](../screenshots/security-alerts-27.txt).

## CodeQL

| Alert | Rule | Where | Answer |
| --- | --- | --- | --- |
| 27 | go/disabled-certificate-check | cmd/thopus-env/run.go | **Fixed.** The client verified the pinned certificate by hand under `InsecureSkipVerify`; it now leaves verification on, the pinned certificate the only root, for `model.TestEnvServerName`, the one name `model.TestEnvCertificate` gives it (as `internal/adapters/awsenv/probe.go` already did). A failed verification still names the `THOPUS_ENV_<NAME>_CA` that pins the certificate. `TestClientVerifiesThePinnedCertificate`; `TestRunPinsARemoteEnvironmentsCertificate` checks a wrong certificate is refused with that message. |
| 28 | go/command-injection | cmd/thopus-env/serve.go | **Dismiss: won't fix.** Text for the dismissal: *thopus-env serve exists to run the lease holder's command in a test environment (docs/design.md, test environments). It runs only for a request carrying the lease's token (constant-time compared), in the run's own folder, without the token in its environment. The command being the caller's is the feature, not an injection.* |

## Scorecard

| Alerts | Check | Answer |
| --- | --- | --- |
| 34, 35 | Pinned-Dependencies: issue-intake.yml, issue-closed.yml | **Fixed.** `actions/checkout` by commit SHA; `hack/check-workflows.sh` now fails an action by tag. |
| 46 | Pinned-Dependencies: verify-release.yml | **Fixed.** Helm is the Makefile's pinned tarball, checked against its sha256, not `get-helm-4` piped into bash; `hack/check-workflows.sh` now fails a download piped into a shell. |
| 37 | Pinned-Dependencies: hack/gh-runner/Dockerfile | **Fixed.** Pinned by tag and digest, and in `hack/check-pinned-images_test.sh`'s list. |
| 43, 44 | Pinned-Dependencies: hack/agent/Dockerfile npm installs | **Fixed.** Claude Code and Codex install with `npm ci` from `hack/agent/harnesses/package-lock.json`, which holds every package's integrity. `TestDockerContextHasCopiedFiles` checks the build context holds the files a Dockerfile copies. Not built in Docker here (no daemon); `npm ci` and both CLIs' `--version` ran outside it. |
| 33 | Fuzzing | **Fixed.** `FuzzParseAlerts` (AlertSource bodies) and `FuzzReadTree` (thopus-env's tree from the network); their seeds run in `make test`. |
| 36, 38 | Pinned-Dependencies: `FROM ${BASE}` in hack/agent, hack/runner | **Dismiss: false positive.** BASE is our own toolchain image, built by the same release and passed in; its Dockerfile is digest-pinned (`hack/check-pinned-images.sh`, #919). |
| 39 to 42 | Pinned-Dependencies: templates/aws-fargate-ts, templates/go-kubebuilder | **Dismiss: won't fix.** These Dockerfiles are scaffolded into users' repositories, which have no Dependabot on Gitea; a digest there would freeze the base image's security fixes, while the tag gets them on each build. The template's own tag is the pin. |
| 45 | Pinned-Dependencies: `dev` npm install | **Dismiss: won't fix.** `./dev setup` installs a developer's own Claude Code and devcontainer CLI into their `.dev/`; both update themselves, and no image or release uses them. |
| 30, 31, 32, 47, 48, 49 | Branch-Protection, Vulnerabilities, SAST, Code-Review, Maintained, CII-Best-Practices | **The owner's.** Repository settings, review practice, the repository's age, a bestpractices.dev entry; SAST counts pull requests CodeQL didn't run on, which its paths filter leaves out by choice. Vulnerabilities needs Scorecard's own list, which the token can't read. |

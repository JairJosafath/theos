# thopus-session devcontainer feature

Installs `thopus-session`, the thopus Session client, and runs `thopus-session start` on
every start of the devcontainer. The client reads the repository's `.thopus.yaml`,
registers a Session on its Container, and sends a heartbeat every 30 seconds.

Stopping a container only signals its first process, so the `app` service in the
operator's `.devcontainer/compose.yaml` passes SIGTERM on to the client, which then
deletes its Session. A devcontainer without Connectors has no compose file; there,
and whenever a devcontainer dies without a clean stop, the operator marks the
Session `Stale` two minutes after its last heartbeat.

The operator writes this feature into every repository it scaffolds, as
`.devcontainer/thopus-session/`, and references it as `./thopus-session`.

| Option | Default | Meaning |
| --- | --- | --- |
| `binaryUrl` | empty | URL of a linux `thopus-session` binary; `${arch}` becomes `amd64` or `arm64`. The operator sets it from `--session-binary-url`. The same directory must serve a `SHA256SUMS` (in `sha256sum`'s format) that lists the binary: the download is checked against it and refused on a mismatch or without one. The chart's defaults, the UI's `/downloads/` and the GitHub release, both publish it. |
| `version` | `latest` | Module version for `go install`, used when `binaryUrl` is empty and Go is present. |
| `actor` | `human` | `human` or `agent`. |
| `summary` | empty | One line about the work. |
| `signerIdentity` | this repository's Release workflow on a `vX.Y.Z` tag | Regular expression of the certificate identity that signs `SHA256SUMS`. A fork that releases its own sets it. |
| `signerIssuer` | `https://token.actions.githubusercontent.com` | OIDC issuer of that certificate. |

`SHA256SUMS` comes from the same origin as the binary, so the checksum guards
the transport only. The GitHub release also carries `SHA256SUMS.sigstore.json`,
a keyless cosign signature of `SHA256SUMS` with its certificate (#1706). When
`cosign` is on the devcontainer's `PATH` and the origin serves that file, the
feature verifies it as `signerIdentity`'s from `signerIssuer`, and refuses the
download when it doesn't verify. Without `cosign`, or from an origin that
serves no signature (the UI's `/downloads/`, whose files the UI image builds),
the build log says the signature was not checked and the checksum alone
decides.

Installing never fails the devcontainer build: without a binary, or with one
that doesn't match its `SHA256SUMS`, the container still works, it just doesn't
show up as a Session; the build log says why.

The client needs to reach the cluster, with a kubeconfig (`KUBECONFIG` or
`~/.kube/config`) for the project's `c4-session` ServiceAccount, or in-cluster
credentials. In v1 that account can touch any Session in its project.

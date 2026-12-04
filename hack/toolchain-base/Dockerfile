# The minimal toolchain: Node, uv and nothing else the factory itself needs, for
# the e2e hello-world Container and Python projects. Node is there for `npm
# ci` of the harness CLIs in hack/agent/Dockerfile and for JavaScript actions on
# a host-mode runner; bash, curl, git, make and TLS are what the runner
# entrypoint, the runner and agent Dockerfiles, the stand-in agent and its
# `make check` use. uv checks, builds and releases a Python project, with the
# Python its `.python-version` pins, which uv downloads on first use.
#
# UV_IMAGE is pinned here; hack/toolchain-go/Dockerfile pins the same one,
# and hack/toolchain-uv_test.sh (make check) fails when they differ.
ARG UV_IMAGE=ghcr.io/astral-sh/uv:0.12.21@sha256:a7aed3216253ee804de3e2d8afa5073baa1a177335345d43845cd4165e43b711
FROM ${UV_IMAGE} AS uv

FROM node:24.21.0-bookworm-slim@sha256:d6aa754f16b3197301076f047b5def2f02ea1dbbc2ca920407d46d7ec7f87b20

RUN apt-get -o Acquire::Retries=5 update \
 && apt-get -o Acquire::Retries=5 install -y --no-install-recommends \
      bash ca-certificates curl git make \
 && rm -rf /var/lib/apt/lists/*

COPY --from=uv /uv /uvx /usr/local/bin/
RUN uv --version

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE

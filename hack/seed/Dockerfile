# syntax=docker/dockerfile:1
# The seed image: seed.sh plus the templates, run by `make seed` as Job gitea/seed.
# Build it from the repository root; BuildKit then uses Dockerfile.dockerignore
# next to this file instead of the root .dockerignore (which only lets Go in):
#   docker build -f hack/seed/Dockerfile -t thopus/seed:dev .
FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
# apk add retries (#1494): apk itself tries a mirror once.
RUN retry() { for i in 1 2 3 4 5; do "$@" && return; [ "$i" = 5 ] || sleep $((i * 10)); done; return 1; } \
 && retry apk add --no-cache bash ca-certificates curl git jq kubectl openssl
COPY --chmod=0755 hack/seed/seed.sh /usr/local/bin/seed
COPY --chmod=0755 hack/seed/catalog.sh /usr/local/bin/catalog.sh
COPY templates/ /templates/
ENV HOME=/tmp TEMPLATES_DIR=/templates
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/seed"]

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE

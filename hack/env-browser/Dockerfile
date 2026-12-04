# syntax=docker/dockerfile:1
# The browser test environment (docs/plans/done/test-environments.md, T7 and T14):
# Playwright's image, with Chromium, Firefox and WebKit and their system
# libraries, and a virtual display, so a test or picture script that drives a
# browser, VS Code or another Electron app runs: headless as it is, headed
# under `xvfb-run -a`. The operator runs thopus-env serve in it, copied in
# from the thopus-agent image by the lease pod's init container, so this image
# holds nothing of the factory's. Published as thopus/env-browser with each
# release; the chart's browser TestEnvironment names it.
# Build: docker build -t thopus/env-browser:dev hack/env-browser
FROM mcr.microsoft.com/playwright:v1.65.2-noble@sha256:d25b33f3d4d72b7cdc149823ebe8ced8df5d9cd2ceb543cfc92e1bfac071d2e5

# xvfb-run, and the xauth it needs, for headed runs.
RUN apt-get -o Acquire::Retries=5 update \
    && apt-get -o Acquire::Retries=5 install -y --no-install-recommends xauth xvfb \
    && rm -rf /var/lib/apt/lists/*

# Playwright finds the image's browsers here; a project on another
# Playwright version installs its own with npx playwright install, over
# public HTTPS, which the environment's fence allows.
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
WORKDIR /work

# The repository the image comes from. GHCR connects a new package to the
# repository this names, whoever pushes it first, a person included, rather
# than leaving it unconnected under the owner, when the push is this image
# alone: from inside an index (a multi-platform push, or buildx's default
# attestations) GHCR doesn't read it (docs/dev/testenv.md, "The GHCR
# packages"). Release passes its own repository, so a fork's names the fork.
ARG IMAGE_SOURCE=https://github.com/JairJosafath/thopus
LABEL org.opencontainers.image.source=$IMAGE_SOURCE

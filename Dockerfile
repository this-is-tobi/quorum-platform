# syntax=docker/dockerfile:1

# Pinned by digest, not by tag: a tag can move under you, a digest cannot.
# Renovate moves the tag and the digest together.
#
# The web app is built first, by the Bun mise.toml pins, so the image holds the app
# `make web` builds. Vite writes it beside web/, into the Go package
# that embeds it, which the Go stage takes in.
FROM oven/bun:1.5.0@sha256:01967713f1169462f5d7a800801b3371a1061262bb44b9425a9049cee5d8eed8 AS web
WORKDIR /src/web

# The manifest and the lockfile first, for the reason go.mod is: this layer only
# invalidates on a dependency change.
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile

COPY web/ ./
RUN bun run build

FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src

# go.mod and go.sum are copied first so this layer only invalidates on a
# dependency change, not on every source edit.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /src/internal/web/dist/app ./internal/web/dist/app

# TARGETOS and TARGETARCH are buildx's automatic per-platform ARGs; VERSION and
# COMMIT arrive from cd.yml, and from ci.yml's build for a pull request, so
# `quorum-platform version` inside the image matches what it was built from.
# CGO_ENABLED=0: no dynamic link to discover missing in the static base below.
# The cache mount keeps Go's build cache out of the layer, where each build left
# 360 MB behind, and hands it to the next build on the same machine.
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/quorum-platform \
    ./cmd/quorum-platform

# The test OIDC provider, a helper of the tests and of CI that no release builds:
# `docker build --target oidc-test-provider` makes it, and the stage after this
# one stays last, so a build with no --target is still the platform. Nothing in
# it comes from the stages above. It takes only the provider's own package, so a
# change anywhere else in the tree leaves its layers alone.
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS oidc-test-provider-build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY internal/oidctest/ ./internal/oidctest/

ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath \
    -ldflags "-s -w" \
    -o /out/oidc-test-provider \
    ./internal/oidctest/cmd/oidc-test-provider

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS oidc-test-provider

COPY --from=oidc-test-provider-build /out/oidc-test-provider /usr/local/bin/oidc-test-provider

USER 65532:65532

ENTRYPOINT ["/usr/local/bin/oidc-test-provider"]

# quorum-runner, which a CI job runs to submit a result: `docker build --target quorum-runner` makes it,
# and a release publishes it beside the platform's image, as ghcr.io/this-is-tobi/quorum-platform-runner.
# The platform's stage stays last, so a build with no --target is still the platform.
#
# It builds in a stage of its own, as the test provider does, and never takes the web build: the binary
# links the standard library and the two packages named below, and nothing of the app. A change to any
# other package leaves these layers alone. A package the runner starts to import must be copied here,
# which the build of this stage in CI finds on the pull request that adds the import.
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS quorum-runner-build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/quorum-runner/ ./cmd/quorum-runner/
COPY internal/inert/ ./internal/inert/
COPY internal/runner/ ./internal/runner/

# The version and the commit are what `quorum-runner version` prints, as the platform's are.
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/quorum-runner \
    ./cmd/quorum-runner

# The platform's base, for the platform's reasons (the comment on the last stage): the binary alone, with
# a CA bundle for the TLS it speaks to the CI's token service and to the platform, and a numeric user.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS quorum-runner

COPY --from=quorum-runner-build /out/quorum-runner /usr/local/bin/quorum-runner

USER 65532:65532

ENTRYPOINT ["/usr/local/bin/quorum-runner"]

# gcr.io/distroless/static: a CA bundle and the /etc/passwd entry for its
# nonroot user, nothing else: no shell, no package manager, no libc for
# anything to reach. Plain `scratch` would build and then fail every TLS
# handshake the platform makes to its identity provider and its database, with
# no /etc/ssl/certs to verify against.
#
# The Debian 13 variant, because Debian 12 left regular security support for
# its LTS tail. The binary is static, so the base's libc never mattered; what
# the move buys is a base that is still rebuilt on Debian's regular security
# releases.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

COPY --from=build /out/quorum-platform /usr/local/bin/quorum-platform

# Numeric, and explicit rather than relied on: the base image already defaults
# to this user, but a number is what lets Kubernetes check `runAsNonRoot`
# against the image alone, and a hardening choice nobody can see in this file is
# one somebody removes by switching base images without noticing what it cost.
USER 65532:65532

ENTRYPOINT ["/usr/local/bin/quorum-platform"]

# serve is what a container with no arguments does. The chart runs migrate in an init container
# beside it, by naming the command, so the image's own default stays the one that serves.
CMD ["serve"]

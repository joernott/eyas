# syntax=docker/dockerfile:1
# eyas container image: static binary on distroless, running as non-root.
# Build: scripts/build-container.sh (or: docker build --build-arg VERSION=1.2.3 -t eyas .)

ARG GO_VERSION=1.27.4

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X github.com/joernott/eyas/cmd.Version=${VERSION}" -o /out/eyas . \
 && mkdir -p /out/keys

FROM gcr.io/distroless/static-debian13:nonroot
ARG VERSION=dev
LABEL org.opencontainers.image.title="eyas" \
      org.opencontainers.image.description="EYAml Server - web frontend for hiera-eyaml compatible encryption" \
      org.opencontainers.image.source="https://github.com/joernott/eyas" \
      org.opencontainers.image.licenses="BSD-3-Clause" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=build /out/eyas /usr/bin/eyas
COPY --from=build --chown=65532:65532 /out/keys /keys
# TLS is terminated by a reverse proxy (see deploy/docker-compose). To serve
# https directly, mount certificate and key and set EYAS_SSL=true,
# EYAS_SSLCERT and EYAS_SSLKEY.
ENV EYAS_SSL=false \
    EYAS_PORT=8080 \
    EYAS_KEYDIR=/keys \
    EYAS_LOGLEVEL=info
WORKDIR /keys
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --start-interval=1s --retries=3 CMD ["/usr/bin/eyas", "healthcheck"]
ENTRYPOINT ["/usr/bin/eyas"]

#!/usr/bin/env bash
# Build the container image with docker (buildx) or podman.
#
# Environment:
#   IMAGE      image name, default: eyas (e.g. ghcr.io/joernott/eyas)
#   PLATFORMS  comma separated platforms, default: the local platform
#              (multiple platforms need docker buildx and PUSH=1)
#   PUSH=1     push the image instead of loading it locally
#   LATEST=1   also tag the image as "latest" (default for release versions)
source "$(dirname "$0")/lib.sh"
cd "${ROOT}"

IMAGE="${IMAGE:-eyas}"
tags=(-t "${IMAGE}:${VERSION}")
if [ "${LATEST:-}" = "1" ] || { [ -z "${LATEST:-}" ] && [[ "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; }; then
    tags+=(-t "${IMAGE}:latest")
fi
labels=(
    --label "org.opencontainers.image.version=${VERSION}"
    --label "org.opencontainers.image.revision=$(git rev-parse HEAD 2>/dev/null || echo unknown)"
    --label "org.opencontainers.image.created=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
)

if command -v docker >/dev/null 2>&1; then
    args=(buildx build --build-arg "VERSION=${VERSION}" "${tags[@]}" "${labels[@]}")
    [ -n "${PLATFORMS:-}" ] && args+=(--platform "${PLATFORMS}")
    if [ "${PUSH:-0}" = "1" ]; then
        args+=(--push)
    else
        args+=(--load)
    fi
    log "Building ${tags[*]} with docker"
    docker "${args[@]}" .
elif command -v podman >/dev/null 2>&1; then
    args=(build --build-arg "VERSION=${VERSION}" "${tags[@]}" "${labels[@]}")
    [ -n "${PLATFORMS:-}" ] && args+=(--platform "${PLATFORMS}")
    log "Building ${tags[*]} with podman"
    podman "${args[@]}" .
    if [ "${PUSH:-0}" = "1" ]; then
        for ((i = 1; i < ${#tags[@]}; i += 2)); do podman push "${tags[i]}"; done
    fi
else
    die "Neither docker nor podman found"
fi

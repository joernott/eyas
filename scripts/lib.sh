#!/usr/bin/env bash
# Common settings for the eyas build scripts. Source it, don't run it.
#
# Environment:
#   VERSION   version to build, default: derived from "git describe" (v1.2.3 -> 1.2.3)
#   DIST      output directory, default: <repo>/dist
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
DIST="${DIST:-${ROOT}/dist}"
NFPM_VERSION="${NFPM_VERSION:-v2.49.1}"
MODULE="github.com/joernott/eyas"

log() {
    printf '%s [%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$(basename "$0")" "$*" >&2
}

die() {
    log "ERROR: $*"
    exit 1
}

detect_version() {
    if [ -n "${VERSION:-}" ]; then
        VERSION="${VERSION#v}"
        return
    fi
    VERSION="$(git -C "${ROOT}" describe --tags --match 'v[0-9]*' --dirty 2>/dev/null || true)"
    VERSION="${VERSION#v}"
    if [ -z "${VERSION}" ]; then
        VERSION="0.0.0-dev"
    fi
}

ldflags() {
    printf -- '-s -w -X %s/cmd.Version=%s' "${MODULE}" "${VERSION}"
}

# go_build <goos> <goarch> <output>
go_build() {
    local goos="$1" goarch="$2" output="$3"
    log "Building ${output#"${ROOT}"/} (${goos}/${goarch}, version ${VERSION})"
    (cd "${ROOT}" && CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" \
        go build -trimpath -ldflags "$(ldflags)" -o "${output}" .)
}

detect_version
export VERSION
mkdir -p "${DIST}"

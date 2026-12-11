#!/usr/bin/env bash
# Build eyas binaries and release archives.
#
# Usage: scripts/build-binaries.sh [goos/goarch ...]
#   default targets: linux/amd64 linux/arm64 windows/amd64
#
# Creates dist/bin/<goos>_<goarch>/eyas[.exe] and the archives
# dist/eyas_<version>_<goos>_<goarch>.tar.gz (.zip for Windows).
source "$(dirname "$0")/lib.sh"

targets=("$@")
if [ ${#targets[@]} -eq 0 ]; then
    targets=(linux/amd64 linux/arm64 windows/amd64)
fi

make_zip() {
    local archive="$1"; shift
    if command -v zip >/dev/null 2>&1; then
        zip -q -j "${archive}" "$@"
    else
        python3 - "${archive}" "$@" <<'PY'
import os, sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_DEFLATED) as z:
    for f in sys.argv[2:]:
        z.write(f, os.path.basename(f))
PY
    fi
}

for target in "${targets[@]}"; do
    goos="${target%/*}"
    goarch="${target#*/}"
    exe="eyas"
    [ "${goos}" = "windows" ] && exe="eyas.exe"
    bindir="${DIST}/bin/${goos}_${goarch}"
    mkdir -p "${bindir}"
    go_build "${goos}" "${goarch}" "${bindir}/${exe}"

    name="eyas_${VERSION}_${goos}_${goarch}"
    staging="$(mktemp -d)"
    cp "${bindir}/${exe}" "${ROOT}/README.md" "${ROOT}/LICENSE" "${staging}/"
    cp "${ROOT}/packaging/eyas.yaml" "${staging}/eyas.yaml.example"
    if [ "${goos}" = "windows" ]; then
        rm -f "${DIST}/${name}.zip"
        make_zip "${DIST}/${name}.zip" "${staging}"/*
        log "Created ${name}.zip"
    else
        cp "${ROOT}/packaging/eyas.service" "${staging}/"
        tar -C "${staging}" -czf "${DIST}/${name}.tar.gz" .
        log "Created ${name}.tar.gz"
    fi
    rm -rf "${staging}"
done

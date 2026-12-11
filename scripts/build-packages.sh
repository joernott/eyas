    binary="${DIST}/bin/linux_${arch}/eyas"
    if [ ! -x "${binary}" ] || [ "${REBUILD:-1}" = "1" ]; then
        "${ROOT}/scripts/build-binaries.sh" "linux/${arch}"
    fi
    # nfpm does not expand variables in contents.src, so stage the binary
    mkdir -p "${ROOT}/.pkgroot"
    cp "${binary}" "${ROOT}/.pkgroot/eyas"
#!/usr/bin/env bash
# Build RPM and DEB packages with nfpm (https://nfpm.goreleaser.com).
# nfpm is used from PATH or run via "go run" (no installation needed).
#
# Usage: scripts/build-packages.sh [arch ...]   (default: amd64 arm64)
# Linux binaries are built first if dist/bin/linux_<arch>/eyas is missing.
source "$(dirname "$0")/lib.sh"
cd "${ROOT}"

archs=("$@")
if [ ${#archs[@]} -eq 0 ]; then
    archs=(amd64 arm64)
fi

if command -v nfpm >/dev/null 2>&1; then
    nfpm=(nfpm)
else
    nfpm=(go run "github.com/goreleaser/nfpm/v2/cmd/nfpm@${NFPM_VERSION}")
fi

for arch in "${archs[@]}"; do
    export ARCH="${arch}"
    binary="${DIST}/bin/linux_${arch}/eyas"
    if [ ! -x "${binary}" ] || [ "${REBUILD:-1}" = "1" ]; then
        "${ROOT}/scripts/build-binaries.sh" "linux/${arch}"
    fi
    # nfpm does not expand variables in contents.src, so stage the binary.
    mkdir -p "${ROOT}/.pkgroot"
    cp "${binary}" "${ROOT}/.pkgroot/eyas"
    for packager in rpm deb; do
        log "Packaging ${packager} for ${arch}"
        "${nfpm[@]}" package --config packaging/nfpm.yaml --packager "${packager}" --target "${DIST}/"
    done
done
ls -1 "${DIST}"/*.rpm "${DIST}"/*.deb
rm -rf "${ROOT}/.pkgroot"

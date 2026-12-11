#!/usr/bin/env bash
# Run the tests and build binaries, RPM/DEB packages and the container image.
# Set SKIP_TESTS=1 or SKIP_CONTAINER=1 to leave out these steps.
source "$(dirname "$0")/lib.sh"
dir="$(dirname "$0")"

[ "${SKIP_TESTS:-0}" = "1" ] || "${dir}/test.sh"
"${dir}/build-binaries.sh"
REBUILD=0 "${dir}/build-packages.sh"
[ "${SKIP_CONTAINER:-0}" = "1" ] || "${dir}/build-container.sh"

log "Writing checksums"
(cd "${DIST}" && sha256sum ./*.tar.gz ./*.zip ./*.rpm ./*.deb 2>/dev/null | sed 's| \./| |' > SHA256SUMS)
cat "${DIST}/SHA256SUMS"

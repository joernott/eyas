#!/usr/bin/env bash
# Run formatting checks, go vet, golangci-lint (if installed) and the tests.
#
# Environment:
#   COVERAGE=1           write dist/coverage.out and print the coverage summary
#   EYAS_REQUIRE_EYAML=1 fail if the hiera-eyaml compatibility tests can't run
source "$(dirname "$0")/lib.sh"
cd "${ROOT}"

log "Checking formatting"
unformatted="$(gofmt -l .)"
if [ -n "${unformatted}" ]; then
    die "Files need gofmt: ${unformatted}"
fi

log "Running go vet"
go vet ./...

if command -v golangci-lint >/dev/null 2>&1; then
    log "Running golangci-lint"
    golangci-lint run ./...
else
    log "golangci-lint not installed, skipping"
fi

if ! command -v eyaml >/dev/null 2>&1; then
    log "eyaml not installed: hiera-eyaml compatibility tests will be skipped (gem install hiera-eyaml)"
fi

log "Running tests"
args=(-race -count=1)
if [ "${COVERAGE:-0}" = "1" ]; then
    args+=(-coverprofile="${DIST}/coverage.out" -covermode=atomic)
fi
go test "${args[@]}" ./...
if [ "${COVERAGE:-0}" = "1" ]; then
    go tool cover -func="${DIST}/coverage.out" | tail -1
fi

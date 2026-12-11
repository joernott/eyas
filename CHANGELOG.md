# Changelog

## Unreleased (2.0.0)

### Changed

- Encryption is done natively in Go (PKCS7, AES-256-CBC, RSA), compatible with
  hiera-eyaml. The `eyaml` binary and Ruby are no longer needed.
- Go 1.27, current versions of all modules; `julienschmidt/httprouter` replaced by
  the standard library router, `gopkg.in/yaml.v3` by `go.yaml.in/yaml/v3`.
- Frontend rewritten without jQuery/jQuery UI in plain JavaScript; the upstream
  LCARS files are used unmodified, eyas specific styles moved to `eyas.css`.
  The layout adapts to the window width.
- Static files are served from `/` instead of `/static/`.
- Environment variables need the prefix `EYAS_` (e.g. `EYAS_PORT`).
- The config file is optional unless `--config` is given explicitly.
- API errors are returned as `{"id", "message", "error"}` with proper HTTP status codes.

### Added

- Options `--bind`, `--sslcert` and `--sslkey`; commands `version` and `healthcheck`.
- `/api/version` and `/healthz` endpoints, security headers (CSP etc.),
  request size limit, graceful shutdown.
- CSV: proper CSV parsing (quoted fields), tab separator, option to skip a header line.
- Output view with copy and download buttons.
- DEB packages, RPM/DEB built with nfpm including a hardened systemd service.
- Container image (`ghcr.io/joernott/eyas`) and a docker compose example with
  traefik and Let's Encrypt.
- Build scripts in `scripts/`, GitHub workflows for CI and releases, Dependabot.
- Unit tests and compatibility tests against the original hiera-eyaml.

### Fixed

- YAML encryption: nested values, lists and numbers are encrypted, the document
  structure is kept and the result is a valid hiera YAML file. Previously only
  top level strings were encrypted, in random order, and keys from the wrong
  directory were used.
- CSV encryption did not receive the CSV data from the form and failed on empty lines.
- Key names are validated (no path traversal).
- Passwords are no longer written to the debug log.
- Encrypted output is no longer inserted into the page as HTML.
- Logging to a file failed because the file was opened read-only.
- A missing key directory did not stop the server.

## 1.0.1 and earlier

See the git history.

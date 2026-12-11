# EYaS - EYaml Server

EYaS is a web frontend for [hiera-eyaml](https://github.com/voxpupuli/hiera-eyaml)
compatible encryption. Users can encrypt passwords for hiera without installing
eyaml or getting the public keys of the puppet servers, and lazy administrators
can encrypt a whole hiera YAML file or a CSV export of a password manager for
several puppet servers at once.

EYaS encrypts natively in Go. The values are identical in structure to those of
`eyaml encrypt` (PKCS7 with AES-256-CBC and RSA key transport) and are decrypted
by hiera-eyaml as usual. Neither eyaml nor Ruby are needed.

## Features

- Encrypt a **single value**, all values of a **YAML** file or a **CSV** list.
- Encrypt for **several PKCS7 keys** (puppet servers) in one go.
- **Block** (folded, 60 columns, as `eyaml encrypt -o block`) or **string** output.
- YAML: nested hashes and arrays are encrypted, keys, comments and order are kept;
  booleans, empty values, already encrypted values and `lookup_options` are left alone.
- Packages for RHEL/Fedora (RPM) and Debian/Ubuntu (DEB), binaries for Linux and
  Windows, and a container image.
- LCARS user interface, because why not.

## Installation

Packages, archives and checksums are published on the
[release page](https://github.com/joernott/eyas/releases).

### RPM (RHEL, Rocky, Alma, Fedora)

```sh
sudo dnf install ./eyas-<version>-1.x86_64.rpm
```

### DEB (Debian, Ubuntu)

```sh
sudo apt install ./eyas_<version>-1_amd64.deb
```

The packages install

| Path | Content |
| --- | --- |
| `/usr/bin/eyas` | the server |
| `/etc/eyas/eyas.yaml` | configuration (kept on updates) |
| `/etc/eyas/keys/` | one directory per puppet server with its `public_key.pkcs7.pem` |
| `/etc/eyas/ssl/` | place for `server.crt` and `server.key` |
| `/usr/lib/systemd/system/eyas.service` | systemd service running as user `eyas` |

After adding keys and a certificate:

```sh
sudo systemctl enable --now eyas.service
```

### Binary archive (other Linux distributions, Windows)

Unpack `eyas_<version>_linux_<arch>.tar.gz` (or the Windows `.zip`), copy
`eyas.yaml.example` to `eyas.yaml` and adapt it. The Linux archive contains
the systemd unit `eyas.service`, which expects the binary in `/usr/bin` and the
configuration in `/etc/eyas`.

### Container

```sh
docker run -d -p 8080:8080 -v ./keys:/keys:ro ghcr.io/joernott/eyas:latest
```

The image listens on port 8080 **without TLS** and is meant to run behind a TLS
terminating reverse proxy. [deploy/docker-compose](deploy/docker-compose/) contains
a complete example with [traefik](https://traefik.io/) and Let's Encrypt
certificates. To serve https directly, mount certificate and key and set
`EYAS_SSL=true`, `EYAS_SSLCERT` and `EYAS_SSLKEY`.

## Configuration

Settings are read from command line flags, environment variables with the
prefix `EYAS_` and the config file, in this order of precedence.

| Flag | Environment | Default | Description |
| --- | --- | --- | --- |
| `--config` | | `eyas.yaml` | Config file. Optional, unless given explicitly. |
| `-b`, `--bind` | `EYAS_BIND` | (all) | Address to listen on |
| `-p`, `--port` | `EYAS_PORT` | `8443` | Port to listen on |
| `-s`, `--ssl` | `EYAS_SSL` | `true` | Serve https |
| `--sslcert` | `EYAS_SSLCERT` | `ssl/server.crt` | Certificate (PEM) |
| `--sslkey` | `EYAS_SSLKEY` | `ssl/server.key` | Private key (PEM, unencrypted) |
| `-k`, `--keydir` | `EYAS_KEYDIR` | `keys` | Directory with the PKCS7 public keys |
| `-l`, `--logfile` | `EYAS_LOGFILE` | (stderr) | Log file (JSON) |
| `-L`, `--loglevel` | `EYAS_LOGLEVEL` | `info` | panic, fatal, error, warn, info, debug, trace |

Example `eyas.yaml`: see [packaging/eyas.yaml](packaging/eyas.yaml).

Without TLS, passwords are transmitted in clear text. Only use `--ssl=false`
behind a reverse proxy that terminates TLS.

Further commands: `eyas version` prints the version, `eyas healthcheck` checks
the `/healthz` endpoint of the local server (used by the container health check).

### Keys

For every puppet server to encrypt for, the key directory contains a
sub directory with the server's public key `public_key.pkcs7.pem` (on the puppet
server usually `/etc/puppetlabs/puppet/eyaml/public_key.pkcs7.pem`). The names of
the sub directories are shown in the UI. Keys can be added or removed while EYaS
is running.

```text
keys/
├── puppet-prod/public_key.pkcs7.pem
└── puppet-test/public_key.pkcs7.pem
```

EYaS never needs the private keys.

## Usage

The menu on the left offers:

- **Single key**: enter the hiera key (e.g. `mymodule::mypassword`), the password
  twice, the output format and one or more keys.
- **YAML**: paste a hiera YAML file. All string and number values are encrypted.
  Numbers become strings, as eyaml only stores strings.
- **CSV**: paste CSV data and specify the key and password columns (starting at 0),
  the separator (a single character, `\t` for tab) and whether to skip a header line.
- **Output**: the result for each selected key, with buttons to copy or download it.

### API

The UI uses a small JSON API, which can also be used directly. Encryption
requests are `application/x-www-form-urlencoded` POSTs; `use` may be repeated.

| Endpoint | Parameters |
| --- | --- |
| `GET /api/keys` | |
| `GET /api/version` | |
| `POST /api/encrypt/single` | `key`, `password1`, `password2` (optional), `output`, `use` |
| `POST /api/encrypt/yaml` | `yaml`, `output`, `use` |
| `POST /api/encrypt/csv` | `csv`, `keycol`, `passcol`, `separator`, `header`, `output`, `use` |
| `GET /healthz` | |

```sh
curl -s https://eyas.example.com/api/encrypt/single \
  -d key=mymodule::password --data-urlencode password1='s3cret' \
  -d output=string -d use=puppet-prod
```

Responses have the form `{"error": null, "data": {"puppet-prod": "..."}}`; errors
set `error` to `{"id": "...", "message": "...", "error": "..."}`.

## Development

Requirements: Go 1.27, bash. Docker or podman for the container.

| Script | Purpose |
| --- | --- |
| `scripts/test.sh` | gofmt, go vet, golangci-lint (if installed) and the tests with race detector. `COVERAGE=1` writes `dist/coverage.out`. |
| `scripts/build-binaries.sh` | Binaries and archives for linux/amd64, linux/arm64 and windows/amd64 in `dist/`. |
| `scripts/build-packages.sh` | RPM and DEB packages via [nfpm](https://nfpm.goreleaser.com/) (used from `PATH` or run with `go run`). |
| `scripts/build-container.sh` | Container image (`IMAGE`, `PLATFORMS`, `PUSH=1`). |
| `scripts/build-all.sh` | All of the above plus `dist/SHA256SUMS`. |

The version is taken from `git describe` (tag `v1.2.3` → `1.2.3`) or the
`VERSION` environment variable.

If [hiera-eyaml](https://github.com/voxpupuli/hiera-eyaml) is installed
(`gem install hiera-eyaml`), the tests also verify that the original eyaml CLI
decrypts what EYaS encrypts. CI always runs these compatibility tests.

### CI and releases

- [CI](.github/workflows/ci.yml) runs on every push and pull request: lint, tests
  (Linux incl. hiera-eyaml compatibility, Windows), builds of binaries, packages
  and container, a container smoke test and package installation tests on
  Rocky Linux 9/10, Debian 13 and Ubuntu 24.04.
- [Release](.github/workflows/release.yml) runs on tags `v*`: CI, then it
  publishes archives, RPM/DEB packages and checksums as a GitHub release and
  pushes the multi-arch image `ghcr.io/joernott/eyas:<version>` (and `latest`).

```sh
git tag -a v2.0.0 -m "eyas 2.0.0" && git push origin v2.0.0
```

## License

BSD 3-Clause, see [LICENSE](LICENSE).

The UI uses [LCARS](https://github.com/joernweissenborn/lcars) by Joern
Weissenborn et al. (MIT, see [doc/lcars.LICENSE.txt](doc/lcars.LICENSE.txt));
`web/css/lcars.min.css`, `web/js/lcars_audio.js` and `web/audio/` are the
unmodified upstream files (last upstream change: January 2021). EYaS specific
styles are in `web/css/eyas.css`.

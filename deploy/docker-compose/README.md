# eyas with docker compose and traefik

This example runs eyas behind [traefik](https://traefik.io/) which terminates
TLS with certificates from Let's Encrypt (ACME TLS-ALPN challenge) and
redirects http to https.

## Setup

1. DNS: point the host name for eyas (e.g. `eyas.example.com`) to the docker host.
   Ports 80 and 443 must be reachable from the internet.
2. Configuration:
   ```sh
   cp .env.example .env
   vi .env   # set EYAS_HOSTNAME and ACME_EMAIL
   ```
3. Keys: create one directory per puppet server below `keys/` containing its
   public key (`/etc/puppetlabs/puppet/eyaml/public_key.pkcs7.pem` on the puppet server):
   ```sh
   mkdir -p keys/puppet1
   cp public_key.pkcs7.pem keys/puppet1/
   ```
   Keys can be added or removed while eyas is running.
4. Start:
   ```sh
   docker compose up -d
   docker compose logs -f
   ```

While testing, set `ACME_CA_SERVER` to the Let's Encrypt staging server to
avoid rate limits; remove the `letsencrypt` volume
(`docker compose down -v`) when switching back to the production CA.

## Access control

eyas only encrypts with public keys, so it never reveals secrets. Still, you
may want to restrict who can use it. Set `EYAS_AUTH_MIDDLEWARE=,eyas-auth`
and `EYAS_BASIC_AUTH` in `.env` to enable basic authentication in traefik, or
add an IP allow list middleware.

## Existing traefik

If traefik already runs on the host, remove the `traefik` service, attach the
`eyas` service to traefik's network and adapt the router labels
(`entrypoints`, `certresolver`) to your traefik configuration.

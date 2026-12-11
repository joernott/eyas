#!/bin/sh
# Create the eyas system user and group.
set -e
if ! getent group eyas >/dev/null 2>&1; then
    groupadd --system eyas
fi
if ! getent passwd eyas >/dev/null 2>&1; then
    useradd --system --gid eyas --home-dir /etc/eyas --no-create-home \
        --shell /usr/sbin/nologin --comment "EYAml Server" eyas
fi
exit 0

#!/bin/sh
# Reload systemd after the unit file has been removed. The eyas user and
# /etc/eyas (keys, certificates) are kept on purpose.
set -e
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload >/dev/null 2>&1 || true
fi
exit 0

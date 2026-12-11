#!/bin/sh
# Reload systemd and restart eyas on upgrades if it was running.
# Called with "1"/"2" (rpm install/upgrade) or "configure" (deb).
set -e
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload >/dev/null 2>&1 || true
    if systemctl is-active --quiet eyas.service; then
        systemctl try-restart eyas.service >/dev/null 2>&1 || true
    fi
fi
exit 0

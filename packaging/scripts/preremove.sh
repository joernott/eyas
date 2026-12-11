#!/bin/sh
# Stop and disable eyas when the package is removed (not on upgrades).
# Called with "0" (rpm erase) / "1" (rpm upgrade) or "remove"/"upgrade" (deb).
set -e
case "$1" in
    0|remove|purge)
        if [ -d /run/systemd/system ]; then
            systemctl disable --now eyas.service >/dev/null 2>&1 || true
        fi
        ;;
esac
exit 0

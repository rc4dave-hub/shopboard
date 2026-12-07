#!/bin/sh
# Starts Shopboard as PUID:PGID (default 568, the TrueNAS SCALE apps user)
# when the container is launched as root. If you set a compose `user:`,
# this skips the chown and runs as that user.
set -eu
PUID="${PUID:-568}"
PGID="${PGID:-568}"
mkdir -p /data/attachments
if [ "$(id -u)" = "0" ]; then
  chown -R "${PUID}:${PGID}" /data
  exec su-exec "${PUID}:${PGID}" /usr/local/bin/shopboard
fi
exec /usr/local/bin/shopboard

#!/usr/bin/env bash
# Encrypted restic backup of a hivestash-db, including .git and attachments.
# Set RESTIC_REPOSITORY (away from the Git host) and RESTIC_PASSWORD_FILE.
set -euo pipefail
db=${1:?usage: backup.sh <hivestash-db>}
: "${RESTIC_REPOSITORY:?}" "${RESTIC_PASSWORD_FILE:?}"
[ -f "$db/config" ] || { echo "not a hivestash-db: $db" >&2; exit 1; }
restic cat config >/dev/null 2>&1 || restic init
cd "$db"
restic backup --tag hivestash-db .
restic check

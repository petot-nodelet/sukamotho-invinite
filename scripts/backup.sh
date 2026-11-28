#!/usr/bin/env bash
# Safe SQLite + uploads backup. Prefer running while app is idle or via sqlite backup API.
set -euo pipefail
DATA_DIR="${DATA_DIR:-/var/lib/sukamoto}"
BACKUP_ROOT="${BACKUP_ROOT:-/var/lib/sukamoto/backups}"
STAMP="$(date +%Y%m%d-%H%M%S)"
DEST="$BACKUP_ROOT/$STAMP"
mkdir -p "$DEST"
if command -v sqlite3 >/dev/null 2>&1; then
  sqlite3 "$DATA_DIR/sukamoto.db" ".backup '$DEST/sukamoto.db'"
else
  cp -a "$DATA_DIR/sukamoto.db" "$DEST/sukamoto.db"
fi
if [ -d "$DATA_DIR/uploads" ]; then
  tar -C "$DATA_DIR" -czf "$DEST/uploads.tar.gz" uploads
fi
echo "Backup written to $DEST"

#!/usr/bin/env sh
# Ежедневное резервное копирование PostgreSQL с хранением 30 дней (проектный документ §6.4).
set -eu

BACKUP_DIR="${BACKUP_DIR:-/var/backups/unitrack}"
RETENTION_DAYS="${RETENTION_DAYS:-30}"
COMPOSE_FILE="${COMPOSE_FILE:-infra/docker-compose.yml}"

mkdir -p "$BACKUP_DIR"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
TARGET="$BACKUP_DIR/unitrack-$STAMP.sql.gz"
TMP="$TARGET.tmp"

echo "[backup] создание копии $TARGET"
docker compose -f "$COMPOSE_FILE" exec -T postgres \
  pg_dump -U unitrack -d unitrack --no-owner --no-privileges \
  | gzip -9 > "$TMP"

mv "$TMP" "$TARGET"
find "$BACKUP_DIR" -name 'unitrack-*.sql.gz' -type f -mtime +"$RETENTION_DAYS" -delete
echo "[backup] готово: $TARGET"

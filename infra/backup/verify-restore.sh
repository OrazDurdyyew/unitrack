#!/usr/bin/env sh
# Еженедельная проверка восстановления последней резервной копии в отдельный контейнер (§6.4).
set -eu

BACKUP_DIR="${BACKUP_DIR:-/var/backups/unitrack}"
LATEST="$(ls -1t "$BACKUP_DIR"/unitrack-*.sql.gz 2>/dev/null | head -n 1 || true)"

if [ -z "$LATEST" ]; then
  echo "[verify] резервные копии в $BACKUP_DIR не найдены" >&2
  exit 1
fi

CONTAINER="unitrack-restore-check-$$"
cleanup() {
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "[verify] проверка восстановления $LATEST"
docker run -d --name "$CONTAINER" \
  -e POSTGRES_USER=unitrack \
  -e POSTGRES_PASSWORD=verify \
  -e POSTGRES_DB=unitrack \
  postgres:17-alpine >/dev/null

until docker exec "$CONTAINER" pg_isready -U unitrack -d unitrack >/dev/null 2>&1; do
  sleep 1
done

gzip -dc "$LATEST" | docker exec -i "$CONTAINER" psql -v ON_ERROR_STOP=1 -U unitrack -d unitrack >/dev/null
COUNT="$(docker exec "$CONTAINER" psql -tAc "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public';" -U unitrack -d unitrack)"
echo "[verify] восстановление успешно, таблиц в public: $COUNT"

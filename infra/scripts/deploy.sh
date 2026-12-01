#!/usr/bin/env sh
# Обновление и запуск UniTrack на сервере института одной командой (§6.4).
set -eu

COMPOSE_FILE="${COMPOSE_FILE:-infra/docker-compose.yml}"
HEALTH_URL="${HEALTH_URL:-http://127.0.0.1:8080/api/v1/ready}"

echo "[deploy] сборка и запуск контейнеров"
docker compose -f "$COMPOSE_FILE" up -d --build --remove-orphans

echo "[deploy] ожидание готовности $HEALTH_URL"
i=0
while [ "$i" -lt 30 ]; do
  if curl -fsS "$HEALTH_URL" >/dev/null 2>&1; then
    echo "[deploy] сервер готов"
    exit 0
  fi
  i=$((i + 1))
  sleep 2
done

echo "[deploy] сервер не ответил за 60 секунд" >&2
docker compose -f "$COMPOSE_FILE" logs --tail=50 api
exit 1

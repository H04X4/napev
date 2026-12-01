#!/usr/bin/env bash
# Builds and runs all backend services locally, without Docker.
#   ./scripts/dev.sh            start everything (Ctrl+C stops all)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/backend/bin"
LOGS="$ROOT/backend/data/logs"

if [[ ! -f "$ROOT/.env" ]]; then
  echo "Нет файла .env — скопируйте .env.example в .env и заполните." >&2
  exit 1
fi
set -a
# shellcheck disable=SC1091
source "$ROOT/.env"
set +a

db_url() { echo "${PG_URL}/napev_$1?${PG_OPTIONS:-sslmode=disable}"; }

echo "→ Базы данных"
for db in auth billing generation analytics notify; do
  if ! psql "${PG_URL}/postgres" -tAc "SELECT 1 FROM pg_database WHERE datname = 'napev_${db}'" | grep -q 1; then
    psql "${PG_URL}/postgres" -qc "CREATE DATABASE napev_${db}"
    echo "  создана napev_${db}"
  fi
done

echo "→ Сборка"
mkdir -p "$BIN" "$LOGS" "$ROOT/backend/data/media"
(cd "$ROOT/backend" && for svc in gateway auth billing generation analytics notify; do
  go build -o "$BIN/$svc" "./services/$svc/cmd"
done)

PIDS=()
start() {
  local name="$1"; shift
  env "$@" "$BIN/$name" > >(sed "s/^/[$name] /") 2>&1 &
  PIDS+=($!)
}
stop_all() {
  echo; echo "→ Останавливаю сервисы"
  kill "${PIDS[@]}" 2>/dev/null || true
  wait 2>/dev/null || true
}
trap stop_all INT TERM EXIT

echo "→ Запуск"
start analytics  HTTP_ADDR=:8084 DATABASE_URL="$(db_url analytics)"
start notify     HTTP_ADDR=:8085 DATABASE_URL="$(db_url notify)"
start auth       HTTP_ADDR=:8081 DATABASE_URL="$(db_url auth)"       ANALYTICS_URL=http://localhost:8084 \
                 GENERATION_URL=http://localhost:8083 NOTIFY_URL=http://localhost:8085
start billing    HTTP_ADDR=:8082 DATABASE_URL="$(db_url billing)"    ANALYTICS_URL=http://localhost:8084 \
                 NOTIFY_URL=http://localhost:8085
start generation HTTP_ADDR=:8083 DATABASE_URL="$(db_url generation)" ANALYTICS_URL=http://localhost:8084 \
                 BILLING_URL=http://localhost:8082 MEDIA_DIR="$ROOT/backend/data/media" NOTIFY_URL=http://localhost:8085
start gateway    HTTP_ADDR=:8080 AUTH_URL=http://localhost:8081 BILLING_URL=http://localhost:8082 \
                 GENERATION_URL=http://localhost:8083 ANALYTICS_URL=http://localhost:8084 NOTIFY_URL=http://localhost:8085

echo "  Gateway:  http://localhost:8080"
echo "  Админка:  cd admin-web && npm run dev → http://localhost:5173"
wait

#!/usr/bin/env bash
# Prepares the server layout. Idempotent: safe to run on every deploy.
# Runs as root on the server; deploy/deploy.sh uploads and calls it.
#
#   /opt/napev/releases/<version>/{bin,admin}   immutable releases
#   /opt/napev/current -> releases/<version>    active release
#   /etc/napev/<service>.env                     config and secrets (root:napev 640)
#   /var/lib/napev/media                         generated audio (napev)
#   /var/backups/napev/<date>/                   nightly database dumps
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
DOMAIN="${DOMAIN:-maxinternet.fun}"
ETC=/etc/napev
LEGACY_ENV=/opt/napev/.env

log() { printf '\033[36m→\033[0m %s\n' "$*"; }

# --- user and directories ----------------------------------------------------
if ! id napev >/dev/null 2>&1; then
  log "системный пользователь napev"
  useradd --system --home-dir /var/lib/napev --shell /usr/sbin/nologin napev
fi
install -d -m 755 /opt/napev /opt/napev/releases
install -d -m 750 -o napev -g napev /var/lib/napev /var/lib/napev/media
install -d -m 750 -o root -g napev "$ETC"

# --- secrets: reuse existing values, generate what is missing ----------------
legacy() { [ -f "$LEGACY_ENV" ] && grep -E "^$1=" "$LEGACY_ENV" | head -1 | cut -d= -f2- || true; }
current() { grep -hE "^$1=" "$ETC"/*.env 2>/dev/null | head -1 | cut -d= -f2- || true; }
pick() { # pick KEY DEFAULT: current config, then the old single .env, then the default
  local v; v="$(current "$1")"; [ -n "$v" ] || v="$(legacy "$1")"; [ -n "$v" ] || v="$2"; printf '%s' "$v"
}

JWT_SECRET="$(pick JWT_SECRET "$(openssl rand -hex 32)")"
INTERNAL_TOKEN="$(pick INTERNAL_TOKEN "$(openssl rand -hex 32)")"
ADMIN_EMAIL="$(pick ADMIN_EMAIL "admin@${DOMAIN}")"
ADMIN_PASSWORD="$(pick ADMIN_PASSWORD "$(openssl rand -hex 8)")"
BILLING_SECRET_KEY="$(pick BILLING_SECRET_KEY "$(openssl rand -hex 32)")"

# The database password is rotated once when moving to this layout.
if [ ! -f "$ETC/.db_password" ]; then
  log "новый пароль БД для роли napev"
  openssl rand -hex 24 > "$ETC/.db_password"
  chmod 600 "$ETC/.db_password"
  runuser -u postgres -- psql -qc "ALTER ROLE napev WITH PASSWORD '$(cat "$ETC/.db_password")'"
fi
DB_PASS="$(cat "$ETC/.db_password")"
log "роль napev без прав суперпользователя"
runuser -u postgres -- psql -qc "ALTER ROLE napev NOSUPERUSER NOCREATEDB NOCREATEROLE"
for db in auth billing generation analytics notify; do
  runuser -u postgres -- psql -tAc "SELECT 1 FROM pg_database WHERE datname='napev_${db}'" | grep -q 1 \
    || runuser -u postgres -- psql -qc "CREATE DATABASE napev_${db} OWNER napev"
done
dsn() { echo "postgres://napev:${DB_PASS}@127.0.0.1:5432/napev_$1?sslmode=disable"; }

write_env() { # write_env FILE: content from stdin, owned root:napev 640
  local tmp; tmp="$(mktemp)"; cat > "$tmp"
  install -m 640 -o root -g napev "$tmp" "$ETC/$1"; rm -f "$tmp"
}

log "конфиги сервисов в $ETC"
write_env gateway.env <<EOF
HTTP_ADDR=127.0.0.1:8080
LOG_FORMAT=json
JWT_SECRET=${JWT_SECRET}
INTERNAL_TOKEN=${INTERNAL_TOKEN}
AUTH_URL=http://127.0.0.1:8081
BILLING_URL=http://127.0.0.1:8082
GENERATION_URL=http://127.0.0.1:8083
ANALYTICS_URL=http://127.0.0.1:8084
NOTIFY_URL=http://127.0.0.1:8085
CORS_ORIGINS=https://${DOMAIN}
TRUST_PROXY=true
RATE_LIMIT_RPS=$(pick RATE_LIMIT_RPS 20)
RATE_LIMIT_BURST=$(pick RATE_LIMIT_BURST 60)
EOF

write_env auth.env <<EOF
HTTP_ADDR=127.0.0.1:8081
LOG_FORMAT=json
DATABASE_URL=$(dsn auth)
JWT_SECRET=${JWT_SECRET}
INTERNAL_TOKEN=${INTERNAL_TOKEN}
ANALYTICS_URL=http://127.0.0.1:8084
GENERATION_URL=http://127.0.0.1:8083
NOTIFY_URL=http://127.0.0.1:8085
ADMIN_EMAIL=${ADMIN_EMAIL}
ADMIN_PASSWORD=${ADMIN_PASSWORD}
VK_CLIENT_ID=$(pick VK_CLIENT_ID "")
YANDEX_CLIENT_ID=$(pick YANDEX_CLIENT_ID "")
EOF

write_env billing.env <<EOF
HTTP_ADDR=127.0.0.1:8082
LOG_FORMAT=json
DATABASE_URL=$(dsn billing)
INTERNAL_TOKEN=${INTERNAL_TOKEN}
ANALYTICS_URL=http://127.0.0.1:8084
NOTIFY_URL=http://127.0.0.1:8085
PUBLIC_BASE_URL=https://${DOMAIN}
APP_RETURN_URL=napev://payment
PAYMENT_PROVIDER=$(pick PAYMENT_PROVIDER yoomoney)
YOOMONEY_CLIENT_ID=$(pick YOOMONEY_CLIENT_ID "")
YOOMONEY_CLIENT_SECRET=$(pick YOOMONEY_CLIENT_SECRET "")
# Encrypts the wallet token and notification secret stored in the database. Don't change it.
BILLING_SECRET_KEY=${BILLING_SECRET_KEY}
# Optional: pin the wallet (4100…). The notification secret is normally entered in the admin panel.
YOOMONEY_WALLET=$(pick YOOMONEY_WALLET "")
YOOMONEY_NOTIFICATION_SECRET=$(pick YOOMONEY_NOTIFICATION_SECRET "")
YOOKASSA_SHOP_ID=$(pick YOOKASSA_SHOP_ID "")
YOOKASSA_SECRET_KEY=$(pick YOOKASSA_SECRET_KEY "")
EOF

write_env generation.env <<EOF
HTTP_ADDR=127.0.0.1:8083
LOG_FORMAT=json
DATABASE_URL=$(dsn generation)
INTERNAL_TOKEN=${INTERNAL_TOKEN}
ANALYTICS_URL=http://127.0.0.1:8084
NOTIFY_URL=http://127.0.0.1:8085
BILLING_URL=http://127.0.0.1:8082
MEDIA_DIR=/var/lib/napev/media
LYRICS_PROVIDER=$(pick LYRICS_PROVIDER template)
BOPPY_BASE_URL=$(pick BOPPY_BASE_URL https://boppy.me)
BOPPY_MODEL=$(pick BOPPY_MODEL AceStep_1_5_XL_Turbo_INT8)
BOPPY_BPM=$(pick BOPPY_BPM 120)
SONG_DURATION_SEC=$(pick SONG_DURATION_SEC 120)
WORKER_CONCURRENCY=$(pick WORKER_CONCURRENCY 2)
EOF

write_env analytics.env <<EOF
HTTP_ADDR=127.0.0.1:8084
LOG_FORMAT=json
DATABASE_URL=$(dsn analytics)
INTERNAL_TOKEN=${INTERNAL_TOKEN}
REPORT_TIMEZONE=Europe/Moscow
EOF

write_env notify.env <<EOF
HTTP_ADDR=127.0.0.1:8085
LOG_FORMAT=json
DATABASE_URL=$(dsn notify)
INTERNAL_TOKEN=${INTERNAL_TOKEN}
EOF

# --- retire the old single-directory layout ----------------------------------
# Old per-service units (napev-auth.service, …); the backup unit belongs to this layout.
OLD_UNITS=$(ls /etc/systemd/system/napev-*.service 2>/dev/null | grep -v '/napev-backup.service$' || true)
if [ -n "$OLD_UNITS" ] || [ -f "$LEGACY_ENV" ]; then
  LEGACY="/opt/napev/legacy-$(date +%Y%m%d-%H%M%S)"
  log "старая раскладка переезжает в $LEGACY"
  install -d -m 700 "$LEGACY"
  for unit in $OLD_UNITS; do
    systemctl disable --now "$(basename "$unit")" >/dev/null 2>&1 || true
    mv "$unit" "$LEGACY/"
  done
  if [ -d /opt/napev/data/media ]; then
    cp -an /opt/napev/data/media/. /var/lib/napev/media/ 2>/dev/null || true
    chown -R napev:napev /var/lib/napev/media
  fi
  for item in bin src data .env; do
    [ -e "/opt/napev/$item" ] && mv "/opt/napev/$item" "$LEGACY/"
  done
fi

# --- systemd -----------------------------------------------------------------
log "systemd: napev@.service, napev.target, бэкапы"
install -m 644 "$HERE/napev@.service" /etc/systemd/system/napev@.service
install -m 644 "$HERE/napev.target" /etc/systemd/system/napev.target
install -m 755 "$HERE/napev-backup.sh" /usr/local/sbin/napev-backup
install -m 644 "$HERE/napev-backup.service" /etc/systemd/system/napev-backup.service
install -m 644 "$HERE/napev-backup.timer" /etc/systemd/system/napev-backup.timer
systemctl daemon-reload
for svc in gateway auth billing generation analytics notify; do
  systemctl enable "napev@${svc}.service" >/dev/null 2>&1
done
systemctl enable napev.target napev-backup.timer >/dev/null 2>&1
systemctl start napev-backup.timer

# --- nginx ---------------------------------------------------------------------
log "nginx"
sed "s/__DOMAIN__/${DOMAIN}/g" "$HERE/nginx-napev.conf" > /etc/nginx/sites-available/napev
chmod 644 /etc/nginx/sites-available/napev
install -m 644 "$HERE/napev-headers.conf" /etc/nginx/snippets/napev-headers.conf
ln -sfn /etc/nginx/sites-available/napev /etc/nginx/sites-enabled/napev
nginx -t -q

echo "setup ok"

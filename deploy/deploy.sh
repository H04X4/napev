#!/usr/bin/env bash
# Builds a release on this Mac and ships it to the server. No build tools or source code
# live on the server: it only receives binaries and the admin panel's static files.
#
#   ./deploy/deploy.sh            build, upload, switch, health-check (rolls back on failure)
#   ./deploy/deploy.sh rollback   switch back to the previous release
#
# Needs: Go, Node, SSH key ~/.ssh/napev_server. No secrets are kept in this repository —
# they live in /etc/napev on the server.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# Куда выкладывать: SERVER=root@host. Домен нужен только для внешней проверки.
SERVER="${SERVER:?Укажите SERVER=root@host}"
KEY="${KEY:-$HOME/.ssh/napev_server}"
PUBLIC_URL="${PUBLIC_URL:-https://${DOMAIN:-localhost}}"
SSH=(ssh -i "$KEY" -o BatchMode=yes -o ConnectTimeout=15 "$SERVER")
SERVICES=(gateway auth billing generation analytics notify)
KEEP_RELEASES=5

say() { printf '\033[36m→\033[0m %s\n' "$*"; }

if [ "${1:-}" = "rollback" ]; then
  say "откат на предыдущий релиз"
  "${SSH[@]}" 'set -e
    cd /opt/napev/releases
    cur=$(basename "$(readlink -f /opt/napev/current)")
    prev=$(ls -1 | sort | grep -B1 -x "$cur" | head -1)
    [ -n "$prev" ] && [ "$prev" != "$cur" ] || { echo "нет предыдущего релиза"; exit 1; }
    ln -sfn "/opt/napev/releases/$prev" /opt/napev/current
    systemctl restart napev.target
    echo "активен $prev"'
  exit 0
fi

VERSION="$(date +%Y%m%d-%H%M%S)"
BUILD="$(mktemp -d)"
trap 'rm -rf "$BUILD"' EXIT
mkdir -p "$BUILD/$VERSION/bin" "$BUILD/$VERSION/admin" "$BUILD/$VERSION/site"

say "сборка сервисов (linux/amd64)"
(cd "$ROOT/backend" && go vet ./... && go test ./... >/dev/null)
for svc in "${SERVICES[@]}"; do
  (cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$BUILD/$VERSION/bin/$svc" "./services/$svc/cmd")
done

say "сборка админки"
(cd "$ROOT/admin-web" && npm ci --no-audit --no-fund --silent && npx tsc -b && npx vite build --base=/admin/ --outDir "$BUILD/$VERSION/admin" --emptyOutDir >/dev/null)

say "юридические страницы"
for page in "$ROOT"/deploy/site/*.html; do
  if grep -q "\[ЗАПОЛНИТЬ" "$page"; then
    echo "  пропущена $(basename "$page"): остались поля [ЗАПОЛНИТЬ]"
  else
    cp "$page" "$BUILD/$VERSION/site/"
  fi
done

say "загрузка релиза $VERSION"
"${SSH[@]}" "install -d -m 755 /opt/napev/releases /opt/napev/deploy"
# COPYFILE_DISABLE keeps macOS "._*" metadata files out of the archive.
COPYFILE_DISABLE=1 tar --no-mac-metadata --no-xattrs -C "$BUILD" -czf - "$VERSION" | "${SSH[@]}" "tar -C /opt/napev/releases -xzf - && chown -R root:root /opt/napev/releases/$VERSION"
COPYFILE_DISABLE=1 tar --no-mac-metadata --no-xattrs -C "$ROOT/deploy/server" -czf - . | "${SSH[@]}" "rm -rf /opt/napev/deploy/* && tar --no-same-owner -C /opt/napev/deploy -xzf - && chown -R root:root /opt/napev/deploy && chmod 755 /opt/napev/deploy"

say "переключение и проверка"
"${SSH[@]}" "VERSION=$VERSION KEEP=$KEEP_RELEASES bash -s" <<'REMOTE'
set -euo pipefail
PREV="$(readlink -f /opt/napev/current 2>/dev/null || true)"
bash /opt/napev/deploy/setup.sh
ln -sfn "/opt/napev/releases/$VERSION" /opt/napev/current
systemctl restart napev.target

healthy() {
  for port in 8080 8081 8082 8083 8084 8085; do
    curl -fsS -o /dev/null --max-time 3 "http://127.0.0.1:$port/healthz" 2>/dev/null || return 1
  done
}
for _ in $(seq 1 20); do healthy && break; sleep 1; done
if ! healthy; then
  echo "сервисы не поднялись — откат" >&2
  journalctl -u 'napev@*' --since '-2 min' --no-pager | tail -40 >&2
  if [ -n "$PREV" ]; then ln -sfn "$PREV" /opt/napev/current && systemctl restart napev.target; fi
  exit 1
fi
systemctl reload nginx

# Keep the newest releases only.
ls -1d /opt/napev/releases/* | sort | head -n -"$KEEP" | xargs -r rm -rf
echo "релиз $VERSION активен"
REMOTE

say "проверка снаружи"
curl -fsS --max-time 10 "${PUBLIC_URL}/healthz" >/dev/null && echo "  ${PUBLIC_URL} — ok"
curl -fsS --max-time 10 -o /dev/null "${PUBLIC_URL}/admin/" && echo "  ${PUBLIC_URL}/admin/ — ok"

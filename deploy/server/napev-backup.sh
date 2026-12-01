#!/usr/bin/env bash
# Nightly dump of the four service databases; keeps 14 days.
# Restore one database: pg_restore --clean --if-exists -d napev_billing /var/backups/napev/<date>/napev_billing.dump
set -euo pipefail

DIR="/var/backups/napev/$(date +%F)"
install -d -m 700 -o postgres -g postgres /var/backups/napev "$DIR"

for db in napev_auth napev_billing napev_generation napev_analytics; do
  runuser -u postgres -- pg_dump --format=custom --file="$DIR/$db.dump" "$db"
done

find /var/backups/napev -mindepth 1 -maxdepth 1 -type d -mtime +14 -exec rm -rf {} +
echo "backup ok: $DIR"

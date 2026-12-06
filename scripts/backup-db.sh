#!/usr/bin/env bash
#
# Backup harian Postgres produksi Qurafy.
#
#   scripts/backup-db.sh backup                # dump + retensi + salin keluar (kalau dikonfigurasi)
#   scripts/backup-db.sh restore-test [file]   # uji restore dump terbaru ke database sementara
#
# Dijalankan di host VPS, bukan di dalam container. Retensi default 7 file
# harian. Lihat docs/ops/runbook-produksi.md untuk pemasangan cron dan
# konfigurasi salinan keluar server.

set -euo pipefail

PROD_DIR="${PROD_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../deploy/prod" && pwd)}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/qurafy}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"
# Opsional. Contoh: "gdrive:qurafy-backup" atau "s3:qurafy-backup".
# Kosong = salinan keluar dilewati (dan itu diperingatkan, bukan didiamkan).
OFFSITE_REMOTE="${OFFSITE_REMOTE:-}"

stamp() { date +%Y%m%d-%H%M%S; }

die() { echo "ERROR: $*" >&2; exit 1; }

db_exec() {
  # $POSTGRES_USER dan $POSTGRES_DB diambil dari environment container db.
  ( cd "$PROD_DIR" && docker compose exec -T db "$@" )
}

latest_dump() {
  ls -1t "$BACKUP_DIR"/qurafy-*.dump 2>/dev/null | head -1
}

do_backup() {
  mkdir -p "$BACKUP_DIR"
  chmod 700 "$BACKUP_DIR"

  local file="$BACKUP_DIR/qurafy-$(stamp).dump"
  echo "Dump database ke $file"

  # -Fc = custom format, sudah terkompresi dan bisa direstore selektif.
  db_exec sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "$file"

  if [ ! -s "$file" ]; then
    rm -f "$file"
    die "dump kosong; backup gagal"
  fi
  chmod 600 "$file"

  # Retensi: simpan RETENTION_DAYS file harian terakhir.
  find "$BACKUP_DIR" -maxdepth 1 -name 'qurafy-*.dump' \
    -mtime "+$((RETENTION_DAYS - 1))" -delete

  echo "Ukuran: $(du -h "$file" | cut -f1). Tersimpan: $(ls -1 "$BACKUP_DIR"/qurafy-*.dump | wc -l | tr -d ' ') file."

  # Salin keluar server. Penyedia belum dipilih; rclone mendukung hampir
  # semua object storage, jadi konfigurasinya cukup satu remote.
  if [ -n "$OFFSITE_REMOTE" ]; then
    command -v rclone >/dev/null || die "OFFSITE_REMOTE diisi tetapi rclone tidak terpasang"
    rclone copy "$file" "$OFFSITE_REMOTE"
    echo "Disalin ke $OFFSITE_REMOTE"
  else
    echo "PERINGATAN: OFFSITE_REMOTE kosong. Backup hanya ada di disk VPS ini."
    echo "           Konfigurasi rclone lalu isi OFFSITE_REMOTE di /etc/qurafy-backup.env."
  fi
}

do_restore_test() {
  local file="${1:-}"
  if [ -z "$file" ]; then
    file="$(latest_dump)"
    [ -n "$file" ] || die "tidak ada dump di $BACKUP_DIR"
  fi
  [ -f "$file" ] || die "file tidak ditemukan: $file"

  local db="restore_test_$(stamp | tr -d '-')"
  local exit_code=0

  echo "Uji restore $file ke database sementara $db"

  cleanup() {
    db_exec sh -c "dropdb -U \"\$POSTGRES_USER\" --if-exists $db" >/dev/null 2>&1 || true
  }
  trap cleanup EXIT

  db_exec sh -c "createdb -U \"\$POSTGRES_USER\" $db"
  db_exec sh -c "pg_restore -U \"\$POSTGRES_USER\" -d $db --no-owner --exit-on-error" < "$file"

  local table_ok
  table_ok="$(db_exec sh -c "psql -U \"\$POSTGRES_USER\" -d $db -tAc \"select to_regclass('public.users') is not null\"")"
  if [ "$table_ok" != "t" ]; then
    exit_code=1
    echo "GAGAL: tabel users tidak ada setelah restore" >&2
  else
    local users migrations
    users="$(db_exec sh -c "psql -U \"\$POSTGRES_USER\" -d $db -tAc 'select count(*) from users'")"
    migrations="$(db_exec sh -c "psql -U \"\$POSTGRES_USER\" -d $db -tAc 'select count(*) from goose_db_version'")"
    echo "OK: users=$users, migrasi tercatat=$migrations"
  fi

  return "$exit_code"
}

case "${1:-}" in
  backup) do_backup ;;
  restore-test) shift; do_restore_test "${1:-}" ;;
  *)
    echo "Pemakaian: $0 {backup|restore-test [file.dump]}" >&2
    exit 2
    ;;
esac

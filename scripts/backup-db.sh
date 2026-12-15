#!/usr/bin/env bash
#
# Backup harian Postgres Qurafy (UAT dan produksi).
#
#   scripts/backup-db.sh backup              # dump + globals + snapshot restic
#   scripts/backup-db.sh restore-test [file] # uji restore dump ke database sementara
#   scripts/backup-db.sh restore-offsite     # unduh snapshot terakhir, lalu uji restore
#   scripts/backup-db.sh prune               # retensi GFS di repo restic (mingguan)
#
# Dijalankan di host, bukan di dalam container. Lihat
# docs/ops/backup-restore.md untuk konfigurasi dan runbook restore.

set -euo pipefail

PROD_DIR="${PROD_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../deploy/prod" && pwd)}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/qurafy}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"
# Nama service Postgres di docker compose (UAT dan prod sama-sama memakai "db").
DB_SERVICE="${DB_SERVICE:-db}"
# Berkas yang ikut diarsipkan. Berisi .env, jadi hanya aman karena restic
# mengenkripsi seluruh snapshot. Yang tidak ada dilewati.
CONFIG_FILES="${CONFIG_FILES:-docker-compose.yaml .env}"
# Repo restic, mis. "rclone:gdrive:qurafy-backup-uat". Kosong = hanya salinan
# lokal (dan itu diperingatkan, bukan didiamkan).
RESTIC_REPOSITORY="${RESTIC_REPOSITORY:-}"
RESTIC_PASSWORD_FILE="${RESTIC_PASSWORD_FILE:-}"

stamp() { date +%Y%m%d-%H%M%S; }

die() { echo "ERROR: $*" >&2; exit 1; }

db_exec() {
  # $POSTGRES_USER dan $POSTGRES_DB diambil dari environment container db.
  ( cd "$PROD_DIR" && docker compose exec -T "$DB_SERVICE" "$@" )
}

latest_dump() {
  ls -1t "$BACKUP_DIR"/qurafy-*.dump 2>/dev/null | head -1
}

restic_ready() {
  [ -n "$RESTIC_REPOSITORY" ] || die "RESTIC_REPOSITORY kosong; isi di env file"
  command -v restic >/dev/null || die "RESTIC_REPOSITORY diisi tetapi restic tidak terpasang"
  if [ -n "$RESTIC_PASSWORD_FILE" ]; then
    [ -r "$RESTIC_PASSWORD_FILE" ] || die "RESTIC_PASSWORD_FILE tidak terbaca: $RESTIC_PASSWORD_FILE"
    export RESTIC_PASSWORD_FILE
  fi
  [ -n "${RESTIC_PASSWORD:-}" ] || [ -n "$RESTIC_PASSWORD_FILE" ] \
    || die "isi RESTIC_PASSWORD atau RESTIC_PASSWORD_FILE"
  export RESTIC_REPOSITORY
}

# pg_dumpall -g menyimpan role: tanpa itu restore punya data tetapi tidak punya
# pemiliknya.
dump_globals() {
  local file="$BACKUP_DIR/globals-$(stamp).sql"
  db_exec sh -c 'pg_dumpall -U "$POSTGRES_USER" -g' > "$file"
  [ -s "$file" ] || { rm -f "$file"; die "dump globals kosong"; }
  chmod 600 "$file"
  echo "$file"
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
  echo "Ukuran: $(du -h "$file" | cut -f1)"

  local globals configs=() name
  globals="$(dump_globals)"
  for name in $CONFIG_FILES; do
    [ -f "$PROD_DIR/$name" ] && configs+=("$PROD_DIR/$name")
  done

  # Retensi lokal: simpan RETENTION_DAYS berkas terakhir per jenis.
  find "$BACKUP_DIR" -maxdepth 1 \( -name 'qurafy-*.dump' -o -name 'globals-*.sql' \) \
    -mtime "+$((RETENTION_DAYS - 1))" -delete

  if [ -n "$RESTIC_REPOSITORY" ]; then
    restic_ready
    restic backup --tag daily "$file" "$globals" "${configs[@]}"
    echo "Snapshot tersimpan di $RESTIC_REPOSITORY"
  else
    echo "PERINGATAN: RESTIC_REPOSITORY kosong. Backup hanya ada di disk server ini."
    echo "           Isi RESTIC_REPOSITORY di env file; lihat docs/ops/backup-restore.md §8."
  fi
}

do_prune() {
  restic_ready
  # GFS: 7 harian, 4 mingguan, 6 bulanan. Prune mingguan saja; harian hanya
  # membebani Drive API.
  restic forget --keep-daily 7 --keep-weekly 4 --keep-monthly 6 --prune
}

do_restore_test() {
  local file="${1:-}"
  if [ -z "$file" ]; then
    file="$(latest_dump)"
    [ -n "$file" ] || die "tidak ada dump di $BACKUP_DIR"
  fi
  [ -f "$file" ] || die "file tidak ditemukan: $file"

  # Bukan `local`: cleanup() dipanggil dari trap EXIT, di luar jangkauan local,
  # dan set -u akan menggagalkan skrip yang sebenarnya sukses.
  db="restore_test_$(stamp | tr -d '-')"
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

do_restore_offsite() {
  restic_ready
  local tmp rc=0 dump
  tmp="$(mktemp -d)"
  echo "Unduh snapshot terakhir dari $RESTIC_REPOSITORY"
  restic restore latest --target "$tmp"
  dump="$(find "$tmp" -name 'qurafy-*.dump' -print -quit)"
  if [ -z "$dump" ]; then
    rm -rf "$tmp"
    die "snapshot terakhir tidak memuat dump qurafy-*.dump"
  fi
  do_restore_test "$dump" || rc=$?
  rm -rf "$tmp"
  return "$rc"
}

case "${1:-}" in
  backup) do_backup ;;
  restore-test) shift; do_restore_test "${1:-}" ;;
  restore-offsite) do_restore_offsite ;;
  prune) do_prune ;;
  *)
    echo "Pemakaian: $0 {backup|restore-test [file.dump]|restore-offsite|prune}" >&2
    exit 2
    ;;
esac

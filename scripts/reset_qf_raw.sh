#!/usr/bin/env bash
#
# Mengosongkan qf_raw supaya sync bisa diuji dari nol.
#
# Yang dihapus HANYA data hasil sync: record, resource, change_log, sync_run,
# dan sync_state. Tabel, migrasi, dan langganan (sync_subscription) tetap.
#
# Data aplikasi di schema public TIDAK disentuh.
#
# Pemakaian:
#   scripts/reset_qf_raw.sh            # minta konfirmasi
#   scripts/reset_qf_raw.sh --yes      # tanpa konfirmasi
#
# Setelah reset, jalankan:
#   make sync-quran
set -euo pipefail

CONTAINER="${QF_PG_CONTAINER:-qurafy-postgres}"
DB_USER="${QF_PG_USER:-admin}"
DB_NAME="${QF_PG_DB:-qurafy}"

if ! docker ps --format '{{.Names}}' | grep -qx "$CONTAINER"; then
    echo "container '$CONTAINER' tidak berjalan." >&2
    echo "set QF_PG_CONTAINER kalau namanya berbeda." >&2
    exit 1
fi

psql() {
    docker exec -i "$CONTAINER" psql -U "$DB_USER" -d "$DB_NAME" "$@"
}

sebelum=$(psql -tAc "SELECT count(*) FROM qf_raw.record;" | tr -d ' ')

if [[ "${1:-}" != "--yes" ]]; then
    echo "qf_raw.record sekarang berisi $sebelum baris."
    echo "Semua data hasil sync akan dihapus; tabel dan langganan tetap."
    read -r -p "Lanjut? [y/N] " jawab
    case "$jawab" in
        y|Y) ;;
        *) echo "dibatalkan."; exit 0 ;;
    esac
fi

echo "mengosongkan qf_raw..."
psql -q -c "
    TRUNCATE qf_raw.record;
    DELETE FROM qf_raw.change_log;
    DELETE FROM qf_raw.resource;
    DELETE FROM qf_raw.sync_run;
    DELETE FROM qf_raw.sync_state;
" >/dev/null

echo "selesai. qf_raw.record: $sebelum -> $(psql -tAc 'SELECT count(*) FROM qf_raw.record;' | tr -d ' ')"
echo
echo "langkah berikutnya:"
echo "  make sync-quran          # bootstrap dari nol"
echo "  make sync-quran-status   # lihat hasilnya"

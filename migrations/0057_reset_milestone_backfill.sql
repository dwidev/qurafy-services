-- +goose Up
-- +goose StatementBegin
-- Aturan khatam berubah: khatam hanya dihitung untuk plan yang menutup 30 juz.
-- Rollup lama yang sudah di-backfill dengan aturan sebelumnya harus dihitung
-- ulang. Mengosongkan backfilled_at membuat backfill lazy berjalan sekali lagi
-- saat pengguna membuka milestone atau menyelesaikan bacaan berikutnya.
UPDATE user_milestone_rollups
SET backfilled_at = NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Tidak ada rollback data: nilai lama tidak disimpan. Backfill lazy tetap
-- idempoten dan akan menghitung ulang pada akses berikutnya.
-- +goose StatementEnd

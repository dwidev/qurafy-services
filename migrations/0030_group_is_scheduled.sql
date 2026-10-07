-- +goose Up
-- +goose StatementBegin
-- is_scheduled: penanda NIAT host saat membuat grup — apakah grup dijadwalkan
-- mulai otomatis pada start_date (startDate di masa depan), atau "mulai hari ini"
-- (host menekan Start manual).
--
-- Diperlukan karena setelah start_date tiba, tak ada cara membedakan grup yang
-- dibuat "untuk hari ini" dari grup yang dijadwalkan lalu tanggalnya tiba:
-- keduanya ber-start_date hari ini. Tanpa penanda ini, auto-start keliru
-- menjalankan grup "hari ini" tanpa host.
ALTER TABLE khatam_groups
    ADD COLUMN IF NOT EXISTS is_scheduled BOOLEAN NOT NULL DEFAULT false;

-- Backfill: grup lama yang belum jalan & start_date masih ke depan dianggap
-- terjadwal (tebakan terbaik — grup lama tak menyimpan niat host). Grup yang
-- start_date-nya sudah tiba/sudah lewat sengaja DIBIARKAN false: memberinya
-- perilaku manual (aman) lebih baik daripada auto-start tanpa host.
UPDATE khatam_groups
SET is_scheduled = true
WHERE is_started = false AND start_date > CURRENT_DATE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_groups DROP COLUMN IF EXISTS is_scheduled;
-- +goose StatementEnd

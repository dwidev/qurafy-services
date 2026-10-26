-- +goose Up
-- Recap mingguan (GET /api/v1/recaps/weekly) membaca porsi grup milik user
-- dalam satu rentang tanggal:
--   WHERE grs.assignee_id = $1 AND grs.scheduled_date BETWEEN $2 AND $3
-- Indeks assignee tunggal masih harus mengambil semua porsi user sepanjang
-- waktu lalu memfilter tanggalnya. Indeks komposit (assignee_id, scheduled_date)
-- membatasi scan ke rentang pekan itu saja, dan sekaligus memenuhi ORDER BY
-- scheduled_date sehingga hasilnya tidak perlu di-sort ulang.
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_assignee_date
    ON group_relay_slots(assignee_id, scheduled_date)
    WHERE assignee_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_group_relay_slots_assignee_date;

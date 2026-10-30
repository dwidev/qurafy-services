-- +goose Up
-- +goose StatementBegin
-- Watermark build delta: kapan terakhir sebuah resource group dirakit ulang.
--
-- Tanpa tabel ini, setiap perubahan sekecil apa pun memicu rebuild seluruh
-- Layer B (~31 detik, 29 detik di antaranya untuk audio yang tidak berubah).
-- Dengan watermark, incremental hanya memproses record qf_raw yang
-- synced_at-nya lebih baru.
--
-- Baris tidak ada berarti "belum pernah dibangun" — build pertama selalu penuh.
CREATE TABLE IF NOT EXISTS quran.build_watermark (
    resource_group text NOT NULL,
    resource_id    text NOT NULL,
    -- Waktu MULAI build terakhir yang sukses, bukan waktu selesai. Lihat
    -- komentar Watermark di internal/quran/build/watermark.go untuk alasannya.
    last_built_at  timestamptz NOT NULL,
    row_count      integer NOT NULL DEFAULT 0,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_group, resource_id)
);
-- +goose StatementEnd

-- +goose StatementBegin
COMMENT ON TABLE quran.build_watermark IS
    'Penanda build delta. last_built_at = waktu MULAI build sukses terakhir; record qf_raw dengan synced_at lebih baru akan diproses pada build berikutnya.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS quran.build_watermark;
-- +goose StatementEnd

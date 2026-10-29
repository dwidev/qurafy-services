-- ============================================================================
-- qf_raw: pembuatan schema oleh admin + izin untuk migrator
-- ============================================================================
--
-- DIJALANKAN SEBAGAI ADMIN (superuser/pemilik database), BUKAN lewat goose.
--
-- Kenapa bukan migrasi:
--   Role `migrator` sengaja hanya punya CONNECT pada database, tanpa CREATE.
--   Itu pembatasan yang benar — migrasi seharusnya mengubah isi database, bukan
--   membuat wadah baru. Memberi `GRANT CREATE ON DATABASE` ke migrator akan
--   membuka izin yang jauh lebih luas daripada yang dibutuhkan (dia bisa
--   membuat schema apa pun, selamanya), hanya untuk satu schema.
--
--   Jadi schema dibuat sekali di sini oleh admin, lalu `migrator` diberi
--   CREATE pada schema itu saja. Migrasi 0042 memakai `CREATE SCHEMA IF NOT
--   EXISTS` sehingga tetap aman dijalankan setelahnya.
--
-- MOUNT POINT: jalankan script ini SEKALI pada database baru, sebelum
-- `make migrate-up`. Untuk database yang sudah berjalan, aman dijalankan ulang
-- (semua pernyataan idempoten).
--
--   psql "postgresql://admin:<password>@<host>:5432/qurafy" \
--        -f scripts/grant_qf_raw_schema.sql
--
-- Kalau nama role berbeda di environment lain, ubah lewat variabel:
--   psql ... -v migrator_role=my_migrator -v app_role=my_app -f ...
-- ============================================================================

\if :{?migrator_role}
\else
  \set migrator_role migrator
\endif

\if :{?app_role}
\else
  \set app_role appuser
\endif

-- ----------------------------------------------------------------------------
-- 1. Schema, dimiliki admin.
-- ----------------------------------------------------------------------------
CREATE SCHEMA IF NOT EXISTS qf_raw AUTHORIZATION admin;

COMMENT ON SCHEMA qf_raw IS
    'Layer A: data mentah Quran Foundation Content Sync. Hanya ditulis worker sync; read model ada di schema quran.';

-- ----------------------------------------------------------------------------
-- 2. migrator: boleh membuat dan mengubah tabel DI DALAM qf_raw saja.
--
--    USAGE  -> boleh "masuk" ke schema
--    CREATE -> boleh CREATE TABLE/INDEX di dalamnya (goose butuh ini)
-- ----------------------------------------------------------------------------
GRANT USAGE, CREATE ON SCHEMA qf_raw TO :"migrator_role";

-- Objek yang sudah ada (kalau script dijalankan ulang setelah migrasi).
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA qf_raw TO :"migrator_role";
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA qf_raw TO :"migrator_role";

-- Objek yang dibuat migrator di masa depan (mis. tabel baru di migrasi 0044+).
ALTER DEFAULT PRIVILEGES FOR ROLE :"migrator_role" IN SCHEMA qf_raw
    GRANT ALL PRIVILEGES ON TABLES TO :"migrator_role";
ALTER DEFAULT PRIVILEGES FOR ROLE :"migrator_role" IN SCHEMA qf_raw
    GRANT ALL PRIVILEGES ON SEQUENCES TO :"migrator_role";

-- ----------------------------------------------------------------------------
-- 3. appuser: HANYA BACA.
--
--    Worker sync berjalan dengan role terpisah dan menulis lewat migrator atau
--    role worker sendiri. Aplikasi tidak boleh bisa mengubah Layer A: schema ini
--    adalah cermin data pihak ketiga, bukan data yang boleh diedit aplikasi.
-- ----------------------------------------------------------------------------
GRANT USAGE ON SCHEMA qf_raw TO :"app_role";
GRANT SELECT ON ALL TABLES IN SCHEMA qf_raw TO :"app_role";

ALTER DEFAULT PRIVILEGES FOR ROLE :"migrator_role" IN SCHEMA qf_raw
    GRANT SELECT ON TABLES TO :"app_role";

-- ----------------------------------------------------------------------------
-- 4. Verifikasi. Hasil yang diharapkan:
--    migrator_usage=t  migrator_create=t  app_usage=t  app_create=f
-- ----------------------------------------------------------------------------
SELECT
    has_schema_privilege(:'migrator_role', 'qf_raw', 'USAGE')  AS migrator_usage,
    has_schema_privilege(:'migrator_role', 'qf_raw', 'CREATE') AS migrator_create,
    has_schema_privilege(:'app_role',      'qf_raw', 'USAGE')  AS app_usage,
    has_schema_privilege(:'app_role',      'qf_raw', 'CREATE') AS app_create;

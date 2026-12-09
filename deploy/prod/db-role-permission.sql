-- Role, schema, dan izin database produksi Qurafy.
--
-- Dijalankan otomatis oleh Deploy Production sebelum migrasi, dan manual pada
-- deploy pertama (docs/ops/produksi.md bagian 4.1). Aman dijalankan berulang:
-- role dibuat hanya bila belum ada, password selalu diselaraskan, dan semua
-- GRANT idempoten.
--
-- Dijalankan sebagai admin (POSTGRES_USER), bukan migrator: pembuatan schema
-- dan ALTER DEFAULT PRIVILEGES butuh hak admin.
--
-- Berbeda dari ../db-role-permission.sql di root project, versi ini tidak
-- menulis nama database, nama admin, atau password di dalam SQL: semuanya
-- diambil dari environment container db (current_database, current_user,
-- APPUSER_PASSWORD, MIGRATOR_PASSWORD).

\getenv app_password APPUSER_PASSWORD
\getenv migrator_password MIGRATOR_PASSWORD

-- Gagal keras, bukan diam-diam mengosongkan password role.
\if :{?app_password}
\else
    DO $$ BEGIN RAISE EXCEPTION 'APPUSER_PASSWORD tidak di-set pada container db'; END $$;
\endif
\if :{?migrator_password}
\else
    DO $$ BEGIN RAISE EXCEPTION 'MIGRATOR_PASSWORD tidak di-set pada container db'; END $$;
\endif
SELECT (length(:'app_password') > 0 AND length(:'migrator_password') > 0) AS creds_ok \gset
\if :creds_ok
\else
    DO $$ BEGIN RAISE EXCEPTION 'APPUSER_PASSWORD/MIGRATOR_PASSWORD kosong'; END $$;
\endif

-- ============================================
-- 1. ROLE (bikin kalau belum ada, lalu selaraskan password)
-- ============================================
SELECT format('CREATE ROLE appuser LOGIN PASSWORD %L', :'app_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'appuser')
\gexec

SELECT format('CREATE ROLE migrator LOGIN PASSWORD %L', :'migrator_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'migrator')
\gexec

ALTER ROLE appuser PASSWORD :'app_password';
ALTER ROLE migrator PASSWORD :'migrator_password';

-- ============================================
-- 2. IZIN DATABASE & SCHEMA public
-- ============================================
DO $$
BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO appuser, migrator', current_database());
END
$$;

GRANT USAGE, CREATE ON SCHEMA public TO migrator;
GRANT USAGE ON SCHEMA public TO appuser;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO appuser;
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO appuser;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO migrator;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO migrator;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA public
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO appuser;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA public
GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO appuser;

-- Objek yang dibuat admin sendiri (mis. hasil restore manual) juga harus
-- terbaca appuser. Nama admin berbeda per lingkungan, jadi dinamis.
DO $$
BEGIN
    EXECUTE format(
        'ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO appuser',
        current_user);
    EXECUTE format(
        'ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO appuser',
        current_user);
END
$$;

-- ============================================
-- 3. SCHEMA qf_raw (Layer A — data mentah QF Content Sync)
-- ============================================
-- Dibuat di sini, bukan oleh goose: migrator sengaja tidak punya CREATE ON
-- DATABASE (hanya CONNECT), supaya tidak bisa membuat schema apa pun.
CREATE SCHEMA IF NOT EXISTS qf_raw AUTHORIZATION CURRENT_USER;

COMMENT ON SCHEMA qf_raw IS
    'Layer A: data mentah Quran Foundation Content Sync. Hanya ditulis worker sync; read model ada di schema quran.';

GRANT USAGE, CREATE ON SCHEMA qf_raw TO migrator;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA qf_raw TO migrator;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA qf_raw TO migrator;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA qf_raw
GRANT ALL PRIVILEGES ON TABLES TO migrator;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA qf_raw
GRANT ALL PRIVILEGES ON SEQUENCES TO migrator;

-- appuser: HANYA BACA. qf_raw adalah cermin data pihak ketiga.
GRANT USAGE ON SCHEMA qf_raw TO appuser;
GRANT SELECT ON ALL TABLES IN SCHEMA qf_raw TO appuser;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA qf_raw
GRANT SELECT ON TABLES TO appuser;

-- ============================================
-- 4. SCHEMA quran (Layer B — read model yang dibaca aplikasi)
-- ============================================
-- appuser hanya baca: isi schema ini dirakit ulang oleh builder dari qf_raw.
CREATE SCHEMA IF NOT EXISTS quran AUTHORIZATION CURRENT_USER;

COMMENT ON SCHEMA quran IS
    'Layer B: read model Quran yang dibaca aplikasi. Dirakit dari qf_raw; aplikasi hanya membaca.';

GRANT USAGE, CREATE ON SCHEMA quran TO migrator;
GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA quran TO migrator;
GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA quran TO migrator;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA quran
GRANT ALL PRIVILEGES ON TABLES TO migrator;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA quran
GRANT ALL PRIVILEGES ON SEQUENCES TO migrator;

GRANT USAGE ON SCHEMA quran TO appuser;
GRANT SELECT ON ALL TABLES IN SCHEMA quran TO appuser;

ALTER DEFAULT PRIVILEGES FOR ROLE migrator IN SCHEMA quran
GRANT SELECT ON TABLES TO appuser;

-- ============================================
-- 5. Verifikasi
-- ============================================
SELECT
    n.nspname AS schema_name,
    a.rolname AS grantee,
    p.privilege_type
FROM pg_namespace n
CROSS JOIN LATERAL aclexplode(n.nspacl) AS acl
JOIN pg_roles a ON a.oid = acl.grantee
CROSS JOIN LATERAL (VALUES (acl.privilege_type)) AS p(privilege_type)
WHERE n.nspname IN ('public', 'qf_raw', 'quran')
ORDER BY n.nspname, a.rolname, p.privilege_type;

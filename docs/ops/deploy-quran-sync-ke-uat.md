# Deploy Quran Content Sync ke UAT

Dokumen ini adalah **checklist** untuk memasang fitur Quran Content Sync (Langkah 1–9) ke server UAT.

Bedakan dari `panduan-setup-cicd-uat.md`: dokumen itu menjelaskan *isi file* CI/CD. Dokumen ini menjelaskan *apa yang harus dikerjakan, dalam urutan apa, dan bagaimana memastikan berhasil*.

Terakhir diperbarui: 2026-10-30.

---

## 0. Baca Dulu: Kenapa Deploy Ini Berbeda

Deploy biasa hanya mengganti image. Deploy ini juga **mengubah struktur database secara permanen** — migrasi `0048` menghapus `public.verses`, `public.surahs`, dan `public.surah_audio_timings`.

Setelah migrasi itu jalan, **tidak ada jalan kembali kecuali restore backup**. Karena itu urutan di dokumen ini wajib diikuti, tidak boleh diacak.

Ada juga satu prasyarat yang **tidak** dikerjakan otomatis oleh pipeline: pembuatan schema `qf_raw` dan `quran` oleh admin database. Tanpa langkah itu, migrasi gagal dan deploy berhenti.

---

## 1. Ringkasan Alur

```
① Persiapan lokal           (di mesin Anda)
      ↓
② Prasyarat di server       (SSH, sekali saja)
      ↓
③ Variabel .env di server   (SSH, sekali saja)
      ↓
④ Merge ke development      (git)
      ↓
⑤ Push → pipeline otomatis  (GitHub Actions)
      ↓
⑥ Verifikasi                (SSH + HTTP)
      ↓
⑦ Nyalakan worker sync      (SSH, sekali saja)
      ↓
⑧ Uji alarm                 (SSH)
```

Langkah ①–③ dan ⑦–⑧ adalah **pekerjaan manual di server**. Sisanya otomatis.

---

## 2. Prasyarat

### 2.1 Yang harus sudah ada

| Hal | Cara cek |
|---|---|
| Akses SSH ke server UAT | `ssh <user>@<host>` berhasil |
| Server punya Docker + Docker Compose v2 | `docker compose version` |
| Repo di server ada di `/opt/qurafy` | `ls /opt/qurafy` |
| File `.env` ada di `/opt/qurafy` | `ls -la /opt/qurafy/.env` |
| Secret GitHub sudah diset | Repo → Settings → Secrets → Actions |

Secret yang dibutuhkan pipeline (nama saja):

```
QURAFY_UAT_SERVER_HOST
QURAFY_UAT_SERVER_PORT
QURAFY_UAT_SERVER_USER
QURAFY_UAT_SERVER_SSH_RSA_KEY
```

### 2.2 Yang belum ada dan harus dibuat

| Hal | Kenapa perlu |
|---|---|
| Schema `qf_raw` + `quran` di database UAT | Migrasi `0042` dan `0044` **gagal** tanpa ini |
| Role `appuser` dan `migrator` | Worker sync butuh hak tulis yang berbeda dari API |
| `QURAN_SYNC_DAILY_AT` di `.env` server | Worker tidak tahu jam sync |

---

## 3. Langkah ① — Persiapan Lokal

### 3.1 Pastikan branch bersih

```bash
git branch --show-current      # harus feature/quran-content-sync
git status --short             # harus kosong
```

### 3.2 Jalankan pemeriksaan penuh

```bash
make check
```

Harus hijau. Ini menjalankan gofmt, vet, dan seluruh test. Jangan lanjut kalau gagal.

### 3.3 Pastikan migrasi bisa jalan dari nol

Ini menangkap masalah migrasi **sebelum** menyentuh UAT. Perintah berikut membuat database sementara, menjalankan semua migrasi, lalu menghapusnya.

```bash
# Buat database kosong
docker exec qurafy-postgres psql -U admin -d postgres \
  -c "DROP DATABASE IF EXISTS qurafy_cek_migrasi;" \
  -c "CREATE DATABASE qurafy_cek_migrasi;"

# Beri izin (migrator perlu ini di database baru)
docker exec qurafy-postgres psql -U admin -d qurafy_cek_migrasi \
  -c "GRANT ALL ON SCHEMA public TO migrator;" \
  -c "ALTER DATABASE qurafy_cek_migrasi OWNER TO migrator;"

# Salin schema qf_raw dan quran (mensimulasikan langkah admin di UAT)
docker exec qurafy-postgres psql -U admin -d qurafy_cek_migrasi \
  -c "CREATE SCHEMA IF NOT EXISTS qf_raw AUTHORIZATION admin;" \
  -c "CREATE SCHEMA IF NOT EXISTS quran AUTHORIZATION admin;" \
  -c "GRANT USAGE, CREATE ON SCHEMA qf_raw TO migrator;" \
  -c "GRANT USAGE, CREATE ON SCHEMA quran TO migrator;"

# Jalankan migrasi
DATABASE_URL_MIGRATOR="postgresql://migrator:<password>@localhost:5432/qurafy_cek_migrasi?sslmode=disable" \
  go run ./cmd/migrate

# Bersihkan
docker exec qurafy-postgres psql -U admin -d postgres \
  -c "DROP DATABASE qurafy_cek_migrasi;"
```

**Ganti `<password>`** dengan password `migrator` dari `.env.local`.

Harus berakhir dengan `successfully migrated database to version: 48`.

---

## 4. Langkah ② — Prasyarat di Server UAT

> **Kerjakan sekali saja**, sebelum deploy pertama.

### 4.1 Cek apakah schema sudah ada

```bash
ssh <user>@<host>

docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT nspname FROM pg_namespace
WHERE nspname IN ('qf_raw','quran');"
```

- **Kedua schema muncul** → lewati ke 4.3
- **Kosong atau salah satu tidak ada** → lanjut ke 4.2

### 4.2 Buat schema dan izin

Skrip `db-role-permission.sql` ada **di luar repo** (satu level di atas `qurafy-services`). Salin ke server:

```bash
# Dari mesin lokal, di direktori induk repo
scp db-role-permission.sql <user>@<host>:/opt/qurafy/
```

Lalu jalankan sebagai admin:

```bash
ssh <user>@<host>
cd /opt/qurafy

docker cp db-role-permission.sql qurafy-postgres:/tmp/
docker exec -i qurafy-postgres psql -U admin -d qurafy -f /tmp/db-role-permission.sql
```

**Baca keluarannya.** Skrip ini idempoten (aman diulang), tapi ia membuat role `appuser` dan `migrator` dengan password bawaan. Kalau role sudah ada, `DO $$` membungkusnya sehingga tidak error.

> ### ⚠️ Password role
>
> Skrip membuat role dengan password contoh. Kalau ini instalasi baru, **ganti password** dan sesuaikan `DATABASE_URL` serta `DATABASE_URL_MIGRATOR` di `.env`. Kalau role sudah ada sejak sebelumnya, password tidak berubah dan tidak perlu diapa-apakan.

### 4.3 Verifikasi schema dan izin

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT nspname FROM pg_namespace WHERE nspname IN ('qf_raw','quran');

SELECT r.rolname, n.nspname, has_schema_privilege(r.rolname, n.nspname, 'CREATE') AS bisa_create
FROM pg_roles r
CROSS JOIN pg_namespace n
WHERE r.rolname = 'migrator' AND n.nspname IN ('qf_raw','quran');"
```

Harus: dua schema ada, dan `bisa_create = true` untuk keduanya.

---

## 5. Langkah ③ — Variabel `.env` di Server

File `.env` di server **tidak ikut ter-commit** (di-gitignore). Setiap variabel baru harus ditambahkan manual.

### 5.1 Cek variabel quran

```bash
ssh <user>@<host>
cd /opt/qurafy
grep -E "QURAN_" .env
```

Yang **wajib** ada:

| Variabel | Nilai | Catatan |
|---|---|---|
| `QURAN_DATA_ENABLED` | `true` | Kalau `false`, worker menolak start |
| `QURAN_SYNC_DAILY_AT` | `00:00` | Jam sync WIB |
| `QURAN_API_BASE_URL` | — | Harus berakhiran `/content/api/v4` |
| `QURAN_API_AUTH_URL` | — | Harus `.quran.foundation`, environment sama dengan base URL |
| `QURAN_CLIENT_ID` | — | Dari dashboard QF |
| `QURAN_CLIENT_SECRET` | — | Dari dashboard QF |

### 5.2 Tambahkan yang belum ada

```bash
# Buka editor
nano /opt/qurafy/.env

# Tambahkan kalau belum ada:
QURAN_DATA_ENABLED=true
QURAN_SYNC_DAILY_AT=00:00
```

### 5.3 Hapus variabel yang sudah tidak dipakai

```bash
grep -n "QURAN_SYNC_INTERVAL_SECONDS" /opt/qurafy/.env
```

Kalau ada, **hapus barisnya**. Variabel ini sudah tidak dibaca siapa pun sejak jadwal diganti ke harian. Menyisakannya membuat pembaca berikutnya mengira ia masih berpengaruh.

### 5.4 Verifikasi config bisa dimuat

Ini menangkap variabel yang hilang **sebelum** pipeline mencoba start container:

```bash
cd /opt/qurafy
docker compose config > /dev/null && echo "compose VALID" || echo "compose INVALID"
```

Kalau `INVALID`, keluarannya menyebut variabel apa yang bermasalah.

---

## 6. Langkah ④ — Merge ke `development`

Branch yang men-deploy UAT saat ini adalah **`feature/calendar`** (lihat `.github/workflows/deploy-uat.yaml` baris 6). Ini tidak cocok dengan pekerjaan quran.

**Keputusan yang perlu diambil sebelum merge:** apakah trigger workflow diubah ke `development`, atau tetap?

### Opsi A — Ubah trigger ke `development` (disarankan)

Sesuai rencana Anda memakai `development` dan PR. Ubah satu baris:

```yaml
on:
  push:
    branches:
      - development
```

Lalu commit perubahan itu di branch quran.

### Opsi B — Biarkan `feature/calendar`

Kalau tetap, push ke `development` **tidak akan men-deploy apa pun**. Anda harus merge `development` → `feature/calendar` untuk memicu deploy.

### 6.1 Buat PR dan merge

```bash
git checkout feature/quran-content-sync
git push -u origin feature/quran-content-sync

# Buka PR ke development di GitHub, lalu merge setelah review
git checkout development
git pull
git merge feature/quran-content-sync
```

---

## 7. Langkah ⑤ — Pipeline Otomatis

Setelah push, GitHub Actions menjalankan `deploy-uat.yaml`. Tiga job berurutan:

| Job | Yang dikerjakan |
|---|---|
| `build` | Build image, push ke GHCR dengan tag `uat-<sha>` |
| `deploy` | Salin compose ke server, jalankan 6 tahap deploy |

Enam tahap di job `deploy`:

| Tahap | Yang terjadi | Kalau gagal |
|---|---|---|
| 1/6 | Baca `IMAGE_TAG` lama | — |
| 2/6 | **Backup database** ke `/opt/qurafy/backups/` | **Deploy berhenti** (sengaja: jangan migrasi tanpa jaring) |
| 3/6 | `docker compose pull api`, tulis tag baru ke `.env` | — |
| 4/6 | Jalankan `qurafy-migrator up` | Tag dikembalikan ke lama, deploy berhenti |
| 5/6 | `docker compose up -d api` | — |
| 6/6 | Healthcheck 20× @ 5 detik | **Rollback otomatis** ke tag lama |

Pantau di tab **Actions** pada repo GitHub.

### 7.1 Yang TIDAK dikerjakan pipeline

Ini penting dan mudah terlewat:

| Hal | Status |
|---|---|
| Menjalankan `quran-sync` | ❌ Pipeline hanya `up -d api` |
| `docker compose pull` untuk `quran-sync` | ❌ Hanya `pull api` |
| Membuat schema `qf_raw`/`quran` | ❌ Manual (Langkah ②) |
| Restart `quran-sync` | ❌ Manual (Langkah ⑦) |

**Konsekuensi:** setelah deploy sukses, `quran-sync` **masih berjalan dengan image lama**, atau belum berjalan sama sekali. Langkah ⑦ wajib.

---

## 8. Langkah ⑥ — Verifikasi Deploy

### 8.1 API hidup

```bash
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz
# harus 200
```

### 8.2 Migrasi tercatat

```bash
ssh <user>@<host>
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY version_id DESC LIMIT 3;"
```

Harus menunjukkan **48**.

### 8.3 Tabel legacy sudah hilang

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT tablename FROM pg_tables
WHERE schemaname='public' AND tablename IN ('verses','surahs','surah_audio_timings','reciters')
ORDER BY 1;"
```

Harus **hanya** `reciters`.

### 8.4 Data quran terisi

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT 'verses' t, count(*) n FROM quran.verses
UNION ALL SELECT 'surahs', count(*) FROM quran.surahs
UNION ALL SELECT 'translations', count(*) FROM quran.translations
UNION ALL SELECT 'audio', count(*) FROM quran.surah_audio_timings;"
```

Target: `verses` 6236, `surahs` 114, `translations` 12472, `audio` 798.

Kalau `quran.verses` masih **0**, artinya worker belum pernah jalan. Itu normal kalau Langkah ⑦ belum dikerjakan.

### 8.5 Data pengguna utuh

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT 'khatam_plans' t, count(*) FROM khatam_plans
UNION ALL SELECT 'plan_schedules', count(*) FROM plan_schedules
UNION ALL SELECT 'reading_sessions', count(*) FROM reading_sessions
UNION ALL SELECT 'daily_verses', count(*) FROM daily_verses;"
```

Bandingkan dengan **backup** yang diambil pipeline di `/opt/qurafy/backups/`. Angkanya harus identik.

### 8.6 Endpoint quran menjawab

```bash
curl -s https://<domain-uat>/api/v1/quran/chapters | head -c 200
curl -s https://<domain-uat>/api/v1/quran/chapters/1/verses | head -c 200
curl -s https://<domain-uat>/api/v1/quran/metadata | head -c 200
```

Route quran bersifat **publik** (tanpa login), jadi bisa diuji langsung dari luar:

| Route | Isi |
|---|---|
| `/quran/metadata` | Daftar surah, juz, halaman |
| `/quran/chapters` | 114 surah |
| `/quran/chapters/{n}/verses` | Ayat per surah |
| `/quran/juz/{n}/verses` | Ayat per juz |

Kalau kosong atau galat padahal 8.4 menunjukkan data ada, kemungkinan **cache Redis** masih menyimpan hasil lama (TTL 24 jam). Hapus:

```bash
docker exec qurafy-redis redis-cli --scan --pattern 'quran:*' \
  | xargs -r -I{} docker exec qurafy-redis redis-cli DEL {}
```

---

## 9. Langkah ⑦ — Nyalakan Worker Sync

Ini langkah yang paling mudah terlupa, karena pipeline tidak mengerjakannya.

### 9.1 Pull image untuk worker

```bash
ssh <user>@<host>
cd /opt/qurafy

# Pipeline hanya pull api; worker butuh image yang sama
docker compose --env-file .env pull quran-sync
```

### 9.2 Jalankan worker

```bash
docker compose --env-file .env up -d quran-sync
```

### 9.3 Periksa log

```bash
docker logs -f qurafy-quran-sync
```

Yang **seharusnya** muncul:

```json
{"msg":"sync harian dijadwalkan","berikutnya":"...T00:00:00+07:00","menunggu":"..."}
```

Worker **menunggu** sampai tengah malam WIB. Ini disengaja — siklus pertama tidak langsung jalan supaya jadwal tidak bergeser setiap restart.

Kalau muncul galat `QURAN_DATA_ENABLED false`, periksa Langkah 5.2.

### 9.4 Bootstrap pertama: jalankan manual

Karena worker menunggu sampai tengah malam, database masih kosong setelah Langkah ⑦. Untuk mengisi sekarang, jalankan **satu siklus** tanpa `-at`:

```bash
docker compose --env-file .env run --rm quran-sync ./qurafy-quran-sync
```

Ini akan menjalankan bootstrap penuh. **Bisa memakan 10–30 menit** untuk 14 resource.

Pantau dengan:

```bash
docker compose --env-file .env run --rm quran-sync ./qurafy-quran-sync -status
```

Yang diharapkan setelah selesai:

```
environment=production token=true last_success=... last_error=-
```

> **Kalau bootstrap gagal di tengah jalan**, tidak ada data parsial yang tersimpan — semuanya dalam satu transaksi. Perbaiki penyebabnya lalu ulangi. Token tidak akan maju, jadi aman diulang.

### 9.5 Bootstrap kedua: build Layer B

Setelah bootstrap, `qf_raw` terisi tapi `quran.*` masih kosong (build butuh perubahan terdeteksi). Jalankan sekali lagi:

```bash
docker compose --env-file .env run --rm quran-sync ./qurafy-quran-sync
```

Cek hasilnya:

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT resource_group, resource_id FROM quran.build_watermark ORDER BY 1,2;"
```

Harus **tepat 4 baris**:

```
   resource_group    | resource_id
---------------------+-------------
 chapter_recitations | *
 quran               | v_verses
 quran_core          | 1
 translations        | 33
```

---

## 10. Langkah ⑧ — Uji Alarm

Gerbang 8 mensyaratkan alarm terbukti berbunyi, bukan hanya ada.

### 10.1 Kondisi normal

```bash
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran
# harus 200
```

### 10.2 Peringatan (>72 jam)

Geser waktu sync terakhir ke 80 jam lalu:

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now() - interval '80 hours'
WHERE status = 'ok';"
```

```bash
curl -s https://<domain-uat>/healthz/quran
# harus 429, severity "warning"
```

### 10.3 Kritis (>120 jam)

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now() - interval '130 hours'
WHERE status = 'ok';"
```

```bash
curl -s https://<domain-uat>/healthz/quran
# harus 503, severity "critical"
```

### 10.4 Kembalikan

**Jangan lupa.** Kalau tidak dikembalikan, health akan terus berbunyi palsu.

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now()
WHERE status = 'ok';"

curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran
# harus kembali 200
```

---

## 11. Setelah Deploy

### 11.1 Yang berjalan otomatis

| Hal | Jadwal |
|---|---|
| Sync harian | Tiap hari 00:00 WIB |
| Build Layer B | Menempel pada sync, kalau ada perubahan |
| Health check | `/healthz/quran`, alarm di 429/503 |

### 11.2 Gerbang 8

Gerbang 8 belum tertutup sampai:

- [ ] Worker berjalan **7 hari berturut-turut** tanpa intervensi
- [ ] Alarm terbukti berbunyi (Langkah ⑧)
- [ ] Runbook diuji oleh orang lain

Pantau tiap hari:

```bash
docker compose --env-file .env run --rm quran-sync ./qurafy-quran-sync -status
```

### 11.3 Yang perlu dipantau setelah 7 hari

| Temuan | Tindakan |
|---|---|
| `sync_run` status `running` menggantung | Proses mati di tengah jalan. Health **tidak** menghitungnya. Periksa manual. |
| `quran.verses` kosong padahal sync sukses | Builder gagal. Health **tidak** mendeteksinya. Periksa `quran.build_log`. |
| `missing_resources` tidak kosong | Ada resource yang tidak tersedia di QF |

---

## 12. Rollback

### 12.1 API saja (image lama)

```bash
ssh <user>@<host>
cd /opt/qurafy

grep '^IMAGE_TAG=' .env          # catat tag sekarang
sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=<tag-lama>/' .env
docker compose --env-file .env pull api
docker compose --env-file .env up -d --no-build api
```

### 12.2 Database (setelah migrasi 0048)

**Tidak ada rollback migrasi.** `0048` sengaja punya `Down` kosong, karena isi tabelnya berasal dari sync dan seeder yang sudah dihapus.

Untuk kembali ke keadaan sebelum deploy:

```bash
cd /opt/qurafy
ls -1t backups/*.sql.gz | head -3      # pilih backup sebelum deploy

# Peringatan: ini MENGGANTI seluruh database
gunzip -c backups/backup_<tag>_<timestamp>.sql.gz \
  | docker exec -i qurafy-postgres psql -U admin -d qurafy
```

Setelah restore, **kembalikan juga `IMAGE_TAG`** ke versi yang sesuai. Image baru membaca `quran.*` yang belum ada di backup lama, sehingga aplikasi akan error sampai tag dikembalikan.

---

## 13. Masalah yang Sudah Diketahui

Daftar ini jujur, bukan untuk disembunyikan.

| # | Masalah | Dampak |
|---|---|---|
| 1 | Workflow men-trigger `feature/calendar`, bukan `development` | Push ke development tidak men-deploy. Harus diubah atau merge lewat calendar. |
| 2 | Pipeline hanya `pull api`, bukan `pull quran-sync` | Worker bisa berjalan dengan image lama. Wajib pull manual (Langkah 9.1). |
| 3 | Pipeline hanya `up -d api` | `quran-sync` tidak pernah dinyalakan otomatis. Wajib manual (Langkah 9.2). |
| 4 | Schema `qf_raw`/`quran` tidak dibuat pipeline | Migrasi gagal kalau Langkah ② dilewati. |
| 5 | `.env` di-gitignore | Variabel baru harus ditambahkan manual di server. |
| 6 | Health hanya memantau sync, bukan builder | Sync sukses + build gagal = health tetap 200. |
| 7 | Tidak ada invalidasi cache | Data baru butuh 6–24 jam muncul. Hapus manual kalau perlu. |
| 8 | Backup menumpuk | Sudah dibatasi 10 terakhir sejak Langkah 9. |

---

## 14. Checklist Ringkas

Cetak atau salin bagian ini.

### Sebelum push

- [ ] `git branch --show-current` = `feature/quran-content-sync`
- [ ] `git status --short` kosong
- [ ] `make check` hijau
- [ ] Migrasi diuji di database sementara (Langkah 3.3)

### Di server (sekali saja)

- [ ] Schema `qf_raw` dan `quran` ada
- [ ] Role `appuser` dan `migrator` punya izin yang benar
- [ ] `.env` punya 6 variabel `QURAN_*`
- [ ] `QURAN_SYNC_DAILY_AT=00:00` ditambahkan
- [ ] `QURAN_SYNC_INTERVAL_SECONDS` dihapus
- [ ] `docker compose config` valid

### Deploy

- [ ] Trigger workflow diubah ke `development` (atau merge lewat calendar)
- [ ] PR dibuat dan di-merge
- [ ] Pipeline hijau di tab Actions
- [ ] Backup pre-deploy ada di `/opt/qurafy/backups/`

### Setelah deploy

- [ ] `/healthz` → 200
- [ ] `goose_db_version` → 48
- [ ] Tabel legacy hilang, `reciters` tetap
- [ ] Data pengguna sesuai backup
- [ ] `docker compose pull quran-sync` dijalankan
- [ ] `docker compose up -d quran-sync` dijalankan
- [ ] Bootstrap manual dijalankan sampai `last_success` terisi
- [ ] `quran.verses` = 6236
- [ ] 4 baris `quran.build_watermark` ada
- [ ] Alarm 429 dan 503 terbukti
- [ ] Waktu `sync_run` dikembalikan ke sekarang

---

## 15. Referensi

| Dokumen | Isi |
|---|---|
| `docs/quran/alur-data-quran.md` | Cara kerja sync dan builder secara lengkap |
| `docs/ops/qf-sync-runbook.md` | Prosedur saat sync bermasalah |
| `docs/ops/panduan-setup-cicd-uat.md` | Isi file CI/CD |
| `docs/features/qf-content-sync-be-execution-plan.md` | Rencana dan gerbang per langkah |

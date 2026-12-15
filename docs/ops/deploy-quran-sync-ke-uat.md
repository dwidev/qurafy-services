# Deploy Quran Content Sync ke UAT

Langkah deploy fitur Quran Content Sync ke UAT yang **server dan CI/CD-nya sudah berjalan**. Kalau Anda baru menyiapkan server dari nol, dokumen ini bukan tempatnya — lihat `panduan-setup-cicd-uat.md`.

Terakhir diperbarui: 2026-12-06.

---

## 1. Apa yang Berubah di Deploy Ini

Dibanding deploy biasa, deploy ini membawa dua hal yang perlu diketahui sebelum mulai:

| Hal | Kenapa penting |
|---|---|
| Migrasi `0042`–`0048` | Membuat schema `quran`, lalu **menghapus permanen** `public.verses`, `public.surahs`, `public.surah_audio_timings` |
| Service baru `quran-sync` | Proses terpisah yang menarik data dari QF dan membangun `quran.*` |

Migrasi `0048` **tidak punya `Down`**. Setelah ia jalan, satu-satunya jalan kembali adalah restore backup. Backup diambil otomatis oleh pipeline sebelum migrasi — itu jaring pengamannya.

---

## 2. Prasyarat yang Belum Ada

Hanya satu, dan wajib dikerjakan **sebelum** push: schema `qf_raw` dan `quran` harus dibuat admin.

Role `migrator` sengaja tidak punya hak `CREATE` di database. Migrasi `0042` dan `0044` hanya melakukan **assertion** — kalau schema belum ada, migrasi gagal dengan pesan yang menyebut penyebabnya. Pipeline akan berhenti dengan aman (tag dikembalikan, API lama tetap jalan), tapi deploy tidak maju.

### 2.1 Salin skrip ke server

`db-role-permission.sql` ada di **luar repo** (satu level di atas `qurafy-services`).

```bash
# dari mesin lokal
cd ~/projects/qurafy-saas
scp db-role-permission.sql <user>@<host>:/opt/qurafy/
```

### 2.2 Jalankan sebagai admin

```bash
ssh <user>@<host>
cd /opt/qurafy

docker cp db-role-permission.sql qurafy-postgres:/tmp/
docker exec -i qurafy-postgres psql -U admin -d qurafy -f /tmp/db-role-permission.sql
```

Skrip ini idempoten — aman dijalankan walau role sudah ada. Baca keluarannya; kalau ada `ERROR`, jangan lanjut.

> **Kalau role `appuser`/`migrator` baru dibuat**, password-nya masih nilai contoh dari skrip. Ganti, lalu sesuaikan `DATABASE_URL` dan `DATABASE_URL_MIGRATOR` di `.env`. Kalau role sudah ada sejak dulu, password tidak berubah.

### 2.3 Verifikasi

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT n.nspname, has_schema_privilege('migrator', n.nspname, 'CREATE') AS bisa_create
FROM pg_namespace n WHERE n.nspname IN ('qf_raw','quran');"
```

Harus **dua baris**, keduanya `bisa_create = t`.

---

## 3. Variabel `.env` di Server

`.env` di-gitignore, jadi variabel baru harus ditambahkan manual.

### 3.1 Cek yang sudah ada

```bash
ssh <user>@<host>
cd /opt/qurafy
grep -E "QURAN_" .env
```

Yang wajib ada:

| Variabel | Nilai |
|---|---|
| `QURAN_DATA_ENABLED` | `true` |
| `QURAN_SYNC_DAILY_AT` | `00:00` |
| `QURAN_API_BASE_URL` | berakhiran `/content/api/v4` |
| `QURAN_API_AUTH_URL` | `.quran.foundation`, environment sama dengan base URL |
| `QURAN_CLIENT_ID` | dari dashboard QF |
| `QURAN_CLIENT_SECRET` | dari dashboard QF |

### 3.2 Tambah yang kurang

```bash
nano /opt/qurafy/.env

QURAN_DATA_ENABLED=true
QURAN_SYNC_DAILY_AT=00:00
```

### 3.3 Hapus yang sudah tidak dipakai

```bash
grep -n "QURAN_SYNC_INTERVAL_SECONDS" /opt/qurafy/.env
```

Kalau ada, **hapus barisnya**. Sudah tidak dibaca siapa pun sejak jadwal diganti harian; menyisakannya menyesatkan pembaca berikutnya.

### 3.4 Verifikasi

```bash
cd /opt/qurafy
docker compose config >/dev/null && echo "compose VALID" || echo "compose INVALID"
```

---

## 4. Deploy

### 4.1 Trigger workflow

Workflow deploy UAT **tidak lagi dipicu branch**. Pemicunya tag `vX.Y.Z` dari commit `main`, dan tag dibuat CEO. Lihat `.github/workflows/deploy-uat.yaml` pada `main` dan [`docs/ops/produksi.md`](produksi.md).

### 4.2 Cabang dan PR

Semua pekerjaan bercabang dari branch rilis `release/x.y.z` dan masuk lewat PR ke branch itu; `development` sudah ditinggalkan. Push ke `release/x.y.z` otomatis memicu UAT. Tag `vX.Y.Z` dibuat CEO di commit branch rilis dan hanya dipakai workflow **Deploy Production** (push tag tidak memicu UAT).

```bash
git checkout main
git pull
git checkout -b <nama-perubahan>

# commit, push, lalu buka PR ke main; jangan push langsung ke main
```

### 4.3 Yang dikerjakan pipeline

| Tahap | Yang terjadi | Kalau gagal |
|---|---|---|
| 1/7 | Catat `IMAGE_TAG` lama | — |
| 2/7 | **Backup database** ke `/opt/qurafy/backups/` | Berhenti (sengaja) |
| 3/7 | Pull image `api` + `quran-sync` | — |
| 4/7 | Jalankan migrasi | Tag dikembalikan, berhenti |
| 5/7 | Naikkan API | — |
| 6/7 | Healthcheck API (20× @ 5 detik) | **Rollback otomatis** |
| 7/7 | Naikkan `quran-sync` + smoke test | Worker dikembalikan ke tag lama |

Worker dinaikkan **setelah** API sehat. Kalau dibalik, worker bisa terlanjur menulis ke schema yang migrasinya ikut ter-rollback.

Pantau di tab **Actions** GitHub. Kalau hijau, lanjut ke verifikasi.

---

## 5. Verifikasi

### 5.1 API dan migrasi

```bash
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz
# 200

ssh <user>@<host>
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT max(version_id) FROM goose_db_version WHERE is_applied;"
# 48
```

### 5.2 Tabel legacy hilang, data pengguna utuh

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT tablename FROM pg_tables
WHERE schemaname='public' AND tablename IN ('verses','surahs','surah_audio_timings','reciters');"
# hanya: reciters

docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT 'khatam_plans' t, count(*) FROM khatam_plans
UNION ALL SELECT 'plan_schedules', count(*) FROM plan_schedules
UNION ALL SELECT 'reading_sessions', count(*) FROM reading_sessions
UNION ALL SELECT 'daily_verses', count(*) FROM daily_verses;"
```

Bandingkan angka terakhir dengan backup di `/opt/qurafy/backups/`. Harus identik.

### 5.3 Worker berjalan

```bash
docker logs --tail 20 qurafy-quran-sync
```

Yang diharapkan:

```json
{"msg":"sync harian dijadwalkan","berikutnya":"...T00:00:00+07:00","menunggu":"..."}
```

Worker **menunggu** sampai tengah malam WIB. Disengaja — siklus pertama tidak langsung jalan supaya jadwal tidak bergeser tiap restart.

> ### ⚠️ `/healthz/quran` akan 503 sampai bootstrap selesai
>
> Kalau `qf_raw.sync_run` belum punya baris `ok`, health mengembalikan **503 `critical`** dengan pesan *"belum pernah ada sync sukses"*. Ini **normal** pada deploy pertama dan **bukan** tanda deploy gagal — API sendiri tetap 200 di `/healthz`.
>
> Status ini berubah jadi 200 setelah Langkah 6 selesai. Jangan menutup Gerbang 8 sebelum itu.

---

## 6. Bootstrap Pertama

Pipeline membuktikan worker bisa start, bukan bahwa data sudah ada. Setelah deploy, `quran.*` **masih kosong** karena worker menunggu tengah malam.

### 6.1 Jalankan bootstrap

```bash
ssh <user>@<host>
cd /opt/qurafy

docker compose exec quran-sync ./qurafy-quran-sync
```

Bisa **10–30 menit** untuk 14 resource. Semua dalam satu transaksi — kalau gagal, tidak ada data parsial dan aman diulang.

> **Kalau keluarannya kosong lalu berhenti**, kemungkinan worker yang sedang berjalan sudah memegang advisory lock. Worker hanya memegang lock saat sync berjalan, bukan saat menunggu, jadi ini jarang terjadi — tapi kalau ada, tunggu siklus itu selesai lalu ulangi. Menjalankan manual saat worker sedang sync memang sengaja dilewati, bukan gagal.

### 6.2 Jalankan sekali lagi (biasanya TIDAK perlu)

Bootstrap pertama **sudah** membangun Layer B di siklus yang sama. Lognya akan menunjukkan:

```json
{"msg":"sync selesai","mode":"bootstrap","perubahan":14,"snapshot":14}
{"msg":"mulai build Layer B","perubahan":14,"snapshot":14}
{"msg":"build Layer B selesai"}
```

Jadi **satu kali cukup**. Siklus kedua hanya perlu kalau Langkah 6.3 menunjukkan build tidak berjalan atau gagal.

> **Kalau build gagal** dengan pesan seperti `chapters language=en berisi 2, mau 114`, berarti environment itu tidak lengkap — prelive hanya punya 9 dari 14 resource dan 2 chapter. Itu normal di prelive, bukan masalah kode. Di production, 114 chapter tersedia.
>
> Gagal build **tidak** membatalkan sync: token sudah tersimpan, jadi siklus berikutnya berjalan incremental dan tidak mengulang bootstrap. Yang perlu diulang hanya build-nya — jalankan sekali lagi setelah penyebabnya diperbaiki.

### 6.3 Pastikan siklus dan build benar-benar jalan

Karena siklus yang dilewati (advisory lock) juga keluar dengan kode 0, jangan hanya melihat exit code. Periksa riwayat:

```bash
docker compose exec quran-sync ./qurafy-quran-sync -status
```

Yang diharapkan:

```
environment=production token=true last_success=... last_error=-

run terakhir:
id  environment  mode       status  hal  ubah  snap  hilang  error
1   production   bootstrap  ok      14   14    14    -       -
```

- `hal` = 14 — semua resource terambil
- `hilang` = `-` — tidak ada resource yang tidak tersedia (di prelive berisi daftar resource yang tidak ada)
- **satu baris** sudah cukup kalau `ubah`/`snap` bukan 0, karena itu berarti build ikut jalan

Kalau `mulai build Layer B` tidak muncul di log, itu tanda `ubah` dan `snap` sama-sama 0 — artinya `qf_raw` sudah terisi sebelumnya dan tidak ada yang berubah. Dalam kondisi itu Layer B memang tidak perlu dirakit ulang.

### 6.4 Verifikasi hasil

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT 'verses' t, count(*) n FROM quran.verses
UNION ALL SELECT 'surahs', count(*) FROM quran.surahs
UNION ALL SELECT 'translations', count(*) FROM quran.translations
UNION ALL SELECT 'audio', count(*) FROM quran.surah_audio_timings;"
```

Target: **6236 / 114 / 12472 / 798**.

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
SELECT resource_group, resource_id FROM quran.build_watermark ORDER BY 1,2;"
```

Harus tepat 4 baris:

```
 chapter_recitations | *
 quran               | v_verses
 quran_core          | 1
 translations        | 33
```

### 6.4 Endpoint quran

```bash
curl -s https://<domain-uat>/api/v1/quran/chapters | head -c 200
curl -s https://<domain-uat>/api/v1/quran/chapters/1/verses | head -c 200
```

Route quran bersifat **publik**, bisa diuji tanpa login.

Kalau kosong padahal 6.3 menunjukkan data ada, cache Redis masih lama (TTL 24 jam):

```bash
docker exec qurafy-redis redis-cli --scan --pattern 'quran:*' \
  | xargs -r -I{} docker exec qurafy-redis redis-cli DEL {}
```

---

## 7. Uji Alarm

Gerbang 8 mensyaratkan alarm terbukti berbunyi.

```bash
# normal
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran   # 200

# geser ke 80 jam lalu → warning
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now() - interval '80 hours' WHERE status='ok';"
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran   # 429

# geser ke 130 jam lalu → kritis
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now() - interval '130 hours' WHERE status='ok';"
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran   # 503
```

**Kembalikan**, jangan lupa:

```bash
docker exec qurafy-postgres psql -U admin -d qurafy -c "
UPDATE qf_raw.sync_run SET started_at = now() WHERE status='ok';"
curl -s -o /dev/null -w "%{http_code}\n" https://<domain-uat>/healthz/quran   # 200 lagi
```

---

## 8. Rollback

### 8.1 Worker saja

```bash
cd /opt/qurafy
docker compose rm -sf quran-sync
docker compose up -d --no-build quran-sync
```

Pipeline melakukan ini otomatis kalau smoke test worker gagal.

### 8.2 API + worker ke image sebelumnya

```bash
cd /opt/qurafy
grep '^IMAGE_TAG=' .env                  # catat tag sekarang
sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=<tag-lama>/' .env
docker compose pull api quran-sync
docker compose up -d --no-build api quran-sync
```

### 8.3 Database

**Tidak ada rollback migrasi.** `0048` sengaja punya `Down` kosong — isi tabelnya berasal dari sync dan seeder yang sudah dihapus.

```bash
cd /opt/qurafy
ls -1t backups/*.sql.gz | head -3

gunzip -c backups/backup_<tag>_<timestamp>.sql.gz \
  | docker exec -i qurafy-postgres psql -U admin -d qurafy
```

Setelah restore, **kembalikan juga `IMAGE_TAG`** ke versi yang sesuai backup. Image baru membaca schema `quran` yang belum ada di backup lama, jadi aplikasi akan error sampai tag dikembalikan.

---

## 9. Setelah Deploy

| Hal | Jadwal |
|---|---|
| Sync harian | Tiap hari 00:00 WIB |
| Build Layer B | Menempel pada sync, kalau ada perubahan |
| Health check | `/healthz/quran`, 429 (>72 jam) / 503 (>120 jam) |

Gerbang 8 belum tertutup sampai worker berjalan **7 hari berturut-turut**, alarm terbukti berbunyi, dan runbook diuji orang lain.

Pantau harian:

```bash
docker compose exec quran-sync ./qurafy-quran-sync -status
```

Yang perlu dicurigai:

| Gejala | Arti |
|---|---|
| `sync_run` status `running` menggantung | Proses mati di tengah jalan. Health **tidak** menghitungnya. |
| `quran.verses` kosong padahal sync sukses | Builder gagal. Health **tidak** mendeteksinya — periksa `quran.build_log`. |
| `hilang` bukan `-` | Ada resource yang tidak tersedia di QF. |

---

## 10. Referensi

| Dokumen | Isi |
|---|---|
| `docs/quran/alur-data-quran.md` | Cara kerja sync dan builder |
| `docs/ops/qf-sync-runbook.md` | Prosedur saat sync bermasalah |
| `docs/ops/panduan-setup-cicd-uat.md` | Setup server dan CI/CD dari nol |

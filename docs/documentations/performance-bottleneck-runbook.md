# Runbook — Investigasi API Lambat (Bottleneck)

**Status:** Runbook operasional · dipakai saat ada laporan "API lambat"
**Lingkup:** service `api` (Go), PostgreSQL, Redis, nginx, dan job latar di dalam proses API — di server UAT `/opt/qurafy`.
**Rujukan:** `docs/documentations/flow-deployment-qurafy.md` (alur deploy), `docs/documentations/performance-audit-n-plus-1.md` (temuan N+1), `AGENTS.md`.

Dokumen ini dipakai saat ada keluhan seperti _"`/api/v1/quran/chapters` kadang 12–18 detik, kadang normal"_. Tujuannya: dalam ~10 menit bisa menjawab **"lambatnya di mana"** sebelum menyentuh kode.

Urutannya sengaja: **buktikan dulu request itu lambat di server atau tidak** (§2). Tanpa itu, semua command lain cuma menebak.

---

## 0. Aturan main saat investigasi

- Jangan restart container saat investigasi — bukti (koneksi menggantung, isi pool) hilang begitu restart.
- Semua command di bawah read-only. Yang berpotensi mengubah state hanya ditandai **[MENGUBAH]**.
- Catat jam server sebelum mulai (§1 langkah 0). Tanpa itu, timestamp trace client tidak bisa dipercaya.
- Kalau masalahnya "kadang-kadang", jalankan §3–§6 **ulang saat kejadian**, bukan setelah normal.

---

## 1. Data yang dikumpulkan dari laporan (dari HP/user)

Dari Alice/HTTP inspector atau log mobile, catat:

1. `request_id` — ada di response header? kalau tidak, catat **waktu request + path**.
2. `Response time` dan `duration` dari client.
3. `date` header dari response server (ini jam server saat response ditulis Go).
4. Path + query, dan apakah kejadiannya sesaat setelah deploy.

**Trik cepat:** bandingkan jam di `date` header dengan waktu request client.

- `date` header ≈ waktu request masuk → server menulis response di detik itu; sisa durasi habis di jaringan/nginx/client.
- `date` header ≈ waktu response diterima → delay memang di server (lanjut §3–§6).
- Selisihnya konsisten ~11 detik untuk **semua** request → curigai **clock server meleset**, bukan performa. Cek dulu:

```bash
# dari laptop
date -u
# jam container API (harus sama dalam hitungan detik)
docker exec qurafy-api date -u
```

Kalau jam meleset, sinkronkan NTP host dulu — kalau tidak, semua analisis timestamp akan menyesatkan.

**Bedakan jenis timeout di client dulu.** Ini menentukan ke mana harus melihat:

| Error di client                                     | Artinya                                                                      | Lihat                                       |
| --------------------------------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------- |
| `connection timeout` (Dio), `status -1`, 0 byte     | TCP connect tidak pernah selesai → request **tidak pernah sampai** ke server | §6 (jaringan/device), bukan performa server |
| `receive timeout` / response lama tapi akhirnya 200 | Server sudah balas, body lambat sampai                                       | §6, cek `rt=`/`urt=` (§6.1)                 |
| Durasi besar, tapi `urt` di log kecil               | Response sudah jadi di server                                                | §6 (bandwidth)                              |

---

## 2. Langkah pertama: apakah servernya yang lambat?

API mencatat `duration_ms` per request beserta `request_id` (`internal/middleware/requestlog.go`). Ini sumber kebenaran utama.

```bash
# ganti <REQUEST_ID> dengan id dari laporan
docker logs qurafy-api --since 6h 2>&1 | grep '<REQUEST_ID>'

# kalau request_id tidak ada, cari berdasarkan path + jam kejadian
docker logs qurafy-api --since 6h 2>&1 | grep '/api/v1/quran/chapters'
```

Contoh baris yang dicari (format teks, level debug):

```
... msg="http request completed" request_id=... method=GET path=/api/v1/quran/chapters status=200 bytes=29500 duration_ms=23
```

**Baca hasilnya:**

| `duration_ms` di log            | Artinya                                                                                      | Lanjut ke  |
| ------------------------------- | -------------------------------------------------------------------------------------------- | ---------- |
| < 100                           | Server cepat. Delay di jaringan / nginx / client.                                            | §6         |
| 200 – 2.000                     | Ada penantian (Redis atau pool DB).                                                          | §3, §4     |
| > 5.000                         | Penantian panjang. Kandidat utama: Redis retry, pool DB habis, atau host kehabisan resource. | §3, §4, §5 |
| tidak ada baris log sama sekali | Request tidak pernah sampai ke Go (nginx/upstream/DNS), atau container mati.                 | §6         |

### 2.1 Ranking request paling lambat (melihat pola)

```bash
# top 20 request terlambat dalam 1 jam terakhir
docker logs qurafy-api --since 1h 2>&1 \
  | grep -o 'duration_ms=[0-9]*' | cut -d= -f2 | sort -n | tail -20

# kalau log ternyata JSON (APP_ENV=production), pakai:
docker logs qurafy-api --since 1h 2>&1 \
  | grep -o '"duration_ms":[0-9]*' | cut -d: -f2 | sort -n | tail -20
```

Kalau yang lambat **acak lintas endpoint** → penyebab shared (Redis, pool DB, host). Kalau **hanya satu endpoint** → lihat query/loop di endpoint itu (§7).

---

## 3. Redis (tersangka untuk 10–18 detik akibat retry)

Setiap request lewat rate limiter (`internal/middleware/ratelimit.go` → `Incr`) dan sebagian besar endpoint quran membaca cache. Client Redis di repo ini **tidak menyetel timeout/retry** (`pkg/redis/client.go`), jadi memakai default go-redis: read timeout 3 s, write timeout 3 s, **retry 3×**. Satu Redis tersendat → 4 percobaan × 3 s ≈ 12 s per command.

```bash
# 1. Latency Redis (Ctrl-C setelah ~10 detik, atau pakai timeout)
docker exec qurafy-redis redis-cli --latency
timeout 10 docker exec qurafy-redis redis-cli --latency

# 2. Command yang lambat tercatat Redis
docker exec qurafy-redis redis-cli slowlog get 10

# 3. Apakah ada fork/BGSAVE yang bikin jeda
docker exec qurafy-redis redis-cli info stats | grep -E 'latest_fork_usec|rejected_connections|expired_keys'
docker exec qurafy-redis redis-cli info persistence | grep -E 'rdb_last_bgsave_status|rdb_last_save_time|aof_enabled'
docker exec qurafy-redis redis-cli info memory | grep -E 'used_memory_human|maxmemory_human|maxmemory_policy'

# 4. Ada client yang memblokir Redis?
docker exec qurafy-redis redis-cli info clients
docker exec qurafy-redis redis-cli client list | head -20
```

**Cara baca:**

| Temuan                                                                    | Arti                                                                                            |
| ------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `--latency` sesekali lompat > 1000 ms                                     | Redis/host tersendat → cocok dengan 12–18 s (retry). Lihat §5 (host) dan kurangi timeout/retry. |
| `latest_fork_usec` > 100.000                                              | BGSAVE memblokir; normalkan kalau terjadi tiap menit.                                           |
| `maxmemory_policy` = `noeviction` dan `used_memory` mendekati `maxmemory` | Redis menolak tulis → error → retry/fallback.                                                   |
| `rejected_connections` naik                                               | Pool/koneksi Redis penuh.                                                                       |
| `slowlog` kosong tapi app tetap lambat                                    | Redis bukan penyebabnya.                                                                        |

---

## 4. PostgreSQL (tersangka #2, terutama "sehabis deploy")

Pool pgx di repo ini **tidak menyetel `MaxConns`** (`pkg/database/postgres.go`), dan `DATABASE_URL` di `/opt/qurafy/.env.uat` tidak punya `pool_max_conns`. Default pgxpool = `max(4, NumCPU)`. Job latar (reminder, notification, group) memakai pool yang sama dan menjalankan catch-up **langsung saat start** setelah deploy.

```bash
# 1. Ringkasan koneksi app + siapa yang menunggu
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select state, wait_event_type, wait_event, count(*)
from pg_stat_activity
where datname = current_database()
group by 1,2,3 order by 4 desc;"'

# 2. Query yang berjalan > 1 detik
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select now() - query_start as durasi, state, wait_event_type, left(query, 120) as query
from pg_stat_activity
where datname = current_database() and state <> '"'"'idle'"'"'
order by durasi desc limit 10;"'

# 3. Batas koneksi server vs yang dipakai
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select (select setting::int from pg_settings where name = '"'"'max_connections'"'"') as max_conn,
       count(*) as terpakai
from pg_stat_activity;"'

# 4. Ada lock yang menahan?
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select pid, wait_event_type, left(query, 100) as query
from pg_stat_activity
where datname = current_database() and wait_event_type = '"'"'Lock'"'"';"'

# 5. Autovacuum / tabel yang perlu di-vacuum (sumber jeda tak terduga)
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select relname, n_dead_tup, last_autovacuum
from pg_stat_user_tables order by n_dead_tup desc limit 10;"'
```

**Cara baca:**

| Temuan                                                                                 | Arti                                                                                                                                       |
| -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Banyak sesi `active` tepat setelah deploy, request user `idle in transaction`/menunggu | Pool habis dipakai job catch-up → request mengantre di `pool.Acquire` (tanpa timeout). Ini pola "lambat 1–2 menit pertama setelah deploy". |
| `wait_event_type = Lock`                                                               | Ada transaksi menahan lock (migrasi/backfill).                                                                                             |
| `terpakai` mendekati `max_conn`                                                        | Pool + job + koneksi lain berebut; naikkan `pool_max_conns` **atau** kecilkan concurrency job.                                             |
| Query > 1 s berulang di tabel yang sama                                                | Query itu yang perlu dioptimasi (indeks), bukan infrastruktur.                                                                             |

Data riwayat sync juga berguna kalau lambatnya bertepatan dengan sync:

```bash
docker logs qurafy-quran-sync --since 24h --tail 50
docker exec qurafy-postgres sh -c 'psql -U $POSTGRES_USER -d $POSTGRES_DB -c "
select id, mode, status, started_at, finished_at, changes_count
from qf_raw.sync_run order by id desc limit 5;"'
```

---

## 5. Host & container (penyebab "semua endpoint ikut lambat")

Kalau host kehabisan CPU/memori/swap, tidak ada kode yang bisa menyelamatkan.

```bash
# 1. Pemakaian per container (CPU, MEM, IO)
docker stats --no-stream

# 2. Memori & swap host
free -m
uptime            # lihat load average vs jumlah CPU
nproc

# 3. Disk (IO jenuh juga bikin Postgres lambat)
df -h /
iostat -x 2 3 2>/dev/null || vmstat 2 3

# 4. Proses paling rakus di host
ps aux --sort=-%cpu | head -8
ps aux --sort=-%mem | head -8
```

**Cara baca:**

| Temuan                                                        | Arti                                                                                         |
| ------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `free -m` swap terpakai banyak, `si/so` di `vmstat` tidak nol | Host swapping → jeda detik-an di semua service. Perbaikan: tambah RAM atau batasi container. |
| `docker stats` MEM api/db mendekati limit host                | Sama seperti di atas.                                                                        |
| Load average > `nproc` terus-menerus                          | CPU habis; cek `quran-sync` atau job yang sedang berjalan.                                   |
| Disk `%util` ~100%                                            | Postgres/Redis ikut lambat.                                                                  |

---

## 6. Jaringan / nginx (kalau `duration_ms` kecil tapi client tetap 11 s)

Gejala khas: log server bilang `duration_ms=20`, `date` header ≈ waktu request masuk, tapi client melihat 11 s. Berarti response sudah jadi, yang lambat adalah pengirimannya.

```bash
# 1. Ukur dari server ke dirinya sendiri (lewat nginx)
curl -s -o /dev/null -w 'dns=%{time_namelookup} tcp=%{time_connect} tls=%{time_appconnect} ttfb=%{time_starttransfer} total=%{time_total}\n' \
  -H 'X-Basic-Auth: Basic <base64 user:pass>' \
  https://api-uat.qurafy.site/api/v1/quran/chapters

# 2. Ulangi 20x, lihat apakah ada outlier
for i in $(seq 20); do
  curl -s -o /dev/null -w '%{time_total}\n' -H 'X-Basic-Auth: Basic <base64>' \
    https://api-uat.qurafy.site/api/v1/quran/chapters
done | sort -n | tail -5

# 3. Cek konfigurasi nginx yang aktif
docker exec qurafy-nginx nginx -T | grep -E 'proxy_http_version|proxy_read_timeout|keepalive|listen 443|ssl_'
```

**Yang dicurigai di `deploy/uat/nginx/default.conf`:**

- Tidak ada `proxy_http_version 1.1` + `Connection ""` → nginx memakai HTTP/1.0 ke upstream (koneksi TCP baru tiap request, tanpa keepalive). Bukan penyebab 11 s sendirian, tapi menambah latensi/handshake.
- Tidak ada `proxy_read_timeout` eksplisit (default 60 s) — kalau upstream menggantung, client menunggu lama tanpa sinyal.
- `listen 443 ssl` tanpa `http2` → tiap request butuh handshake TLS penuh; di jaringan seluler buruk ini bisa beberapa detik.
- Uji juga dari jaringan lain (seluler vs wifi). Kalau lambat **hanya** di satu jaringan, BE tidak bersalah — pakai poin ini sebagai bukti ke tim mobile.

### 6.1 Baca `rt=` / `urt=` di access log

Sejak 2026-11-12, access log nginx memakai `log_format qurafy` yang menambahkan dua field di ujung baris:

```
... "GET /api/v1/quran/recitations/5/chapters HTTP/2.0" 200 6260 "-" "Dart/3.13" rt=0.061 urt=0.060
```

| Field | Arti                                                                                                             |
| ----- | ---------------------------------------------------------------------------------------------------------------- |
| `rt`  | waktu dari byte pertama request dibaca sampai nginx **selesai menyerahkan response ke socket** (`$request_time`) |
| `urt` | waktu yang dihabiskan upstream/API saja (`$upstream_response_time`)                                              |

Cara membacanya:

| Pola                                                    | Arti                                                                                                                             |
| ------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `urt` besar, `rt` ≈ `urt`                               | Server yang lambat → lanjut §3/§4                                                                                                |
| `urt` kecil, `rt` besar                                 | Server cepat, nginx yang menunggu → curigai koneksi client/bandwidth (§6)                                                        |
| **`rt` dan `urt` sama-sama kecil, client tetap lambat** | Response sudah masuk buffer socket, tapi **pengiriman ke HP belum selesai** → bandwidth/jaringan. Ini pola kasus 12 detik di §8. |

Penting: `rt` berhenti menghitung begitu seluruh body masuk buffer socket kernel. Kalau jendela TCP client sempit (sinyal jelek, bandwidth ±3,6 KB/s), angka `rt=0.061` bisa berpasangan dengan client yang menunggu 12 detik. Jadi **selisih antara waktu response diterima client dan waktu baris log ditulis = waktu transfer body**, dan itu yang dipakai mendiagnosis kasus di §8.

---

## 7. Titik lemah yang sudah diketahui di code (untuk perbaikan)

Catat di sini supaya tidak perlu membaca ulang seluruh codebase.

| #   | Lokasi                                                | Masalah                                                                                                                                                                                                                                              | Status (per 2026-11-12)                                                                                                                                                                                            |
| --- | ----------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | `pkg/redis/client.go` (`NewClient`)                   | Tidak ada `DialTimeout`/`ReadTimeout`/`WriteTimeout`/`MaxRetries` → default go-redis: 5 s dial, 3 s read/write, retry 3×. `cachedWithTTL` sudah _fail-open_ (error Redis jatuh ke DB), jadi memperpendek timeout hanya memotong waktu tunggu — aman. | **SELESAI di kode 2026-11-12** (dial 2 s, read/write 1 s, pool 2 s, retry 1×). Menunggu deploy.                                                                                                                    |
| 2   | `pkg/database/postgres.go` (`NewPool`)                | `MaxConns` tidak disetel → default `max(4, NumCPU)`; `MinConns` 0.                                                                                                                                                                                   | **SELESAI di kode 2026-11-12** (`MaxConns` 20, `MinConns` 2, tetap bisa ditimpa lewat `pool_max_conns`/`pool_min_conns` di URL). Menunggu deploy.                                                                  |
| 3   | `cmd/api/run.go`                                      | `WriteTimeout` 30 s, tidak ada timeout per-request                                                                                                                                                                                                   | **SELESAI di kode 2026-11-12** — `internal/middleware/timeout.go`, plafon 10 s, balasan JSON `503`. Menunggu deploy.                                                                                               |
| 4   | `internal/quran/usecase/service.go` (`cachedWithTTL`) | Tanpa singleflight                                                                                                                                                                                                                                   | **Belum, sengaja.** Belum ada bukti cache stampede; tunda sampai §3–§5 menunjukkannya.                                                                                                                             |
| 5   | `internal/quran/handler/handler.go`                   | `Cache-Control` hanya di `MushafPage` dan `Tafsir`; `/chapters`, `/chapters/{id}/verses`, `/juz/{id}/verses`, `/recitations` tidak                                                                                                                   | **Terbukti, tapi dampaknya turun.** Bukti: endpoint yang sama diunduh 2× dalam 18 menit (06:34:46 lalu 06:52:30). Setelah gzip aktif (§7 #7) ongkosnya tinggal 20% — tetap layak, tapi bukan lagi prioritas utama. |
| 6   | `internal/middleware/ratelimit.go`                    | Key memakai `r.RemoteAddr` (di belakang nginx = IP nginx), bukan `X-Real-IP`                                                                                                                                                                         | **Belum.** Ini bug korektnes (satu client bisa menghabiskan kuota semua orang), bukan penyebab lambat. PR terpisah.                                                                                                |
| 7   | `deploy/uat/nginx/default.conf`                       | `gzip` mati, tanpa `http2`, tanpa `proxy_http_version 1.1`/`proxy_*_timeout` eksplisit, dan access log tidak mencatat `$request_time`                                                                                                                | **SELESAI 2026-11-12.** gzip + `http2 on` + `rt=`/`urt=` di log. Hasil di §8.                                                                                                                                      |

### 7.1 Mana yang dikerjakan lebih dulu

Pisahkan **pagar** dari **optimasi**. Pagar tidak menunggu bukti karena tugasnya membatasi kerusakan, dan tidak bisa "dites setelah kejadian"; optimasi menunggu bukti, karena menebak justru bisa memperburuk.

1. **#2 pool Postgres** — ✅ kode selesai. Bukan tebakan: plafon 4 koneksi sementara dua job latar minta 8+8 sudah terukur di UAT.
2. **#1 timeout Redis** — ✅ kode selesai. Fail-open sudah ada, jadi perubahannya hanya memotong waktu tunggu.
3. **#3 timeout per-request** — ✅ kode selesai, satu middleware.
4. **#5 `Cache-Control`** — berikutnya. Perubahan Go, butuh build + rollout.
5. **#6 rate limit** — PR sendiri kapan saja; jangan dibundel ke pekerjaan performa.
6. **#4 singleflight** — tunda. Baru kerjakan kalau §3–§5 menunjukkan lonjakan query DB identik saat cache dingin.

Sesudah 1–3 ter-deploy, ulangi §8 poin 3 (pool saat container baru start) dan pastikan `pg_stat_activity` tidak lagi mentok di 4 koneksi saat idle.

### 7.2 Jebakan operasional: config nginx tidak ter-apply

`deploy/uat/docker-compose.yaml` mem-bind-mount **satu file** (`./nginx/default.conf`). Kalau file itu diganti (`scp`, `git checkout`, `rsync` — semuanya membuat inode baru), container **tetap membaca inode lama**. `nginx -t` lolos dan `nginx -s reload` "sukses", tapi config yang aktif tetap yang lama — tanpa error apa pun.

Kalau mengubah config nginx di server, selalu:

```bash
# 1. tulis in-place, jangan scp
ssh -i ~/.ssh/id_qurafy_uat_action_rsa -p 2206 kalea@43.173.13.101 \
  'cat > /opt/qurafy/nginx/default.conf' < deploy/uat/nginx/default.conf

# 2. recreate container — reload saja TIDAK cukup kalau inode sudah berubah
ssh -i ~/.ssh/id_qurafy_uat_action_rsa -p 2206 kalea@43.173.13.101 \
  'cd /opt/qurafy && docker compose up -d --no-deps --force-recreate nginx'

# 3. verifikasi dari sisi client, bukan dari `nginx -t`
curl -sI -H 'Accept-Encoding: gzip' https://api-uat.qurafy.site/api/v1/quran/chapters | grep -i content-encoding
```

Deploy pipeline saat ini (`flow-deployment-qurafy.md` Tahap 4) hanya menjalankan `docker compose up -d --no-build api` dan tidak me-recreate nginx — jadi **perubahan `nginx/default.conf` tidak pernah ter-apply lewat deploy**. Perbaikan permanen: ubah mount jadi direktori (`./nginx:/etc/nginx/conf.d:ro`) atau tambahkan recreate nginx di langkah deploy.

**Jalur kode `/quran/chapters` (untuk konteks):** handler → `usecase.Chapters` (`internal/quran/usecase/reader.go`) → Redis `GET` → (miss) `ListSurahs` ke Postgres → Redis `SET`. Satu query 114 baris. Tidak ada N+1, tidak ada panggilan eksternal. Jadi lambat di endpoint ini hampir selalu **penantian Redis/pool**, bukan komputasi.

### Arah perbaikan

Urutan dan alasannya ada di §7.1 — jangan diduplikasi di sini.

---

## 8. Sesudah perbaikan: cara membuktikan berhasil

1. Ulangi §2.1: `duration_ms` maksimum dalam 1 jam harus di bawah ambang yang wajar (mis. 500 ms untuk endpoint cache).
2. Ulangi §3: `redis-cli --latency` tanpa lonjakan > 1 s.
3. Ulangi §4 saat container baru start: tidak ada antrean `active` yang menumpuk di pool.
4. Simulasi kondisi terburuk: `docker exec qurafy-redis redis-cli flushdb` di jam sepi, lalu panggil endpoint quran berturut-turut — harus tetap di bawah ~1 s, bukan 10 s.
5. Catat hasil sebelum/sesudah di dokumen ini (tambahkan tabel di bawah) supaya investigasi berikutnya punya baseline.

| Tanggal              | Versi image         | Gejala                                                                                                                                                                      | Penyebab                                                                                                                                                                                                                                                     | Perbaikan                                                                                                 | Hasil                                                                                                                |
| -------------------- | ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| 2026-11-11 15:41 WIB | UAT                 | `GET /quran/chapters` sukses tapi **11,13 s**, 29,50 kB, `200`. Response header `date: Wed, 11 Nov 2026 08:41:27 GMT` = **sama** dengan waktu request client (08:41:27 UTC) | Sama seperti 2026-11-12 13:52: server sudah menulis response di detik request masuk, sisa ±11 s habis di transfer body 29,5 kB tanpa gzip (±2,6 KB/s). Ini kejadian yang memicu runbook ini — catatan lama menyebutnya "Redis retry 12–18 s", ternyata bukan | gzip + http2 (§7 #7)                                                                                      | Proyeksi: 29.500 B → ±6.000 B                                                                                        |
| 2026-11-12 11:47 WIB | UAT (21 jam uptime) | `GET /quran/pages/50` gagal, `DioException [connection timeout]` 15,000 s, `status -1`, 0 byte                                                                              | Device pindah ISP di tengah jalan (IP `103.255.156.31` STARNET → `114.10.79.67` Indosat). SYN tidak pernah sampai; nol entri di nginx & log API; `ListenOverflows`/`ListenDrops` = 0                                                                         | Tidak ada (di luar server)                                                                                | Request yang sama sukses 53 s kemudian, `duration_ms=0`. Tindak lanjut: retry sekali di app saat `connectionTimeout` |
| 2026-11-12 13:52 WIB | UAT (21 jam uptime) | `GET /quran/recitations/5/chapters` sukses tapi **12,16 s**; server sendiri `duration_ms=0`, `bytes=43180`                                                                  | `gzip` mati di nginx. 43.180 B dikirim apa adanya ke link ±3,6 KB/s. Tidak ada `Cache-Control`, endpoint sama sudah diunduh 18 menit sebelumnya                                                                                                              | `gzip on` + `gzip_types application/json` + `http2 on` + `rt=`/`urt=` di log (recreate nginx, lihat §7.2) | 43.180 B → **6.260 B** (−85,5%), HTTP/2 aktif, proyeksi 12,1 s → ±1,7 s                                              |

**Baseline ukuran response setelah gzip (2026-11-12, `Accept-Encoding: gzip`):**

| Endpoint                        | Sebelum   | Sesudah       | Hemat |
| ------------------------------- | --------- | ------------- | ----- |
| `/quran/recitations/5/chapters` | 43.180 B  | 6.260 B       | 85,5% |
| `/quran/pages/50`               | 53.963 B  | 11.167 B      | 79,3% |
| `/quran/chapters`               | 31.111 B  | 7.048 B       | 77,3% |
| `/quran/chapters/5/verses`      | 232.671 B | 55.569 B      | 76,1% |
| `/quran/juz/1/verses`           | —         | **217.769 B** | —     |

`/quran/juz/1/verses` masih 217 KB **walau sudah gzip** — endpoint terberat yang ada, perlu paginasi (bukan config).

---

## 9. Perintah yang **jangan** dilakukan saat investigasi

- `docker compose restart api` / `down` — menghapus bukti (pool, koneksi menggantung, log tail). Lakukan setelah data §2–§5 terkumpul.
- `redis-cli FLUSHALL` saat produksi/UAT aktif — memicu cache stampede ke DB dan membuat kejadian berikutnya lebih parah (lihat §7 #4).
- `VACUUM FULL` / `REINDEX` di jam trafik tanpa perencanaan — mengunci tabel.
- Membaca `.env.uat` lalu menempelkan isinya ke chat/issue — dokumen itu berisi kredensial.
- `scp`/`rsync`/`git checkout` pada `/opt/qurafy/nginx/default.conf` lalu berharap `nginx -s reload` menerapkannya — bind-mount satu file terikat ke inode lama. Lihat §7.2.

# Produksi — SumoPod Tencent, 2 vCPU / 8 GB / 80 GB

Satu dokumen untuk server produksi Qurafy: keputusan, boot pertama, deploy, backup, pemantauan, dan penelusuran masalah. Stack berjalan dari satu VPS dengan `/opt/qurafy/docker-compose.yaml` (salinan `deploy/prod/docker-compose.yaml` di repo).

`<DOMAIN>` di bawah = domain produksi (mis. `api.qurafy.site`), `<IP>` = IPv4 VPS.

---

## 1. Keputusan dan spesifikasi

**Paket: SumoPod / Tencent, 2 vCPU / 8 GB / 80 GB, region Jakarta, Rp150.000/bulan.** Harga katalog publik SumoPod (bukan harga kontrak). Egress 2,56 TB/bulan, tanpa snapshot/backup otomatis.

Alasan angkanya:

| Komponen | Puncak | Limit di compose |
|---|---|---|
| OS + Docker | 0,5 GB | — |
| nginx | 60 MB | 128 MB |
| api | 0,8 GB | 1 GB |
| quran-sync (saat sync) | 0,6 GB | 750 MB |
| Postgres (shared_buffers 2 GB + 24 koneksi) | 3,1 GB | 3,5 GB |
| Redis | 0,3 GB | 512 MB |
| **Total** | **±5,4 GB** | **±5,9 GB** |

Sisa ±2 GB untuk page cache dan cadangan. Di 4 GB, sync harian yang bertumpuk dengan 100 pengguna akan memaksa swap.

Batas kapasitas: disk terpakai ≤48 GB (60% dari 80 GB), database ≤40 GB, RAM terpakai ≤7 GB, CPU p95 ≤60%, ≤35 req/s rata-rata (puncak 60), ≤200 concurrent. Angka ini perhitungan dari kode dan skema, bukan benchmark — pantau minggu pertama.

Kapan naik paket: lihat bagian 8.

---

## 2. Yang wajib diputuskan CEO sebelum server dibeli

1. **Domain produksi** dan email ops. TLS tidak bisa terbit tanpa domain yang sudah mengarah ke IP.
2. **Firebase harus project yang SAMA dengan aplikasi mobile.** Token Firebase memuat identitas project; kalau server memverifikasi dengan project berbeda, semua login ditolak. `FIREBASE_PROJECT_ID` + file service account harus dari project aplikasi.
3. **Kredensial Quran Foundation produksi** (client ID/secret production, bukan prelive). Sebaiknya dibuat baru khusus server ini, agar bisa dicabut tanpa mengganggu UAT.
4. **Penyedia salinan backup keluar server.** Tanpa ini, backup hanya ada di disk yang sama dengan database.
5. **Admin dashboard SumoPod dan GHCR**, plus siapa yang menyalakan VPS kalau egress habis (mati total sampai dinyalakan manual).
6. **Migrasi tetap manual** saat go-live (CI tidak diubah oleh PR ini).
7. **Tag rilis dan required reviewer.** Tag `vX.Y.Z` hanya dibuat CEO. Pasang required reviewer pada environment `production` di Settings → Environments (sekali): deploy produksi memang manual, tetapi approval ganda ini yang memastikan tidak ada satu pun orang bisa menaikkan produksi sendirian.
8. **Password role `appuser` dan `migrator`.** Isi `APPUSER_PASSWORD` dan `MIGRATOR_PASSWORD` di `.env`, nilainya harus sama dengan password di `DATABASE_URL`/`DATABASE_URL_MIGRATOR`. Role dan schema **tidak** dibuat workflow: jalankan sekali perintah psql di bagian 4.1 sebelum deploy pertama, dan ulangi manual hanya kalau password/role diubah.

---

## 3. Boot pertama di VPS kosong

### 3.1 Beli dan pilih OS

Dashboard SumoPod → VPS → Create: provider **Tencent**, region **Jakarta**, OS **Ubuntu Server 24.04 LTS**, paket starter **2 vCPU / 8 GB / 80 GB**. Simpan root password yang diisi saat pembelian; SumoPod tidak menyimpannya.

Buat A record `<DOMAIN>` → `<IP>` dan tunggu propagasi sebelum certbot.

### 3.2 User non-root

```bash
ssh root@<IP>
adduser --disabled-password --gecos "" deploy
usermod -aG sudo deploy
mkdir -p /home/deploy/.ssh && chmod 700 /home/deploy/.ssh
nano /home/deploy/.ssh/authorized_keys   # tempel public key
chmod 600 /home/deploy/.ssh/authorized_keys
chown -R deploy:deploy /home/deploy/.ssh

# uji di terminal kedua SEBELUM menutup sesi root:
ssh deploy@<IP>
```

Setelah login `deploy` berhasil, kunci login root:

```bash
sudo sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
sudo systemctl restart ssh
```

### 3.3 Firewall

```bash
sudo apt-get update && sudo apt-get install -y ufw
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp
sudo ufw enable && sudo ufw status verbose
```

Docker menulis aturan iptables sendiri dan **melewati ufw**. Karena itu db dan redis tidak boleh di-publish di compose (file prod sudah tidak mem-publish keduanya). Jangan menambah `ports:` untuk keduanya.

### 3.4 Docker

```bash
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker deploy
# logout lalu login lagi
docker compose version
```

### 3.5 Sertifikat TLS

Sertifikat dulu, baru nginx: konfigurasi nginx menunjuk file yang harus sudah ada.

```bash
sudo apt-get install -y certbot
sudo certbot certonly --standalone -d <DOMAIN> --agree-tos -m <email-ops> --non-interactive
sudo ls /etc/letsencrypt/live/<DOMAIN>/
```

Perpanjangan memakai webroot karena port 80 sudah dipakai nginx:

```bash
sudo certbot renew --webroot -w /opt/qurafy/certbot/www --quiet
sudo systemctl list-timers | grep certbot
```

Kalau timer bawaan memakai `--standalone`, ubah `/etc/letsencrypt/renewal/<DOMAIN>.conf` menjadi `authenticator = webroot` + `webroot_path = /opt/qurafy/certbot/www`, lalu `sudo certbot renew --dry-run`.

---

## 4. Deploy dari tag, rollback, dan migrasi

Backend memakai branch siklus `release/x.y.z`; `main` adalah cermin produksi dan baru di-update setelah rilis produksi (CEO merge sendiri atau memerintahkan Rais). Ringkasan aturan branch ada di [`docs/branching.md`](../branching.md). Deploy UAT otomatis dari branch rilis; deploy produksi manual dengan memilih tag yang sudah lolos UAT.

### Jalur UAT

| Tahap | Cara | Nama image |
|---|---|---|
| Commit masuk ke `release/x.y.z` | Push ke `release/x.y.z` → **otomatis** Deploy UAT | `uat-<short sha>` |
| Deploy ulang | **Deploy UAT** manual (`workflow_dispatch`) dengan `ref` = branch rilis atau commit di dalamnya | `uat-<short sha>` |

Commit di luar branch `release/*` ditolak gate — `main` bukan jalur UAT dan tag tidak memicu UAT.

Dua aturan yang membuat kedua jalur tidak saling menabrak:

1. **Setelah tag rilis dibuat, jangan push commit baru ke `release/x.y.z`** selama menguji calon rilis itu. Commit setelah tag adalah isi rilis berikutnya; mencampurnya membuat yang Anda uji bukan yang akan naik.
2. **Produksi hanya dari tag yang commit-nya sama dengan UAT terakhir.** Bukan "tag yang seharusnya sama", tetapi tag yang benar-benar sudah berjalan dan lolos uji di UAT.

- Pola tag: `vX.Y.Z` (mis. `v0.0.1` sebelum rilis Play Store pertama, lalu `v1.0.0`). Tag lain tidak lolos gate. Versi backend mengikuti versi rilis aplikasi; aturan lengkap di [`docs/branching.md`](../branching.md).
- Tag hanya dibuat **CEO**, tidak pernah oleh agent atau workflow, di commit `release/x.y.z`.
- Gate produksi menerima tag yang commit-nya ada di branch `release/x.y.z` yang sesuai; branch rilis disimpan (tidak dihapus) supaya tag lama tetap bisa di-re-deploy untuk rollback.
- Tag tidak memicu UAT. Produksi naik hanya kalau seseorang menjalankan `Deploy Production`, memilih tag itu, dan menyetujui environment `production` — itu tindakan sadar, bukan efek samping tag.

Urutan rilis yang benar: **tag → tunggu UAT hijau → uji manual di UAT → jalankan `Deploy Production` dengan tag yang sama → merge `release/x.y.z` ke `main`.** Jangan menyetujui produksi sebelum UAT terbukti. Tidak ada mekanisme "produksi otomatis setelah UAT sukses"; satu-satunya penahan rilis yang salah adalah manusia yang memilih tag.

### 4.1 Deploy pertama: sekali, manual

Server belum punya `.env`, sertifikat, dan konfigurasi nginx, jadi deploy tag pertama tetap butuh langkah ini. Repo tidak di-clone penuh di server; `/opt/qurafy` hanya berisi file deploy, sama seperti layout UAT:

```bash
sudo mkdir -p /opt/qurafy && sudo chown deploy:deploy /opt/qurafy
cd /opt/qurafy

# dari mesin lokal, salin file deploy dari tag pertama (tanpa source):
#   git show <tag-pertama>:deploy/prod/docker-compose.yaml > docker-compose.yaml
#   git show <tag-pertama>:deploy/prod/db-role-permission.sql > db-role-permission.sql
#   git show <tag-pertama>:deploy/prod/.env.example > .env.example
#   scp docker-compose.yaml db-role-permission.sql .env.example deploy@<IP>:/opt/qurafy/
#   scp scripts/backup-db.sh deploy@<IP>:/home/deploy/bin/backup-db.sh

cp .env.example .env
nano .env          # isi semua baris "WAJIB DIISI MANUAL" di komentar atas
chmod 600 .env

mkdir -p secrets certbot/www nginx
# dari mesin lokal:
#   scp firebase-service-account.json deploy@<IP>:/opt/qurafy/secrets/
# Container berjalan sebagai user non-root, jadi file harus bisa dibaca
# user tersebut: 644 (seperti UAT). 600 membuat API gagal start.
chmod 644 secrets/firebase-service-account.json
```

Konfigurasi nginx produksi tidak ada di repo (berisi domain dan path sertifikat). Buat dari konfigurasi UAT di mesin lokal lalu salin ke server:

```bash
sed 's/api-uat\.qurafy\.site/<DOMAIN>/g' deploy/uat/nginx/default.conf > nginx/default.conf
scp nginx/default.conf deploy@<IP>:/opt/qurafy/nginx/default.conf
```

Login GHCR di server, lalu migrasi dan jalankan:

```bash
echo <PAT-dengan-read:packages> | docker login ghcr.io -u <github-user> --password-stdin

cd /opt/qurafy
docker compose pull
docker compose up -d --no-deps db

# Role, schema qf_raw/quran, dan izin. Wajib sebelum migrasi: goose sengaja
# gagal kalau schema belum ada. Dijalankan manual sekali di sini; workflow
# tidak menjalankan SQL ini. Ulangi manual kalau password role dirotasi.
APP_PW=$(sed -n 's/^APPUSER_PASSWORD=//p' .env)
MIG_PW=$(sed -n 's/^MIGRATOR_PASSWORD=//p' .env)
docker compose exec -T -e APPUSER_PASSWORD="$APP_PW" -e MIGRATOR_PASSWORD="$MIG_PW" \
  db sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
  < db-role-permission.sql

docker compose run --rm api ./qurafy-migrator up

# Deploy pertama saja: API menolak start kalau data Quran belum ada.
docker compose run --rm --no-deps quran-sync ./qurafy-quran-sync

docker compose up -d
docker compose ps
```

Perintah `psql ... < db-role-permission.sql` di atas dijalankan manual sekali sebelum deploy pertama; workflow tidak menjalankan SQL role. Kalau deploy pertama lewat `Deploy Production`, cukup jalankan sampai perintah psql itu (db + role + schema), lalu biarkan workflow menjalankan migrasi dan container. Kalau mau manual penuh, lanjutkan sisa blok di atas.

`quran-sync` tidak menjalankan migrasi. Dengan `QURAN_DATA_ENABLED=false` worker langsung keluar dan container restart-loop; isi `true` hanya setelah kredensial QF produksi diverifikasi.

### 4.2 Deploy rilis berikutnya

**Langkah 0 — pastikan data Quran sudah ada (sekali, manual).** Workflow tidak menjalankan sync awal; kalau `quran.verses` masih kosong, API akan gagal healthcheck dan deploy dianggap gagal. Jalankan di server sebelum deploy pertama:

```bash
cd /opt/qurafy
docker compose run --rm --no-deps quran-sync ./qurafy-quran-sync
```

**Langkah 1 — CEO membuat tag di branch rilis:**

```bash
git fetch origin
git checkout -B release/0.0.1 origin/release/0.0.1
git tag v0.0.1
git push origin v0.0.1
```

Tag tidak memicu deploy apa pun; UAT sudah diuji dari branch `release/0.0.1`. Tag hanya menandai commit mana yang boleh naik ke produksi.

**Langkah 2 — pastikan UAT untuk commit itu sudah hijau dan diuji manual.** Periksa `/healthz`, alur yang berubah, dan log. Rilis yang belum terbukti di sini belum boleh naik.

**Langkah 3 — jalankan `Deploy Production`:**

Actions → `Deploy Production` → **Run workflow** → isi input `tag` dengan tag yang baru diuji (mis. `v0.0.1`) → Run. Job `deploy` menunggu persetujuan reviewer pada environment `production`; setelah disetujui, image `v0.0.1` dibangun, migrasi jalan, dan container diganti di `/opt/qurafy`.

Kalau input tag tidak ada, workflow gagal di langkah checkout (`couldn't find remote ref`); tidak ada build, tidak ada deploy, dan server tidak tersentuh. Tag yang ada tetapi bukan `vX.Y.Z`, atau commit-nya bukan bagian dari `release/x.y.z`, ditolak `gate` dengan pesan yang menyebut alasannya.

**Langkah 4 — tutup siklus.** Setelah produksi sehat, merge `release/x.y.z` ke `main` (CEO manual atau perintah ke Rais). Branch `release/x.y.z` tetap disimpan sebagai jejak rilis; `main` kembali mencerminkan produksi.

Workflow tidak menjalankan `db-role-permission.sql`; role, schema, dan izin dibuat manual dengan perintah psql di bagian 4.1 sebelum deploy pertama (dan diulang manual setelah rotasi password di `.env`). Sebelum migrasi, workflow hanya memastikan container `db` healthy. Lalu migrasi dijalankan (`qurafy-migrator up`), dengan backup `pg_dump -Fc` diambil lebih dulu. Migrasi 0042/0044 menolak berjalan kalau schema `qf_raw`/`quran` belum dibuat manual.

### 4.3 Kalau deploy gagal di tengah

- **Tag tidak dihapus** dan tidak diubah oleh workflow. Riwayat tetap jujur: rilis itu memang gagal.
- **Container lama tetap jalan.** Pull gagal atau migrasi gagal → `.env` dikembalikan ke `IMAGE_TAG` sebelumnya dan container lama tidak disentuh.
- **Healthcheck API gagal** → workflow otomatis mengembalikan `.env` ke tag sebelumnya, menarik ulang image lama, dan menaikkan ulang `api` + `quran-sync`. Deploy tetap ditandai merah.
- **Smoke test `quran-sync` gagal setelah API sehat** → hanya worker yang dikembalikan; API tetap di versi baru.
- **Migrasi sudah terlanjur jalan** → mengganti image tidak membatalkan migrasi. Kalau migrasi tidak punya `Down`, restore backup (bagian 5).

Mengulang deploy: jangan hapus lalu push ulang tag yang sama. Untuk UAT, jalankan `Deploy UAT` manual dengan `ref` = branch rilis/commit. Untuk produksi, jalankan lagi `Deploy Production` dengan input tag yang sama. Kalau ada perbaikan kode, buat tag versi berikutnya.

### 4.4 Verifikasi

```bash
curl -fsS https://<DOMAIN>/healthz && echo OK
curl -fsS https://<DOMAIN>/healthz/quran   # hanya berarti bila sync aktif
cd /opt/qurafy && docker compose ps && docker compose logs --tail=100 api quran-sync
```

db, redis, dan api harus `healthy`; nginx tidak restart-loop. Nginx gagal start hampir selalu karena `nginx/default.conf` belum dibuat atau sertifikat belum ada.

### 4.5 Rollback ke tag sebelumnya

Cara paling aman, karena memakai jalur yang sama dengan deploy: jalankan `Deploy Production` lagi dengan input tag sebelumnya (mis. `v0.1.0`), lalu setujui environment `production`. Tag lama tetap ada, jadi tidak ada yang perlu dibuat ulang.

Cara manual di server, kalau CI tidak bisa dipakai:

```bash
cd /opt/qurafy
grep ^IMAGE_TAG .env                     # catat tag yang sedang jalan
sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=v0.1.0/' .env
docker compose pull api quran-sync
docker compose up -d --no-deps api quran-sync
curl -fsS https://<DOMAIN>/healthz
```

Kalau deploy membawa migrasi tanpa `Down`, mengganti image tidak cukup: API lama akan jalan di schema baru. Restore backup (bagian 5) ke database baru, arahkan `DATABASE_URL`, baru jalankan image lama. Jangan restore menimpa database produksi yang masih dipakai.

---

## 5. Backup dan uji restore

Runbook lengkap — latar belakang, konsep RPO/RTO, offsite Google Drive, retensi
GFS, pemasangan, dan semua skenario restore — ada di
[`backup-restore.md`](backup-restore.md).

Ringkas:

- **Harian 02.00 WIB**: dump database + global role + arsip konfigurasi, lalu
  diunggah terenkripsi ke Google Drive (`restic` + `rclone`).
- **Mingguan**: `restic forget --keep-daily 7 --keep-weekly 8 --keep-monthly 6 --prune`.
- **Sebelum deploy**: workflow mengambil dump `pg_dump -Fc` sendiri.
- **Uji restore bulanan**: `scripts/backup-db.sh restore-test` dan
  `restore-offsite`; kuartalan di mesin lain.
- Backup belum dianggap ada sampai restore dari Drive pernah lulus.

Jangan memasang cron skema baru sebelum script `backup-db.sh` versi lengkap
mendarat (lihat status di `backup-restore.md` §15).

---

## 6. Pemantauan

Satu baris untuk disk, RAM, dan container:

```bash
df -h / && free -m && docker stats --no-stream --format 'table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}'
```

Yang dibaca: disk di bawah 48 GB, RAM terpakai di bawah 7 GB, tidak ada container mendekati `mem_limit`-nya.

Status dan galat:

```bash
cd /opt/qurafy
docker compose ps
docker compose logs --since 24h api | grep -iE 'error|panic'
```

Egress hanya akurat di dashboard SumoPod → VPS → Usage/Bandwidth. Hitungan di dalam VM tidak sama dengan yang ditagih. Aktifkan notifikasi email kalau tersedia.

### Egress 70%

Batas 2,56 TB/bulan. Waspada **1,8 TB (70%)**, tindakan **2,3 TB (90%)**.

1. Pastikan audio Quran masih dilayani CDN QF: `docker compose logs nginx | awk '{print $7}' | sort | uniq -c | sort -rn | head` tidak boleh menunjukkan path audio besar.
2. Cari pemakai tak wajar: `docker compose logs nginx | awk '{print $1}' | sort | uniq -c | sort -rn | head`.
3. Tunda unduh/unggah besar (backup, image) dari VPS ini.
4. Kalau tetap naik, upgrade paket paling lambat di 2,3 TB. Upgrade permanen, **tidak bisa downgrade**.

### Kalau egress habis

Tencent mematikan VPS otomatis. Bukan bug, bukan kerusakan server. Disk tetap utuh, kuota reset tanggal 1 bulan berikutnya, dan VPS **dinyalakan manual** dari dashboard — tidak menyala sendiri. Pastikan ada orang yang bertanggung jawab menyalakannya.

---

## 7. Logging dan penelusuran masalah

### 7.1 Yang sudah ada

- Log JSON terstruktur (`log/slog`) saat `APP_ENV=production`, yang sudah dipasang di compose.
- Satu baris per request: `request_id`, `method`, `path`, `status`, `bytes`, `duration_ms`, `user_id` (bila login), dan `query_keys` — hanya nama parameter, nilainya tidak pernah dicatat.
- Panic ditangkap dan dicatat lengkap dengan stack.

### 7.2 Yang belum ada (perbaikan ada di tangan Sanad)

- `request_id` **tidak dikirim balik ke klien**, tidak di header dan tidak di body error. Pengguna yang mengeluh tidak punya apa pun untuk dikutip.
- Log galat di `pkg/httpresponse` **tidak memuat `request_id` maupun `user_id`**, jadi baris galat tidak bisa disambungkan ke baris akses.
- Retensi log lama hanya 30 MB per service, habis dalam hitungan jam. Sekarang 50 MB × 5 = 250 MB per service; total 5 service ±1,25 GB (di bawah 1,5 GB, ±1,6% dari disk 80 GB).

### 7.3 Keadaan akhir yang diharapkan

- Setiap respons (termasuk error) membawa `request_id` — header `X-Request-Id` dan/atau field `request_id` di body error, plus ditampilkan di layar galat aplikasi.
- Baris galat memuat `request_id` dan `user_id` yang sama dengan baris akses request itu.
- Retensi 50m × 5 cukup untuk menyelidiki keluhan yang masuk beberapa hari kemudian. Tidak ada Loki/Promtail; satu server, 8 GB, jangan tambah stack.

### 7.4 Alur saat ada keluhan (setelah perbaikan Sanad)

1. Minta pengguna mengirim **request id** dari layar galat.
2. Cari baris akses:
   ```bash
   cd /opt/qurafy
   docker compose logs --since 72h api | grep '"request_id":"<id>"'
   ```
3. Baris yang sama akan muncul dua kali: baris akses (`http request ...`, ada `path`, `status`, `duration_ms`) dan baris galat (`http request error`, ada `code`, `message`, `error`). Keduanya membawa `user_id` bila pengguna login.
4. Cocokkan `path` + `status` dengan laporan pengguna, lalu cek apakah masalahnya di query (`log_min_duration_statement=500ms`), di upstream, atau di klien.
5. Kalau perlu, cari semua request pengguna itu:
   ```bash
   docker compose logs --since 72h api | grep '"user_id":"<uuid>"'
   ```

### 7.5 Alur sementara (sebelum perbaikan terpasang)

Belum ada request id dari klien, jadi penelusuran memakai waktu dan user:

```bash
docker compose logs --since 2h api | grep '"path":"<path>"'
docker compose logs --since 72h api | grep '"user_id":"<uuid>"'
```

Cocokkan `duration_ms`, `status`, dan waktu kejadian. Ini perkiraan, bukan korelasi pasti — itulah alasan bagian 7.2 harus dibereskan sebelum pengguna banyak.

### 7.6 Membaca dan menyimpan log

```bash
docker compose logs --since 24h --timestamps api
docker compose logs --since 72h api > /tmp/api-72h.log   # sebelum restart, kalau perlu disimpan
```

Rotasi ditangani Docker (`50m`, 5 file per service). Jangan menambah logrotate terpisah. Log lama yang sudah terpotong tidak bisa dipulihkan; kalau perlu bukti jangka panjang, simpan hasil `docker compose logs` ke luar server sebelum restart.

---

## 8. Batas kapasitas dan pemicu naik paket

| Pemicu | Ambang | Tindakan |
|---|---|---|
| CPU | p95 >60% selama 15 menit, atau `pgxpool.Acquire` p95 >100 ms | tambah vCPU (paket 4/8 Rp560.000 atau 4/8/60 Cloudeka Rp275.000) |
| Disk / DB | disk >48 GB atau database >40 GB | pindah ke paket disk lebih besar (2/8/100 Rp185.000, 4/8/180 Rp560.000) |
| RAM | terpakai >7 GB, ada satu `OOMKilled`, atau swap-in >10 MB/detik | naik RAM 8→16 GB |
| Egress | 1,8 TB waspada, 2,3 TB tindakan | upgrade paket (permanen) |
| Beban | 200 concurrent rutin | evaluasi ulang kapasitas; 100 adalah target desain |

Satu `OOMKilled` sudah cukup untuk naik RAM; jangan tunggu berulang. Tidak ada snapshot/backup otomatis dari penyedia — backup adalah tanggung jawab kita (bagian 5).

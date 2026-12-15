# Backup dan Restore — Database Qurafy

Runbook lengkap backup, offsite, retensi, dan restore database produksi.
Berlaku untuk satu VPS dengan stack `deploy/prod/docker-compose.yaml`.

- Target: **RPO 24 jam**, **RTO 30–60 menit**.
- Offsite: **Google Drive 15 GB** via `rclone`, dienkripsi dan dirotasi oleh `restic`.
- Retensi: harian 7, mingguan 8, bulanan 6 (GFS).
- Uji restore: otomatis bulanan, uji mesin lain tiap kuartal.

Dokumen ini juga dipakai untuk **simulasi di UAT** sebelum dipasang di produksi.
Bedanya hanya `PROD_DIR`, `BACKUP_DIR`, dan nama repo restic (lihat §8.7).

---

## 1. Ringkasan

| Kebutuhan | Jawaban |
|---|---|
| Backup harian | `pg_dump -Fc` + global role + arsip konfigurasi, tiap 02.00 WIB |
| Backup sebelum deploy | `pg_dump -Fc` di workflow Deploy Production (sudah ada) |
| Offsite | Google Drive 15 GB, terenkripsi restic |
| Retensi | 7 harian lokal, 7 harian / 8 mingguan / 6 bulanan di offsite |
| Uji restore | script `restore-test`, otomatis bulanan |
| RPO | 24 jam (paling banyak kehilangan data sehari) |
| RTO | 30–60 menit (restore ke DB baru + arahkan API) |
| Biaya | Rp0 sampai pemakaian melewati 15 GB |

Backup yang belum pernah di-restore bukan backup. Karena itu bagian 10 dan 11
sama pentingnya dengan bagian 8.

---

## 2. Latar belakang masalah

### 2.1 Data apa yang dilindungi

Database menyimpan hal yang tidak bisa dibuat ulang: akun pengguna, pengaturan
notifikasi, rencana khatam, progres bacaan, sesi membaca, langganan, dan
riwayat pengingat. Kehilangannya bukan gangguan sementara, melainkan kehilangan
produk.

Konten Quran sendiri bisa diambil ulang dari Quran Foundation, tetapi memakan
waktu dan bergantung pada kredensial QF. Tetap ikut dibackup.

### 2.2 Keadaan sebelum dokumen ini

| Lingkaran | Backup | Lokasi | Retensi | Offsite |
|---|---|---|---|---|
| UAT | hanya sebelum deploy, `pg_dump` plain `.sql.gz` | `/opt/qurafy/backups` | 10 file | **tidak** |
| Prod | sebelum deploy, `pg_dump -Fc` | `/opt/qurafy/backups` | 10 file | **tidak** |
| Prod | script harian `scripts/backup-db.sh` sudah ada | `/var/backups/qurafy` | 7 hari | **belum aktif** (`RESTIC_REPOSITORY` kosong) |
| Prod | cron harian | — | — | **belum dipasang** |

Empat cacat yang membuat skema lama belum cukup:

1. **Backup berada di disk yang sama dengan database.** Satu disk rusak, satu
   VPS hilang, atau satu akun hosting disuspend → database dan seluruh backup
   hilang bersamaan.
2. **Tidak ada backup harian di UAT.** Kalau data rusak tanpa deploy, tidak ada
   titik pulih.
3. **Dump database saja tidak lengkap.** Role, password role, dan ownership
   schema berada di level cluster, bukan di dalam dump database. Tanpa global
   role dan arsip konfigurasi, database bisa pulih tetapi aplikasi tidak bisa
   login.
4. **Tidak ada notifikasi.** Backup yang berhenti tiga minggu lalu tidak
   ketahuan sampai dibutuhkan.

### 2.3 Skenario yang harus ditahan

| Kejadian | Tanpa offsite + uji restore | Dengan skema ini |
|---|---|---|
| Salah `DELETE`/`UPDATE` massal | Data hilang permanen | Restore snapshot harian; kehilangan ≤1 hari |
| Migrasi merusak data | Backup pre-deploy di disk yang sama; kalau disk bermasalah, habis | Pre-deploy + harian + offsite |
| Disk VPS rusak / VPS hilang | Semua hilang | Unduh dari Drive ke server baru, RTO <1 jam |
| Kerusakan baru ketahuan 3 minggu kemudian | Backup harian sudah terhapus | Backup mingguan 8 minggu / bulanan 6 bulan |
| Dump terakhir korup | Tidak ada versi lain | GFS menyimpan versi sebelumnya |
| Ransomware / akun server diambil alih | Backup ikut terenkripsi atau terhapus | Salinan offsite tidak dapat ditulis dari server |

### 2.4 Kenapa sekarang

Server produksi dibeli 10–12 Desember. Setelah pengguna pertama masuk, tidak ada
lagi kesempatan "memasang backup nanti". Backup dipasang dan diuji sebelum
produksi menerima trafik.

---

## 3. Konsep yang dipakai

### 3.1 Backup bukan high availability

Backup melindungi **data** dari kehilangan. Backup tidak membuat aplikasi tetap
hidup saat server mati. Untuk satu VPS, jawaban atas server mati adalah
memulihkan dari backup, bukan failover.

### 3.2 Jenis backup

| Jenis | Cara | Dipakai Qurafy |
|---|---|---|
| Logis | `pg_dump` → file `.dump` | **Ya.** Portabel, bisa restore selektif, ukuran kecil |
| Fisik | salin data dir / `pg_basebackup` | Tidak. Terikat versi & arsitektur |
| Berkelanjutan (PITR) | base backup + arsip WAL | Belum. RPO menit, tetapi menambah sistem yang harus dirawat |

Ambang naik ke PITR: ketika kehilangan beberapa jam data sudah tidak dapat
diterima (mis. sudah ada pengguna berbayar aktif).

### 3.3 RPO dan RTO

- **RPO** (Recovery Point Objective): paling banyak data yang boleh hilang.
  Backup harian → RPO 24 jam.
- **RTO** (Recovery Time Objective): lama sampai layanan hidup lagi.

RPO ditentukan oleh frekuensi backup. RTO ditentukan oleh ukuran dump, kecepatan
unduh, dan seberapa lancar runbook diikuti. Keduanya diukur di bagian 11.

### 3.4 Aturan 3-2-1

3 salinan, 2 media berbeda, 1 di luar lokasi. Skema ini memenuhi:

1. Database hidup (VPS).
2. Dump lokal (`/var/backups/qurafy`).
3. Dump offsite (Google Drive).

### 3.5 Retensi GFS

GFS (Grandfather-Father-Son) menyimpan backup berlapis, bukan semua harian dan
bukan hanya beberapa file terakhir:

```
Harian  : 7 file terakhir                          (salah hapus, migrasi gagal)
Mingguan: 1 snapshot per minggu × 8                (kerusakan baru ketahuan belakangan)
Bulanan : 1 snapshot per bulan × 6                 (audit, kasus jangka panjang)
```

Contoh: data rusak 20 November, dilaporkan 7 Desember. Backup harian sudah
terhapus; backup mingguan masih menyimpan kondisi 20 November.

### 3.6 Kenapa restic

- **Enkripsi di sisi klien**: isi Drive tidak bisa dibaca tanpa password restic.
- **Dedupe**: konten Quran statis; snapshot harian hanya menambah blok yang
  berubah, sehingga muat di 15 GB jauh lebih lama.
- **Retensi GFS bawaan**: `restic forget --keep-*` + `--prune`.
- **Verifikasi**: `restic check` memeriksa integritas repo.

`rclone` hanya menjadi transport ke Google Drive, bukan alat backup.

### 3.7 Konsistensi dump

`pg_dump` membuka transaksi snapshot; aplikasi tetap melayani tulisan selama
dump berjalan. Isi dump adalah kondisi pada saat dump dimulai, bukan campuran
waktu. Tidak perlu mematikan API.

---

## 4. Keputusan penyimpanan

Diputuskan 8 Desember 2026: **Google Drive 15 GB via rclone**, dengan restic
untuk enkripsi dan retensi.

| Opsi | Gratis | Setelah gratis | Catatan |
|---|---|---|---|
| **Google Drive** (dipilih) | 15 GB | langganan | Tanpa kartu; bukan storage kelas backup |
| Cloudflare R2 | 10 GB | $0,015/GB/bulan, egress gratis | Perlu metode pembayaran terdaftar |
| Backblaze B2 | 10 GB | $6,95/TB/bulan | Perlu metode pembayaran terdaftar |
| Laptop/NAS sendiri | semua | Rp0 | Andal hanya kalau selalu online |

Konsekuensi yang diterima:

- Kuota 15 GB dipakai bersama Gmail/Photos akun tersebut → **gunakan akun
  Google khusus backup**.
- Tidak ada object lock atau versioning independen. Perlindungan terhadap
  penghapusan bergantung pada restic (snapshot) dan keamanan akun.
- Restore bulanan mengunduh beberapa ratus MB–GB; Drive membatasi kuota harian.
  Untuk uji restore, unduh satu snapshot saja, bukan seluruh repo.
- Kalau kuota tembus 80%, pindah ke R2. Repo restic dapat disalin, tidak perlu
  mulai dari nol.

Biaya sekarang: **Rp0**. Yang berbayar hanyalah VPS.

---

## 5. Arsitektur target

```
                    ┌─────────────────────────────────────────┐
                    │ VPS produksi                            │
                    │                                         │
 02.00 WIB ────────►│ backup-db.sh backup                     │
 (cron deploy)      │   ├─ pg_dump -Fc        → /var/backups  │
                    │   ├─ pg_dumpall globals → /var/backups  │
                    │   └─ arsip .env+secrets → /var/backups  │
                    │              │                          │
                    │              ▼                          │
                    │        restic backup (enkripsi+dedupe)  │
                    └──────────────┬──────────────────────────┘
                                   │ rclone (HTTPS)
                                   ▼
                    ┌─────────────────────────────────────────┐
                    │ Google Drive — 15 GB                    │
                    │ qurafy-backup/                          │
                    │   snapshots harian / mingguan / bulanan │
                    └─────────────────────────────────────────┘

 Minggu 03.00 ─────► restic forget --keep-* --prune
 Bulan ────────────► restore-test (DB sementara) + restic check
```

Deploy produksi tetap mengambil backup pre-deploy sendiri sebelum migrasi.
Backup harian melengkapi, bukan menggantikan.

---

## 6. Isi backup

| File | Isi | Kenapa |
|---|---|---|
| `qurafy-<stamp>.dump` | seluruh database `qurafy`, format custom | Data aplikasi |
| `qurafy-globals-<stamp>.sql.gz` | role, password role, ownership global | Tanpa ini restore di server baru gagal login |
| `qurafy-config-<stamp>.tar.gz` | `.env`, `secrets/`, `nginx/` | Tanpa ini database pulih tetapi aplikasi tidak jalan |

Tidak ikut dibackup:

- **Redis** — isi cache dan blacklist logout. Setelah restore, semua pengguna
  perlu login ulang; token yang sudah logout bisa berlaku lagi sampai TTL habis.
  Ini konsekuensi yang diterima, bukan bug backup.
- **Log container** — bukan sumber kebenaran.
- **Sertifikat TLS** — diterbitkan ulang oleh certbot.
- **File service account Firebase** — ikut di arsip konfigurasi; salinan asli
  tetap disimpan di tempat aman terpisah.

---

## 7. Prasyarat

- [ ] Akun Google khusus backup, 2FA aktif, kuota 15 GB bersih.
- [ ] Password restic (`openssl rand -base64 24`) tersimpan di password manager.
      **Hilang = repo tidak bisa dibuka. Tidak ada reset.**
- [ ] Akses SSH ke server sebagai user `deploy` (bukan root).
- [ ] `rclone` dan `restic` terpasang (bagian 8.3).
- [ ] Server dalam zona waktu `Asia/Jakarta` (bagian 8.3).
- [ ] Script `scripts/backup-db.sh` versi yang mendukung `backup`, `prune`,
      `restore-test`, dan `restore-offsite` (§15).

---

## 8. Pemasangan

Catatan pemasangan yang benar-benar dijalankan di UAT (akun, path, cron,
troubleshooting) ada di [`backup-uat-setup.md`](backup-uat-setup.md). Bagian di
bawah adalah versi umum untuk produksi.

Contoh memakai produksi. Untuk UAT lihat §8.7.

### 8.1 Siapkan akun Google

1. Buat akun khusus, mis. `qurafy.backup`.
2. Aktifkan 2FA.
3. Buat folder `qurafy-backup` di Drive (rclone juga bisa membuatnya).

Jangan memakai akun pribadi: kuota 15 GB bercampur dengan Gmail/Photos dan
pencabutan akses menjadi berisiko.

### 8.2 Otorisasi rclone (di laptop)

Google OAuth membutuhkan browser; server tidak punya.

```bash
brew install rclone
rclone config
```

Jawaban:

```
n) New remote
name> gdrive
Storage> drive
client_id> (kosong)
client_secret> (kosong)
scope> 1                # full access; folder ini khusus backup
service_account_file> (kosong)
Edit advanced config> n
Use auto config?> y     # browser terbuka, login akun backup
Configure this as a team drive?> n
y) Yes, keep
q) Quit
```

Verifikasi:

```bash
rclone lsd gdrive:
rclone mkdir gdrive:qurafy-backup
```

### 8.3 Siapkan server

```bash
sudo apt-get update
sudo apt-get install -y restic rclone
sudo timedatectl set-timezone Asia/Jakarta
date                                    # harus WIB

mkdir -p ~/.config/rclone
chmod 700 ~/.config/rclone
```

Salin config dari laptop:

```bash
# di laptop
scp ~/.config/rclone/rclone.conf deploy@<IP>:~/.config/rclone/rclone.conf
# di server
chmod 600 ~/.config/rclone/rclone.conf
rclone about gdrive:                    # harus tampil kuota 15 GB
```

Penting: jalankan sebagai `deploy`. Kalau memakai `sudo`, rclone membaca config
milik root, bukan milik `deploy`.

### 8.4 Buat repo restic (sekali)

```bash
export RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup
export RESTIC_PASSWORD='<dari password manager>'
restic init
restic snapshots                        # kosong, tetapi repo valid
```

`restic init` mencetak ID repo. Catat ID itu di password manager bersama
password — berguna saat memeriksa repo yang benar setelah restore.

### 8.5 File environment

```bash
sudo install -m 600 -o deploy -g deploy /dev/null /etc/qurafy-backup.env
sudo -u deploy nano /etc/qurafy-backup.env
```

Isi:

```bash
# PATH eksplisit: cron tidak mewarisi PATH shell.
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

BACKUP_DIR=/var/backups/qurafy
RETENTION_DAYS=7

RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup
RESTIC_PASSWORD_FILE=/home/deploy/.config/restic/prod.pass

# Nama service Postgres di compose. UAT dan prod memakai "db".
DB_SERVICE=db
# Berkas yang ikut diarsipkan ke snapshot (berisi .env, aman karena restic
# mengenkripsi snapshot).
CONFIG_FILES="docker-compose.yaml .env"
```

`OFFSITE_REMOTE` dari skema lama tidak dipakai lagi: salinan keluar sekarang
selalu lewat restic, dan tanpa `RESTIC_REPOSITORY` skrip berisik dengan
peringatan alih-alih diam-diam hanya menyimpan di disk.

### 8.6 Cron

Sebagai `deploy` (bukan root):

```bash
crontab -e
```

```
0 2 * * *   set -a; . /etc/qurafy-backup.env; set +a; /opt/qurafy/scripts/backup-db.sh backup >> /var/log/qurafy-backup.log 2>&1
30 3 * * 0  set -a; . /etc/qurafy-backup.env; set +a; /opt/qurafy/scripts/backup-db.sh prune  >> /var/log/qurafy-backup.log 2>&1
```

- `backup` setiap hari 02.00 WIB.
- `prune` (GFS + hapus data yatim) setiap Minggu 03.30 WIB. Prune harian tidak
  perlu dan membebani Drive API.
- `2>&1` wajib: tanpa itu error cron hilang.

### 8.7 Simulasi di UAT lebih dulu

Data UAT dipakai untuk membuktikan backup dapat dibaca kembali. Jangan mencampur
repo UAT dan produksi.

```bash
# repo terpisah
export RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup-uat
export RESTIC_PASSWORD='<password uji>'
restic init

# /etc/qurafy-backup.env UAT
#   PROD_DIR=/opt/qurafy/deploy/uat
#   BACKUP_DIR=/opt/qurafy/backups
#   RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup-uat

# jalankan manual
sudo -u deploy sh -c 'set -a; . /etc/qurafy-backup.env; set +a; \
  /opt/qurafy/scripts/backup-db.sh backup'
```

Verifikasi:

```bash
restic snapshots
restic stats --mode raw-data
ls -lh /opt/qurafy/backups
```

Lalu uji restore (§10.1 dan §10.2). Baru setelah keduanya lulus, pasang cron UAT
dan biarkan satu malam; besok pagi periksa `restic snapshots` bertambah satu dan
log tidak berisi `ERROR`.

### 8.8 Verifikasi hari pertama (produksi)

1. `restic snapshots` → satu snapshot baru.
2. `ls -lh /var/backups/qurafy` → tiga file baru (dump, globals, config).
3. `docker exec qurafy-postgres psql ... -c '\l'` tetap normal.
4. `tail -50 /var/log/qurafy-backup.log` tidak ada `ERROR`/`FATAL`.
5. `rclone about gdrive:` → pemakaian wajar (ratusan MB, bukan 15 GB penuh).

---

## 9. Operasi harian

| Waktu | Tugas | Otomatis? |
|---|---|---|
| 02.00 WIB | dump + upload restic | ya (cron) |
| Setiap deploy | backup pre-deploy | ya (workflow) |
| Minggu 03.30 | GFS prune + hapus data yatim | ya (cron) |
| Bulan | `restore-test` + `restic check` | manual/semi (checklist) |
| Kuartal | restore di mesin lain, catat RTO | manual |

Retensi:

| Lapisan | Disimpan | Contoh isi |
|---|---|---|
| Lokal | 7 hari | `/var/backups/qurafy/qurafy-*.dump` |
| Offsite harian | 7 snapshot | kondisi tiap hari |
| Offsite mingguan | 8 snapshot | satu per minggu |
| Offsite bulanan | 6 snapshot | satu per bulan |

Yang dibaca setiap kali memeriksa:

```bash
restic snapshots --compact
restic stats --mode raw-data
rclone about gdrive:
du -sh /var/backups/qurafy
```

Tanda bahaya:

- snapshot tidak bertambah → cron/restic gagal, baca log.
- ukuran repo naik tak wajar → ada file besar ikut terbawa; periksa.
- kuota Drive >80% (12 GB) → rencanakan pindah ke R2.
- `restic check` melaporkan error → jangan prune; tambah snapshot baru, selidiki.

---

## 10. Restore

Aturan yang tidak boleh dilanggar:

1. **Restore selalu ke database baru.** Jangan menimpa database yang sedang
   dipakai.
2. **Uji dulu, arahkan API kemudian.** Database lama tetap utuh sampai
   verifikasi selesai.
3. **Jangan restore backup UAT ke produksi** atau sebaliknya.

### 10.1 Uji restore lokal (dump terakhir di server)

```bash
sudo -u deploy sh -c 'set -a; . /etc/qurafy-backup.env; set +a; \
  /opt/qurafy/scripts/backup-db.sh restore-test'
```

Script membuat database sementara, restore dump terbaru, memeriksa tabel
`users` dan riwayat migrasi, lalu menghapus database sementara. Database
produksi tidak disentuh.

### 10.2 Uji restore dari Drive (offsite)

```bash
sudo -u deploy sh -c 'set -a; . /etc/qurafy-backup.env; set +a; \
  /opt/qurafy/scripts/backup-db.sh restore-offsite'
```

Script mengunduh snapshot terakhir dari Drive, restore ke database sementara,
lalu menjalankan pemeriksaan yang sama. Bukti yang disimpan: keluaran perintah
(jumlah `users`, jumlah migrasi, jumlah baris tabel kritikal) dan waktunya.

Kalau langkah ini tidak pernah lulus, backup offsite belum ada gunanya.

### 10.3 Insiden: data rusak, server masih hidup

1. Hentikan API agar tidak ada tulisan baru:
   ```bash
   cd /opt/qurafy
   docker compose stop api quran-sync
   ```
2. Restore ke database baru (`qurafy_restore`) memakai dump yang dipilih:
   ```bash
   docker compose exec -T db sh -c 'createdb -U "$POSTGRES_USER" qurafy_restore'
   docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d qurafy_restore --no-owner --exit-on-error' \
     < /var/backups/qurafy/qurafy-<stamp>.dump
   ```
3. Verifikasi: jumlah `users`, `reading_sessions`, `khatam_plans`, dan migrasi
   terakhir.
4. Arahkan API:
   ```bash
   sed -i 's|/qurafy?|/qurafy_restore?|' .env
   docker compose up -d api quran-sync
   curl -fsS https://<DOMAIN>/healthz
   ```
5. Kalau hasilnya salah, kembalikan `.env` ke `/qurafy?` lalu `docker compose up
   -d api`. Database lama masih ada.
6. Setelah yakin, rename database lama menjadi `qurafy_lama` (jangan langsung
   dihapus) dan `qurafy_restore` menjadi `qurafy`.

### 10.4 Insiden: server hilang total

Urutan ini juga menjadi latihan RTO. Di server baru `/etc/qurafy-backup.env`
belum ada, jadi repo dan password di-set manual dulu:

```bash
export RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup
export RESTIC_PASSWORD='<dari password manager>'
```

1. **Siapkan VPS baru** mengikuti `docs/ops/produksi.md` §3 (user, firewall,
   Docker, TLS, clone repo pada tag yang sedang berjalan).
2. **Ambil arsip konfigurasi terbaru** dari Drive:
   ```bash
   restic restore latest --target /tmp/restore-config --include '/var/backups/qurafy/qurafy-config-*'
   ```
   Ekstrak `.env`, `secrets/`, `nginx/` ke `/opt/qurafy/`, lalu `chmod 600`.
3. **Ambil dump terbaru:**
   ```bash
   restic restore latest --target /tmp/restore-db --include '/var/backups/qurafy/qurafy-*.dump'
   ```
4. **Nyalakan db, buat role, restore:**
   ```bash
   docker compose up -d --no-deps db
   APP_PW=$(sed -n 's/^APPUSER_PASSWORD=//p' .env)
   docker compose exec -T -e APPUSER_PASSWORD="$APP_PW" db \
     sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
     < db-role-permission.sql
   docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --exit-on-error' \
     < /tmp/restore-db/var/backups/qurafy/qurafy-<stamp>.dump
   ```
5. **Migrasi ke versi image yang dipakai** (kalau dump lebih lama):
   ```bash
   docker compose run --rm api ./qurafy-migrator up
   ```
6. **Nyalakan semuanya dan verifikasi:**
   ```bash
   docker compose up -d
   curl -fsS https://<DOMAIN>/healthz
   ```
7. **Rotasi rahasia** kalau server lama dicurigai diambil alih: password DB,
   `JWT_SECRET` (semua pengguna login ulang), service account Firebase, PAT GHCR.
8. **Catat durasi** dari langkah 1 sampai `/healthz` hijau. Itu RTO nyata, bukan
   perkiraan.

---

## 11. Uji berkala dan bukti

| Frekuensi | Uji | Lulus bila |
|---|---|---|
| Mingguan (otomatis) | `restic snapshots` bertambah | 7 snapshot harian tersedia |
| Bulanan | `restore-test` | tabel `users` + migrasi ada, jumlah baris wajar |
| Bulanan | `restore-offsite` | snapshot Drive berhasil diunduh dan direstore |
| Bulanan | `restic check --read-data-subset=10%` | tidak ada error integritas |
| Kuartalan | restore di mesin lain + ukur RTO | <60 menit, API `/healthz` hijau |

Bukti yang disimpan (satu baris per uji, di item/PR/notes):

```
2026-12-__ restore-test: users=..., migrasi=..., durasi=...s
2026-12-__ restore-offsite: snapshot=..., users=..., durasi=...s
```

Uji restore yang gagal lebih berharga daripada uji yang tidak pernah dijalankan.

---

## 12. Pemantauan dan batas 15 GB

Perintah pemeriksaan:

```bash
restic snapshots --compact
restic stats --mode raw-data
rclone about gdrive:
du -sh /var/backups/qurafy
tail -100 /var/log/qurafy-backup.log
```

Ambang:

| Pemakaian Drive | Tindakan |
|---|---|
| <60% (9 GB) | normal |
| 60–80% | kurangi retensi mingguan/bulanan, periksa file besar |
| >80% (12 GB) | siapkan pindah ke R2/B2 |
| 100% | backup offsite berhenti; segera pindah |

Belum ada alert otomatis. Sampai itu ada, pemeriksaan dilakukan saat uji bulanan
dan setelah setiap deploy besar. Notifikasi backup gagal adalah pekerjaan
terpisah (lihat §15).

---

## 13. Troubleshooting

| Gejala | Kemungkinan penyebab | Tindakan |
|---|---|---|
| `Fatal: unable to open config file` | rclone.conf tidak ada/terbaca user yang salah | Jalankan sebagai `deploy`; cek `~/.config/rclone/rclone.conf` |
| `wrong password or no key found` | `RESTIC_PASSWORD` salah/kosong | Cek `/etc/qurafy-backup.env`; jangan menebak-nebak, ambil dari password manager |
| `repository is already locked` | proses sebelumnya mati di tengah | `restic unlock`, lalu ulangi |
| `403 rateLimitExceeded` | Drive membatasi permintaan (sering saat prune) | Tunggu, ulangi; pindahkan prune ke mingguan |
| dump kosong / `ERROR: dump kosong` | container db mati atau kredensial salah | `docker compose ps`; cek `POSTGRES_USER`/`DB` |
| cron tidak jalan | PATH cron minim, env tidak termuat | Pastikan baris cron memakai `set -a; . env; set +a` dan `PATH` ada di env |
| backup jalan tetapi snapshot tidak bertambah | restic gagal setelah dump | Baca `/var/log/qurafy-backup.log` |
| disk penuh | retensi lokal tidak jalan | `find` retensi manual; periksa `RETENTION_DAYS` |
| restore lambat | dump besar / Drive lambat | Normal untuk RTO; ukur dan catat |

Log tidak berputar sendiri kalau hanya append ke `/var/log/qurafy-backup.log`.
Untuk volume ini ukurannya kecil; kalau perlu, tambahkan logrotate mingguan
(maks 50 MB, simpan 4).

---

## 14. Keamanan

- **Enkripsi**: restic mengenkripsi sebelum data keluar server. Google hanya
  melihat blob terenkripsi.
- **Password restic**: hanya di password manager dan `/etc/qurafy-backup.env`
  (mode 600, milik `deploy`). Jangan di repo, jangan di chat.
- **Akun Google**: khusus backup, 2FA, tidak dipakai untuk hal lain. Kalau akun
  diambil alih, penyerang bisa menghapus backup — karena itu password restic
  tetap melindungi isi, dan repo R2/pindahan berikutnya memakai kredensial
  terpisah.
- **Akses server**: backup dijalankan sebagai `deploy`, bukan root.
- **Arsip konfigurasi** memuat `.env` dan service account Firebase. Karena ikut
  di dalam repo restic, perlakuannya setara dengan dump database: terenkripsi,
  jangan disalin ke tempat tidak terenkripsi.
- **Uji restore** memakai database sementara; hapus setelah selesai agar tidak
  ada salinan data produksi menumpuk di server.

---

## 15. Status implementasi

| Bagian | Status |
|---|---|
| `scripts/backup-db.sh` — `backup` + `restore-test` (dump, retensi lokal) | **sudah ada** |
| Deploy prod — backup pre-deploy | **sudah ada** |
| `scripts/backup-db.sh` — globals + `.env` + restic + `prune` + `restore-offsite` | **sudah ada** |
| `docs/ops/produksi.md` §5 | menunjuk ke dokumen ini |
| Pemasangan di UAT | snapshot + uji restore lulus 14 Des; cron belum |
| Pemasangan di produksi | setelah UAT lulus satu malam |
| Alert backup gagal | belum; pekerjaan terpisah |

Tanpa `RESTIC_REPOSITORY` skrip tetap membuat dump lokal dan mencetak
peringatan, jadi cron yang terpasang tidak pernah "sukses diam-diam" tanpa
salinan offsite.

---

## 16. Checklist go-live backup

- [ ] Akun Google khusus + 2FA, folder `qurafy-backup` ada.
- [ ] Password restic tersimpan di password manager (dan ID repo).
- [ ] `rclone about gdrive:` di server menampilkan kuota.
- [ ] `restic init` sukses; `restic snapshots` berjalan.
- [ ] `/etc/qurafy-backup.env` mode 600 milik `deploy`.
- [ ] Backup manual sukses; tiga file muncul; snapshot bertambah.
- [ ] `restore-test` lulus.
- [ ] `restore-offsite` lulus.
- [ ] Cron terpasang; log bersih setelah satu malam.
- [ ] UAT lulus simulasi penuh sebelum produksi.
- [ ] Uji restore pertama dijadwalkan di kalender.
- [ ] RTO nyata dicatat.

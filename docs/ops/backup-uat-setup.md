# Backup & restore UAT — catatan pemasangan

Dokumen ini mencatat **apa yang benar-benar dipasang** di server UAT pada
14 Des 2026, dari mesin kosong sampai cron berjalan, plus alur backup dan
restore. Latar belakang konsep (RPO/RTO, 3-2-1, GFS, skenario insiden) tetap di
[`backup-restore.md`](backup-restore.md); dokumen ini adalah versi operasionalnya.

Ringkasan yang sekarang hidup:

| | |
|---|---|
| Server | SSH alias `qurafy-uat`, user `kalea`, Ubuntu 24.04.5 |
| Aplikasi | `/opt/qurafy` (compose + `.env`), service Postgres `db` |
| Akun backup | `qurafy.backup@gmail.com`, Drive 5 GiB |
| Repo restic | `rclone:gdrive:qurafy-backup-uat` (id `791fafbf`) |
| Skrip | `/home/kalea/bin/backup-db.sh` (`scripts/backup-db.sh` di repo) |
| Env | `/home/kalea/.config/restic/uat.env` |
| Password restic | `/home/kalea/.config/restic/uat.pass` (600) |
| Jadwal | 02.00 WIB: `backup`; Minggu 03.30 WIB: `prune` |

---

## 1. Kenapa restic, bukan `rclone copy`

Drive adalah tempat menyimpan, bukan alat backup. `rclone copy` dump mentah
punya empat cacat: isi DB terbaca Google, tanpa versi lama, tanpa retensi, dan
tidak pernah bisa dibuktikan bisa dibaca kembali. restic menambahkan enkripsi
sebelum keluar server, dedupe, snapshot bertanggal, dan retensi GFS.

Hasil nyata di UAT: dump 47 MB, snapshot kedua hanya menambah **1,4 MiB**
karena dedupe — 5 GiB cukup untuk ratusan snapshot.

---

## 2. Pemasangan dari nol

### 2.1 Akun Google khusus backup

1. Buat akun baru (`qurafy.backup`), aktifkan 2FA.
2. Buat folder `qurafy-backup` di Drive.

Jangan pakai akun pribadi: kuota bercampur dengan Gmail/Photos, dan rclone
memegang akses **penuh** ke seluruh Drive akun itu.

### 2.2 rclone di laptop

```bash
brew install rclone
rclone config
```

Nama remote: `gdrive`. Jenis: **Google Drive (nomor 24 / `drive`)** — bukan nama
remote-nya.

rclone v1.76 ke atas menolak client_id bawaan (`shared client_id` pensiun selama
2026), jadi buat client_id sendiri:

1. `console.cloud.google.com` → project baru.
2. *APIs & Services* → *Library* → aktifkan **Google Drive API**.
3. *OAuth consent screen* → External → isi nama + email → **Test users**:
   tambahkan akun backup → **Publish app**.
4. *Credentials* → *Create credentials* → **OAuth client ID** → **Desktop app**.
5. Tempel `Client ID` dan `Client secret` ke prompt rclone, lalu `scope 1`
   (akses penuh; folder ini khusus backup).

Saat browser terbuka, login sebagai `qurafy.backup@gmail.com`. Layar "Google
hasn't verified this app" → **Advanced** → **Go to rclone (unsafe)** → Allow.

Bila muncul **"Access blocked: rclone has not completed the verification"**,
akun backup belum terdaftar sebagai test user di langkah 3.

Verifikasi:

```bash
rclone about gdrive:          # harus 5 GiB, used 0
rclone mkdir gdrive:qurafy-backup
```

### 2.3 Server

```bash
ssh qurafy-uat
sudo apt-get update && sudo apt-get install -y restic rclone
mkdir -p ~/.config/rclone ~/bin
chmod 700 ~/.config/rclone
```

Salin config dari laptop (bukan dari server — OAuth butuh browser):

```bash
scp ~/.config/rclone/rclone.conf qurafy-uat:.config/rclone/rclone.conf
```

```bash
# di server
chmod 600 ~/.config/rclone/rclone.conf
rclone about gdrive:
```

Jalankan sebagai user biasa (`kalea`), bukan root: `sudo` membuat rclone membaca
config milik root.

### 2.4 Repo restic (sekali saja)

```bash
mkdir -p ~/.config/restic && chmod 700 ~/.config/restic
openssl rand -base64 24            # simpan di password manager
nano ~/.config/restic/uat.pass     # satu baris, isi hasil di atas
chmod 600 ~/.config/restic/uat.pass

export RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup-uat
export RESTIC_PASSWORD_FILE=~/.config/restic/uat.pass
restic init                        # catat repository ID
```

Password ini satu-satunya kunci isi snapshot. Hilang = isi tidak bisa dibuka
siapa pun, termasuk Google.

### 2.5 Skrip

Skrip ada di repo, bukan ditulis di server:

```bash
# di laptop
scp ~/projects/qurafy-saas/qurafy-services/scripts/backup-db.sh \
  qurafy-uat:bin/backup-db.sh

# di server
chmod +x ~/bin/backup-db.sh
```

Folder tujuan harus ada lebih dulu; `scp` tidak membuat direktori.

### 2.6 Env file

`/home/kalea/.config/restic/uat.env` (mode 600):

```sh
PROD_DIR=/opt/qurafy
BACKUP_DIR=/opt/qurafy/backups
DB_SERVICE=db
RETENTION_DAYS=7
RESTIC_REPOSITORY=rclone:gdrive:qurafy-backup-uat
RESTIC_PASSWORD_FILE=/home/kalea/.config/restic/uat.pass
CONFIG_FILES="docker-compose.yaml .env"
```

`DB_SERVICE` harus cocok dengan nama service di compose. Cek dengan
`docker compose -f /opt/qurafy/docker-compose.yaml config --services` → `db`.

### 2.7 Jalankan sekali, lalu buktikan

```bash
set -a; . ~/.config/restic/uat.env; set +a
~/bin/backup-db.sh backup
~/bin/backup-db.sh restore-test
```

Harus keluar `OK: users=<n>, migrasi tercatat=<n>`. Kalau belum, jangan pasang
cron.

### 2.8 Cron

Server memakai WIB (`timedatectl`); kalau UTC, tambahkan `TZ=Asia/Jakarta` di
baris pertama crontab.

```
0 2 * * *    set -a; . /home/kalea/.config/restic/uat.env; set +a; /home/kalea/bin/backup-db.sh backup >> /home/kalea/qurafy-backup.log 2>&1
30 3 * * 0   set -a; . /home/kalea/.config/restic/uat.env; set +a; /home/kalea/bin/backup-db.sh prune >> /home/kalea/qurafy-backup.log 2>&1
```

`prune` **wajib**. Tanpa itu snapshot menumpuk sampai kuota habis dan backup
berhenti diam-diam. Prune mingguan saja; harian hanya membebani Drive API.

### 2.9 Verifikasi hari pertama

```bash
restic -r rclone:gdrive:qurafy-backup-uat --password-file ~/.config/restic/uat.pass snapshots
tail -20 ~/qurafy-backup.log
rclone about gdrive:
```

Target: snapshot bertambah satu, log tanpa `ERROR`, kuota naik tipis.

---

## 3. Alur backup

```
cron 02.00
   └─ backup-db.sh backup
        ├─ pg_dump -Fc            → backups/qurafy-<stamp>.dump   (47 MB)
        ├─ pg_dumpall -g          → backups/globals-<stamp>.sql  (role/pemilik)
        ├─ sisipkan .env + docker-compose.yaml
        ├─ retensi lokal: hapus dump > 7 hari
        └─ restic backup --tag daily
             └─ rclone → Drive: qurafy-backup-uat (terenkripsi, dedupe)

cron Minggu 03.30
   └─ backup-db.sh prune
        └─ restic forget --keep-daily 7 --keep-weekly 4 --keep-monthly 6 --prune
```

Satu snapshot memuat empat hal: dump database, globals (role), `.env`, dan
`docker-compose.yaml`. Tanpa `.env` restore ke server baru berakhir di aplikasi
yang tidak bisa boot; tanpa globals datanya ada tapi pemiliknya tidak.

Yang tidak dicakup backup ini: volume Redis (cache, aman hilang), sertifikat
certbot (bisa diterbitkan ulang), dan file besar di luar DB.

**Jangan mengandalkan status exit untuk menilai.** Versi skrip sebelum PR #73
keluar dengan status non-zero walau restore sukses; baca baris `OK:`.

---

## 4. Alur restore

Aturan yang tidak boleh dilanggar: **selalu ke database baru**, dan jangan
pernah mencampur UAT dengan produksi.

### 4.1 Uji rutin (bulanan, aman, tidak menyentuh data hidup)

```bash
set -a; . ~/.config/restic/uat.env; set +a
~/bin/backup-db.sh restore-test          # dump lokal terbaru
~/bin/backup-db.sh restore-offsite       # snapshot terakhir dari Drive
```

Keduanya membuat database `restore_test_<stamp>`, mengembalikan isinya,
mencetak jumlah `users` dan migrasi, lalu menghapus database itu. Database yang
dipakai aplikasi tidak tersentuh.

`restore-offsite` yang menentukan salinan Drive benar-benar berguna atau tidak.

### 4.2 Data rusak, server masih hidup

1. Hentikan penulis agar tidak ada data baru masuk:
   ```bash
   cd /opt/qurafy && docker compose stop api quran-sync
   ```
2. Restore ke database baru:
   ```bash
   docker exec qurafy-postgres sh -c 'createdb -U "$POSTGRES_USER" qurafy_restore'
   docker exec -i qurafy-postgres sh -c \
     'pg_restore -U "$POSTGRES_USER" -d qurafy_restore --no-owner --exit-on-error' \
     < /opt/qurafy/backups/qurafy-<stamp>.dump
   ```
3. Verifikasi jumlah `users`, `reading_sessions`, `khatam_plans`, dan migrasi
   terakhir — bandingkan dengan angka sebelum insiden.
4. Arahkan aplikasi: ubah nama database di `.env`, `docker compose up -d api
   quran-sync`, lalu `curl -fsS https://<domain>/healthz`.
5. Salah? Kembalikan `.env`. Database lama masih utuh.
6. Yakin? Rename database lama jadi `qurafy_lama` (jangan langsung dihapus).

### 4.3 Server hilang total

Urutannya: server baru → `apt-get install restic rclone` → salin
`rclone.conf` dan `uat.pass` → `restic restore latest --target /tmp/restore` →
ambil `qurafy-*.dump`, `globals-*.sql`, `.env`, `docker-compose.yaml` dari
dalamnya → `docker compose up -d db` → restore globals lalu dump → isi `.env` →
`docker compose up -d` → `healthz`.

Latihan ini juga cara mengukur RTO yang sebenarnya.

---

## 5. Kalau ada masalah

| Gejala | Sebab | Tindakan |
|---|---|---|
| `service "postgres" is not running` | `DB_SERVICE` tidak cocok | set `DB_SERVICE=db` |
| `no parent snapshot found` | isi snapshot berbeda dari sebelumnya | normal, dedupe tetap jalan |
| `Access blocked ... verification` | akun bukan test user OAuth | tambahkan di consent screen |
| `401 Unauthorized` / token mati | client_id bawaan rclone pensiun | buat client_id sendiri (§2.2) |
| `repository is already locked` | proses sebelumnya mati di tengah | `restic unlock` lalu ulangi |
| Backup diam saja | cron gagal, log tidak dibaca | `tail -20 ~/qurafy-backup.log` |
| Kuota Drive penuh | `prune` tidak jalan | jalankan `prune`, kurangi retensi |

Belum ada alert otomatis kalau backup gagal: selama sebulan pertama, cek pagi
di §2.9 adalah alarmnya.

---

## 6. Saat pindah ke produksi

Yang berbeda dari UAT hanya tiga hal:

1. Repo baru: `rclone:gdrive:qurafy-backup-prod` di akun yang sama.
2. **Password restic berbeda**, disimpan terpisah di password manager.
3. `PROD_DIR` dan `BACKUP_DIR` mengikuti lokasi produksi (`/opt/qurafy`,
   `/var/backups/qurafy` di runbook asli).

Jangan satu repo untuk UAT dan produksi: `prune` menghapus berdasarkan kebijakan
retensi, bukan berdasarkan asal data.

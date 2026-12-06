# Runbook Produksi — SumoPod Tencent 2 vCPU / 8 GB / 80 GB

Untuk satu VPS produksi yang menjalankan seluruh stack (`deploy/prod/docker-compose.yaml`): nginx, api, quran-sync, Postgres, Redis.

Angka acuan: RAM 8 GB, disk 80 GB, egress 2,56 TB/bulan, harga Rp150.000/bulan (katalog SumoPod, region Jakarta). Egress dihitung di sisi penyedia, bukan di dalam VM.

Sebutan di bawah: `<DOMAIN>` = domain produksi (mis. `api.qurafy.site`), `<IP>` = IPv4 VPS.

---

## 1. Boot pertama di VPS kosong

### 1.1 Beli dan pilih OS

Di dashboard SumoPod: VPS → Create. Provider **Tencent**, region **Jakarta**, OS **Ubuntu Server 24.04 LTS**, paket Tencent starter **2 vCPU / 8 GB / 80 GB**. Simpan root password yang diisi saat pembelian — SumoPod tidak menyimpannya.

### 1.2 DNS

Buat A record `<DOMAIN>` → `<IP>`. Tunggu propagasi sebelum menerbitkan sertifikat (certbot gagal kalau domain belum mengarah ke VPS ini).

### 1.3 Masuk dan buat user non-root

```bash
ssh root@<IP>

adduser --disabled-password --gecos "" deploy
usermod -aG sudo deploy
mkdir -p /home/deploy/.ssh && chmod 700 /home/deploy/.ssh
# tempel public key dari mesin lokal:
nano /home/deploy/.ssh/authorized_keys && chmod 600 /home/deploy/.ssh/authorized_keys
chown -R deploy:deploy /home/deploy/.ssh

# uji di terminal kedua SEBELUM menutup sesi root:
ssh deploy@<IP>
```

Setelah login `deploy` berhasil, kunci login root:

```bash
sudo sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
sudo systemctl restart ssh
```

### 1.4 Firewall

Hanya 22, 80, 443.

```bash
sudo apt-get update && sudo apt-get install -y ufw
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw enable
sudo ufw status verbose
```

Catatan: Docker menulis aturan iptables sendiri dan **melewati ufw**. Karena itu port database dan Redis tidak boleh di-publish di compose (file prod sudah tidak mem-publish keduanya). Jangan menambah `ports:` untuk db/redis.

### 1.5 Docker

```bash
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker deploy
# logout lalu login lagi supaya grup docker aktif
docker compose version
```

### 1.6 Sertifikat TLS

Urutan ini penting: sertifikat dulu, baru nginx (konfigurasi nginx menunjuk file sertifikat yang harus sudah ada).

```bash
sudo apt-get install -y certbot
sudo certbot certonly --standalone -d <DOMAIN> --agree-tos -m <email-ops> --non-interactive
sudo ls /etc/letsencrypt/live/<DOMAIN>/
```

Perpanjangan otomatis berikutnya memakai webroot, bukan standalone (port 80 sudah dipakai nginx):

```bash
sudo certbot renew --webroot -w /opt/qurafy/deploy/prod/certbot/www --quiet
sudo systemctl list-timers | grep certbot   # timer bawaan paket certbot
```

Kalau timer memakai `--standalone`, ubah `/etc/letsencrypt/renewal/<DOMAIN>.conf` ke `authenticator = webroot` dan isi `webroot_path = /opt/qurafy/deploy/prod/certbot/www`, lalu `sudo certbot renew --dry-run`.

---

## 2. Deploy

### 2.1 Siapkan direktori dan konfigurasi

```bash
sudo mkdir -p /opt/qurafy && sudo chown deploy:deploy /opt/qurafy
git clone git@github.com:dwidev/qurafy-services.git /opt/qurafy
cd /opt/qurafy
git checkout <tag-atau-sha>

cd deploy/prod
cp .env.example .env
nano .env          # isi semua baris "WAJIB DIISI MANUAL" di komentar atas
chmod 600 .env

mkdir -p secrets certbot/www
# dari mesin lokal:
#   scp firebase-service-account.json deploy@<IP>:/opt/qurafy/deploy/prod/secrets/
chmod 600 secrets/firebase-service-account.json
```

Konfigurasi nginx produksi tidak ada di repo (berisi domain dan path sertifikat). Buat dari konfigurasi UAT, ganti domainnya, dan pastikan tidak ikut ter-commit:

```bash
mkdir -p nginx
sed 's/api-uat\.qurafy\.site/<DOMAIN>/g' ../uat/nginx/default.conf > nginx/default.conf
echo 'deploy/prod/nginx/' >> /opt/qurafy/.git/info/exclude
echo 'deploy/prod/certbot/' >> /opt/qurafy/.git/info/exclude
grep -n '<DOMAIN>' nginx/default.conf   # harus muncul di blok 80 dan 443
```

### 2.2 Login GHCR (image privat)

```bash
echo <PAT-dengan-read:packages> | docker login ghcr.io -u <github-user> --password-stdin
```

### 2.3 Migrasi, lalu jalankan

```bash
cd /opt/qurafy/deploy/prod
docker compose pull
docker compose run --rm api ./qurafy-migrator up
docker compose up -d
docker compose ps
```

`quran-sync` sengaja tidak menjalankan migrasi. Kalau `QURAN_DATA_ENABLED=false`, worker langsung keluar dengan galat dan container restart-loop; untuk produksi isi `true` hanya setelah kredensial QF produksi diverifikasi.

### 2.4 Verifikasi

```bash
curl -fsS https://<DOMAIN>/healthz && echo OK
curl -fsS https://<DOMAIN>/healthz/quran   # hanya berarti bila QURAN_DATA_ENABLED=true
docker compose ps
docker compose logs --tail=100 api quran-sync
```

Semua service harus `healthy` (db, redis, api) dan nginx tidak restart-loop. Kalau nginx gagal start, hampir selalu karena `nginx/default.conf` belum dibuat atau sertifikat belum ada — cek `docker compose logs nginx`.

---

## 3. Rollback ke image sebelumnya

Deploy normal = ganti `IMAGE_TAG` di `.env` ke tag baru, lalu:

```bash
docker compose pull api quran-sync
docker compose up -d --no-deps api quran-sync
curl -fsS https://<DOMAIN>/healthz
```

Rollback = langkah yang sama dengan tag **sebelumnya**. Sebelum deploy, catat tag yang sedang jalan:

```bash
grep ^IMAGE_TAG .env
```

Kalau deploy membawa migrasi yang tidak punya `Down`, mengganti image tidak cukup: API lama akan jalan di schema baru. Dalam kasus itu, restore backup (bagian 6) ke database baru, arahkan `DATABASE_URL`, baru jalankan image lama. Jangan pernah restore langsung menimpa database produksi yang masih dipakai.

---

## 4. Cek kesehatan harian

Satu baris untuk disk, RAM, dan pemakaian container:

```bash
df -h / && free -m && docker stats --no-stream --format 'table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}'
```

Yang dibaca: disk tetap di bawah 60% (48 GB dari 80 GB), RAM terpakai di bawah 7 GB, tidak ada container yang mendekati `mem_limit`-nya.

Log dan status:

```bash
cd /opt/qurafy/deploy/prod
docker compose ps
docker compose logs --since 24h --tail=200 api | grep -iE 'error|panic'
```

Batas log sudah dipasang di compose (10 MB × 3 per service), jadi tidak perlu logrotate terpisah.

---

## 5. Egress mendekati 1,8 TB (70%)

Angka batas: 2,56 TB/bulan. Ambang waspada: **1,8 TB (70%)**; ambang tindakan: **2,3 TB (90%)**.

Cek di dashboard SumoPod → VPS → tab Usage / Bandwidth. Ini satu-satunya angka yang ditagih; hitungan di dalam VM (`/sys/class/net/...`) tidak sama karena tidak menghitung trafik di edge. Kalau dashboard menyediakan notifikasi email, aktifkan.

Saat melewati 1,8 TB:
1. Pastikan audio Quran tetap dilayani CDN QF, bukan server ini. Cek `docker compose logs nginx | awk '{print $7}' | sort | uniq -c | sort -rn | head` — tidak boleh ada path audio besar.
2. Cek pemakaian tak wajar: `docker compose logs nginx | awk '{print $1}' | sort | uniq -c | sort -rn | head`. Kalau ada satu IP mendominasi, blokir di firewall penyedia atau nginx.
3. Jangan mengunduh/mengunggah file besar (backup, image) lewat VPS ini sampai bulan berikutnya.

Kalau setelah itu tetap naik: upgrade paket di dashboard (upgrade permanen, **tidak bisa downgrade**) paling lambat di 2,3 TB.

**Kalau egress habis:** penyedia (Tencent) mematikan VPS secara otomatis. Ini bukan bug dan bukan tanda server rusak. Data di disk tetap utuh, kuota reset pada tanggal 1 bulan berikutnya, dan VPS **dinyalakan manual** dari dashboard SumoPod — tidak menyala sendiri. Rencanakan siapa yang menyalakan dan kapan, karena selama mati layanan tidak bisa diakses.

---

## 6. Backup

Pemasangan sekali:

```bash
sudo mkdir -p /var/backups/qurafy && sudo chown deploy:deploy /var/backups/qurafy
sudo nano /etc/qurafy-backup.env
```

Isi `/etc/qurafy-backup.env` (sesuaikan):

```
BACKUP_DIR=/var/backups/qurafy
RETENTION_DAYS=7
# kosongkan kalau salinan keluar belum dikonfigurasi; script akan berperingatan
OFFSITE_REMOTE=
```

Salinan keluar server (wajib, jangan dilewati). Penyedia belum dipilih; `rclone` mendukung hampir semua object storage. Konfigurasinya di luar repo:

```bash
sudo apt-get install -y rclone
rclone config          # buat remote, mis. nama "gdrive" atau "s3"
# lalu isi OFFSITE_REMOTE di /etc/qurafy-backup.env, contoh:
#   OFFSITE_REMOTE=gdrive:qurafy-backup
```

Cron harian pukul 02:00 WIB:

```bash
crontab -e
# 0 2 * * * set -a; . /etc/qurafy-backup.env; set +a; /opt/qurafy/scripts/backup-db.sh backup >> /var/log/qurafy-backup.log 2>&1
```

Uji restore (jalankan setelah backup pertama, lalu minimal sebulan sekali dan setiap sebelum deploy besar):

```bash
/opt/qurafy/scripts/backup-db.sh restore-test
```

Script membuat database sementara, me-restore dump terbaru ke sana, memastikan tabel `users` dan riwayat migrasi ada, lalu menghapus database sementara itu. Database produksi tidak disentuh.

Restore manual ke database baru (bila benar-benar diperlukan):

```bash
cd /opt/qurafy/deploy/prod
docker compose exec -T db sh -c 'createdb -U "$POSTGRES_USER" qurafy_restore'
docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d qurafy_restore --no-owner --exit-on-error' \
  < /var/backups/qurafy/qurafy-<stamp>.dump
# verifikasi, lalu ganti DATABASE_URL dan restart api:
docker compose up -d --no-deps api
```

---

## 7. Batas kapasitas yang perlu diingat

- 80 GB disk: database aman sampai 40 GB; di atas 48 GB terpakai, pindah ke paket 100 GB (Rp185.000) atau 180 GB (Rp560.000).
- 8 GB RAM: puncak normal ±5,4 GB; ada OOMKilled = naikkan paket, jangan tunggu.
- 2 vCPU: CPU p95 di atas 60% selama 15 menit = tambah vCPU.
- Tidak ada snapshot/backup otomatis dari penyedia. Backup adalah tanggung jawab kita (bagian 6).

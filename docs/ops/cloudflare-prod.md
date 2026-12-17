# Cloudflare di Produksi — Latar Belakang, Setup, dan Runbook

Dokumen ini menjelaskan kenapa produksi Qurafy memakai Cloudflare, apa yang
dikerjakan CF (dan yang tidak), langkah setup lengkap, aturan firewall origin
yang dipakai, serta cara verifikasi dan rollback. Lingkup: **produksi saja**.
UAT (`api-uat.qurafy.site`) tidak memakai Cloudflare.

---

## 1. Latar belakang

Produksi Qurafy berjalan di satu VPS dengan Docker Compose:

| Service | Port publik | Catatan |
|---|---|---|
| `nginx` | 80, 443 | reverse proxy ke API |
| `api` | internal 5000 | Go API |
| `quran-sync` | internal 5000 | sinkronisasi konten |
| `postgres` | internal 5432 | data termasuk haid |
| `redis` | internal 6379 | cache/rate limit |

Audio Quran **tidak** dilayani server; aplikasi mengambil audio langsung dari
CDN Quran. Jadi trafik yang lewat CF hanya JSON API (auth, settings, haid,
khatam, dll) dan halaman web statis di Vercel.

Sebelum CF, IP publik VPS terbuka langsung ke internet:

- rawan DDoS/bot flood yang menghabiskan bandwidth dan membuat API down;
- scanner otomatis terus mencoba exploit;
- IP origin mudah diketahui dari DNS sehingga proteksi apa pun bisa di-bypass;
- TLS certbot harus diurus/renew sendiri;
- WAF/rate limit harus dibangun sendiri.

Cloudflare menempatkan lapisan **DNS + reverse proxy + edge network** di depan
origin. DNS record `api` diarahkan ke CF, lalu CF meneruskan request yang sudah
disaring ke VPS.

---

## 2. Apa yang CF kerjakan untuk Qurafy

Sudah aktif:

- **DNS + TLS edge** untuk `api.qurafy.site`; sertifikat publik diurus CF.
- **DDoS mitigation default** dan proteksi dasar edge.
- **Origin IP tersembunyi** — firewall VPS hanya menerima 80/443 dari IP CF.
- **SSL Full (strict)** dengan **Origin Certificate** dari CF di nginx.
- **Cache bypass** untuk `/api/*` dan `/healthz` — respons per user tidak
  pernah disimpan CF (`cf-cache-status: DYNAMIC`).
- **Analytics & Security Events** di dashboard.

Tidak tersedia di plan Free (butuh upgrade):

- **Managed Ruleset** WAF (Cloudflare Managed Ruleset/OWASP). Yang tersedia di
  Free adalah **5 Custom rules** dan **1 Rate limiting rule** buatan sendiri.

Tidak boleh diaktifkan tanpa persiapan:

- **Bot Fight Mode / Managed Challenge** untuk `/api/*` — aplikasi mobile
  (Dart/OkHttp) tidak bisa menyelesaikan challenge, request akan ditolak 403.

Tidak dicakup CF (tetap tanggung jawab VPS):

- hardening SSH, UFW, patching OS/Docker, secret, backup/restore, keamanan
  Postgres/Redis, monitoring disk/uptime.

---

## 3. Keputusan & nilai aktual

| Item | Nilai |
|---|---|
| Domain | `qurafy.site` (registrar Hostinger) |
| Record CF yang di-proxy | hanya `A api` → IP VPS prod |
| Nameserver CF | `vera.ns.cloudflare.com`, `viddy.ns.cloudflare.com` |
| Plan | Free |
| SSL mode | Full (strict) + Origin Certificate (15 tahun) |
| UAT | `api-uat` DNS only (tidak lewat CF) |

Inventory DNS yang harus ada di CF (14 record):

| Jenis | Nama | Konten | Proxy |
|---|---|---|---|
| A | `api` | IP VPS prod | **Proxied** |
| A | `api-uat` | IP VPS UAT | DNS only |
| A | `@` | Vercel | DNS only |
| CNAME | `www` | Vercel | DNS only |
| CNAME | `hostingermail-a._domainkey` | `hostingermail-a.dkim.mail.hostinger.com` | DNS only |
| CNAME | `hostingermail-b._domainkey` | `hostingermail-b.dkim.mail.hostinger.com` | DNS only |
| CNAME | `hostingermail-c._domainkey` | `hostingermail-c.dkim.mail.hostinger.com` | DNS only |
| CNAME | `autodiscover` | `autodiscover.mail.hostinger.com` | DNS only |
| CNAME | `autoconfig` | `autoconfig.mail.hostinger.com` | DNS only |
| MX | `@` | `mx1.hostinger.com` (5), `mx2.hostinger.com` (10) | DNS only |
| TXT | `@` | SPF Hostinger | DNS only |
| TXT | `@` | google-site-verification | DNS only |
| TXT | `_dmarc` | `v=DMARC1; p=none` | DNS only |

**Peringatan:** scan otomatis CF bisa mem-proxy record non-API (`@`, `www`,
CNAME mail/DKIM) dan bisa melewatkan record (mis. `api-uat`). Selalu cocokkan
dengan inventory registrar sebelum ganti nameserver. Record mail/DKIM yang
diproxy bisa merusak email; `@`/`www` yang diproxy saat origin Vercel belum siap
bisa merusak web.

---

## 4. Urutan setup dari nol

### 4.1 Persiapan registrar

1. Turunkan TTL record `api` ke 300 sebelum pindah NS (mempercepat propagasi
   dan rollback).
2. Catat semua record DNS yang ada.
3. Pastikan DNSSEC nonaktif sebelum ganti NS.

### 4.2 Add site di Cloudflare

1. Daftar di `dash.cloudflare.com` → **Add domain** → `qurafy.site` → plan Free.
2. Cocokkan record hasil scan dengan tabel bagian 3; tambahkan `api-uat` dan
   record lain yang terlewat.
3. Set proxy: hanya `api` yang **Proxied**; sisanya **DNS only**.
4. Ganti nameserver di registrar ke dua NS CF; hapus NS parking lama.
5. Tunggu status CF **Active**. Cek langsung ke registry:
   ```bash
   dig NS qurafy.site @a.gtld-servers.net +short
   dig +short api.qurafy.site        # harus IP Cloudflare (104.x/172.67.x)
   dig +short api-uat.qurafy.site    # harus tetap IP VPS UAT
   ```
   Jika resolver lokal masih mengembalikan IP lama, itu cache TTL lama:
   flush cache (`sudo dscacheutil -flushcache; sudo killall -HUP mDNSResponder`
   di macOS) atau tunggu TTL habis.

### 4.3 SSL Full (strict) + Origin Certificate

1. CF **SSL/TLS → Overview** → **Full (strict)** → Save.
2. CF **SSL/TLS → Origin Server → Create Certificate**:
   - hostname `qurafy.site` dan `*.qurafy.site`;
   - private key RSA 2048 (generate with Cloudflare), validity 15 tahun;
   - **simpan cert dan private key saat itu juga** (key hanya tampil sekali).
3. Di VPS, simpan cert/key sementara:
   ```bash
   sudo mkdir -p /etc/ssl/cloudflare && sudo chmod 700 /etc/ssl/cloudflare
   sudo nano /etc/ssl/cloudflare/origin.pem
   sudo nano /etc/ssl/cloudflare/origin.key
   sudo chmod 600 /etc/ssl/cloudflare/origin.pem /etc/ssl/cloudflare/origin.key
   ```
   Verifikasi:
   ```bash
   sudo openssl x509 -in /etc/ssl/cloudflare/origin.pem -noout -subject -issuer -dates
   sudo openssl pkey -in /etc/ssl/cloudflare/origin.key -noout
   ```

### 4.4 Pasang cert di nginx (tanpa rebuild container)

Di prod, nginx container me-mount:
- `/etc/letsencrypt -> /etc/letsencrypt`
- `/opt/qurafy/certbot/www -> /var/www/certbot`
- `/opt/qurafy/nginx/default.conf -> /etc/nginx/conf.d/default.conf`

`/etc/ssl/cloudflare` **tidak** ter-mount, jadi letakkan file di bawah
`/etc/letsencrypt/cloudflare` agar terbaca container:

```bash
sudo mkdir -p /etc/letsencrypt/cloudflare
sudo cp /etc/ssl/cloudflare/origin.pem /etc/letsencrypt/cloudflare/origin.pem
sudo cp /etc/ssl/cloudflare/origin.key /etc/letsencrypt/cloudflare/origin.key
sudo chmod 644 /etc/letsencrypt/cloudflare/origin.pem
sudo chmod 600 /etc/letsencrypt/cloudflare/origin.key
```

Edit `default.conf` **in-place** (jangan `sed -i`; file di-mount sebagai file
tunggal sehingga penggantian inode membuat container tetap membaca isi lama):

```bash
sudo cp /opt/qurafy/nginx/default.conf /opt/qurafy/nginx/default.conf.bak.$(date +%F-%H%M)
sudo python3 - <<'EOF'
p = '/opt/qurafy/nginx/default.conf'
s = open(p).read()
s = s.replace('/etc/letsencrypt/live/api.qurafy.site/fullchain.pem',
              '/etc/letsencrypt/cloudflare/origin.pem')
s = s.replace('/etc/letsencrypt/live/api.qurafy.site/privkey.pem',
              '/etc/letsencrypt/cloudflare/origin.key')
open(p, 'w').write(s)
EOF
NGINX=$(docker ps -q --filter name=nginx | head -1)
docker exec "$NGINX" nginx -t && docker exec "$NGINX" nginx -s reload
curl -s https://api.qurafy.site/healthz
```

Catatan: jangan ganti cert origin sebelum CF **Active** / trafik sudah lewat
CF; selama masih direct, client membutuhkan certbot yang dipercaya publik.
Setelah stabil, certbot renewal lama tidak dipakai nginx (boleh dinonaktifkan
nanti).

### 4.5 Real IP nginx

Agar backend/log melihat IP user asli, bukan IP CF, tambahkan di bagian atas
`default.conf` (level http/include `conf.d`) semua range IP CF:

```nginx
set_real_ip_from 173.245.48.0/20;
# ... seluruh range v4 + v6 dari https://www.cloudflare.com/ips-v4 / ips-v6
real_ip_header CF-Connecting-IP;
```

Terapkan in-place + reload seperti 4.4. Verifikasi dengan `curl` dari laptop,
lalu cek log nginx menampilkan IP publik laptop (bukan `172.x`/IP CF).

### 4.6 Firewall origin (UFW + DOCKER-USER)

UFW prod awal: default deny incoming, allow 80/443/2222 Anywhere. Dua hal wajib:

1. **UFW**: tambahkan allow 80/443 hanya dari range IP CF, lalu hapus rule
   `80/tcp` & `443/tcp` dari `Anywhere` (v4 & v6). Biarkan 2222 tetap ada
   (disarankan nanti dibatasi ke IP admin/VPN). Postgres/Redis tidak bind ke
   host; hanya nginx yang publish 80/443 (`docker ps`).
2. **DOCKER-USER**: port yang di-publish Docker **tidak melewati INPUT/UFW**,
   melainkan chain `DOCKER-USER`. Rebuild dengan daftar IP CF:

```bash
curl -s https://www.cloudflare.com/ips-v4 | sudo tee /etc/cloudflare-ips-v4.txt >/dev/null
curl -s https://www.cloudflare.com/ips-v6 | sudo tee /etc/cloudflare-ips-v6.txt >/dev/null
```

> **Penting — arah trafik:** `DOCKER-USER` juga melihat trafik **keluar** dari
> container (forwarded dari bridge Docker ke internet). Karena itu allow/ DROP
> rules **wajib dibatasi `-i "$WAN"`** supaya hanya trafik masuk dari internet
> yang difilter. Tanpa `-i "$WAN"`, rule `DROP tcp dport 443` ikut memblokir
> koneksi keluar container (gejala: login 503 `INVALID_GOOGLE_TOKEN`, Google
> JWKS timeout 10 detik, push/Play API gagal).

Script `/usr/local/sbin/cf-origin-allowlist.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

WAN=$(ip -o -4 route show default | awk '{print $5; exit}')
[ -n "$WAN" ] || { echo "WAN interface not found" >&2; exit 1; }

iptables -F DOCKER-USER
iptables -A DOCKER-USER -m conntrack --ctstate ESTABLISHED,RELATED -j RETURN
for ip in $(cat /etc/cloudflare-ips-v4.txt); do
  iptables -A DOCKER-USER -i "$WAN" -s "$ip" -p tcp -m multiport --dports 80,443 -j RETURN
done
iptables -A DOCKER-USER -i "$WAN" -p tcp --dport 80 -j DROP
iptables -A DOCKER-USER -i "$WAN" -p tcp --dport 443 -j DROP
iptables -A DOCKER-USER -j RETURN

if ip6tables -S DOCKER-USER >/dev/null 2>&1; then
  ip6tables -F DOCKER-USER
  ip6tables -A DOCKER-USER -m conntrack --ctstate ESTABLISHED,RELATED -j RETURN
  for ip in $(cat /etc/cloudflare-ips-v6.txt); do
    ip6tables -A DOCKER-USER -i "$WAN" -s "$ip" -p tcp -m multiport --dports 80,443 -j RETURN
  done
  ip6tables -A DOCKER-USER -i "$WAN" -p tcp --dport 80 -j DROP
  ip6tables -A DOCKER-USER -i "$WAN" -p tcp --dport 443 -j DROP
  ip6tables -A DOCKER-USER -j RETURN
fi
```

Persist dengan systemd unit `cf-origin-allowlist.service` (`After=docker.service`,
`Requires=docker.service`, `Type=oneshot`, `ExecStart=/usr/local/sbin/cf-origin-allowlist.sh`,
`RemainAfterExit=yes`, `WantedBy=multi-user.target`). UFW tidak mengelola
`DOCKER-USER`; `iptables-persistent` rawan urutan karena Docker baru membuat
chain setelah boot.

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now cf-origin-allowlist.service
systemctl status cf-origin-allowlist.service --no-pager
```

Update daftar IP CF (jarang berubah): perbarui `/etc/cloudflare-ips-v4.txt` dan
`/etc/cloudflare-ips-v6.txt` lalu
`sudo systemctl restart cf-origin-allowlist.service`.

### 4.7 Cache bypass API

CF **Caching → Cache Rules → Create rule**:

- Name: `Bypass API`
- Expression:
  `(starts_with(http.request.uri.path, "/api/") or http.request.uri.path eq "/healthz")`
- Action: **Bypass cache**
- Deploy.

Verifikasi: `curl -sI https://api.qurafy.site/healthz` dan endpoint `/api/...`
harus `cf-cache-status: DYNAMIC` (bukan `HIT`).

### 4.8 WAF & bot pada plan Free

- **Managed Rules** membutuhkan upgrade plan → tidak dipakai.
- **5 Custom rules** dan **1 Rate limiting rule** tersedia, tetapi kosong secara
  sengaja saat rilis: rule generik tanpa data serangan berisiko menolak app
  mobile, dan rate limit per IP CF rentan false-positive di Indonesia (banyak
  user di belakang NAT operator).
- **Jangan aktifkan Bot Fight Mode / Managed Challenge** untuk `/api/*` tanpa
  skip rule; app mobile tidak bisa menyelesaikan challenge.
- Jika nanti perlu: buat custom rule **Skip** untuk
  `starts_with(http.request.uri.path, "/api/")` terhadap Bot Fight Mode/Security
  Level (jangan skip managed rules jika tersedia), dan/atau rate limit login
  dengan threshold longgar atau lebih baik rate limit per akun di backend.
- Pantau **Security → Events** untuk melihat rule yang kena.

### 4.9 Urutan deploy backend vs CF

App baru membutuhkan backend `v0.0.2` (`profileOnboardingCompleted`, Haid
Pause finish `planChoice`). Deploy backend prod dulu (atau paralel dengan setup
CF) sebelum rilis app:

```bash
git checkout release/0.0.2 && git pull     # HEAD 82426ab
git tag v0.0.2 && git push origin v0.0.2
# GitHub Actions → Deploy Production → tag v0.0.2 → approve
```

Verifikasi prod:

```bash
curl -s https://api.qurafy.site/healthz
cd /opt/qurafy && docker compose ps
docker compose logs --tail 50 api | grep -i -E "error|panic|fatal" || true
docker compose exec -T db sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "SELECT max(version_id) FROM goose_db_version"'
```

Target: healthz ok, container healthy, goose **67**, log bersih.

---

## 5. Verifikasi akhir

Dari laptop (bukan VPS):

```bash
dig +short api.qurafy.site                 # IP Cloudflare (104.x/172.67.x)
dig +short api-uat.qurafy.site             # tetap IP VPS UAT (DNS only)
curl -s https://api.qurafy.site/healthz    # {"status":"ok"}
curl -sI https://api.qurafy.site/healthz | grep -i -E 'server|cf-ray|cf-cache-status'
# server: cloudflare, ada cf-ray, cf-cache-status: DYNAMIC

# bypass langsung ke IP origin harus gagal/timeout
curl -m 5 -I http://<IP_PROD>/
curl -m 5 -k -I --resolve api.qurafy.site:443:<IP_PROD> https://api.qurafy.site/healthz
```

Dari VPS:

```bash
sudo iptables -S DOCKER-USER | head -12     # ada -i eth0 dan range CF
systemctl is-enabled cf-origin-allowlist.service && systemctl is-active cf-origin-allowlist.service
```

Smoke test aplikasi prod: login (Google/Firebase), onboarding profil, ganti
tema/ukuran font (PATCH settings), tracker haid (akun perempuan), tidak ada
request haid untuk akun pria, ganti akun, dan cek CF Analytics tidak ada
lonjakan 403/5xx.

---

## 6. Rollback cepat

- **Origin bermasalah / CF mengganggu API**: CF DNS → record `A api` → ubah ke
  **DNS only** (awan abu-abu). Setelah TTL habis, API kembali langsung ke VPS.
  Ingat: jika nginx sudah memakai Origin cert, direct client akan melihat cert
  Cloudflare Origin CA yang tidak dipercaya publik — rollback penuh juga
  kembalikan `default.conf` dari backup certbot lalu reload.
- **nginx gagal setelah edit config**:
  `sudo cp /opt/qurafy/nginx/default.conf.bak.<timestamp> /opt/qurafy/nginx/default.conf`
  lalu `nginx -t && nginx -s reload`.
- **DOCKER-USER salah**:
  `sudo iptables-restore < /tmp/iptables-before-cf.rules` atau jalankan ulang
  `sudo systemctl restart cf-origin-allowlist.service`.

---

## 7. Troubleshooting

| Gejala | Penyebab umum | Tindakan |
|---|---|---|
| `dig api` masih IP origin setelah CF Active | TTL lama 14400 masih cache, atau record belum Proxied | cek DNS CF oranye; `dig @vera.ns.cloudflare.com`; tunggu TTL/flush cache |
| `dig NS` masih `solar/lunar.dns-parking.com` | nameserver registrar belum tersimpan/terpropagasi | ubah di menu Nameservers Hostinger, cek `dig NS @a.gtld-servers.net` |
| Web/email mati setelah pindah NS | record `@`/`www`/mail/DKIM ke-proxy atau hilang | set DNS only + tambah record dari inventory |
| Error 526 / SSL | Full (strict) tapi cert origin tidak valid/tidak ke-mount | cek cert di `/etc/letsencrypt/cloudflare/`, `nginx -t`, reload |
| Login 503 `INVALID_GOOGLE_TOKEN` / timeout Google JWKS | rule DOCKER-USER memblokir outbound container (tanpa `-i "$WAN"`) | pasang ulang script dengan `-i "$WAN"`, restart service |
| App dapat 403 / challenge CF | Bot Fight Mode/Managed Challenge aktif untuk `/api/*` | matikan atau tambah skip rule `/api/*` |
| Log nginx berisi IP CF semua | real IP belum terpasang | tambah `set_real_ip_from` + `real_ip_header CF-Connecting-IP` |
| Respons user tercampur/aneh | cache rule salah | pastikan bypass `/api/*` dan request ber-Authorization/cookie |

---

## 8. Yang belum tercakup / tindak lanjut

- Daftar IP CF disimpan statis di `/etc/cloudflare-ips-*.txt`; belum ada
  auto-refresh berkala dari `cloudflare.com/ips-v4`.
- Managed WAF ruleset butuh plan berbayar; custom rules/rate limit belum dibuat
  menunggu data trafik nyata.
- Certbot renewal lama masih bisa berjalan tapi tidak dipakai nginx; bisa
  dinonaktifkan setelah masa observasi.
- SSH port 2222 masih `Anywhere` di UFW; disarankan dibatasi ke IP admin/VPN.
- Verifikasi persist DOCKER-USER setelah reboot pertama pasca-perubahan.

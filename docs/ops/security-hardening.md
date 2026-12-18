# Security Hardening — Manual Production & UAT Checklist

Dokumen ini mencatat perubahan keamanan backend yang butuh tindakan operator
(env, nginx, compose) di luar deploy image biasa. Jangan menempelkan secret asli
ke repo.

## 1. Env baru / nilai yang wajib diganti

| Env | Aturan baru | Catatan |
| --- | --- | --- |
| `APP_ENV` | `dev` hanya untuk lokal; UAT/produksi bukan `dev` | `APP_ENV=dev` satu-satunya bypass validasi secret lemah (mis. `.env.example` lokal). |
| `JWT_SECRET` | minimal 32 karakter acak, bukan placeholder/`ISI_*`/contoh | Buat `openssl rand -hex 32`. Rotasi membuat access token lama invalid; user refresh/re-login. Token access kini wajib issuer `qurafy` + audience `qurafy-api`. |
| `BASIC_AUTH_PASSWORD` | minimal 16 karakter acak, bukan placeholder/`ISI_*` | Buat `openssl rand -hex 24`; sinkronkan dengan client mobile/ops. |
| `TRUSTED_PROXIES` | CIDR dipisah koma; kosong = default `127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16` | Isi eksplisit subnet nginx di produksi bila berbeda; jangan masukkan IP publik. |
| `IAP_ALLOW_PAYLOAD_USER_ID` | harus `false`/kosong di non-dev | Fallback `userId` di payload webhook hanya aktif dengan `APP_ENV=dev` + flag ini `true`. |

`APP_ENV` UAT kini diteruskan dari `.env` compose UAT; pastikan `.env` UAT
memakai secret acak kuat (validasi startup akan menolak secret contoh/lemah).

## 2. Perubahan nginx yang perlu diterapkan manual ke produksi

Template `deploy/uat/nginx/default.conf` sudah diperbarui. Konfigurasi nginx
produksi tidak ada di repo (lihat `docs/ops/produksi.md`); terapkan perubahan
yang sama ke `/opt/qurafy/nginx/default.conf` di server produksi lalu
`nginx -t && nginx -s reload` (atau recreate container nginx):

- `upstream qurafy_api { server api:5000; keepalive 32; }` + `proxy_pass
  http://qurafy_api;` dan `proxy_http_version 1.1; proxy_set_header Connection "";`.
- `limit_req_zone $binary_remote_addr zone=api_rps:10m rate=30r/s;` dan
  `limit_req zone=api_rps burst=60 nodelay;` di `location /`.
- HSTS `Strict-Transport-Security "max-age=31536000; includeSubDomains"`.
- Cloudflare real IP: `set_real_ip_from` daftar range Cloudflare,
  `real_ip_header CF-Connecting-IP; real_ip_recursive on;`.
- Header ke backend: `CF-Connecting-IP`, `X-Real-IP`, `X-Forwarded-For` diisi
  dari `$remote_addr` (hasil realip / IP klien langsung), bukan nilai kiriman
  klien mentah.

## 3. Compose / Docker

- Image dipin ke tag pasti: `nginx:1.27.5-alpine`, `redis:7.4.6-alpine`,
  `postgres:18.7-alpine` (cek kompatibilitas sebelum deploy).
- `security_opt: no-new-privileges:true` di semua service; `cap_drop: ALL` di
  `api` dan `quran-sync` (keduanya non-root).
- Temuan Low #10 (publish Postgres `5432:5432` di UAT) sengaja di-skip sesuai
  keputusan CEO; port UAT dibiarkan terbuka untuk kebutuhan operasional UAT.
- Salin perubahan `deploy/prod/docker-compose.yaml` ke
  `/opt/qurafy/docker-compose.yaml` di server produksi sebelum deploy tag
  berikutnya; jangan menerapkan langsung ke server dari sesi ini.

## 4. Database & token

- Migrasi additive baru: `0068_refresh_token_family.sql` (`refresh_tokens.family_id`).
- Logout tanpa `refreshToken` mencabut semua refresh token milik user; logout
  dengan token hanya mencabut token itu (milik user yang sama).
- Reuse token yang sudah dicabut mencabut seluruh keluarga token dan menjawab
  `401 INVALID_REFRESH_TOKEN`; race rotasi juga `401`, bukan 500.
- Kode error baru IAP: `409 PURCHASE_ACCOUNT_MISMATCH` bila
  `obfuscatedExternalAccountId` (Play) / `appAccountToken` (Apple) tidak cocok
  dengan hash akun yang memverifikasi.
- **Koordinasi app iOS:** Play sudah mengirim `obfuscatedAccountId` 32 hex
  pertama SHA-256(userId). Apple `appAccountToken` wajib UUID; app iOS perlu
  mengirim `applicationUserName` dalam format UUID dari 32 hex yang sama
  (`8-4-4-4-12`). Backend menormalkan tanda hubung, jadi hash polos/UUID sama
  diterima. Selama app iOS belum mengirim `appAccountToken`, receipt Apple lama
  tanpa binding tetap diizinkan (guard ledger `PURCHASE_ALREADY_LINKED` tetap
  berlaku).

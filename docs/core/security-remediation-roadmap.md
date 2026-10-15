# Roadmap Perbaikan Kerentanan Keamanan — Qurafy Backend

**Status:** Roadmap eksekusi untuk menutup seluruh temuan di `docs/core/security-register.md`. Setiap temuan (`SEC-*`) yang tercatat di register **wajib** muncul di sini dengan fase, langkah, dan bukti verifikasi.

**Rujukan:** `docs/core/security-register.md` (detail & bukti tiap temuan — single source of truth), `docs/core/backend-requirements.md` (Clean Architecture & business rules), `docs/core/backend-roadmap.md` (urutan build fitur), `AGENTS.md` (aturan repo), `docs/core/api-contract.md` (kontrak API — ubah lebih dulu bila perbaikan mengubah error shape).

**Prinsip urutan:** perbaiki dulu yang **menghentikan eskalasi lintas-akun** (SEC-AC-1), lalu yang **memberi privilege penuh** (SEC-AC-2, SEC-SEC-1), lalu yang **melemahkan pertahanan auth** (SEC-RL-1, SEC-WHK-1), baru hardening & higiene (SEC-INF-1, SEC-AUTH-1, SEC-VAL-1).

---

## 1. Ringkasan Fase

| Fase | Tema | Temuan | Target | Gate keluar |
|---|---|---|---|---|
| **S0** | Verifikasi & baseline | semua | 1 hari | Temuan `Critical`/`High` dikonfirmasi PoC atau dinyatakan tidak-exploitable |
| **S1** | Hentikan akses lintas-akun | SEC-AC-1 | 2–3 hari | ✅ Test lintas-user hijau; tidak ada usecase menyentuh resource ber-owner tanpa `userID` |
| **S2** | Cabut jalur privilege escalation | SEC-AC-2, SEC-SEC-1 | 1–2 hari | Route grant di-disable/terlindungi; semua secret dirotasi |
| **S3** | Perkuat pertahanan auth | SEC-RL-1, SEC-WHK-1 | 2 hari | Rate limit fail-closed di endpoint sensitif; webhook tidak percaya `userId` mentah |
| **S4** | Hardening infra & higiene | SEC-INF-1, SEC-AUTH-1, SEC-VAL-1 | 1–2 hari | TLS DB/Redis sesuai kebutuhan; keputusan SEC-AUTH-1 tercatat |
| **S5** | Review lanjutan & cakupan | §4 register (belum diperiksa) | berkelanjutan | Dependency/secret scan bersih; adapter & usecase ter-review |

**Definition of Done lintas fase** (berlaku untuk setiap item):

1. Perubahan kode lolos `make fmt` dan test (`go test ./...`), termasuk test baru yang mereproduksi kerentanan.
2. Jika menyentuh business rule (`backend-requirements.md` §3) → test di `usecase/*_test.go` di PR yang sama (`AGENTS.md` §3).
3. Jika mengubah kontrak API → `docs/core/api-contract.md` diubah **lebih dulu** (`AGENTS.md` §5), lalu diikuti kode.
4. Status temuan di `security-register.md` diperbarui ke `In Progress`/`Fixed` **hanya setelah** bukti verifikasi ada.
5. Ringkas daftar file yang berubah di deskripsi PR (`AGENTS.md` §6).

---

## 2. Fase S0 — Verifikasi & Baseline

**Tujuan:** memastikan temuan nyata (bukan false positive) sebelum menghabiskan effort perbaikan, dan menyiapkan harness untuk regression.

- [ ] S0.1 — Siapkan instance lokal yang berjalan (`docker compose up`) + dua akun uji (A dan B) dengan plan khatam masing-masing.
- [ ] S0.2 — Tulis PoC IDOR `SEC-AC-1`: B mengakses `GET /tracker/khatam/plans/{idA}` dan `POST /tracker/khatam/schedules/{idA}/complete` dengan token B. Simpan sebagai skrip di `scripts/security/` (di luar produksi).
- [ ] S0.3 — Konfirmasi `SEC-RL-1`: matikan Redis, panggil endpoint auth berulang, amati tidak ada 429.
- [ ] S0.4 — Konfirmasi `SEC-SEC-1`: cek `git log --all -p -- .env .env.local .env.uat` dan scan history.
- [ ] S0.5 — Catat hasil di `security-register.md` §3 (ubah keyakinan/status bila perlu).

**Exit criteria:** setiap temuan `Critical`/`High` punya status eksploitabilitas yang terkonfirmasi; PoC `SEC-AC-1` tersimpan sebagai regression test.

---

## 3. Fase S1 — Hentikan Akses Lintas-Akun (`SEC-AC-1`) — ✅ SELESAI

Fase **paling berisiko dan paling luas dampaknya** — satu kelas bug menutup 13 endpoint. Dikerjakan dari dalam (usecase/query) ke luar (handler), bukan sebaliknya.

**Keputusan desain (S1.1–S1.2):**
- **Semantik resource bukan-milik-pemanggil = `404 Not Found`** (anti-probe), konsisten dengan pola yang sudah ada di `Overview`/`Pause`/`Resume` (`errPlanNotFound`). Tidak ada perubahan error shape kontrak → `api-contract.md` §10 tidak perlu diubah.
- Alih-alih mengubah signature `FindByID` (yang berdampak ke banyak mock/test), ditambahkan **lookup owner-scoped baru** di repository: `FindByIDForUser`. `FindByID` tetap ada untuk pemakaian internal (setelah ownership sudah terbukti).
- Helper ownership di usecase (`internal/khatam/usecase/helper.go`): `ownedPlan(ctx, planID, userID)` dan `ownedSchedule(ctx, scheduleID, userID)`, keduanya mengembalikan `errPlanNotFound`/`errScheduleNotFound` (404). `ownedActivePlan` (pause/resume) di-refactor memakai `ownedPlan`.

### 3.1 Ubah kontrak lebih dulu (jika perlu)

- [x] S1.1 — Semantik bukan-milik = **404** (anti-probe). Kontrak API tidak berubah (error shape sudah 404 di pola lama).
- [x] S1.2 — Helper ownership: `ownedPlan` / `ownedSchedule` di `usecase/helper.go`.

### 3.2 Layer repository / SQL

- [x] S1.3 — `db/queries/khatam.sql`: tambah varian owner-scoped:
  - `FindKhatamPlanByIDForUser` → `WHERE id = $1 AND user_id = $2`.
  - `FindKhatamScheduleByIDForUser` → `plan_schedules ps JOIN khatam_plans kp ON kp.id = ps.plan_id` + `WHERE ps.id = $1 AND kp.user_id = $2`.
  - Query by-id lain sudah owner-scoped sejak awal (`*ByUserID`), jadi tidak ada yang tertinggal.
- [x] S1.4 — `sqlc generate` dijalankan; `db/generated/khatam.sql.go` ter-commit.

### 3.3 Layer usecase

- [x] S1.5 — `UserID` ditambahkan ke signature/struct: `Detail(planID, userID)`, `Cancel(planID, userID)`, `Regenerate(planID, userID, targetDate, op)`, `Schedules(planID, userID, params, status)`, `GetSessionHistory(scheduleID, userID)`, `CreateSessionInput.UserID`, `CompleteScheduleInput.UserID`. `PauseInput`/`Resume` sudah menerima `UserID` sejak awal.
- [x] S1.6 — Helper ownership dipanggil di awal setiap method; not-found bila bukan milik pemanggil.
- [x] S1.7 — `CompleteSchedule`/`CreateSession` memakai `userID` pemanggil lewat `ownedSchedule` (validasi kepemilikan via join), bukan sekadar mengambil `plan.UserID`.

### 3.4 Layer handler & routing

- [x] S1.8 — `internal/khatam/handler/handler.go`: `appmiddleware.UserID(r.Context())` diambil di `Detail`, `Schedules`, `Sessions`, `CreateSession`, `Complete`, `Regenerate`, `Cancel`; bila kosong → 401.
- [x] S1.9 — `internal/quran/handler/handler.go` `VersesBySchedule` + `internal/quran/usecase/schedule_verses.go`: `userID` diteruskan; `quran/usecase.ScheduleReader` mendapat `FindScheduleForUser`, diimplementasikan adapter `internal/adapter/quran.go` lewat `FindByIDForUser`.
- [x] S1.10 — `Overview` (pola acuan), `Archive`, `ArchiveShareSummary`, `Pause`, `Resume` diverifikasi: semuanya memakai `userID` untuk cek kepemilikan.

### 3.5 Test

- [x] S1.11 — Test usecase lintas-user di `internal/khatam/usecase/ownership_test.go`: `Detail`, `Cancel`, `Regenerate`, `Schedules`, `CompleteSchedule`, `CreateSession`, `GetSessionHistory` → B mengakses milik A = not-found (404). Plus test positif pemilik.
- [x] S1.12 — Test negatif: id/`userID` kosong → not-found; id tidak ada → not-found (bukan 500).

**Exit criteria:** ✅ seluruh test `ownership_test.go` hijau; tidak ada method usecase Khatam/Quran yang menyentuh resource ber-owner tanpa `userID`. **Sisa:** PoC dua-akun live (S0.2) masih opsional (butuh instance berjalan).

**File yang berubah:** `db/queries/khatam.sql`, `db/generated/khatam.sql.go`, `internal/khatam/repository/{contracts,plan_repository,schedule_repository}.go`, `internal/khatam/usecase/{helper,plan,schedule,session,regenerate,pause}.go`, `internal/khatam/handler/handler.go`, `internal/quran/usecase/{service,schedule_verses}.go`, `internal/quran/handler/handler.go`, `internal/adapter/quran.go`, `internal/middleware/auth.go` (helper `WithPrincipal` untuk test), dan test terkait.

---

## 4. Fase S2 — Cabut Jalur Privilege Escalation

### 4.1 `SEC-AC-2` — Route grant Pro

- [x] S2.1 — Putuskan nasib route `/admin/subscriptions/grant`: **disable di produksi** (paling cepat) atau lindungi dengan auth operator sesungguhnya + allowlist IP + audit log.
- [x] S2.2 — Hapus pendaftaran route dari `internal/httpserver/router.go`; handler `GrantPro` dan struct `grantRequest` dihapus dari `internal/subscription/handler/handler.go` (serta test-nya). Usecase `GrantPro` tetap ada untuk tooling internal. Tidak ada perubahan `api-contract.md` karena route ini tidak pernah masuk kontrak publik.
- [x] S2.3 — Route sudah tidak ada, sehingga tidak lagi memakai kredensial `BASIC_AUTH_*`.

### 4.2 `SEC-SEC-1` — Rotasi & higiene secret

- [ ] S2.4 — Rotasi `JWT_SECRET` (secret acak ≥32 byte, per environment). Catatan: rotasi JWT secret meng-invalidate semua access token yang beredar — koordinasikan dengan tim mobile.
- [ ] S2.5 — Rotasi `BASIC_AUTH_PASSWORD`; sinkronkan dengan client (mobile) sebelum deploy.
- [ ] S2.6 — Rotasi `QURAN_CLIENT_SECRET` dan `PLAY_STORE_WEBHOOK_SECRET`/`APP_STORE_WEBHOOK_SECRET` bila sudah diset.
- [ ] S2.7 — Pindahkan secret dari file `.env` disk ke secret manager / CI secret; pastikan `.env.example` tidak memuat nilai nyata.
- [ ] S2.8 — Verifikasi `.dockerignore` meng-exclude `.env*` dan `secrets/` (kaitkan dengan SEC-INF-1).
- [ ] S2.9 — Jalankan secret scanning atas seluruh git history; catat hasil.

**Exit criteria:** tidak ada secret lemah/default yang aktif; route grant tidak dapat dipanggil dengan kredensial client/`/api/v1` biasa; hasil rotasi tercatat di register.

---

## 5. Fase S3 — Perkuat Pertahanan Auth

### 5.1 `SEC-RL-1` — Rate limit fail-closed

- [x] S3.1 — Ubah kebijakan `internal/middleware/ratelimit.go`: endpoint auth + mutasi → fail-closed saat Redis error (atau fallback limiter in-memory).
- [x] S3.2 — Fallback implementasi: `memoryLimiter` (`sync.Mutex`, window reset per bucket) di `internal/middleware/ratelimit.go`.
- [x] S3.3 — Tambah test: Redis error pada endpoint auth → request tetap dibatasi/ditolak (`TestRateLimit_RedisError_FallsBackToMemory`).
- [ ] S3.4 — Backlog S4: pasang `RealIP` aman di `internal/httpserver/router.go` agar `r.RemoteAddr` benar di belakang reverse proxy.

### 5.2 `SEC-WHK-1` — Webhook tidak percaya `userId` mentah

- [x] S3.4 — **Fixed:** verifikasi IAP nyata diterapkan — Google Play Developer API (`iap/play.go`) dan Apple App Store Server API (`iap/apple.go`), plus endpoint `POST /api/v1/subscriptions/verify` untuk merekam pemetaan saat pembelian.
- [x] S3.5 — Dokumentasikan status "Fixed" di `security-register.md` beserta bukti perbaikan.
- [x] S3.6 — Mapping `providerSubId → internal userId` dicatat saat pembelian (`subscriptions.provider_sub_id` / `original_transaction_id` + tabel `iap_verifications`); webhook me-resolve `userId` dari ledger lewat `resolveWebhookUser`, bukan dari payload.
- [x] S3.7 — Log tidak memuat signature/body (dipertahankan); `iap_verifications` menyimpan `request_hash`, bukan token mentah.

**Exit criteria:** rate limit tidak dapat dilumpuhkan dengan menjatuhkan Redis; webhook tidak dapat menetapkan entitlement ke `userId` arbitrer dari body (tercapai saat IAP selesai).

---

## 6. Fase S4 — Hardening Infra & Higiene

### 6.1 `SEC-INF-1`

- [ ] S4.1 — Tentukan kebijakan `sslmode` per environment; untuk jalur tak tepercaya → `verify-full`. Dokumentasikan di `docs/ops/`.
- [ ] S4.2 — Aktifkan Redis auth (+TLS bila dapat dijangkau di luar jaringan internal).
- [ ] S4.3 — Audit `.dockerignore` dan build context.

### 6.2 `SEC-AUTH-1`

- [ ] S4.4 — Ambil keputusan trade-off fail-closed blacklist (tetap fail-closed vs cache lokal/circuit breaker vs degradasi read-only) dan **catat keputusannya** di `security-register.md` SEC-AUTH-1.
- [ ] S4.5 — Bila diubah: implementasi + test bahwa gangguan Redis tidak mematikan seluruh API secara tak terkendali.

### 6.3 `SEC-VAL-1`

- [ ] S4.6 — `internal/analytics/handler/handler.go` + `internal/savedverse/handler/handler.go`: tolak input malformed dengan `400 INVALID_REQUEST` atau clamp eksplisit ke rentang valid.
- [ ] S4.7 — Test: query param non-numerik → 400, bukan default 0 diam-diam.

**Exit criteria:** keputusan tiap item tercatat; koneksi DB/Redis sesuai kebijakan; tidak ada input malformed yang lolos diam-diam.

---

## 7. Fase S5 — Review Lanjutan & Perluasan Cakupan

- [ ] S5.1 — Review `internal/adapter/*` (bridge antar domain) untuk cek ownership/otentikasi.
- [ ] S5.2 — Full-body review `internal/notification/usecase/*` dan `internal/reminder/usecase/*` (baru dicek handler-level).
- [ ] S5.3 — Jalankan `govulncheck ./...` dan `go list -m -u all`; catat CVE dependency.
- [ ] S5.4 — (Opsional, bila ingin exploit-validated) jalankan Strix dengan scope per domain untuk memverifikasi ulang, mis.:
  ```bash
  strix -n -t ./internal/khatam --max-budget 15 \
    --instruction "Multi-user app; user id dari JWT via middleware.UserID(ctx). Cek setiap route /tracker/khatam/plans/{id} dan /schedules/{id}: apakah id diverifikasi milik user login. Lacak handler→usecase→db/queries/khatam.sql."
  ```
- [ ] S5.5 — Jadikan review keamanan bagian dari DoD fitur baru (tambahkan ke `AGENTS.md` §6 bila disetujui).

---

## 8. Regression & Bukti Verifikasi

Simpan **semua** PoC dan test negatif sebagai regression agar tidak kembali. Untuk setiap temuan, bukti minimum:

| Temuan | Bukti verifikasi |
|---|---|
| SEC-AC-1 | Test usecase lintas-user (B→A = not-found) + PoC dua-akun gagal |
| SEC-AC-2 | Route tidak dapat dipanggil dengan kredensial client biasa; log keputusan |
| SEC-SEC-1 | Bukti rotasi (tanggal, siapa) + hasil secret scan history |
| SEC-RL-1 | Test Redis-error pada endpoint auth → dibatasi/ditolak |
| SEC-WHK-1 | Test: payload bertanda tangan ke `userId` arbitrer → ditolak/dipetakan, bukan diterapkan |
| SEC-INF-1 | Konfigurasi environment + audit `.dockerignore` |
| SEC-AUTH-1 | Keputusan tercatat + (bila diubah) test degradasi |
| SEC-VAL-1 | Test query param malformed → 400 |

**Tempat bukti:** test di `usecase/*_test.go` (in-repo, jalan di CI) untuk yang bisa diotomatiskan; skrip PoC di `scripts/security/` untuk yang manual. Semua hasil dicatat singkat di `security-register.md` §3 (status) dan §5 (riwayat).

---

## 9. Urutan Eksekusi yang Disarankan (ringkas)

```
S0  verifikasi & PoC                 (blocker untuk sisanya)
 └─ S1  SEC-AC-1  ← paling luas, kerjakan lebih dulu     [Critical]
     └─ S2  SEC-AC-2 + SEC-SEC-1  ← cabut privilege penuh [High]
         └─ S3  SEC-RL-1 + SEC-WHK-1  ← pertahanan auth   [High]
             └─ S4  SEC-INF-1, SEC-AUTH-1, SEC-VAL-1      [Medium/Low]
                 └─ S5  review lanjutan & dependency scan [berkelanjutan]
```

Item `Critical`/`High` (`SEC-AC-1`, `SEC-AC-2`, `SEC-SEC-1`, `SEC-RL-1`, `SEC-WHK-1`) harus selesai sebelum rilis produksi berikutnya. Item `Medium`/`Low` boleh menyusul tetapi tetap terlacak di register.

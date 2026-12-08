# Register Kerentanan Keamanan — Qurafy Backend

**Status:** **Satu-satunya sumber kebenaran (single source of truth) untuk kerentanan keamanan Qurafy backend.** Setiap temuan ditulis **lengkap satu kali** di dokumen ini dan diberi ID. Dokumen lain hanya menyebut **ID** dan merujuk ke sini — tidak menyalin ulang teks temuan.

**Rujukan:** `docs/core/backend-requirements.md` (aturan teknis & Clean Architecture), `docs/core/security-remediation-roadmap.md` (urutan pengerjaan perbaikan), `AGENTS.md` (aturan repo, §5 larangan tanpa konfirmasi).

**Aturan pemeliharaan:**

1. Setiap temuan baru diberi ID `SEC-<n>` yang **tidak pernah didaur ulang**. Temuan yang sudah diperbaiki diberi status `Fixed`, bukan dihapus, agar rujukan lama tetap jelas.
2. Status hanya boleh diubah setelah ada **bukti verifikasi** (test yang gagal sebelum fix dan lolos sesudahnya, atau PoC exploit yang tidak lagi berhasil).
3. Setiap perbaikan kerentanan yang menyentuh business rule (§3 `backend-requirements.md`) **wajib** disertai test di `usecase/*_test.go` pada PR yang sama.
4. Perubahan kontrak API akibat perbaikan (mis. error 404 vs 403 baru) **wajib** mengubah `docs/core/api-contract.md` lebih dulu — Flutter sudah dibangun terhadap kontrak itu (`AGENTS.md` §5).

---

## 1. Cara Membaca Register Ini

- **ID** memakai prefix domain kerentanan: `SEC-AC` (access control), `SEC-AUTH` (autentikasi/sesi), `SEC-WHK` (webhook), `SEC-RL` (rate limit), `SEC-SEC` (manajemen secret), `SEC-INF` (infrastruktur/transport), `SEC-VAL` (validasi input).
- **Severity** memakai skala CVSS-like: `Critical`, `High`, `Medium`, `Low`.
- **Status:** `Open` · `In Progress` · `Fixed` · `Accepted Risk` (dengan alasan tertulis) · `Won't Fix` (dengan alasan tertulis).
- **Keyakinan** menyatakan seberapa kuat bukti: `Tinggi` (jalur data terlacak end-to-end handler → SQL), `Sedang` (indikasi kuat, butuh konfirmasi runtime), `Rendah` (perlu verifikasi lanjutan).

### 1.1 Metode review & keterbatasan

Register ini awalnya disusun dari **white-box static review** (baca source → bangun model route → sink → authorization check). **Tidak ada temuan yang sudah diverifikasi sebagai PoC live** pada saat penyusunan: tool exploit-validated (Strix) belum tersedia di environment, dan belum ada instance yang berjalan untuk diuji.

> **Konsekuensi:** anggap semua temuan sebagai *belum dikonfirmasi secara runtime* sampai langkah verifikasi di `docs/core/security-remediation-roadmap.md` §5 dijalankan. Temuan dengan keyakinan `Tinggi` tetap harus di-*treat* sebagai nyata karena jalur datanya sudah terlacak ke query SQL.

### 1.2 Cakupan yang belum diperiksa

Kode berikut **belum** masuk review dan tidak boleh diasumsikan bersih:

- `internal/adapter/*` (bridge antar domain).
- `cmd/*` (migrate, seed_quran) — di luar jalur request.
- Full-body review `internal/notification/usecase/*` dan `internal/reminder/usecase/*` (baru dicek handler-level: sudah scope `userID`).
- Dependency/CVE scan (`go list -m -u`, `govulncheck`) — belum dijalankan.
- Secret scanning atas seluruh git history.

---

## 2. Ringkasan Temuan

| ID | Temuan | Severity | Status | Keyakinan |
|---|---|---|---|---|
| **SEC-AC-1** | Broken Access Control (IDOR) di seluruh domain Khatam & endpoint Quran versi-by-schedule | **Critical** | Fixed | Tinggi |
| **SEC-WHK-1** | Webhook langganan mempercayai `userId` dari body yang ditandatangani → mint Pro ke user arbitrer | **High** | Open | Tinggi |
| **SEC-RL-1** | Rate limiter **fail-open** saat Redis error, di endpoint auth & mutasi | **High** | Fixed | Tinggi |
| **SEC-AC-2** | `/admin/subscriptions/grant` hanya dijaga Basic Auth statis (tanpa identitas operator / RBAC / allowlist) | **High** | Fixed | Tinggi |
| **SEC-SEC-1** | Secret lemah & berulang di `.env.local`/`.env.uat` + Firebase SA di disk | **High** | Open | Sedang |
| **SEC-INF-1** | `sslmode=disable` di semua koneksi DB + Redis tanpa auth/TLS | **Medium** | Open | Tinggi |
| **SEC-AUTH-1** | Blacklist token: Redis error → fail-closed → seluruh API terautentikasi bisa Down (DoS) | **Medium** | Open | Sedang |
| **SEC-VAL-1** | Query param numerik di beberapa handler mengabaikan error parse (`strconv.Atoi`) | **Low** | Open | Tinggi |
| **SEC-RL-2** | Route `/khatam/groups/*` tanpa rate limit; kode undangan 6 karakter (30 bit) → brute-force `/join` | **Medium** | Fixed | Tinggi |

**Skor prioritas perbaikan (urutan di roadmap):** `SEC-AC-1` → `SEC-AC-2` + `SEC-SEC-1` → `SEC-RL-1` → `SEC-WHK-1` → `SEC-INF-1` → `SEC-AUTH-1` → `SEC-VAL-1` → `SEC-RL-2`.

---

## 3. Detail Temuan

### SEC-AC-1 — Broken Access Control (IDOR) di domain Khatam & Quran {#sec-ac-1}

| Field | Nilai |
|---|---|
| **Severity** | **Critical** |
| **Status** | **Fixed** (lihat *Resolusi*) |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A01:2021 — Broken Access Control |
| **Pemilik** | Backend Khatam domain |

**Deskripsi.**
Endpoint Khatam yang menerima path param `{id}` (plan id atau schedule id) tidak pernah memverifikasi kepemilikan resource terhadap user yang terautentikasi. Handler tidak mengirim `userID` ke usecase, usecase tidak menerimanya, dan query SQL memfilter hanya `id` — bukan `user_id`. Akibatnya setiap user yang login dapat membaca **dan memodifikasi** data user lain dengan menebak/mengetahui UUID.

**Bukti — handler tidak mengirim `userID`:**

`internal/khatam/handler/handler.go`:

| Handler | Pemanggilan | Masalah |
|---|---|---|
| `Detail` | `h.khatam.Detail(r.Context(), planID)` | tanpa `userID` |
| `Schedules` | `h.khatam.Schedules(r.Context(), planID, params, status)` | tanpa `userID` |
| `Sessions` | `h.khatam.GetSessionHistory(r.Context(), scheduleID)` | tanpa `userID` |
| `CreateSession` | `input CreateSessionInput{...}` | struct tanpa field `UserID` |
| `Complete` | `input CompleteScheduleInput{...}` | struct tanpa field `UserID` |
| `Regenerate` | `h.khatam.Regenerate(r.Context(), planID, ...)` | tanpa `userID` |
| `Cancel` | `h.khatam.Cancel(r.Context(), planID)` | tanpa `userID` |

**Bukti — usecase tidak menerima `userID`:**

- `internal/khatam/usecase/plan.go`: `Detail(ctx, planID)`, `Cancel(ctx, planID)`
- `internal/khatam/usecase/schedule.go`: `Schedules(ctx, planID, ...)`, `CompleteSchedule(ctx, input)`
- `internal/khatam/usecase/session.go`: `CreateSession(ctx, input)`, `GetSessionHistory(ctx, scheduleID)`
- `internal/quran/usecase/schedule_verses.go`: `VersesBySchedule(ctx, scheduleID, audioRecitationID)`

**Bukti — query SQL hanya filter `id`:**

`db/queries/khatam.sql`:

```sql
-- name: FindKhatamPlanByID :one
SELECT ... FROM khatam_plans WHERE id = $1 LIMIT 1;          -- ⚠️ tidak ada AND user_id

-- name: FindKhatamScheduleByID :one
SELECT ... FROM plan_schedules WHERE id = $1 LIMIT 1;        -- ⚠️ tidak ada join ke owner
```

**Endpoint terdampak** (semua butuh JWT valid, jadi attacker cukup punya akun biasa):

| Method | Route | Dampak |
|---|---|---|
| GET | `/tracker/khatam/plans/{id}` | Baca detail plan korban |
| GET | `/tracker/khatam/plans/{id}/schedules` | Baca jadwal korban |
| GET | `/tracker/khatam/plans/{id}/overview` | (sudah kirim userID — verifikasi terpisah) |
| GET | `/tracker/khatam/plans/{id}/archive` | Baca arsip korban |
| GET | `/tracker/khatam/plans/{id}/archive/share` | Baca ringkasan share korban |
| GET | `/tracker/khatam/schedules/{id}/sessions` | Baca riwayat + refleksi (`encryptedContent`) korban |
| GET | `/quran/schedules/{id}/verses` | Baca ayat untuk jadwal korban |
| POST | `/tracker/khatam/schedules/{id}/sessions` | Tulis sesi + analytics rollup atas nama korban |
| POST | `/tracker/khatam/schedules/{id}/complete` | Selesaikan jadwal korban; bisa tandai plan `completed` |
| POST | `/tracker/khatam/plans/{id}/regenerate` | Ubah jadwal korban |
| POST | `/tracker/khatam/plans/{id}/cancel` | Batalkan plan korban |
| POST | `/tracker/khatam/plans/{id}/pause` | Jeda plan korban |
| POST | `/tracker/khatam/plans/{id}/resume` | Resume plan korban |

**Bukti dampak memodifikasi (bukan sekadar read).** `CompleteSchedule` menulis analytics rollup memakai `plan.UserID` — yaitu **user id korban** (`internal/khatam/usecase/schedule.go`):

```go
ktx.RecordSessionRollup(ctx, plan.UserID, activityDate, input.DurationSeconds, ...) // plan.UserID = korban
ktx.RecordTargetMet(ctx, plan.UserID, activityDate)
ktx.CompletePlanWithStats(ctx, schedule.PlanID, plan.UserID, ...)
```

Attacker yang memanggil `POST /tracker/khatam/schedules/{id}/complete` dengan `{id}` milik korban akan menulis data ke akun korban dan dapat memicu notifikasi "khatam selesai" atas nama korban.

**Root cause.** Tidak ada satu titik enforcement. Domain lain (notifikasi, reminder, settings, analytics, savedverse) **sudah benar** — semuanya scope query dengan `userID` dari konteks. Pola itulah yang belum diterapkan di Khatam/Quran.

**Perbaikan (root cause, bukan per-route).**

1. Setiap method usecase yang menyentuh resource ber-owner **wajib** menerima `userID` sebagai parameter; dan repository query **wajib** menambah filter `AND user_id = $n` (defense-in-depth dua layer).
2. Untuk schedule, filter lewat join ke pemilik plan:
   ```sql
   SELECT ps.* FROM plan_schedules ps
   JOIN khatam_plans kp ON kp.id = ps.plan_id
   WHERE ps.id = $1 AND kp.user_id = $2;
   ```
3. Sentralkan helper `requirePlanOwnership(ctx, userID, planID)` / `requireScheduleOwnership(ctx, userID, scheduleID)` di usecase, dipakai semua entry point.
4. Resource yang tidak ditemukan **atau** bukan milik pemanggil → kembalikan `404` (jangan `403`) agar tidak bisa dipakai mem-*probe* keberadaan id korban. **Perubahan kontrak ini wajib masuk `api-contract.md` lebih dulu.**
5. Tambah test `usecase/*_test.go`: user B mengakses resource user A → expect not-found.

**Verifikasi.** Test unit (mock repo) + PoC manual dua akun (lihat roadmap §5). Setelah fix, PoC harus gagal.

**Resolusi — Fase S1 (✅ selesai).** Perbaikan diterapkan di dua layer (repository + usecase), bukan per-route:

1. **SQL (`db/queries/khatam.sql`)** — tambah varian owner-scoped `FindKhatamPlanByIDForUser` (`WHERE id = $1 AND user_id = $2`) dan `FindKhatamScheduleByIDForUser` (join `plan_schedules ps JOIN khatam_plans kp ON kp.id = ps.plan_id` + `AND kp.user_id = $2`). `sqlc generate` dijalankan.
2. **Repository** — `PlanRepository.FindByIDForUser(ctx, id, userID)` dan `ScheduleRepository.FindByIDForUser(ctx, id, userID)` (not-found bila tidak ada / bukan milik pemanggil). `FindByID` lama tetap ada hanya untuk pemakaian internal setelah ownership terbukti.
3. **Usecase** — helper `ownedPlan(ctx, planID, userID)` / `ownedSchedule(ctx, scheduleID, userID)` di `usecase/helper.go`, mengembalikan `errPlanNotFound`/`errScheduleNotFound` (**404**). Dipakai di `Detail`, `Cancel`, `Regenerate`, `Schedules`, `CompleteSchedule`, `CreateSession`, `GetSessionHistory`; `ownedActivePlan` (pause/resume) di-refactor memakainya; `quran` `VersesBySchedule` memakai `FindScheduleForUser` via adapter.
4. **Handler** — `Detail`, `Schedules`, `Sessions`, `CreateSession`, `Complete`, `Regenerate`, `Cancel`, dan quran `VersesBySchedule` mengambil `appmiddleware.UserID(r.Context())` dan meneruskannya (401 bila kosong). Semua route sudah di belakang JWT middleware.
5. **Semantik resource bukan-milik = 404** (anti-probe). Error shape tidak berubah → `api-contract.md` tidak perlu diubah.

**Bukti verifikasi (in-repo, CI):** `internal/khatam/usecase/ownership_test.go` — untuk `Detail`, `Cancel`, `Regenerate`, `Schedules`, `CompleteSchedule`, `CreateSession`, `GetSessionHistory`: B mengakses resource A → `KHATAM_PLAN_NOT_FOUND`/`KHATAM_SCHEDULE_NOT_FOUND` dengan HTTP 404; plus test positif pemilik dan test id/`userID` kosong. `go test ./...` hijau.

**Sisa (opsional):** PoC IDOR dua-akun live (roadmap S0.2) belum dijalankan karena butuh instance berjalan; regression in-repo sudah menutup jalur yang sama.

---

### SEC-WHK-1 — Webhook langganan mempercayai `userId` dari payload {#sec-whk-1}

| Field | Nilai |
|---|---|
| **Severity** | **High** |
| **Status** | **Fixed** |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A01/A04 — Broken Access Control / Insecure Design |
| **Pemilik** | Subscription domain |

**Deskripsi.** `ProcessWebhookEvent` mengambil `userId` dari body webhook dan langsung meng-upsert subscription untuk user tersebut. Verifikasi HMAC **secara kripto benar**, tetapi memindahkan seluruh kepercayaan ke pemegang shared-secret: siapa pun yang tahu secret dapat memalsukan payload dan memberi Pro ke user ID arbitrer.

**Bukti (sebelum perbaikan).** `internal/subscription/usecase/service.go` mengambil `userId` dari payload.

**Perbaikan (selesai).**

1. Verifikasi store nyata menggantikan HMAC: `internal/subscription/iap/play.go` (Google Play Developer API `purchases.subscriptionsv2.get` + acknowledge) dan `internal/subscription/iap/apple.go` (App Store Server API + JWS).
2. Endpoint klien → server untuk merekam pemetaan: `POST /api/v1/subscriptions/verify` (`VerifyPurchase`) menulis baris `subscriptions` dan `iap_verifications` dalam satu transaksi, dengan identitas diambil dari sesi login (bukan payload).
3. Webhook **tidak lagi** menurunkan `userId` dari payload: `resolveWebhookUser` mencari baris langganan lewat `providerSubId` (Play purchase token) atau `originalTransactionId` (Apple/perpanjangan Play). Payload `userId` hanya dipakai sebagai jalan terakhir untuk grant dev.
4. Verifier webhook asli: OIDC Google untuk Pub/Sub push Play (`PLAY_PUBSUB_AUDIENCE` + email `PLAY_PUBSUB_SERVICE_ACCOUNT`) dan rantai sertifikat JWS Apple (`APPLE_ROOT_CA_PEM`). Guard HMAC interim hanya hidup saat `IAP_ALLOW_HMAC=true`, dan **ditolak saat start pada build produksi** (`validateNoHMACInProduction`).
5. Token/signature tetap tidak pernah masuk log; `iap_verifications` menyimpan `request_hash`, bukan token mentah.

**Sisa (opsional).** Rotasi secret webhook setelah go-live, dan pembatasan endpoint webhook ke IP/provider dikenal bila memungkinkan.

---

### SEC-RL-1 — Rate limiter fail-open saat Redis error {#sec-rl-1}

| Field | Nilai |
|---|---|
| **Severity** | **High** |
| **Status** | **Fixed** |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A04 — Insecure Design / A07 — Auth Failures |
| **Pemilik** | Middleware |

**Deskripsi.** `RateLimit` meloloskan request tanpa limit saat `store.Incr` error. Saat Redis down/di-flood, seluruh rate limit hilang — termasuk pada `/auth/google`, `/auth/refresh`, dan endpoint mutasi.

**Bukti.** `internal/middleware/ratelimit.go`:

```go
count, err := store.Incr(r.Context(), key, window)
if err != nil {
    // On Redis error, fail open to avoid blocking legitimate users
    next.ServeHTTP(w, r)   // ⚠️ error → lolos tanpa limit
    return
}
```

**Catatan tambahan.** Identifier anonim memakai `r.RemoteAddr`. Tanpa middleware `RealIP`/penanganan `X-Forwarded-For`, di belakang reverse proxy semua user bisa berbagi satu IP → limit tidak efektif atau mudah tersaturasi. Router (`internal/httpserver/router.go`) tidak memasang `RealIP`.

**Perbaikan.**

1. Endpoint sensitif (auth + mutasi) → **fail-closed**, atau fallback ke limiter in-memory saat Redis error.
2. Tambahkan test: Redis error pada endpoint auth → request tetap dibatasi/ditolak sesuai kebijakan.

**Resolusi — Fase S3 (✅ selesai).** `RateLimit` sekarang memiliki in-memory fallback (`memoryLimiter`) yang aktif saat Redis error. `Store.Incr` error → fallback increment → jika melebihi limit, tetap 429. Fallback ini terbatas per proses, tetapi menjaga rate limiter tetap fail-closed. Test `TestRateLimit_RedisError_FallsBackToMemory` ditambahkan.

**Sisa risiko (diterima / dipindahkan ke backlog).** Masalah `r.RemoteAddr` di belakang reverse proxy belum diperbaiki karena memerlukan setup `RealIP` yang mengenal proxy tepercaya. Ini bukan kelemahan rate-limit saat ini, tapi membuat limiter anonim kurang akurat. Catat sebagai hardening S4.

---

### SEC-RL-2 — Route groups tanpa rate limit + kode undangan 6 karakter {#sec-rl-2}

| Field | Nilai |
|---|---|
| **Severity** | **Medium** |
| **Status** | **Fixed** |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A04 — Insecure Design / A07 — Auth Failures |
| **Pemilik** | Group + Router |

**Deskripsi.** Route `/api/v1/khatam/groups/*` dipasang hanya dengan `AuthMiddleware`, tanpa `RateLimiter` (beda dari `/auth`, `/subscriptions`, dan `/khatam` yang memasangnya eksplisit). Endpoint `POST /join` menerima kode undangan, dan kode tampil sengaja dipendekkan menjadi **6 karakter** base32 (32⁶ ≈ 1,07 miliar, **30 bit**). Gabungan keduanya membuat `/join` bisa disapu brute-force tanpa hambatan: pada 8 karakter (40 bit) risikonya kecil, tetapi pada 6 karakter tanpa throttle jendela serangan terbuka lebar.

**Bukti.** `internal/httpserver/router.go` — sebelumnya:

```go
api.Route("/khatam/groups", func(groups chi.Router) {
    groups.Use(dependencies.AuthMiddleware)   // ⚠️ tanpa RateLimiter
    ...
    groups.Post("/join", dependencies.Group.Join)
})
```

**Perbaikan.**

1. Pasang `RateLimiter` (60/menit) sebagai baseline di seluruh route `/khatam/groups`.
2. Pasang limiter **khusus** `JoinRateLimiter` (10/menit, per user) pada `POST /join`, karena kode 6 karakter menuntut batas jauh di bawah batas umum.
3. `generateInviteCode` menghasilkan kode 6 karakter base32 tanpa prefix, dengan rejection-sampling agar pemilihan simbol bebas bias bila alfabet kelak berubah.
4. Test `TestGenerateInviteCode_Format` mengunci panjang 6 + alfabet valid.

**Sisa risiko (diterima).** Ruang kode 30 bit tetap jauh lebih kecil dari 40 bit sebelumnya. Risiko dikelola berlapis: (a) limiter 10/menit per user pada `/join`, (b) `/join` butuh JWT sehingga penyerang harus punya akun, (c) undangan berumur 7 hari dan bisa ditutup host. Bila kelak `/join` dibuka lebih longgar atau kode dibuat sekali-pakai, tinjau ulang panjang kode.

---

### SEC-AC-2 — `/admin/subscriptions/grant` hanya Basic Auth statis {#sec-ac-2}

| Field | Nilai |
|---|---|
| **Severity** | **High** |
| **Status** | **Fixed** |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A01 — Broken Access Control / A07 — Auth Failures |
| **Pemilik** | Subscription domain / Ops |

**Deskripsi.** Route grant Pro hanya dijaga oleh `BasicAuth` global dari `/api/v1` (satu kredensial bersama `BASIC_AUTH_USER`/`BASIC_AUTH_PASSWORD`). Tidak ada identitas operator, RBAC, MFA, atau allowlist IP. Kredensial ini adalah *bearer credential bersama*: jika bocor, siapa pun dapat `POST /admin/subscriptions/grant` dan memberi Pro (bahkan tanpa expiry dengan menghilangkan `durationDays`) ke user mana pun.

**Bukti.** `internal/httpserver/router.go`:

```go
api.Route("/admin/subscriptions", func(admin chi.Router) {
    admin.Post("/grant", dependencies.Subscriptions.GrantPro)
})
```

**Perbaikan.**

1. Hapus/disable di produksi, **atau** lindungi dengan auth operator sesungguhnya (per-operator credential / OIDC) + allowlist IP + audit log terpisah.
2. Jangan pakai kredensial yang sama dengan guard `/api/v1`.
3. Batasi masa berlaku tool ini; kode sudah menandai sebagai sementara — jadikan penghapusannya bagian dari Definition of Done integrasi store.

**Resolusi — Fase S2 (✅ selesai).** Route `/admin/subscriptions/grant` dihapus dari `internal/httpserver/router.go`, dan method handler `GrantPro` beserta struct `grantRequest` dihapus dari `internal/subscription/handler/handler.go` (beserta test-nya). Usecase `GrantPro` tetap ada di `internal/subscription/usecase/grant.go` untuk tooling internal/manual bila dibutuhkan, tetapi **tidak ada jalur HTTP publik** yang mengarah ke sana lagi.

**Bukti verifikasi.** Route tidak lagi terdaftar; test handler `GrantPro` dihapus; `go test ./...` hijau.

---

### SEC-SEC-1 — Secret lemah & berulang {#sec-sec-1}

| Field | Nilai |
|---|---|
| **Severity** | **High** |
| **Status** | Open |
| **Keyakinan** | Sedang |
| **Kelas** | OWASP A02 — Cryptographic Failures / A05 — Security Misconfiguration |
| **Pemilik** | Ops |

**Deskripsi.** `.gitignore` **sudah** meng-ignore `*env*` dan `/secrets*`, dan `git ls-files` mengonfirmasi hanya `.env.example` yang ter-track (baik). Namun `.env.local` dan `.env.uat` berisi secret nyata yang lemah dan berulang:

- `JWT_SECRET=QurafyJwtSecret` — lemah, dipakai di dua environment. HS256 dengan secret yang bisa ditebak → token dapat di-*forge*.
- `BASIC_AUTH_PASSWORD=qurafy_secret` — lemah, menggerakkan guard seluruh `/api/v1` dan route grant admin.
- `QURAN_CLIENT_SECRET=qfcs_...` — client secret pihak ketiga, tersimpan plaintext di disk.
- `secrets/firebase-service-account.json` ada di disk dan dimount ke container.

**Perbaikan.**

1. **Rotasi** `JWT_SECRET`, `BASIC_AUTH_PASSWORD`, `QURAN_CLIENT_SECRET` (dan pertimbangkan Firebase SA).
2. Gunakan secret acak ≥32 byte (mis. `openssl rand -base64 48`); secret berbeda per environment.
3. Pindah ke secret manager (bukan file `.env` di disk); validasi `.env.example` tidak memuat nilai nyata.
4. Jalankan secret scanning atas seluruh git history untuk memastikan pernah-tidaknya ter-commit.

---

### SEC-INF-1 — Transport/infra DB & Redis {#sec-inf-1}

| Field | Nilai |
|---|---|
| **Severity** | **Medium** |
| **Status** | Open |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A02 — Cryptographic Failures |
| **Pemilik** | Ops |

**Deskripsi.**

- `sslmode=disable` di semua `DATABASE_URL` (`.env*` dan `docker-compose.yaml`). Di jaringan internal Docker mungkin dapat diterima; jika DB remote → kredensial plaintext di network.
- Redis tanpa `requirepass` dan tanpa TLS (`redis://redis:6379/0`).
- `Dockerfile` memakai `COPY . .` pada konteks build → **verifikasi `.dockerignore` meng-exclude `.env*` dan `secrets/`** agar secret tidak ikut masuk layer image.

**Perbaikan.**

1. Untuk deployment yang melewati jaringan tak tepercaya → `sslmode=verify-full`.
2. Aktifkan Redis auth + TLS bila Redis dapat dijangkau di luar jaringan internal.
3. Audit `.dockerignore`; pastikan `.env*` dan `secrets/` tidak tersalin ke image.

---

### SEC-AUTH-1 — Blacklist token fail-closed = potensi DoS {#sec-auth-1}

| Field | Nilai |
|---|---|
| **Severity** | **Medium** |
| **Status** | Open |
| **Keyakinan** | Sedang |
| **Kelas** | OWASP A04 — Insecure Design (Availability) |
| **Pemilik** | Auth domain |

**Deskripsi.** Di `parse`, error dari Redis blacklist di-treat sebagai "revoked". Ini pilihan fail-closed yang defensif (lebih aman dari fail-open), tetapi satu gangguan Redis = seluruh API lumpuh untuk semua user ber-JWT.

**Bukti.** `internal/auth/usecase/service.go`:

```go
ok, err := s.blacklist.Exists(ctx, "auth:blacklist:"+claims.ID)
if err != nil || ok {
    return Claims{}, apperror.ErrTokenRevoked
}
```

**Perbaikan.** Pertimbangkan cache blacklist lokal + circuit breaker, atau degradasi terbatas (mis. tetap izinkan read-only) dengan log peringatan. Keputusan trade-off ini dicatat di sini saat diambil.

---

### SEC-VAL-1 — Query param numerik mengabaikan error parse {#sec-val-1}

| Field | Nilai |
|---|---|
| **Severity** | **Low** |
| **Status** | Open |
| **Keyakinan** | Tinggi |
| **Kelas** | OWASP A03 — Injection (input validation, dampak rendah) |
| **Pemilik** | Analytics + Savedverse handler |

**Deskripsi.** Beberapa handler mengabaikan error `strconv.Atoi` diam-diam dan memakai default 0.

**Bukti.** `internal/analytics/handler/handler.go` — `month`, `year`, `days`, `recentLimit` di-swallow (`if parsed, err := strconv.Atoi(...); err == nil { ... }`), sedangkan `weekOffset`/`year` (di endpoint lain) di-handle. Pola sama di `internal/savedverse/handler/handler.go` untuk `page`/`limit`.

**Perbaikan.** Konsisten tolak input malformed dengan `400 INVALID_REQUEST`, atau clamp eksplisit ke rentang valid. Bukan vektor eksploitasi langsung, tetapi input malformed tidak boleh lolos diam-diam.

---

## 4. Yang Sudah Benar (agar perbaikan konsisten)

Bagian ini bukan temuan — dipelihara sebagai **pola referensi** yang harus direplikasi.

- **Domain notifikasi, reminder, settings, analytics, savedverse** — semua scope query dengan `userID` dari konteks. Ini pola acuan yang sekarang juga diikuti Khatam/Quran.
- **Khatam & Quran (setelah SEC-AC-1)** — lookup owner-scoped `FindByIDForUser` + helper `ownedPlan`/`ownedSchedule`, not-found (404) untuk resource bukan-milik. Jadikan pola rujukan untuk domain baru.
- **HMAC webhook** (`internal/subscription/iap/verifier.go`) — `hmac.Equal` (constant-time), hex decode, secret kosong = *unconfigured* (menolak). Implementasi kripto benar.
- **Basic Auth** — memakai `subtle.ConstantTimeCompare`.
- **JWT** — pin `SigningMethodHS256` eksplisit (mencegah alg-confusion/`none`), refresh token di-hash SHA-256 sebelum disimpan, ada rotasi + blacklist.
- **Idempotency** `request_id` via Redis pada endpoint mutasi.
- **`.gitignore`** menutup `*env*` dan `/secrets*`.
- **Dockerfile** non-root (`appuser`) + multi-stage build.

---

## 5. Riwayat Perubahan

| Tanggal | Perubahan | Oleh |
|---|---|---|
| _(isi saat pertama kali register dibuat)_ | Register awal dibuat dari white-box static review; 8 temuan dicatat (`SEC-AC-1` … `SEC-VAL-1`). | Security review |
| _(Fase S1)_ | `SEC-AC-1` → **Fixed**: ownership owner-scoped di layer SQL + repository + usecase (`ownedPlan`/`ownedSchedule`) + handler; regression test `internal/khatam/usecase/ownership_test.go`; `go test ./...` hijau. PoC dua-akun live masih opsional. | Backend |

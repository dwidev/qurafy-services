# Roadmap Eksekusi Backend: Subscription & Qurafy Pro

**Dokumen Acuan Otoritatif:**
- `docs/core/subscription-feature-spec.md` — Spesifikasi Fungsional, Penetapan Harga & Ketentuan Free vs Pro
- `docs/core/api-contract.md` — Single source of truth wire contract API
- `docs/core/backend-requirements.md` — Engineering rules, database design, & Clean Architecture

> Dokumen ini adalah panduan eksekusi teknis backend. Seluruh detail *apa* yang dibangun dan *mengapa* dibangun merujuk pada `subscription-feature-spec.md`. Dokumen ini mengatur *urutan* pengerjaan, *bagaimana* membangunnya di codebase Go, dan *kriteria selesai* per fase.

---

## 1. Peta Ketergantungan & Urutan Rilis

Garis eksekusi bersifat sekuensial. Fase berikutnya tidak dapat dimulai sebelum fase sebelumnya mencapai Definition of Done (DoD).

```
┌────────────────────────────────────────────────────────────────────────┐
│ Phase 1: API Contract & Error Register Freeze                          │
│ - Daftarkan sentinel apperror & bekukan wire shape di api-contract     │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │
                                    ▼
┌────────────────────────────────────────────────────────────────────────┐
│ Phase 2: Domain Subscription & Authoritative Entitlement Engine        │
│ - Migration: subscriptions, subscription_events                        │
│ - Domain internal/subscription & Endpoint GET /me/entitlements         │
│ - Ganti hardcoded freeTierProvider dengan SubscriptionTierProvider     │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │
                                    ▼
┌────────────────────────────────────────────────────────────────────────┐
│ Phase 3: Adaptasi & Gating Fitur Existing (Server-Side Enforcement)    │
│ - Khatam: Smart Recovery (rolling 7 hari) & Mode Jeda (unmetered Pro)   │
│ - Archive: Export CSV & Share Summary Pro-gated                        │
│ - Reminder: Custom Send Hour & Weekend/Behind Pro-gated                │
│ - Analytics: Historical Weekly/Monthly Pro-gated                       │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │
                                    ▼
┌────────────────────────────────────────────────────────────────────────┐
│ Phase 4: Fitur Baru — Analytics Tahunan & Weekly Recap                 │
│ - GET /analytics/yearly (12 bucket bulan kalender, X-Timezone)         │
│ - GET /recaps/weekly (In-app Senin pagi, no push di v1)                │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │
                                    ▼
┌────────────────────────────────────────────────────────────────────────┐
│ Phase 5: Fitur Baru — Group Khatam Core (Social Differentiator)        │
│ - Domain internal/group & Migrations Group                             │
│ - Host Pro only, Join Free/Pro via token, Cap Atomik 50 Member         │
│ - Privasi tertutup (invite-only), Tanpa Leaderboard/Ranking            │
└────────────────────────────────────────────────────────────────────────┘
```

---

## 2. Rincian Eksekusi per Fase

### Phase 1: API Contract & Error Register Freeze
**Tujuan:** Membekukan seluruh kontrak wire response/error sebelum perubahan data dan logika domain menyentuh database.

**A. Sinkronisasi Kontrak (`docs/core/api-contract.md`):**
1.  Request Body `POST /api/v1/tracker/khatam/plans/:id/regenerate`: Tambahkan field wajib `operation: "smart_recovery" | "target_change"`.
2.  Response Body `GET /api/v1/reminders`: Tambahkan field `sendHourIsCustom: bool`.
3.  Response `GET /api/v1/tracker/khatam/plans/archive/export`: Perbarui deskripsi status menjadi *Memerlukan Qurafy Pro*.
4.  Penambahan target endpoint baru ke spek tabel endpoint dan ringkasan error:
    - `GET /api/v1/me/entitlements`
    - `GET /api/v1/analytics/yearly?year=YYYY`
    - `GET /api/v1/recaps/weekly?weekStart=YYYY-MM-DD`
    - `POST /api/v1/tracker/khatam/groups` (Create)
    - `GET /api/v1/tracker/khatam/groups` (List)
    - `GET /api/v1/tracker/khatam/groups/:groupId` (Detail)
    - `POST /api/v1/tracker/khatam/groups/:groupId/invitations` (Generate Invite)
    - `POST /api/v1/tracker/khatam/groups/join` (Join via Token)
    - `POST /api/v1/tracker/khatam/groups/:groupId/leave` (Leave)

**B. Registrasi Error Sentinels (`pkg/apperror/errors.go`):**
```go
ErrSmartRecoveryLimitExceeded      // 422 SMART_RECOVERY_LIMIT_EXCEEDED
ErrArchiveExportProRequired        // 422 ARCHIVE_EXPORT_PRO_REQUIRED
ErrArchiveShareProRequired         // 422 ARCHIVE_SHARE_PRO_REQUIRED
ErrReminderCustomSendHourProRequired // 422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED
ErrAnalyticsProRequired            // 422 ANALYTICS_PRO_REQUIRED
ErrWeeklyRecapProRequired          // 422 WEEKLY_RECAP_PRO_REQUIRED
ErrGroupKhatamHostProRequired      // 422 GROUP_KHATAM_HOST_PRO_REQUIRED
ErrGroupMemberLimitExceeded        // 422 GROUP_MEMBER_LIMIT_EXCEEDED
ErrGroupInvitationExpired          // 410 GROUP_INVITATION_EXPIRED
ErrGroupInvitationInvalid          // 404 GROUP_INVITATION_INVALID
```

**Definition of Done (DoD) Phase 1:**
- File `api-contract.md` dan `apperror/errors.go` selaras tanpa kontradiksi penamaan.
- Perintah `make check` (format, vet) tetap hijau.
- Unit test `pkg/apperror` memverifikasi pemetaan HTTP status dan pesan error standar.

---

### Phase 2: Domain Subscription & Authoritative Entitlement Engine
**Tujuan:** Membangun fondasi penyimpanan state langganan yang provider-neutral, penanganan webhook idempoten, dan pembacaan tier yang dinamis dan ter-cache.

**A. Migrasi Database (`migrations/0022_subscriptions.sql`):**
```sql
CREATE TABLE subscriptions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tier                TEXT NOT NULL CHECK (tier IN ('free', 'pro')),
    status              TEXT NOT NULL CHECK (status IN ('active', 'grace', 'expired', 'refunded', 'revoked')),
    provider            TEXT NOT NULL, -- 'play_store', 'app_store', 'stripe', 'lifetime_founder'
    provider_sub_id     TEXT,
    started_at          TIMESTAMPTZ NOT NULL,
    expires_at          TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT false,
    environment         TEXT NOT NULL DEFAULT 'production',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_subscriptions_user_lookup ON subscriptions(user_id, status, expires_at);

CREATE TABLE subscription_events (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id            TEXT NOT NULL UNIQUE, -- Idempotency key eksternal dari Store
    provider            TEXT NOT NULL,
    event_type          TEXT NOT NULL,
    payload             JSONB NOT NULL,
    processed_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**B. Domain `internal/subscription`:**
- **Repository:** Implementasi metode `FindActiveByUserID(ctx, userID)` dengan query prioritas status aktif/terbaru (`WHERE status IN ('active', 'grace') AND (expires_at IS NULL OR expires_at > now())`).
- **Usecase:**
  - `ResolveTier(ctx, userID) (entitlement.Tier, error)`: Logika penentu tier aktif dengan fallback aman ke `TierFree` jika terjadi outage atau ketiadaan record.
  - `GetEntitlements(ctx, userID) (EntitlementsView, error)`: Menyusun snapshot kanonis untuk client berupa tier, status, expiresAt, dan daftar `activeFeatureKeys` lengkap.
  - `ProcessWebhookEvent(ctx, provider, eventID, eventType, payload)`: Memproses event pembelian, perpanjangan, pembatalan, dan refund secara atomik dengan deduplikasi via constraint `subscription_events.event_id`.
- **Handler:**
  - `GET /api/v1/me/entitlements` (Auth: Security Headers + Bearer Token).
  - `POST /api/v1/subscriptions/webhook/:provider` (Auth: Provider Signature Verification).

**C. Penyambungan Tier Provider Dinamis (`cmd/api/main.go`):**
- Buat struct `SubscriptionTierProvider` yang mengimplementasikan interface `TierProvider`.
- Gantikan seluruh instansiasi `freeTierProvider` yang saat ini mengikat domain `khatam`, `reminder`, dan `analytics` agar menggunakan provider baru yang membaca entitlement dinamis dari PostgreSQL.
- Implementasikan caching di Redis dengan key `entitlement:user:<user_id>` (TTL 5-15 menit, diinvalidasi seketika saat webhook atau pembelian baru masuk).

**Definition of Done (DoD) Phase 2:**
- Unit test usecase subscription mencakup: pembelian sukses, perpanjangan, kedaluwarsa otomatis, refund penuh, periode tenggang (*grace period*), dan penolakan event duplikat.
- Endpoint `GET /api/v1/me/entitlements` mengembalikan data valid dan respons konsisten secara lintas perangkat.

---

### Phase 3: Adaptasi & Gating Fitur Existing

**1. Smart Recovery vs Target Change (`internal/khatam`):**
- Migrasi: `ALTER TABLE khatam_plans ADD COLUMN smart_recovery_count INT NOT NULL DEFAULT 0;` dan `ADD COLUMN last_smart_recovery_at TIMESTAMPTZ NULL;`.
- Logika `regenerate.go`: Jika `operation == "smart_recovery"`, Free dibatasi 1x per rolling 7 hari kalender per plan (tolak permintaan kedua jika `last_smart_recovery_at` < 7 hari lalu dengan `422 SMART_RECOVERY_LIMIT_EXCEEDED` + `data.nextAvailableAt`). `target_change` tidak menyentuh counter maupun timestamp.

**2. Mode Jeda Pro (`pkg/entitlement` & `internal/khatam`):**
- Perbarui `pkg/entitlement/limits.go`: `LimitsFor(TierPro)` mengembalikan `PauseMaxDays: 0` (representasi unmetered).
- Logika `pause.go`: Nilai limit `0` melewati pengecekan durasi produk, namun tetap tunduk pada validasi tanggal logis dan proteksi downgrade aman (MR-12).

**3. Ekspor CSV Arsip (`internal/khatam`):**
- Logika `archive.go`: Kunci handler `ExportArchives` dengan validasi tier sebelum menghasilkan file (`422 ARCHIVE_EXPORT_PRO_REQUIRED`). Jaminan: list dan detail arsip tetap gratis.

**4. Pengingat Send Hour (`internal/reminder`):**
- Konfigurasi: `REMINDER_DEFAULT_SEND_HOUR` (default 20).
- Logika `GET/PATCH`: Uji validasi `sendHourIsCustom` dan blokir perubahan custom hour bagi Free. Worker `reminderjob` secara otomatis menyaring pengiriman jika entitlement habis.

**5. Retrospektif Analytics (`internal/analytics`):**
- Logika `analytics.go`: Injeksikan `TierProvider`. Tolak pengguna Free pada `GetAnalytics` dengan `422 ANALYTICS_PRO_REQUIRED`. Jaminan: `/plans/active` dan `/overview` tetap Free.

**Definition of Done (DoD) Phase 3:**
- Seluruh unit test domain `khatam`, `reminder`, dan `analytics` lulus (`go test ./internal/...`).
- Tidak ada regresi fungsional pada fitur Free. Kode galat persis dengan `api-contract.md`.

---

### Phase 4: Fitur Baru — Analytics Tahunan & Weekly Recap

**1. Analytics Tahunan Kalender (`internal/analytics`):**
- Endpoint: `GET /api/v1/analytics/yearly?year=YYYY` (Header: `X-Timezone`).
- Agregasi: Query `sqlc` per bulan kalender (1 s/d 12) berdasarkan batas tanggal lokal user.
- Perhitungan: `totalPagesRead`, `totalDurationSeconds`, `totalSessionsCount`, `activeDays` per bulan. Bulan masa depan dikembalikan kosong (`isAvailable: false`).

**2. Weekly Recap In-App (`internal/recap`):**
- Endpoint: `GET /api/v1/recaps/weekly?weekStart=YYYY-MM-DD` (Header: `X-Timezone`).
- Aturan: Read-model harian Senin pagi, diskualifikasi data privat (tanpa reflection/note/pause reason), dedup per `user + local week`, explicit empty state.

**Definition of Done (DoD) Phase 4:**
- Endpoint terdaftar pada chi router `httpserver/router.go`.
- Unit test agregasi statistik tahunan dan mingguan tuntas dengan coverage penuh.

---

### Phase 5: Fitur Baru — Group Khatam Core

**A. Migrasi Database (`migrations/0024_khatam_groups.sql`):**
```sql
CREATE TABLE khatam_groups (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    target_date    DATE NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'archived')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE group_members (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role           TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('host', 'admin', 'member')),
    joined_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (group_id, user_id)
);
CREATE TABLE group_invitations (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    token_hash     TEXT NOT NULL UNIQUE,
    expires_at     TIMESTAMPTZ NOT NULL,
    is_revoked     BOOLEAN NOT NULL DEFAULT false,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**B. Domain `internal/group`:**
- **Host Pro:** Hanya user dengan feature key `group_khatam_host` yang dapat membuat grup.
- **Join via Invite:** Pengguna Free maupun Pro bebas bergabung menggunakan token undangan yang valid.
- **Atomik Membership Cap:** Maksimal 50 member total (incl. host). Pengecekan dan insert anggota menggunakan transaksi `FOR UPDATE` atomik.
- **Privasi:** Grup hanya menampilkan progres kolektif (persentase & sisa hari), dilarang menampilkan leaderboard atau membandingkan anggota paling lambat.

**Definition of Done (DoD) Phase 5:**
- Unit test konkurensi membuktikan anggota ke-51 tertolak dengan aman tanpa melebihi batas 50.
- Unit test membuktikan api grup tidak membocorkan teks refleksi atau data sensitif user.

---

## 3. Matriks Validasi & Acceptance Test

| Fitur | Skenario Uji Validasi | Hasil yang Diharapkan |
|---|---|---|
| **Entitlement** | Purchase atau Renewal pada perangkat A, restore pada perangkat B | Snapshot entitlement identik di kedua perangkat |
| **Smart Recovery** | User Free melakukan `smart_recovery` 1x lalu request ke-2 dalam < 7 hari | Request pertama sukses, request ke-2 ditolak `422 SMART_RECOVERY_LIMIT_EXCEEDED` |
| **Target Change** | User Free melakukan 5x `target_change` berurutan | Seluruhnya sukses, counter `smart_recovery_count` tetap 0 |
| **Mode Jeda** | User Pro menjeda selama 45 hari berturut-turut | Berhasil tanpa error `PAUSE_DURATION_EXCEEDED` |
| **Mode Jeda Downgrade** | Expiry Pro terjadi saat user sedang dalam jeda 20 hari | Jeda tetap aktif hingga `paused_until`, Free limit hanya berlaku pada jeda selanjutnya |
| **Arsip View vs Export** | User Free memanggil `/plans?status=completed` dan `/plans/archive/export` | List sukses menampilkan arsip, Export ditolak `422 ARCHIVE_EXPORT_PRO_REQUIRED` |
| **Reminder Custom Hour** | User Free menyetel jam kirim menjadi 22:00 (default: 20:00) | Ditolak `422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` |
| **Reminder Quiet Hours** | User Free mengubah jam tenang 22:00–04:30 | Berhasil tanpa penolakan tier |
| **Analytics Gate** | User Free memanggil `/api/v1/analytics` | Ditolak `422 ANALYTICS_PRO_REQUIRED` |
| **Active Progress** | User Free memanggil `GET /plans/active` | Berhasil menampilkan status jadwal bacaan hari ini |
| **Group Race** | 2 request join masuk bersamaan saat grup berisi 49 anggota | 1 sukses menjadi anggota ke-50, 1 ditolak `GROUP_MEMBER_LIMIT_EXCEEDED` |
| **Weekly Recap** | User Free memanggil `GET /recaps/weekly?weekStart=2026-09-28` | Ditolak `422 WEEKLY_RECAP_PRO_REQUIRED` |

---

## 4. Protokol Teknis Wajib per Fase

Pola eksekusi standar di codebase Go yang wajib dijalankan untuk setiap fase:

1.  **Update Kontrak & Dokumen:** Sinkronkan perubahan ke dokumen terkait sebelum menulis kode migrasi.
2.  **Tulis Migrasi (Goose Up/Down):** Buat file migrasi baru tanpa mengedit migrasi lama. Jalankan `goose up`.
3.  **Generate Type-Safe Query (sqlc):** Letakkan query SQL di `db/queries/` dan jalankan `sqlc generate`.
4.  **Tulis Unit Test:** Tulis test di `internal/<domain>/usecase/*_test.go` menggunakan mock repository (TDD).
5.  **Implementasi Domain & Handler:** Tulis business logic di `usecase` dan pasang endpoint tipis di `handler`.
6.  **Jalankan Quality Gate:** Buktikan `make check` (format, vet, full test tuntas) lulus 100% tanpa regresi.
7.  **Handoff Mobile:** Dokumentasikan perubahan payload ke tim mobile Flutter sebelum deploy ke environment staging.

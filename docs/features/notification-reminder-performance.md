# Notification & Reminder Performance Enhancement

Dokumen ini merangkum analisis performa sistem notifikasi dan pengingat (Reminder) saat ini serta rencana optimasi teknis untuk skala pengguna yang lebih besar.

---

## 1. Arsitektur Saat Ini

Sistem notifikasi dan pengingat di Qurafy menggunakan pola **Dual-Track Delivery**:
1. **Interactive / Direct Push (Event-Driven):**
   - Event pencapaian/milestone (contoh: `first_plan`, `khatam_completed`).
   - Disimpan ke database (`notification_items`), kemudian langsung dieksekusi secara asinkron via `WithImmediatePusher` ke Firebase Cloud Messaging (FCM).
2. **Scheduled Batch Delivery (Job Scheduler):**
   - Reminder membaca Quran harian (`internal/reminder/job`).
   - Fan-out ayat hikmah harian (`daily_verse`).
   - Retry / flusher untuk item pending yang belum terkirim (`internal/notification/job`).

---

## 2. Analisis Masalah & Bottleneck Performa

### 2.1 Masalah N+1 Query pada `PreparePushBatch` (Kritis)
- **Lokasi:** `internal/notification/usecase/deliver.go`
- **Gejala:** 
  Pada setiap putaran flusher (default batch 200 item), kode melakukan 3 query terpisah per item:
  1. `scheduleFor(ctx, item.UserID)` $\to$ query tabel `reminder_settings`
  2. `overSystemCeiling(ctx, ...)` $\to$ query aggregate `COUNT` pada `notification_items`
  3. `activeTokens(ctx, item.UserID)` $\to$ query tabel `device_tokens`
- **Dampak:** 1 batch 200 item memicu **600+ query SQL individual**, membebani connection pool database.

### 2.2 Sekuensial Fan-Out Ayat Hikmah
- **Lokasi:** `internal/notification/usecase/hikmah.go`
- **Gejala:** 
  Loop pengguna yang jatuh tempo menerima ayat hikmah diproses satu per satu secara serial (1 `INSERT` notification row + 1 `UPDATE` next send time per user).
- **Dampak:** Jika ada ribuan pengguna dengan jadwal waktu fajar/subuh yang sama, proses fan-out memakan waktu lama dan menahan lock scheduler.

### 2.3 Unbounded Goroutine pada Direct Push
- **Lokasi:** `internal/notification/usecase/deliver.go:dispatchPushDirect`
- **Gejala:**
  Membuat goroutine baru secara langsung (`go func() { ... }()`) untuk setiap event interaktif tanpa pembatasan jumlah worker (*unbounded*).
- **Dampak:** Lonjakan serentak (traffic spike) dapat memicu ribuan goroutine bersamaan, menekan memori dan menghabiskan pool koneksi HTTP ke FCM.

---

## 3. Rencana Solusi & Optimasi Teknis

### Fase 1: Eliminasi N+1 Query (Prioritas Tertinggi)
- **Tindakan:**
  - Buat query komposit di SQL (`sqlc`) untuk mengambil pending items beserta relasi timezone, quiet hours, dan status kuota harian dalam 1 query `JOIN`.
  - Batch token lookup menggunakan `WHERE user_id = ANY($1)`.
- **Hasil:** Mengurangi query per batch dari $3N + 1$ menjadi $\le 2$ query SQL.

### Fase 2: Bounded Worker Pool untuk Direct Push
- **Tindakan:**
  - Gunakan bounded channel queue / worker pool di memory (contoh: max 10 concurrent worker).
  - Tambahkan timeout context yang ketat (10s) dan graceful shutdown buffer agar tidak ada push yang terpotong saat service restart.
- **Hasil:** Proteksi terhadap traffic spike dan mencegah exhaustion koneksi network.

### Fase 3: Bulk Processing Fan-Out Ayat Hikmah
- **Tindakan:**
  - Ubah penyimpanan item dari loop tunggal menjadi batch chunk (500 user per chunk).
  - Gunakan `COPY` atau batch insert `unnest` via pgx untuk menulis ribuan notifikasi hikmah sekaligus.
  - Pisahkan generate feed notifikasi (in-app) dengan jadwal delivery FCM.

### Fase 4: FCM Multicast Batching
- **Tindakan:**
  - Gabungkan payload identik (seperti ayat hikmah hari ini) lintas pengguna menjadi request FCM multicast `SendEachForMulticast` hingga 500 token per request.
- **Hasil:** Mengurangi ratusan HTTP round-trips ke Firebase menjadi beberapa request saja.

---

## 4. Checklist Penerapan

- [x] Optimasi SQL: Batch query data pendukung delivery di `internal/notification/repository/`
- [x] Refactor `PreparePushBatch` untuk konsumsi data batch
- [~] Tambahkan bounded dispatcher worker pool untuk `ImmediatePusher` — tidak relevan lagi; direct push dihapus (first plan kini list-only, verse/pencapaian lewat flusher)
- [x] Optimasi bulk insert fan-out ayat hikmah
- [ ] Benchmark latency dan throughput background job

# Policy: Jeda & Smart Recovery — Batas Free Tier Tanpa Membuat Pengguna Kabur

**Status:** ✅ Keputusan sudah diambil (lihat §0). Seksi §1–§10 dipertahankan sebagai catatan analisis yang mendasari keputusan.
**Penulis:** Engineering (hasil telaah kode + dokumen otoritatif).
**Rujukan mengikat:** `docs/core/business-rules.md` §6 (`MR-1` … `MR-21`), `docs/core/subscription-feature-spec.md` §2, §3.1, §3.2, §10, §11, `docs/core/api-contract.md` §3.6.
**Rujukan implementasi:** `internal/khatam/usecase/regenerate.go`, `internal/khatam/usecase/pause.go`, `pkg/entitlement/limits.go`.

---

## 0. Keputusan Final & Status Implementasi

Setelah telaah, tim memutuskan:

| Fitur | Keputusan |
| --- | --- |
| **Smart Recovery** | **Gratis tanpa kuota untuk semua paket.** Pembatasan Free 1x/rolling 7 hari **dicabut**. |
| **Jeda** | Tetap pembeda Pro. Free dilonggarkan: **5 hari/jeda, 2x/plan, total shift 10 hari**. Pro unmetered. |

Alasan utama mencabut kuota recovery: `target_change` memakai mesin jadwal yang sama (`rebuildSchedule`) dan sudah bebas kuota, sehingga kuota recovery tidak bermakna secara teknis; selain itu pemulihan jadwal tertinggal adalah hak ibadah (`MR-1`…`MR-10`).

**Implementasi backend (selesai):**
- `internal/khatam/usecase/regenerate.go` — blok gating kuota Free dihapus; helper `smartRecoveryWindowActive` dan konstanta `SmartRecoveryWindowDuration` dihapus.
- `pkg/entitlement/limits.go` — Free: `PauseMaxDays: 5`, `PauseMaxCount: 2`, `PauseMaxTotalShiftDays: 10`.
- `pkg/apperror/errors.go` — sentinel `ErrSmartRecoveryLimitExceeded` dihapus.
- Test diperbarui: `regenerate_test.go`, `pause_test.go`, `apperror/errors_test.go`.

**Dokumen yang disinkronkan:** `subscription-feature-spec.md`, `business-rules.md`, `api-contract.md`, `backend-roadmap.md`, `mobile-implementation-smart-recovery-free-vs-pro.md`.

**Metrik tetap dipantau (§8).** Meski kuota recovery dicabut, metrik `% pengguna Gratis yang menyentuh batas` kini tidak berlaku; fokus bergeser ke dampak batas jeda dan konversi Pro.

---

## 1. Pertanyaan yang Dijawab Dokumen Ini

Dua pertanyaan pengguna:

1. Aman dan tidak bikin pengguna muak, kah, membatasi **Smart Recovery** untuk paket Free?
2. Perlukah **Jeda** dan **Smart Recovery** dijadikan **gratis selamanya** sebagai daya jual?

Jawaban singkat:

- Membatasi kuota **boleh**, tetapi desain saat ini membatasi **di titik yang salah** dan itu berisiko.
- Menjadikan keduanya **gratis selamanya**, **tidak disarankan** — bertabrakan dengan posisi paket (§6) dan mengunci diri secara permanen (`MR-18`).
- ⟶ **Keputusan akhir (lihat §0):** Smart Recovery dicabut kuotanya sepenuhnya; Jeda tetap Pro dengan batas Free yang dilonggarkan.

---

## 2. Diagnosis: Apa yang Sebenarnya Berisiko

Risiko uninstall **bukan berasal dari keberadaan kuota**, melainkan dari **kapan dan bagaimana kuota menyergap**.

### 2.1 Masalah 1 — Kuota menyergap pada momen paling emosional

Smart Recovery berbeda dari Jeda dalam hal emosi pengguna:

| | Jeda | Smart Recovery |
| --- | --- | --- |
| Pemicu | Pengguna **merencanakan** berhenti (sakit, safar, nifas) | Pengguna **sudah** terlewat tanpa rencana |
| Kondisi emosional | Netral, terkendali | Sudah merasa bersalah / ketinggalan |
| Fungsi | Menghindari rasa bersalah | **Cara keluar** dari rasa bersalah |
| Sensitivitas | Sedang | **Tinggi** |

Fitur yang menjadi *cara keluar dari rasa gagal* lebih sensitif daripada fitur yang mencegah gagal. Menguncinya justru di momen itu terasa menghukum.

### 2.2 Masalah 2 — Free justru lebih ketat pada fitur yang lebih sensitif

Bandingkan batas Free untuk kedua fitur (sumber: `subscription-feature-spec.md` §2):

| Fitur | Batas Free saat ini | Kelonggaran |
| --- | --- | --- |
| Jeda | 3 hari/jeda, 2x/plan, total shift 6 hari | Sedang |
| Smart Recovery | **1x per rolling 7 hari** | Keras |

Jeda mendapat ruang napas; recovery mendapat cubitan. Padahal §6 `business-rules.md` baris 167 menempatkan pemulihan jadwal sejajar dengan jeda sebagai **"jalan keluar saat sakit/berhalangan"** — hak ibadah yang tidak boleh di-paywall. Ketidakkonsistenan ini yang paling sulit dipertahankan.

### 2.3 Masalah 3 — Skenario "hari kedua" memukul retensi

Skenario paling merugikan:

```
Hari 1-8   : pengguna Free membaca rutin, content
Hari 9-10  : sakit, terlewat
Hari 11    : buka app -> gembok. Pakai Smart Recovery -> beres. Senang.
Hari 20-21 : sakit lagi, terlewat
Hari 22    : buka app -> gembok lagi. Recovery DITOLAK (limit 7 hari).
             Pesan: "Smart Recovery paket Gratis bisa dipakai lagi setelah 1 Okt."
```

Yang pengguna rasakan: *"aplikasi menghalangi aku baca Quran karena aku tidak bayar."* Itu persis kekhawatiran yang ditulis tim di `subscription-feature-spec.md` §11 sebagai ukuran kegagalan utama.

### 2.4 Masalah 4 — Momen penolakan adalah momen yang dilarang untuk upsell

`subscription-feature-spec.md` §10.2 melarang menawarkan langganan saat pengguna sedang menjalani hari terlewat. Konsekuensi yang sering terlewat: `SMART_RECOVERY_LIMIT_EXCEEDED` **hanya** bisa terjadi pada momen tersebut. Ini berarti titik penolakan kuota dan titik yang dilarang untuk upsell adalah **titik yang sama**. Desain harus mengakui kenyataan ini, bukan berpura-pura batas dan privasi momen dapat dipisahkan.

---

## 3. Mengapa "Lifetime Free Total" Bukan Jawaban

Walaupun terdengar menolong pengguna, menjadikan Jeda & Recovery gratis selamanya memiliki tiga biaya:

### 3.1 Bertentangan dengan posisi paket yang sudah ditetapkan

`subscription-feature-spec.md` §1.1 dan `business-rules.md` §6 baris 161 menempatkan "**fleksibilitas tanpa kuota (pause & recovery)**" sebagai **kemampuan** yang boleh Pro. Yang wajib tersedia di Free adalah *jalan keluarnya*, bukan *kelonggaran tanpa batasnya*. Desain saat ini sudah benar secara arah; yang salah adalah ketatnya angka.

### 3.2 Tidak dapat dibatalkan di kemudian hari (`MR-18`)

> `MR-18`: Kemampuan yang gratis pada rilis perdana tetap gratis. Tidak boleh dikunci, dibatasi, atau dipindahkan ke paket berbayar di kemudian hari.

Keputusan "lifetime free" bukan keputusan 6 bulan — ia **permanen**. Jika fitur ini terbukti menjadi fitur yang paling sering dipakai, tidak akan ada jalan kembali. Jangan mengunci pintu yang belum yakin ingin dikunci.

### 3.3 Mengosongkan salah satu pilar Pro

Fitur Pro yang sudah terdaftar (analytics, arsip export/share, group, reminder, weekly recap) memang cukup, tetapi Jeda & Recovery adalah dua fitur yang paling **sering disentuh** pengguna harian. Menyerahkannya gratis melemahkan alasan membayar di momen yang paling terasa bagi pengguna aktif.

---

## 4. Prinsip Desain yang Diusulkan

Tiga prinsip, dengan turunan implementasi.

### Prinsip 1 — Jalan keluar selalu gratis; kemewahan tetap Pro

Pisahkan dua hal yang selama ini tercampur:

- **Jalan keluar (wajib Free, tanpa batas):** pengguna Free **tidak boleh pernah** menghadapi gembok permanen. Selalu ada cara membuka gembok dan melanjutkan membaca.
- **Kemewahan (Pro):** *rebalancing* jadwal otomatis, penyesuaian berulang, tanpa mikir kuota.

Turunan teknis: **`target_change` adalah jalan keluar gratis dan sudah tidak memakan kuota** (`regenerate.go:79` hanya menyentuh kuota untuk `smart_recovery`; dikonfirmasi `TestRegenerate_TargetChange_DoesNotConsumeSmartRecoveryQuota`). Tugas produk adalah memastikan UI **mengarahkan** ke sini saat kuota recovery habis, sehingga pengguna selalu punya aksi nyata.

### Prinsip 2 — Recovery pertama per plan tidak pernah ditolak

Ubah aturan Free dari:

> 1x per rolling 7 hari (sejak recovery pertama)

menjadi:

> **Recovery pertama di setiap plan: selalu gratis, tanpa batas waktu.** Recovery ke-2 dan seterusnya: 1x per rolling 7 hari.

Alasan:

- Skenario "hari kedua" (user baru, sakit, langsung kena tembok) **hilang sepenuhnya**.
- Masa awal penggunaan — yang paling menentukan retensi — tidak pernah memukul.
- Diferensiasi Pro tetap tajam untuk pengguna yang benar-benar sering terlewat.

Catatan implementasi: aturan ini **hanya bergantung pada `smart_recovery_count == 0`**, yang sudah tersedia. Tidak perlu kolom baru. Lihat §6.

### Prinsip 3 — Saat kuota habis, tanggal adalah pesan; tombol adalah jalan keluar

Penolakan kuota **wajib** memenuhi tiga hal:

1. Pesan menyebut **tanggal kembali**, bukan bahasa "kuota habis".
2. **Tanpa** paywall, harga, banner Pro, atau ajakan upgrade (`§10.2`).
3. Selalu disertai **satu aksi yang benar-benar bekerja**: "Sesuaikan target tanggal sekarang" (`target_change`, bebas kuota).

Pengguna tidak boleh berhenti di layar buntu. Ini pemenuhan `MR-21`: data dan ibadah pengguna bukan alat negosiasi.

---

## 5. Opsi Desain dan Penilaiannya

| # | Desain | Aman dari "muak"? | Masih menjual? | Catatan |
| --- | --- | --- | --- | --- |
| A | Lifetime free total | Sangat aman | ⚠️ Lemah | Bertentangan arah §6; permanen (`MR-18`) |
| B | Status quo: 1x/7 hari sejak recovery pertama | ⚠️ Berisiko | Kuat | Skenario "hari kedua" memukul user baru |
| C | **Recovery pertama selalu aman, sisanya 1x/7 hari** | ✅ Aman | ✅ Kuat | **Rekomendasi utama** |
| D | Seperti C, plus jeda Free dinaikkan (mis. 3x/plan) | ✅ Aman | ✅ Kuat | Konsistensi jeda–recovery |

**Rekomendasi awal: Opsi C**, dengan Opsi D sebagai peninjauan lanjutan bila data menunjukkan batas jeda juga menyentuh pengguna normal.

> **⚠️ Tidak diadopsi.** Saat menelaah lebih dalam ditemukan bahwa `target_change` memakai mesin jadwal yang sama dan sudah bebas kuota, sehingga kuota recovery apa pun (termasuk Opsi C) tidak bermakna. Keputusan akhir: **cabut kuota recovery sepenuhnya** (§0). Seksi di bawah dipertahankan sebagai jejak analisis.

---

## 6. Usulan Perubahan Terukur

> **⚠️ Tidak diadopsi.** Seksi ini adalah usulan awal (Opsi C). Keputusan akhir berbeda: kuota recovery dicabut total, bukan disisakan untuk recovery ke-2+. Lihat §0 untuk implementasi yang benar-benar dilakukan.

### 6.1 Smart Recovery (prioritas utama)

**Aturan baru Free:**

```
Recovery pertama per plan  -> selalu lolos, kapan pun
Recovery ke-2 dan seterusnya -> 1x per rolling 7 hari (gated last_smart_recovery_at)
```

**Perubahan backend minimal** (draft arah, bukan patch final):

```go
// regenerate.go, di dalam blok operation == SmartRecovery
if tier == entitlement.TierFree {
    // Recovery pertama selalu aman; jangan pernah tolak plan yang belum pernah recovery.
    if plan.SmartRecoveryCount > 0 && smartRecoveryWindowActive(plan.LastSmartRecoveryAt, time.Now()) {
        // tolak 422 SMART_RECOVERY_LIMIT_EXCEEDED + nextAvailableAt
    }
}
```

- Bergantung pada `plan.SmartRecoveryCount` yang sudah ada (`entity.go:128`). **Tidak perlu migrasi DB baru.**
- `last_smart_recovery_at` tetap dipakai sebagai gerbang untuk recovery ke-2+.
- Counter tetap di-increment untuk semua paket (telemetri), tidak berubah.

**Perubahan kontrak:** tidak ada perubahan wire selain **hilangnya** sebagian penolakan 422 (kasus plan yang belum pernah recovery). Ini kompatibel mundur — klien lama hanya akan lebih jarang menerima 422.

### 6.2 Jeda (diadopsi sebagian)

Bila data menunjukkan pengguna normal menyentuh batas jeda:

- Naikkan `PauseMaxCount` Free dari 2 ke 3, atau
- Pertimbangkan "jeda pertama per plan tidak menghitung kuota", meniru Prinsip 2.

Belum diusulkan berubah sekarang — cukup dicatat agar kedua fitur tetap konsisten secara filosofi.

> **Status akhir:** `PauseMaxCount` Free **tetap 2** (tidak dinaikkan ke 3). Yang berubah adalah `PauseMaxDays` 3→5 dan `PauseMaxTotalShiftDays` 6→10. Lihat §0.

### 6.3 UI (wajib, terlepas dari pilihan angka)

Lengkapi `docs/documentations/mobile-implementation-smart-recovery-free-vs-pro.md` §5.3 dengan dua elemen:

- Saat kuota habis: pesan tanggal + tombol **"Sesuaikan target tanggal sekarang"** (`target_change`).
- **Tanpa** elemen upsell apa pun.

---

## 7. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Opsi C mengurangi daya jual Pro | Konversi lebih lambat | Data akan menunjukkan; dukungan Pro lain masih ada. Belum dikorbankan apa pun sebelum diukur. |
| Penyalahgunaan "plan baru untuk reset kuota" | Pengguna membuat plan berulang demi recovery gratis | Cap **1 plan aktif** sudah berlaku (`KHATAM_PLAN_ALREADY_ACTIVE`); plan lama harus selesai/dibatalkan. Pantau pola pembuatan plan. |
| Perubahan aturan menyentuh dokumen otoritatif | Inkonsistensi spec | Perubahan ini **wajib** diikuti pembaruan `subscription-feature-spec.md` §2 dan `business-rules.md` §6 lebih dulu. |
| "Lifetime free" diambil sebagai kompromi cepat | Terkunci permanen (`MR-18`) | Dokumen ini menolaknya secara eksplisit dengan alasan. |

---

## 8. Metrik yang Wajib Dipantau Sebelum dan Sesudah

`subscription-feature-spec.md` §11 sudah menetapkan prinsip: *"Kemampuan dengan pemakaian rendah dievaluasi, bukan ditambah."* Untuk Jeda & Recovery, ini metrik minimum:

| Metrik | Kenapa penting | Ambang waspada |
| --- | --- | --- |
| % pengguna Free yang menyentuh `SMART_RECOVERY_LIMIT_EXCEEDED` per bulan | Menentukan apakah kuota terasa | > 5–10% = sinyal bahaya |
| Distribusi `smartRecoveryCount` saat penolakan | Membedakan user baru vs user sering terlewat | Konsentrasi di count rendah = masalah Opsi B |
| Uninstall/retensi setelah penolakan kuota vs yang tidak | Menghubungkan penolakan ke churn | Kenaikan terukur |
| Rasio penggunaan `target_change` setelah penolakan | Mengukur apakah escape hatch benar-benar dipakai | Rendah = UI tidak mengarahkan |
| Konversi ke Pro dalam 30 hari pasca-penolakan | Mengukur daya jual batas | — |

Aturan keputusan: **jangan memperluas atau memperketat apa pun sebelum metrik pertama terukur.**

---

## 9. Urutan Pelaksanaan yang Diusulkan

1. **Diskusi produk** atas dokumen ini; pilih Opsi C (atau C+D).
2. **Bila disetujui:** perbarui `subscription-feature-spec.md` §2 dan `business-rules.md` §6 **lebih dulu** (dokumen otoritatif mengikuti keputusan produk).
3. **Backend:** ubah gerbang kuota Free menjadi bergantung `SmartRecoveryCount > 0` (§6.1). Tambah unit test meniru `TestRegenerate_SmartRecovery_*` yang ada.
4. **Mobile:** tambahkan tombol escape hatch + pastikan tidak ada upsell di momen missed (§6.3).
5. **Rilis bertahap** dengan instrumen metrik §8 aktif sejak hari pertama.
6. **Tinjau 30–60 hari** untuk memutuskan perluasan (jeda) atau berhenti.

---

## 10. Ringkasan untuk Pengambil Keputusan

- **Jangan** jadikan Jeda & Recovery gratis selamanya. Itu mengosongkan pilar Pro dan mengunci diri permanen (`MR-18`).
- **Jangan** biarkan status quo tanpa perubahan. Status quo memukul pengguna baru di momen paling rapuh.
- **Lakukan:** recovery pertama selalu aman, sisanya 1x/7 hari; jalan keluar `target_change` selalu tersedia; penolakan berbahasa tanggal, tanpa paywall.
- **Ukur dulu**, perluas kemudian. Ini konsisten dengan filosofi tim yang sudah tertulis di §11.

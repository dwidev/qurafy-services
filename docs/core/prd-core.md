# PRD Core — Qurafy (MVP)

**Versi:** 3.0 (konsolidasi)
**Status:** MVP sudah dikerjakan dan berjalan
**Sifat dokumen:** Kebutuhan bisnis inti. Ringkas dengan sengaja — detail pelaksanaan ada di dokumen teknis.
**Rujukan:** `docs/core/business-rules.md` (register tunggal aturan bisnis) · `docs/core/prd-next-phase.md` (fase berikutnya) · `docs/core/subscription-feature-spec.md` (langganan) · `docs/core/api-contract.md` (kontrak antarmuka) · `docs/core/backend-requirements.md` (aturan teknis)

> **Aturan presedensi:** Teks aturan bisnis inti produk kini tinggal di `docs/core/business-rules.md` §2 (`BR-CORE-1` … `BR-CORE-9`). Aturan itu **hanya boleh diperluas**, tidak boleh dikurangi, oleh dokumen lain. Bila ada pertentangan antara register itu dan dokumen lain, register yang menang.

---

## 1. Latar Belakang dan Posisi Produk

Qurafy dibangun karena kebutuhan yang sederhana tetapi jarang dipenuhi aplikasi Al-Qur'an: kemampuan untuk benar-benar **menyelesaikan** target khatam, bukan sekadar membaca tanpa arah.

Kebanyakan aplikasi berhenti di level pembaca — menampilkan teks, terjemahan, dan audio — tetapi tidak menjawab pertanyaan paling praktis yang muncul setiap hari:

> **"Hari ini saya harus membaca sampai mana agar target khatam saya tercapai?"**

Qurafy diposisikan sebagai **pendamping perjalanan khatam**, bukan pembaca biasa.

> **"Plan the reading, not just display the Quran."**
> Pembaca adalah alat. **Rencana khatam adalah produk intinya.**

Seluruh keputusan desain mengikuti satu prinsip: layanan ini adalah **sumber kebenaran** atas jadwal, kemajuan, dan penyelesaian bacaan. Aplikasi mobile tidak pernah menjadi otoritas status.

---

## 2. Target Pengguna

Muslim yang ingin membaca Al-Qur'an secara teratur dengan target khatam yang ia tentukan sendiri.

- _"Saya ingin khatam dalam 30 hari."_
- _"Saya sudah sampai halaman 120, mau lanjut sampai selesai dalam 20 hari."_

---

## 3. Tujuan MVP

1. Pengguna membuat target khatam dari posisi awal dan tanggal target.
2. Sistem menghasilkan jadwal bacaan harian secara otomatis.
3. Pengguna selalu tahu bacaan hari ini, kapan saja.
4. Pengguna membaca Al-Qur'an di dalam aplikasi.
5. Mode Fokus membatasi bacaan pada konten hari itu saja.
6. Sistem mencatat bacaan sebenarnya, dan mengizinkan lebih dari satu sesi per hari.
7. Pengguna melihat kemajuan khatamnya secara keseluruhan.
8. Sistem mengenali hari yang terlewat.
9. Pengguna dapat menyesuaikan rencana dari posisi bacaan terakhir tanpa kehilangan riwayat.
10. Pengguna menyelesaikan khatamnya.

---

## 4. Di Luar Cakupan MVP

**Masih belum dijadwalkan:** pelacak hafalan (hifz), pelacak kebiasaan, pemindaian posisi khatam melalui kamera (OCR), dan autentikasi email/sandi beserta OTP.

**Sudah selesai setelah MVP:** simpanan ayat (favorit, penanda, catatan tadabbur), wawasan bacaan (rentetan hari, grafik, perbandingan, kecepatan baca), audio murottal, dan catatan refleksi harian yang terenkripsi.

**Dijadwalkan di dokumen lain:** pengingat harian, mode jeda, arsip khatam, kartu ayat untuk berbagi, khatam bareng, dan mode Ramadan → `docs/core/prd-next-phase.md`. Langganan → `docs/core/subscription-feature-spec.md`.

---

## 5. Alur Inti Pengguna

```
Masuk (Google) → Buat rencana khatam
   → Pilih posisi awal → Pilih tanggal target
   → Sistem membuat jadwal harian → Bacaan hari ini
   → Mode Fokus → Selesaikan bacaan → Kemajuan diperbarui
   → (berulang setiap hari) → Khatam selesai  🎉
```

---

## 6. Fitur Inti

### 6.1 Autentikasi

Masuk dengan Google melalui Firebase Authentication. Setelah verifikasi berhasil, layanan menerbitkan token akses berumur pendek dan token pembaruan berumur panjang. Token pembaruan disimpan dalam bentuk hash, tidak pernah mentah. Keluar berarti token pembaruan dicabut dan token akses yang masih berlaku dimasukkan daftar hitam sampai kedaluwarsa.

Di sisi aplikasi: token akses disuntikkan otomatis pada setiap permintaan, dan kegagalan karena token kedaluwarsa harus diperbarui sekali saja — permintaan yang gagal bersamaan tidak boleh memicu beberapa pembaruan sekaligus.

### 6.2 Pembaca Al-Qur'an

Layanan berperan sebagai perantara dan penyimpan sementara konten Al-Qur'an, bukan sumber data primer. Konten yang didukung: surah, ayat, juz, halaman, terjemahan, dan transliterasi. Dua mode tampilan: per ayat dan menyerupai mushaf.

Pengaturan pembaca disimpan per pengguna: tema, mode tampilan, ukuran dan jenis huruf Arab, pilihan qari, tampil terjemahan, dan tampil transliterasi.

### 6.3 Rencana Khatam — definisi

Rencana khatam menentukan bagaimana pengguna menyelesaikan Al-Qur'an sampai tanggal target tertentu.

> **Aturan inti:** satu pengguna hanya boleh memiliki **satu rencana khatam aktif** pada satu waktu. Rencana lama yang sudah selesai atau dibatalkan tetap disimpan sebagai riwayat.

### 6.4 Membuat rencana

Pengguna menentukan posisi awal (juz, surah beserta ayat, atau halaman) dan tanggal target. Sistem menghitung sisa hari dari tanggal mulai sampai tanggal target.

### 6.5 Pembentukan jadwal

```
Sisa konten Al-Qur'an ÷ Sisa hari → Target bacaan harian
```

Satuan distribusi yang dipakai konsisten adalah **halaman**, karena paling mudah divalidasi dan dipahami pengguna. Nomor ayat dipakai sebagai penanda presisi tambahan pada posisi bacaan. Hasilnya: satu jadwal per hari, dari tanggal mulai sampai tanggal target.

### 6.6 Batas bacaan harian (aturan keras)

> Pengguna **hanya dapat menyelesaikan bacaan yang termasuk jadwal hari itu.** Menelusuri pembaca secara bebas tetap boleh untuk rujukan, tetapi penyelesaian hanya sah untuk rentang hari berjalan.

### 6.7 Sesi bacaan

Satu hari boleh memiliki banyak sesi, karena pengguna dapat membaca terputus-putus:

```
Target hari 1: halaman 1 → 20
  Sesi #1: halaman 1 → 10
  Sesi #2: halaman 11 → 15
Bacaan sebenarnya: halaman 1 → 15   (belum mencapai target)
```

Sesi bacaan menyimpan kenyataan yang terjadi, terpisah dari target pada jadwal.

### 6.8 Status jadwal

Hanya dua nilai yang disimpan: **selesai** dan **terlewat**. Status "belum selesai dan belum lewat waktunya" dihitung saat dibutuhkan, tidak pernah disimpan.

- **Selesai** — seluruh target hari itu terbaca. Layanan memvalidasi ini; klaim aplikasi tidak pernah dipercaya begitu saja.
- **Terlewat** — tanggalnya sudah lewat dan target belum tercapai. Bacaan yang sudah tercatat **tetap tersimpan dan tidak dihapus**.

### 6.9 Penyesuaian rencana

Dipicu pengguna ketika keadaan sebenarnya tidak lagi sesuai jadwal, misalnya karena ada hari yang terlewat.

```
Posisi bacaan terakhir yang nyata + sisa konten + sisa hari
    → jadwal baru, dihitung dari hari ini
```

> **Aturan penting:** penyesuaian **tidak pernah menghapus riwayat bacaan**. Yang berubah hanya jadwal untuk hari ini dan seterusnya. Bacaan yang sudah tercatat tidak pernah dianggap belum dibaca.

### 6.10 Mengubah tanggal target

Pengguna dapat mengubah tanggal target kapan saja pada rencana yang sedang aktif. Perubahan itu memicu penyesuaian jadwal berbasis posisi bacaan terkini, dan riwayat bacaan tetap dipertahankan.

### 6.11 Penyelesaian khatam

Ketika seluruh konten dari posisi awal sampai akhir Al-Qur'an selesai dibaca, rencana berubah status menjadi selesai, dan pengguna melihat ringkasan penyelesaian: jumlah hari, jumlah ayat, dan tanggal selesai.

### 6.12 Batasan satu rencana aktif

Bila pengguna mencoba membuat rencana baru saat masih ada rencana aktif, sistem menampilkan pilihan: batalkan rencana lama, atau pertahankan rencana lama dan urungkan pembuatan rencana baru.

```
Ada rencana aktif → pengguna membuat rencana baru → tampilkan konfirmasi
   → pilih: batalkan rencana lama  ATAU  pertahankan dan batalkan yang baru
   → bila dibatalkan → rencana lama berstatus dibatalkan (riwayatnya tetap ada)
                      → rencana baru menjadi rencana aktif
```

Batasan ini ditegakkan di dua lapisan: aturan pada data dan pemeriksaan pada logika layanan. Tidak boleh hanya bergantung pada salah satunya.

### 6.13 Ringkasan rencana

Halaman rincian rencana membutuhkan banyak data sekaligus: rencana aktif, kemajuan terhitung (persentase, sisa hari, rentetan hari), jadwal hari ini, seluruh daftar jadwal, dan status per hari untuk kalender konsistensi.

Agar aplikasi tidak perlu memanggil banyak permintaan terpisah untuk satu halaman, layanan menyediakan satu ringkasan gabungan khusus halaman itu. Prinsipnya:

- Murni tambahan untuk membaca — bukan pengganti permintaan yang sudah ada.
- Seluruh angka turunan dihitung di layanan, bukan di aplikasi, agar hanya ada satu sumber kebenaran.
- Tidak ada aturan bisnis baru di dalamnya; ia hanya menyusun data yang sudah ada.

---

## 7. Model Domain

```
User (1) ──── (0..1) Rencana Khatam aktif
                     │
                     └── (1..N) Jadwal Harian
                                    │
                                    └── (0..N) Sesi Bacaan

User (1) ──── (0..1) Pengaturan Pengguna
```

| Entitas | Isi pokok |
| --- | --- |
| **User** | Identitas dari Firebase, nama, surel, gambar profil |
| **UserSettings** | Tema, mode tampilan, ukuran dan jenis huruf Arab, qari, tampil terjemahan dan transliterasi |
| **KhatamPlan** | Pemilik, label, posisi awal, sumber posisi awal, tanggal mulai, tanggal target, status (aktif / selesai / dibatalkan) |
| **PlanSchedule** | Rencana induk, urutan hari, tanggal, posisi awal dan akhir, status (selesai / terlewat, boleh kosong) |
| **ReadingSession** | Jadwal induk, posisi awal dan akhir, waktu mulai dan selesai, durasi |

**Posisi bacaan** disimpan sebagai satu bentuk yang sama di seluruh sistem, dipakai di posisi awal rencana, posisi awal dan akhir jadwal, serta posisi awal dan akhir sesi bacaan:

```json
{ "page": 120, "surah": 5, "verse": 32, "juz": 6 }
```

Halaman adalah satuan utama untuk perhitungan jadwal; surah, ayat, dan juz dipakai untuk presisi dan tampilan.

Bentuk rinci skema, kolom, dan batasan ada di `docs/core/backend-requirements.md` §4.

---

## 8. Aturan Bisnis Inti

> **Aturan bisnis kini terpusat di `docs/core/business-rules.md` §2 (`BR-CORE-1` … `BR-CORE-9`).** Bagian ini sengaja tidak lagi menyalin teks aturannya; dokumen ini adalah PRD (latar, target pengguna, alur, fitur), sedangkan teks aturan mengikat tinggal di register tunggal itu.

Aturan inti berikut wajib ditegakkan di dalam kode, bukan hanya ditulis di dokumen. Setiap aturan wajib memiliki pengujian.

- Satu pengguna hanya memiliki satu rencana khatam **aktif** (`BR-CORE-1`).
- Riwayat bacaan **tidak pernah** dihapus atau diubah (`BR-CORE-2`).
- Jadwal yang sudah lampau **tidak pernah** diubah (`BR-CORE-3`).
- Status jadwal hanya **selesai** atau **terlewat** (`BR-CORE-4`).
- Penyelesaian **divalidasi sistem**, bukan klaim pengguna (`BR-CORE-5`).
- Layanan ini **sumber kebenaran** atas kemajuan dan penyelesaian (`BR-CORE-6`).
- Penyelesaian berjalan **utuh**: berhasil seluruhnya atau tidak sama sekali (`BR-CORE-7`).
- Permintaan yang **diulang tidak menghasilkan pencatatan ganda** (`BR-CORE-8`).
- Kesalahan wajar dikembalikan sebagai **pesan yang jelas** (`BR-CORE-9`).

Dua rincian turunan yang tetap berlaku penuh sebagai konsekuensinya: jadwal berstatus **selesai** hanya jika seluruh target hari itu tuntas (turunan `BR-CORE-5`/`BR-CORE-6`), dan penyesuaian rencana menghitung ulang jadwal dari **posisi bacaan nyata terakhir**, bukan dari target lama (turunan `BR-CORE-3`).

---

## 9. Arsitektur dan Pembagian Tanggung Jawab

```
Aplikasi mobile (Flutter) → Layanan (Go) → PostgreSQL
                                   ↓
                            Redis → sumber konten Al-Qur'an
```

- Lapisan penyajian menerima permintaan, memvalidasi, memanggil logika, lalu menyusun jawaban. Tidak ada aturan bisnis di lapisan ini.
- Logika bisnis tidak bergantung pada kerangka kerja maupun penggerak data; ia hanya berbicara lewat antarmuka penyimpanan.
- Penyimpanan sementara dipakai untuk konten Al-Qur'an, pembatasan laju permintaan, dan pencegahan pencatatan ganda.
- Tidak ada penyelarasan luring. Semua perubahan dikirim langsung ke layanan, dan status selalu mengikuti jawaban layanan.

Rincian struktur, aturan penulisan kode, dan penggunaan penyimpanan sementara ada di `docs/core/backend-requirements.md`.

### 9.1 Keutuhan dan pencegahan pengulangan

Penyelesaian bacaan adalah operasi berlapis yang harus berjalan **sebagai satu kesatuan**: berhasil seluruhnya atau tidak sama sekali. Tidak boleh terjadi jadwal berstatus selesai sementara kemajuan belum diperbarui.

Operasi penyelesaian dan pembuatan sesi harus aman terhadap pengiriman ulang, misalnya karena koneksi terputus. Pengguna mengirim satu penanda permintaan untuk setiap tindakan, dan penanda itu dipakai untuk mencegah pencatatan ganda.

---

## 10. Kontrak dan Aturan Teknis

Dokumen ini sengaja berhenti pada batas bisnis.

- **Kontrak antarmuka** — bentuk permintaan, jawaban, dan format kesalahan: `docs/core/api-contract.md`. Dokumen itu satu-satunya sumber kebenaran, dipakai bersama aplikasi mobile. Jangan ubah bentuknya tanpa memperbarui dokumen itu lebih dulu.
- **Aturan teknis** — arsitektur, praktik penulisan kode, desain basis data, dan penggunaan penyimpanan sementara: `docs/core/backend-requirements.md`.
- **Pilihan teknologi** — `docs/core/backend-tech-stack.md`.

---

## 11. Status dan Arah Berikutnya

Seluruh alur inti pada §5 sudah berjalan, termasuk alur penuh dari masuk, membuat rencana, menerima jadwal harian, membaca, mencatat, melihat kemajuan, sampai menyelesaikan khatam.

Keadaan pengujian dan utang teknis dicatat di `docs/core/backend-roadmap.md`.

Arah pengembangan berikutnya tidak lagi ditentukan dokumen ini:

- **Fitur fase berikutnya** (pengingat, mode jeda, arsip khatam, kartu ayat, khatam bareng, mode Ramadan) → `docs/core/prd-next-phase.md`; aturan bisnisnya di `docs/core/business-rules.md`
- **Langganan Qurafy Pro** (paket, harga, garis merah, aturan langganan) → `docs/core/subscription-feature-spec.md`; garis merah `MR-*` di `docs/core/business-rules.md` §6
- **Seluruh aturan bisnis (register tunggal)** → `docs/core/business-rules.md`

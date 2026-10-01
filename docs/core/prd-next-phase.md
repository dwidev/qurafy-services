# PRD Next Phase — Qurafy Pasca-MVP

**Versi:** 3.0 (konsolidasi)
**Status:** Menunggu persetujuan pemilik produk
**Cakupan:** Enam fitur pasca-MVP dan rencana rilisnya
**Sifat dokumen:** Kebutuhan bisnis. Tidak memuat rincian teknis, bentuk data, atau pilihan teknologi.
**Rujukan:** `docs/core/prd-core.md` (aturan inti produk) · `docs/core/subscription-feature-spec.md` (paket dan langganan) · `docs/core/api-contract.md` · `docs/core/backend-requirements.md`

> **Aturan presedensi:** Aturan bisnis inti pada `docs/core/prd-core.md` §8 tetap mengikat dan **hanya boleh diperluas**. Bila dokumen ini bertentangan dengan dokumen itu, aturan inti yang menang.

Dokumen ini menggantikan `docs/business-roadmap-post-mvp.md` dan `docs/prd-post-mvp.md` yang sudah dihapus. Pembagian paket Gratis dan Pro tidak lagi ditulis di sini — sumbernya `docs/core/subscription-feature-spec.md`.

---

## 0. Latar Belakang Pasca-MVP

### 0.1 Empat sebab pengguna berhenti

MVP menjawab pertanyaan pertama pengguna: *"bagaimana saya bisa mengkhatamkan Al-Qur'an dengan jadwal yang jelas?"* Pertanyaan kedua belum terjawab: *"kenapa saya harus tetap bersama Qurafy sampai khatam selesai?"*

Perjalanan khatam berlangsung dari 30 hari sampai lebih dari satu tahun. Dalam rentang itu pengguna berhenti karena empat sebab, dan tidak satu pun karena kekurangan fitur:

1. **Lupa.** Tidak ada yang mengingatkan, jadwal menumpuk, lalu terasa mustahil dan ditinggalkan.
2. **Hidup tidak bisa diprediksi.** Sakit, safar, pekerjaan, atau halangan lain. Satu-satunya jalan keluar adalah membatalkan rencana, dan membatalkan berarti mengakhiri perjalanan.
3. **Rasa bersalah.** Hari yang terlewat ditampilkan sebagai kegagalan, bukan sebagai sesuatu yang bisa dibereskan.
4. **Tidak ada jejak.** Setelah khatam, tidak ada yang tersisa untuk dikenang, dan tidak ada alasan memulai lagi.

### 0.2 Janji yang tidak boleh dilanggar

Qurafy sudah melampaui cakupan MVP awal. Yang **sudah berjalan dan dinikmati pengguna tanpa biaya**: pembaca Al-Qur'an beserta terjemahan dan audio murottal, simpanan ayat (favorit, penanda, catatan tadabbur), wawasan bacaan (rentetan hari, grafik mingguan, perbandingan bulanan, waktu baca terbaik, kecepatan baca), dan catatan refleksi harian yang terenkripsi.

> **Yang gratis saat rilis, tetap gratis sesudahnya.** Dokumen ini tidak boleh mencabut, membatasi, atau memindahkan kemampuan itu ke paket berbayar di kemudian hari. Aplikasi belum dirilis dan belum punya pengguna, sehingga aturan ini adalah komitmen ke depan, bukan perbaikan masa lalu. Garis merahnya ada di `docs/core/subscription-feature-spec.md` §4 dan §7.2.

Satu prinsip menaungi seluruh dokumen dan mengalahkan pertimbangan lain, termasuk pertimbangan bisnis:

> **Data ibadah pengguna bersifat permanen.** Riwayat bacaan, jadwal lampau, catatan, dan refleksi tidak pernah dihapus, tidak pernah ditimpa, dan tidak pernah disandera — tidak oleh perubahan rencana, tidak oleh proses pemulihan, dan tidak oleh berakhirnya langganan.

---

## 1. Ringkasan Produk Pasca-MVP

### 1.1 Visi lanjutan

> **Dari membantu menyelesaikan, menjadi menemani sampai tuntas — lalu menemani lagi.**

MVP membuat perjalanan khatam mungkin dimulai. Fase berikutnya membuat perjalanan itu tidak berhenti, tidak menyiksa saat hidup tidak berjalan sesuai rencana, meninggalkan jejak yang bisa dikenang, dan bisa dijalani bersama orang lain.

### 1.2 Tiga segmen yang belum terlayani

| Segmen | Ciri | Yang ia butuhkan | Fitur penjawab |
| --- | --- | --- | --- |
| **Yang hidupnya tidak terduga** | Pernah gagal menyelesaikan rencana karena sakit, safar, atau pekerjaan | Cara berhenti sebentar tanpa merasa gagal | Mode Jeda (§6) |
| **Yang butuh ditemani** | Motivasi turun setelah minggu kedua | Diingatkan pada waktu yang ia pilih sendiri | Pengingat Harian (§5) |
| **Yang berjalan bersama** | Keluarga, majelis, lingkaran pertemanan | Menjalani khatam bersama orang lain | Khatam Bareng (§10), Mode Ramadan (§11) |

### 1.3 Tujuan pasca-MVP

1. Menurunkan jumlah pengguna yang berhenti di tengah perjalanan khatam.
2. Menurunkan jumlah pembatalan rencana, dengan menyediakan jalan tengah antara "terus" dan "berhenti total".
3. Menjaga pengalaman hari terlewat tetap terasa dapat dibereskan, tanpa rasa bersalah dan tanpa kehilangan kendali.
4. Memberi pengguna jejak permanen atas setiap khatam yang diselesaikan.
5. Menyediakan alasan membuka Qurafy di luar kewajiban harian.
6. Membuka jalur pertumbuhan melalui pengguna sendiri, tanpa iklan.
7. Membangun jalur pendapatan yang tidak membebani ibadah pengguna.

### 1.4 Di luar cakupan dokumen ini

- Hifz / pelacak hafalan.
- Pelacak kebiasaan di luar bacaan Al-Qur'an.
- Pemindaian posisi khatam melalui kamera (OCR).
- Pengingat yang berdiri sendiri di luar rencana khatam — bertentangan dengan aturan satu rencana aktif.
- Unduhan untuk luring: aplikasi belum memilikinya, dan menambahkannya berarti membangun kemampuan baru yang hanya berguna bagi sebagian kecil pengguna.
- Buku kenangan tercetak, laporan tahunan berbentuk barang fisik, atau produk cetak lain.
- Paket keluarga, paket lembaga, paket sekolah, dan kerja sama masjid.
- Qadha / pilihan cara menyusul bacaan (§7).

---

## 2. Aturan yang Mengikat Semua Fitur

### 2.1 Lima prinsip produk

1. **Ibadah lebih dulu, aplikasi kemudian.** Qurafy mendampingi, bukan menilai. Tidak ada fitur yang membuat pengguna merasa ditegur, dipermalukan, atau dihakimi.
2. **Tidak ada data ibadah yang hilang.** Riwayat, jadwal lampau, catatan, dan refleksi bersifat permanen.
3. **Nilai dulu, permintaan kemudian.** Notifikasi, ajakan, dan tawaran hanya muncul saat memberi manfaat nyata.
4. **Kesederhanaan sebagai bentuk penghormatan.** Setiap fitur harus dapat dipahami tanpa penjelasan panjang.
5. **Keberhasilan diukur sampai khatam, bukan sampai pengguna membuka aplikasi.**

### 2.2 Batasan MVP yang tetap berlaku

| ID | Aturan | Catatan pada dokumen ini |
| --- | --- | --- |
| **BR-CORE-1** | Satu pengguna hanya memiliki satu rencana khatam aktif | Rencana yang dijeda **tetap** rencana aktif (§6.4) |
| **BR-CORE-2** | Riwayat bacaan tidak pernah dihapus atau diubah | Berlaku mutlak untuk Mode Jeda, pemulihan hari terlewat, Khatam Bareng, dan berakhirnya langganan |
| **BR-CORE-3** | Jadwal yang sudah lampau tidak pernah diubah | Mengubah target dan pemulihan hanya menyentuh hari ini ke depan |
| **BR-CORE-4** | Status jadwal hanya selesai atau terlewat | Mode jeda tidak menambah status baru |
| **BR-CORE-5** | Penyelesaian divalidasi sistem, bukan klaim pengguna | Berlaku juga untuk kemajuan kelompok |
| **BR-CORE-6** | Layanan ini sumber kebenaran atas kemajuan dan penyelesaian | Berlaku juga untuk kemajuan kelompok |
| **BR-CORE-7** | Penyelesaian berjalan utuh: berhasil seluruhnya atau tidak sama sekali | Tidak berubah |
| **BR-CORE-8** | Permintaan yang diulang tidak menghasilkan pencatatan ganda | Berlaku untuk pencatatan dari pengingat, kartu ayat, dan kelompok |
| **BR-CORE-9** | Kesalahan wajar dikembalikan sebagai pesan yang jelas | Berlaku untuk seluruh fitur baru |

### 2.3 Larangan mengubah atau menghapus masa lalu

1. **Dilarang menghapus** riwayat bacaan, jadwal lampau, catatan, atau refleksi — termasuk saat menjeda, mengulang, membatalkan, atau berhenti berlangganan.
2. **Dilarang menimpa** catatan atau refleksi pengguna, termasuk untuk memperbaiki tampilan.
3. **Dilarang menahan** data pengguna sebagai syarat pembayaran.

---

## 3. Metrik Bisnis

### 3.1 Metrik utama

**Tingkat Penyelesaian Khatam** — persentase rencana yang berakhir dengan status khatam, dibandingkan yang dibatalkan atau berhenti tanpa keputusan. Inilah satu-satunya angka yang menunjukkan Qurafy benar-benar bekerja.

### 3.2 Metrik pendukung per fitur

| Fitur | Metrik utama | Yang ingin dibuktikan |
| --- | --- | --- |
| Pengingat (§5) | Tingkat pengaktifan; bacaan harian selesai pada 30 hari pertama | Pengguna bersedia ditemani, dan pendampingan menaikkan kebiasaan |
| Mode Jeda (§6) | Jumlah pembatalan rencana; jumlah jeda yang berakhir dengan kembali membaca | Pengguna memilih berhenti sebentar, bukan berhenti selamanya |
| Arsip Khatam (§8) | Jumlah khatam per pengguna; tingkat memulai khatam kedua | Jejak membuat pengguna kembali |
| Kartu Ayat (§9) | Tingkat berbagi per pengguna aktif; pengguna baru dari tautan berbagi | Pengguna menjadi jalur pertumbuhan |
| Khatam Bareng (§10) | Jumlah kelompok aktif; pengguna baru dari undangan; retensi kelompok vs individu | Berjalan bersama lebih tahan lama |
| Mode Ramadan (§11) | Pengguna baru pada periode Ramadan; retensi 30 dan 60 hari setelah Idulfitri | Lonjakan musiman menjadi pengguna tetap |
| Pusat Pemberitahuan (§12) | Tingkat pembukaan mutiara ayat; jumlah pencapaian yang benar-benar dirayakan | Daftar pemberitahuan dipakai kembali, bukan dibiarkan kosong |

### 3.3 Kebutuhan pengukuran

> **Setiap fitur pada dokumen ini wajib memiliki cara pengukurannya sebelum dirilis.** Fitur yang tidak dapat diukur tidak dapat dievaluasi, dan tidak boleh masuk rilis berikutnya tanpa alasan yang dicatat.

---

# BAGIAN I — TUJUH FITUR PASCA-MVP

---

## 4. Peta Fitur

### 4.1 Fase rilis

| Fase | Fitur | Hasil bisnis yang diharapkan |
| --- | --- | --- |
| **Fase A** | Pengingat (§5), Mode Jeda (§6), Arsip Khatam (§8) | Pengguna tidak berhenti di tengah perjalanan |
| **Fase B** | Kartu Ayat untuk Berbagi (§9) | Nilai harian dan jalur pertumbuhan |
| **Fase C** | Khatam Bareng (§10), Mode Ramadan (§11) | Komunitas dan musim permintaan tertinggi |
| **Fase E** | Pusat Pemberitahuan (§12) | Alasan kembali membuka aplikasi di luar kewajiban harian |

### 4.2 Alasan urutan rilis

Fase A menahan pengguna yang sudah ada. Fase B memperkuat nilai dan mendatangkan pengguna baru. Fase C memperbesar skala. Fase E memberi tempat bagi nilai yang sudah dikirim agar tidak lewat begitu saja.

> **Fase C tidak boleh dimulai sebelum Fase A selesai.** Mengerjakan komunitas dan musim sebelum menahan pengguna sama dengan menuang air ke ember bocor.

### 4.3 Ketergantungan antar fitur

- **Mode Jeda (§6)** melengkapi pemulihan hari terlewat yang sudah berjalan, bukan menggantikannya.
- **Arsip Khatam (§8)** bergantung pada penyelesaian khatam yang sudah ada; ia tidak menambah cara menyelesaikan.
- **Kartu Ayat (§9)** memakai pembaca dan simpanan ayat yang sudah ada.
- **Khatam Bareng (§10)** bergantung pada Arsip Khatam dan pemulihan hari terlewat yang sudah berjalan.
- **Mode Ramadan (§11)** berdiri di atas seluruh fitur sebelumnya; ia kemasan musiman, bukan mesin baru.
- **Pusat Pemberitahuan (§12)** memakai ulang mesin pengiriman Pengingat (§5) dan membaca keadaan yang sudah dihitung Arsip Khatam (§8) dan statistik bacaan. Ia tidak menambah mesin pengiriman kedua.

### 4.4 Hubungan dengan paket Gratis dan Pro

Ketujuh fitur ini **tersedia di paket Gratis**. Yang dibuka Pro adalah kedalaman, skala, dan kenyamanan di dalamnya — bukan akses ke fiturnya. Matriks lengkapnya ada di `docs/core/subscription-feature-spec.md` §6; setiap fitur di bawah hanya menyebut pembagiannya sekilas pada sub-bagian terakhir.

Prinsip pembatasnya satu: **perjalanan gratis harus tetap utuh dan menyenangkan.**

---

## 5. Pengingat Harian

### 5.1 Masalah

Setelah minggu pertama, pengguna tidak lagi membuka aplikasi atas kemauan sendiri. Bacaan tertinggal tanpa disadari, jarak antara kenyataan dan target melebar, dan saat akhirnya membuka Qurafy, tumpukan itu terasa mustahil. Masalahnya bukan kurang niat, melainkan tidak ada yang mengingatkan pada saat yang tepat.

### 5.2 Tujuan bisnis

Mengubah Qurafy dari aplikasi yang harus diingat menjadi pendamping yang mengingatkan. Sasaran: menaikkan jumlah pengguna yang menyelesaikan bacaan harian pada 30 hari pertama, dan menaikkan retensi hari ke-30.

### 5.3 Nilai yang diterima pengguna

Pengguna memilih satu jam yang paling memungkinkan untuk membaca. Qurafy mengingatkan pada jam itu, sesuai zona waktu pengguna, dengan bahasa yang mengundang. Pengguna dapat menunda, melewati hari ini, atau mengubah jamnya kapan saja — dan memadamkannya dengan satu langkah.

### 5.4 Aturan bisnis

1. **BR-REM-1 — Pengingat bersifat pilihan pengguna.** Tidak pernah aktif dengan sendirinya. Penawaran muncul setelah rencana pertama dibuat, bukan saat aplikasi pertama dibuka.
2. **BR-REM-2 — Batas atas frekuensi.** Paket Gratis maksimal satu pengingat per hari; paket Pro maksimal tiga per hari.
3. **BR-REM-3 — Pengingat tambahan wajib dinyalakan satu per satu.** Tidak ada paket yang menyalakannya otomatis.

> **Yang dibeli Pro adalah pengingat yang tepat sasaran, bukan pengingat yang lebih banyak.** Pengingat Pro bersifat kontekstual: menjelang akhir pekan, atau saat bacaan mulai tertinggal.

4. **BR-REM-4 — Jam tenang dipatuhi semua paket.** Pengingat yang jatuh pada jam tenang digeser ke waktu terdekat yang diizinkan, atau dibatalkan bila tidak ada waktu yang layak.
5. **BR-REM-5 — Isi pengingat bersifat mengundang.** Dilarang memakai bahasa yang menyalahkan, menakut-nakuti, menyebut kegagalan, atau membandingkan pengguna dengan orang lain.
6. **BR-REM-6 — Pengingat dapat dipadamkan dengan satu langkah**, dari dalam pengingat itu sendiri.
7. **BR-REM-7 — Pengingat tidak memuat data sensitif**, termasuk isi catatan tadabbur dan refleksi pribadi.
8. **BR-REM-8 — Pengingat selalu terikat pada rencana yang berjalan.** Bila rencana dijeda, pengingat mengikuti keadaan jeda; bila rencana selesai atau dibatalkan, pengingat berhenti.
9. **BR-REM-9 — Pengingat mengikuti zona waktu pengguna**, dan menyesuaikan diri bila pengguna berpindah zona waktu.
10. **BR-REM-10 — Pengingat tidak dikirim saat pengguna sudah membaca hari itu**, kecuali pengguna menyalakan pengingat tambahan untuk tujuan lain.
11. **BR-REM-11 — Setiap pengingat mencatat apakah ia berguna** (dibaca dalam waktu wajar setelah dikirim), agar kualitas isi dan jam kirim dapat dievaluasi tanpa mengganggu pengguna.

### 5.5 Kriteria penerimaan

- ✓ Pengguna dapat menyalakan pengingat dan memilih jam kirimnya, dan pengingat tiba pada jam itu menurut zona waktunya.
- ✓ Pengingat tidak pernah tiba pada jam tenang yang pengguna tetapkan.
- ✓ Pengguna dapat memadamkan pengingat dalam satu langkah dari dalam pengingat itu sendiri.
- ✓ Tidak ada pengingat yang memakai kata menyalahkan atau menyebut jumlah hari kegagalan dengan nada menghakimi.
- ✓ Pengguna yang sudah membaca hari itu tidak menerima pengingat biasa.
- ✓ Pengguna Gratis tidak pernah menerima lebih dari satu pengingat per hari, dan pengguna Pro tidak pernah lebih dari tiga.
- ✓ Pengingat berhenti dengan sendirinya saat rencana dijeda, selesai, atau dibatalkan.

### 5.6 Paket

Pengingat harian tunggal gratis. Pro menambahkan pengingat kontekstual dan pilihan nada, dengan batas tiga per hari dan kewajiban menyalakan tiap pengingat satu per satu. Rincian di `docs/core/subscription-feature-spec.md` §6.2.

### 5.7 Risiko dan metrik

Risiko utama: pengingat berlebihan merusak kepercayaan, dan pemadaman permanen jauh lebih sulit dipulihkan daripada pengaktifan pertama. Mitigasi: batas frekuensi, jam tenang, dan evaluasi bahasa sebelum rilis.

Metrik: tingkat pengaktifan, bacaan harian selesai pada 30 hari pertama, retensi hari ke-30, dan jumlah pemadaman.

---

## 6. Mode Jeda

### 6.1 Masalah

Hidup tidak dapat dijadwalkan. Sakit, safar, masa nifas, atau pekerjaan padat membuat pengguna tertinggal beberapa hari atau minggu. Satu-satunya pilihan saat ini adalah membatalkan rencana — dan membatalkan terasa seperti menyerah, padahal pengguna hanya perlu berhenti sebentar. Akibatnya pengguna memilih satu dari dua hal yang sama-sama buruk: berjalan dengan jadwal menumpuk, atau berhenti dan tidak kembali.

### 6.2 Tujuan bisnis

Menyediakan jalan tengah antara "terus seolah tidak terjadi apa-apa" dan "berhenti total". Sasaran: menurunkan jumlah pembatalan rencana, dan menaikkan jumlah pengguna yang kembali membaca setelah masa jeda.

### 6.3 Nilai yang diterima pengguna

Pengguna memilih jeda sampai tanggal tertentu. Perjalanan khatamnya menunggu, target tanggal menyesuaikan, dan tidak ada satu pun bacaan yang hilang. Saat kembali, ia melanjutkan dari posisi terakhir — bukan dari awal, dan bukan dengan tumpukan utang yang menakutkan.

### 6.4 Aturan bisnis

1. **BR-PAUSE-1 — Jeda tidak menghapus apa pun.** Riwayat bacaan, jadwal lampau, catatan, dan refleksi tetap utuh.
2. **BR-PAUSE-2 — Rencana yang dijeda tetap rencana aktif.** Jeda adalah penanda pada rencana yang sama, bukan status baru, sehingga pengguna tetap tidak dapat membuat rencana kedua.

> Dengan aturan ini, aturan inti tentang satu rencana aktif tidak dilanggar, dan tidak ada celah untuk menjalankan dua perjalanan sekaligus.

3. **BR-PAUSE-3 — Saat jeda berakhir, jadwal dilanjutkan dari posisi bacaan terakhir yang benar-benar terekam**, bukan dari posisi yang seharusnya menurut jadwal.
4. **BR-PAUSE-4 — Jeda wajib menyebut tanggal selesainya.** Jeda tanpa tanggal akhir adalah pembatalan yang menyamar, dan tidak diizinkan.
5. **BR-PAUSE-5 — Batas jeda per paket.** Gratis: maksimal 3 hari per jeda, 2 kali per rencana. Pro: maksimal 30 hari per jeda, 6 kali per rencana, dengan total pergeseran target tidak melebihi 90 hari.
6. **BR-PAUSE-6 — Memperpanjang jeda dihitung sebagai jeda baru**, sehingga batas pada BR-PAUSE-5 tetap berlaku.
7. **BR-PAUSE-7 — Rentetan hari dibekukan selama jeda, untuk semua paket.** Hari di dalam rentang jeda tidak memutus rentetan dan tidak menambahnya; rentetan dilanjutkan dari nilai sebelum jeda.

> Pembekuan rentetan berlaku sama untuk Gratis dan Pro. Ini bukan fitur berbayar. Cara mencegah penyalahgunaan jeda adalah batas pada BR-PAUSE-5, bukan menjadikan rentetan sebagai barang dagangan.

8. **BR-PAUSE-8 — Selama jeda, pengguna tetap dapat membaca lebih awal bila ingin.** Bacaan itu tetap tercatat dan menggeser posisi lanjutan.
9. **BR-PAUSE-9 — Jeda tidak mengubah status jadwal yang sudah lampau.** Jadwal yang sudah terlewat tetap terlewat dan tetap tersimpan pada riwayat; penanganannya mengikuti pemulihan otomatis yang sudah berjalan.
10. **BR-PAUSE-10 — Pengguna tetap dapat membatalkan rencana saat dijeda.** Jeda tidak boleh menjadi jebakan yang mengunci pengguna.
11. **BR-PAUSE-11 — Selama jeda, pengingat harian dihentikan** dan diganti satu pesan saat jeda berakhir, kecuali pengguna memilih untuk tetap diingatkan.
12. **BR-PAUSE-12 — Target tanggal bergeser, dan pengguna diberi tahu.** Tidak ada pergeseran target tanpa sepengetahuan pengguna.

### 6.5 Kriteria penerimaan

- ✓ Pengguna dapat menjeda rencana dengan menentukan tanggal selesai, dan tidak dapat menjeda tanpa tanggal selesai.
- ✓ Tidak ada satu pun riwayat bacaan yang hilang atau berubah akibat jeda.
- ✓ Setelah jeda berakhir, pengguna melanjutkan dari posisi bacaan terakhir yang terekam, bukan dari awal rencana.
- ✓ Rentetan hari pengguna tidak berkurang karena jeda.
- ✓ Pengguna tidak dapat membuat rencana kedua saat rencananya sedang dijeda.
- ✓ Batas jumlah dan panjang jeda diberlakukan sesuai paket, dan ditolak dengan penjelasan yang jelas bila dilampaui.
- ✓ Pengguna yang membatalkan rencana saat dijeda tidak kehilangan riwayat bacaan yang sudah tercatat.

### 6.6 Paket

Jeda tersedia untuk semua paket; yang berbeda hanya batasnya. Rincian di `docs/core/subscription-feature-spec.md` §6.1.

### 6.7 Risiko dan metrik

Risiko utama: jeda dipakai terlalu sering sehingga rentetan kehilangan makna, dan jeda menjadi cara halus untuk berhenti tanpa mengakui berhenti. Mitigasi: batas jumlah dan panjang, wajib tanggal selesai, dan satu pesan saat jeda berakhir.

Metrik: jumlah pembatalan rencana (turun), jumlah jeda yang berakhir dengan kembali membaca (naik), rata-rata panjang jeda, dan jumlah jeda yang berakhir tanpa kelanjutan.

---

## 7. Qadha — Ditunda

**Status: tidak dikerjakan sekarang.** Bagian ini dipertahankan sebagai catatan keputusan.

### 7.1 Keputusan

Qadha — memberi pengguna tiga pilihan cara menyusul bacaan tertinggal — **ditunda tanpa batas waktu**. Pemulihan otomatis untuk hari terlewat yang sudah berjalan dianggap cukup.

### 7.2 Alasan

1. **Sudah ada penggantinya.** Pemulihan otomatis mendeteksi hari terlewat, mengunci jadwal hari ini, lalu membagi ulang bacaan ke sisa hari. Menambah tiga pilihan di atasnya berarti memperbaiki hal yang belum tentu dirasakan sebagai masalah.
2. **Menambah pilihan menambah kebingungan.** Pengguna yang baru tertinggal beberapa hari harus memahami bedanya "sebar", "susul hari ini", dan "tunda terencana" — padahal yang ia butuhkan hanya lanjut membaca.
3. **Belum ada bukti masalahnya.** Belum ada data yang menunjukkan pengguna berhenti karena tidak punya pilihan cara menyusul.
4. **Fase A lebih baik diisi hal yang jelas.** Pengingat, Mode Jeda, dan Arsip Khatam menjawab masalah yang sudah terlihat.

### 7.3 Syarat membuka kembali

- Data menunjukkan pengguna berhenti membaca tepat setelah hari terlewat, dan pemulihan otomatis tidak menahan mereka.
- Pengguna meminta secara berulang kemampuan menyusul pada tanggal pilihan sendiri.

Bila dibuka kembali, aturan berikut sudah ditetapkan: ketiga cara menyusul gratis untuk semua paket dan tidak boleh dipindahkan ke paket berbayar; menyusul bacaan tidak pernah mengubah atau menghapus riwayat lampau; tampilannya tidak memakai bahasa yang menghakimi; bila target bergeser, pengguna harus melihat dan menyetujuinya.

### 7.4 Yang tetap berlaku tanpa Qadha

1. Pengguna tetap dapat mengetahui bahwa ada bacaan yang tertinggal.
2. Riwayat hari yang terlewat tetap tersimpan dan tetap tampil pada riwayat serta kalender konsistensi.
3. Beban susulan tetap harus manusiawi: pemulihan otomatis tidak boleh menghasilkan satu hari dengan beban bacaan yang jauh melampaui kebiasaan pengguna tanpa sepengetahuannya.
4. Seluruh tampilan yang menyentuh hari terlewat tetap dilarang memakai kata gagal, terlambat, atau malas.

---

## 8. Arsip Khatam dan Statistik per Khatam

### 8.1 Masalah

Pengguna menyelesaikan perjalanan panjang, lalu tidak ada apa pun yang tersisa. Tidak ada bukti perjalanan, tidak ada kenangan, dan tidak ada alasan memulai lagi. Pengguna yang sudah khatam justru kehilangan alasan membuka Qurafy.

### 8.2 Tujuan bisnis

Mengubah khatam dari peristiwa sesaat menjadi catatan perjalanan seumur hidup. Sasaran: menaikkan jumlah pengguna yang memulai khatam berikutnya setelah menyelesaikan satu khatam.

### 8.3 Nilai yang diterima pengguna

Pengguna memiliki daftar khatam yang pernah diselesaikan, masing-masing dengan ringkasan perjalanannya: tanggal mulai dan selesai, berapa hari, total waktu membaca, jumlah halaman, dan surah tempat ia memulai. Daftar ini dapat dibuka kapan saja dan dibagikan sebagai bukti perjalanan.

### 8.4 Aturan bisnis

1. **BR-ARCH-1 — Arsip bersifat permanen.** Riwayat khatam tidak pernah hilang, termasuk bila pengguna mengulang, menjeda, mengganti rencana, atau berhenti berlangganan.
2. **BR-ARCH-2 — Daftar khatam dan ringkasan dasarnya gratis selamanya**, tanpa batas jumlah dan tanpa batas usia.

> **Daftar riwayat khatam tidak boleh dipindahkan ke paket berbayar, dibatasi jumlahnya, atau dikunci dengan alasan apa pun.** Melihat kembali perjalanan ibadah sendiri adalah hak pengguna, bukan fitur.

3. **BR-ARCH-3 — Statistik hanya berisi pencapaian pengguna sendiri.** Tidak ada perbandingan dengan pengguna lain di seluruh produk.
4. **BR-ARCH-4 — Statistik tidak menampilkan catatan pribadi pengguna**, termasuk catatan tadabbur dan refleksi harian.
5. **BR-ARCH-5 — Pengguna dapat mengekspor riwayat khatamnya** kapan saja, tanpa biaya dan tanpa syarat.
6. **BR-ARCH-6 — Cap "khatam" hanya muncul pada perjalanan yang benar-benar selesai.** Rencana yang belum selesai boleh memiliki ringkasan, tetapi tidak boleh terlihat seolah sudah khatam.
7. **BR-ARCH-7 — Arsip tidak dapat terhapus secara tidak sengaja.** Bila pengguna memang ingin menghapus data pribadinya, jalurnya harus disengaja dan akibatnya dijelaskan.
8. **BR-ARCH-8 — Setiap entri arsip menyimpan asal muasal perjalanan**: posisi awal, tanggal mulai, tanggal selesai, dan berapa kali rencana itu diubah.

### 8.5 Kriteria penerimaan

- ✓ Setiap khatam yang selesai menghasilkan entri arsip yang tetap ada selamanya.
- ✓ Pengguna dapat membuka daftar seluruh khatamnya tanpa biaya, tanpa batas jumlah, dan tanpa batas waktu.
- ✓ Ringkasan perjalanan menampilkan tanggal mulai dan selesai, jumlah hari, total waktu membaca, jumlah halaman, dan surah awal.
- ✓ Rencana yang belum selesai tidak pernah menampilkan cap khatam.
- ✓ Pengguna dapat mengekspor riwayat khatamnya kapan saja.
- ✓ Tidak ada catatan pribadi yang muncul pada statistik atau pada ringkasan yang dibagikan.
- ✓ Riwayat khatam tetap dapat dibuka setelah langganan berakhir.

### 8.6 Paket

Daftar khatam, ringkasan dasar, dan ekspor gratis selamanya. Pro menambahkan statistik lanjutan, laporan perjalanan per khatam, laporan tahunan, dan tampilan ringkasan yang layak dibagikan. Rincian di `docs/core/subscription-feature-spec.md` §6.1 dan §6.4.

### 8.7 Risiko dan metrik

Risiko utama: ringkasan yang dibagikan memuat data pribadi tanpa disadari, dan cap khatam muncul sebelum perjalanan benar-benar selesai. Mitigasi: BR-ARCH-4 dan BR-ARCH-6 diuji sebelum rilis.

Metrik: jumlah khatam per pengguna, tingkat memulai khatam kedua, dan jumlah arsip yang dibagikan atau diekspor.

---

## 9. Kartu Ayat untuk Berbagi

### 9.1 Masalah

Pengguna membaca ayat yang bermakna bagi hidupnya, menyimpannya, lalu berhenti di situ. Tidak ada cara membagikannya kepada keluarga atau teman, dan tidak ada jalur alami bagi orang di luar Qurafy untuk mengenal Qurafy.

### 9.2 Tujuan bisnis

Menjadikan pengguna sebagai jalur pertumbuhan. Setiap ayat yang dibagikan adalah undangan terbuka bagi orang baru. Sasaran: rasio berbagi yang stabil, dan pertumbuhan pengguna baru dari tautan berbagi.

### 9.3 Nilai yang diterima pengguna

Pengguna memilih ayat — dari halaman baca atau dari ayat yang disimpan — memilih tampilan, lalu membagikannya sebagai gambar yang indah dan layak. Ayat tetap utuh, sumbernya jelas, dan terjemahannya berasal dari sumber resmi.

### 9.4 Aturan bisnis

Bagian ini paling sensitif dalam dokumen ini. Kesalahan pada teks atau makna ayat yang menyebar luas merusak reputasi secara permanen.

1. **BR-SHARE-1 — Ayat tidak boleh dipotong sebagian.** Yang dibagikan adalah ayat utuh sesuai nomor ayatnya.
2. **BR-SHARE-2 — Sumber selalu tercantum.** Nama surah dan nomor ayat wajib tampil pada gambar.
3. **BR-SHARE-3 — Teks Arab tidak boleh diubah, ditambah, atau dihias ulang** dengan cara yang mengubah bacaannya. Hiasan visual diperbolehkan; perubahan teks tidak.
4. **BR-SHARE-4 — Terjemahan wajib mencantumkan sumber resminya.** Tidak ada terjemahan yang berasal dari pengguna.
5. **BR-SHARE-5 — Pesan pribadi tidak boleh menempel pada teks ayat.** Bila pengguna menambahkan pesan, pesan itu tampil terpisah dan jelas bukan bagian dari ayat.
6. **BR-SHARE-6 — Catatan pribadi pengguna tidak ikut terbawa ke gambar**, termasuk catatan tadabbur dan refleksi.
7. **BR-SHARE-7 — Gambar tidak boleh menyerupai fatwa, nasihat keagamaan resmi, atau atribusi kepada tokoh tertentu.**
8. **BR-SHARE-8 — Ayat dibaca langsung dari sumber data resmi Qurafy, bukan diketik pengguna.**
9. **BR-SHARE-9 — Identitas Qurafy tampil wajar pada kartu versi gratis**, sebagai tanda asal, bukan iklan yang mengganggu.
10. **BR-SHARE-10 — Kartu tidak boleh menampilkan angka kemajuan pribadi yang bersifat memamerkan**, kecuali pengguna secara sadar memilih membagikan ringkasan perjalanannya (§8).

### 9.5 Kriteria penerimaan

- ✓ Setiap kartu yang dihasilkan memuat ayat utuh, nama surah, nomor ayat, dan sumber terjemahan.
- ✓ Tidak ada kartu yang dapat dibuat tanpa melalui penguncian teks dan sumber.
- ✓ Catatan pribadi pengguna tidak pernah muncul pada kartu.
- ✓ Pengguna dapat membagikan ayat langsung dari simpanannya.
- ✓ Kartu versi gratis memuat tanda Qurafy; kartu versi Pro tidak.
- ✓ Ayat yang tampil pada kartu sama persis dengan ayat yang tampil pada pembaca.

### 9.6 Paket

Kartu ayat gratis dengan tanda Qurafy dan pilihan tampilan terbatas. Pro menghilangkan tanda Qurafy dan menambah pilihan tampilan. Rincian di `docs/core/subscription-feature-spec.md` §6.5.

### 9.7 Risiko dan metrik

Risiko utama: kesalahan teks atau makna pada konten yang menyebar luas. Mitigasi: BR-SHARE-1 sampai BR-SHARE-4 dan BR-SHARE-8, serta pemeriksaan wajib sebelum fitur dirilis.

Metrik: jumlah berbagi per pengguna aktif, pengguna baru dari berbagi, dan jumlah pembukaan Qurafy dari kartu yang dibagikan.

---

## 10. Khatam Bareng

### 10.1 Masalah

Khatam saat ini adalah perjalanan sendirian, padahal dalam praktiknya khatam sering dijalani bersama keluarga, majelis, atau lingkaran pertemanan. Qurafy belum mewakili cara beribadah yang justru umum ini — dan pengguna yang berjalan bersama orang lain lebih jarang berhenti.

### 10.2 Tujuan bisnis

Menambah lapisan alasan sosial untuk bertahan, dan membuka pertumbuhan melalui undangan. Sasaran: pertumbuhan pengguna dari undangan, dan retensi kelompok yang lebih tinggi daripada retensi individu.

### 10.3 Nilai yang diterima pengguna

Pengguna membuat kelompok khatam, membagi bagian bacaan di antara anggota, lalu melihat kemajuan bersama. Satu kelompok dapat menyelesaikan khatam lebih cepat daripada satu orang, dan setiap anggota melihat kontribusinya sendiri — tanpa merasa diawasi.

### 10.4 Aturan bisnis

1. **BR-GROUP-1 — Ibadah bersifat pribadi secara bawaan.** Kemajuan anggota hanya terlihat oleh anggota kelompok yang bersangkutan, dan setiap anggota harus menyetujui sebelum kemajuannya ditampilkan.
2. **BR-GROUP-2 — Anggota dapat keluar kapan saja**, tanpa merusak kelompok dan tanpa kehilangan riwayat bacaan pribadinya.
3. **BR-GROUP-3 — Dilarang menampilkan peringkat yang mempermalukan.** Tidak ada daftar anggota paling lambat, tidak ada perbandingan antar pengguna, dan tidak ada pemberitahuan yang menyoroti anggota yang tertinggal.
4. **BR-GROUP-4 — Kelompok tidak memiliki kuasa atas rencana pribadi seseorang.** Rencana pribadi tetap utuh dan tidak dapat diubah, dijeda, atau dibatalkan oleh kelompok.
5. **BR-GROUP-5 — Konten pribadi tidak dibagikan ke kelompok**, termasuk catatan tadabbur dan refleksi. Yang terlihat hanya angka kemajuan.
6. **BR-GROUP-6 — Bergabung ke kelompok selalu gratis, tanpa batas.** Yang dibatasi adalah jumlah kelompok yang dikelola dan kapasitas anggotanya.
7. **BR-GROUP-7 — Batas kapasitas kelompok.** Gratis: satu kelompok yang dikelola, sampai 5 anggota. Pro: sampai 50 anggota dan boleh mengelola beberapa kelompok sekaligus.
8. **BR-GROUP-8 — Mengikuti kelompok tidak mewajibkan mengikuti rencana kelompok.** Anggota yang sudah punya rencana pribadi tetap dapat bergabung tanpa mengubah rencananya.
9. **BR-GROUP-9 — Kelompok tidak aktif diarsipkan otomatis setelah 90 hari tanpa kegiatan**, dapat dipulihkan, dan tidak pernah dihapus. Riwayat kemajuan anggota tetap tersimpan.
10. **BR-GROUP-10 — Anggota baru yang bergabung di tengah perjalanan mengikuti bagian yang tersisa**, bukan bagian yang sudah selesai. Bagian yang belum tersentuh dihitung ulang agar tidak ada yang terlewat.
11. **BR-GROUP-11 — Kemajuan kelompok dihitung dari kemajuan pribadi yang sah**, bukan dari klaim anggota. Aturan validasi penyelesaian tetap berlaku penuh.

### 10.5 Kriteria penerimaan

- ✓ Pengguna dapat membuat kelompok, mengundang anggota, dan membagi bagian bacaan.
- ✓ Kemajuan anggota tidak terlihat oleh anggota lain sebelum anggota itu menyetujuinya.
- ✓ Tidak ada tampilan mana pun yang memeringkat anggota berdasarkan kecepatan atau menyoroti yang tertinggal.
- ✓ Anggota dapat keluar kapan saja, dan riwayat bacaan pribadinya tetap utuh.
- ✓ Kelompok yang tidak aktif selama 90 hari diarsipkan, dan dapat dipulihkan kembali.
- ✓ Catatan pribadi anggota tidak pernah muncul di tampilan kelompok.
- ✓ Rencana pribadi anggota tidak dapat diubah oleh kelompok.

### 10.6 Paket

Bergabung selalu gratis. Membuat kelompok gratis sampai 5 anggota; Pro sampai 50 anggota, boleh beberapa kelompok, dengan rincian per anggota dan laporan periode. Rincian di `docs/core/subscription-feature-spec.md` §6.5.

### 10.7 Risiko dan metrik

Risiko terbesar bukan teknis, melainkan sosial: tekanan kelompok membuat pengguna merasa diawasi saat beribadah, lalu berhenti memakai Qurafy sama sekali. Mitigasi: kerahasiaan sebagai bawaan, larangan peringkat, kemudahan keluar, dan pemisahan tegas antara rencana pribadi dan rencana kelompok.

Metrik: jumlah kelompok aktif, jumlah anggota per kelompok, tingkat penyelesaian kelompok, dan pengguna baru dari undangan.

---

## 11. Mode Ramadan

### 11.1 Masalah

Ramadan adalah puncak minat beribadah sepanjang tahun, sekaligus puncak keinginan mengkhatamkan Al-Qur'an. Qurafy saat ini tidak menyadari konteks ini: target, pengingat, dan tampilannya sama seperti bulan biasa. Padahal ini juga musim kedatangan pengguna baru terbesar.

### 11.2 Tujuan bisnis

Menangkap permintaan musiman sebesar-besarnya, dan mengubahnya menjadi pengguna jangka panjang. Sasaran: lonjakan pengguna baru pada Ramadan, dan yang lebih penting — jumlah pengguna Ramadan yang masih aktif dua bulan setelah Idulfitri.

### 11.3 Nilai yang diterima pengguna

Saat Ramadan, Qurafy menawarkan target yang lazim dijalani umat: satu juz per hari. Pengingat menyesuaikan waktu sahur dan tarawih, tampilan bernuansa Ramadan, dan pengguna dapat memilih target Ramadan dengan satu langkah. Setelah Ramadan, ia dapat kembali ke rencana biasa tanpa kehilangan apa pun.

### 11.4 Aturan bisnis

1. **BR-RMD-1 — Mode Ramadan bersifat musiman.** Hanya ditawarkan pada rentang Ramadan menurut kalender Hijriah.

> **Akses Mode Ramadan tidak dibatasi dalam bentuk apa pun, termasuk bila pengguna memakai sasaran yang sama berulang kali.** Ramadan adalah musim kedatangan pengguna terbesar; membatasinya menghancurkan peluang yang justru paling besar sepanjang tahun.

2. **BR-RMD-2 — Target Ramadan adalah pilihan, bukan paksaan.** Rencana yang sedang berjalan tidak pernah diubah secara otomatis.
3. **BR-RMD-3 — Perpindahan masuk dan keluar mode Ramadan tidak menghapus apa pun.** Riwayat bacaan, jadwal lampau, catatan, dan refleksi tetap utuh.
4. **BR-RMD-4 — Aturan satu rencana aktif tetap berlaku.** Bila pengguna sudah memiliki rencana berjalan, target Ramadan dijalankan sebagai perubahan target pada rencana itu, bukan sebagai rencana kedua.
5. **BR-RMD-5 — Frekuensi pengingat tidak dinaikkan pada Ramadan.** Batas pada BR-REM-2 tetap berlaku.
6. **BR-RMD-6 — Sasaran Ramadan dapat dipakai ulang tanpa batas dan tanpa biaya.** Yang menjadi kemampuan Pro hanyalah sasaran simpanan di luar Ramadan.
7. **BR-RMD-7 — Batas sasaran simpanan pada paket Gratis tidak boleh menjadi penghalang masuk mode Ramadan.**
8. **BR-RMD-8 — Setelah Ramadan berakhir, pengguna diberi pilihan yang jelas**: melanjutkan rencana dengan target biasa, atau menutupnya dengan baik.
9. **BR-RMD-9 — Acuan awal dan akhir Ramadan mengikuti penetapan pemerintah sebagai bawaan**; pengguna yang mengikuti perhitungan lain dapat mengalihkan acuannya sendiri, dan peralihan itu gratis.
10. **BR-RMD-10 — Tampilan Ramadan tidak boleh mengubah cara membaca**, tidak mengubah teks, dan tidak menambahkan unsur yang menyimpang dari tata cara.
11. **BR-RMD-11 — Ringkasan Ramadan perjalanan pengguna tersedia untuk semua pengguna**, dan tetap dapat dibuka setelah Ramadan berakhir.

### 11.5 Kriteria penerimaan

- ✓ Pengguna dapat memilih target Ramadan dengan satu langkah, tanpa biaya dan tanpa syarat tambahan.
- ✓ Rencana yang sedang berjalan tidak pernah berubah menjadi target Ramadan tanpa persetujuan pengguna.
- ✓ Tidak ada riwayat, catatan, atau refleksi yang hilang akibat berpindah masuk atau keluar mode Ramadan.
- ✓ Mode Ramadan tidak pernah menaikkan frekuensi pengingat di luar batas yang berlaku.
- ✓ Setelah Ramadan berakhir, pengguna menerima pilihan yang jelas untuk melanjutkan atau menutup rencananya.
- ✓ Pengguna dapat memakai ulang sasaran Ramadan tanpa batas jumlah pemakaian.
- ✓ Pengguna yang baru mengenal Qurafy pada Ramadan tetap dapat melanjutkan rencananya setelah Ramadan tanpa membuat ulang.

### 11.6 Paket

Mode Ramadan gratis penuh, termasuk sasaran Ramadan yang dipakai ulang. Pro menambahkan kemampuan menyimpan beberapa sasaran lain di luar Ramadan. Rincian di `docs/core/subscription-feature-spec.md` §6.5.

### 11.7 Risiko dan metrik

Risiko utama: pengguna musiman yang hilang setelah Ramadan — kita hanya meminjam pengguna, bukan mendapatkannya. Mitigasi: jalur lanjutan (BR-RMD-8) dirancang bersamaan dengan mode ini, bukan ditambahkan belakangan.

Risiko kedua: perbedaan penetapan awal Ramadan menimbulkan kebingungan. Mitigasi: acuan bawaan yang jelas dan pilihan beralih yang gratis (BR-RMD-9).

Metrik: pengguna baru pada periode Ramadan, tingkat penyelesaian target Ramadan, dan retensi 30 serta 60 hari setelah Idulfitri.

---

## 12. Pusat Pemberitahuan

### 12.1 Masalah

Pengingat (§5) sudah mengirim nilai setiap hari: pengingat bacaan, pengingat kontekstual, dan pesan kembali setelah jeda. Tetapi begitu notifikasi itu hilang dari layar kunci, isinya ikut hilang. Pengguna yang membuka aplikasi dua jam kemudian tidak punya cara mengetahui apa yang tadi dikatakan Qurafy, dan pengguna yang ponselnya sedang jauh tidak pernah tahu bahwa pengingatnya tiba sama sekali.

Ada dua akibat yang lebih dalam daripada sekadar kehilangan satu pesan. Pertama, momen yang seharusnya dirayakan lewat begitu saja tanpa jejak: khatam yang selesai, rentetan hari yang bertahan lama, rencana pertama yang dimulai. Kedua, ayat yang dibaca pagi hari hilang dari ingatan sebelum malam, padahal mengulang satu ayat sehari jauh lebih mungkin menempel daripada membaca satu halaman sekali lalu.

Halaman pemberitahuan sudah ada di aplikasi, tetapi isinya masih contoh. Ia menampilkan kategori yang belum pernah dikirim sistem mana pun, sehingga selama dibiarkan begitu, ia mengajarkan pengguna untuk tidak mempercayai Qurafy.

### 12.2 Tujuan bisnis

Membuat nilai yang sudah dikirim Pengingat tidak hilang begitu saja, dan menambah dua alasan baru untuk kembali membuka aplikasi: satu ayat yang menunggu setiap hari, dan pengakuan atas perjalanan yang sudah dijalani. Sasaran: menaikkan jumlah pembukaan aplikasi di luar kewajiban harian, dan menaikkan jumlah khatam kedua per pengguna.

### 12.3 Nilai yang diterima pengguna

Pengguna melihat satu halaman berisi semua yang pernah dikatakan Qurafy kepadanya, tersusun menurut waktu dan dapat disaring menurut jenisnya. Setiap pesan menandai dirinya sudah dibaca atau belum, dan seluruhnya dapat ditandai terbaca dalam satu langkah.

Tiga jenis isi mengisi halaman itu. **Pengingat** adalah riwayat pengingat yang benar-benar tiba. **Pencapaian** adalah pengakuan atas momen yang layak dirayakan: rencana pertama dimulai, khatam selesai, rentetan hari mencapai tujuh, tiga puluh, atau seratus hari, dan jumlah juz yang terlewati. **Mutiara ayat** adalah satu ayat pilihan yang sama untuk seluruh pembaca pada tanggal lokal yang sama, dikirim pada satu jam yang berlaku umum, tunduk pada jam tenang, dan dapat dimatikan kapan saja.

Halaman itu tidak pernah membangunkan siapa pun dengan sendirinya. Isi yang tidak dapat dikirim tepat waktu tetap tercatat di sana, sehingga pengguna menemukannya saat membuka aplikasi, bukan kehilangannya.

### 12.4 Aturan bisnis

1. **BR-NOTIF-1 — Hanya tiga kategori.** Pusat pemberitahuan memuat pengingat, pencapaian, dan mutiara ayat. Tidak ada kategori keempat tanpa perubahan pada dokumen ini lebih dulu.
2. **BR-NOTIF-2 — Riwayat hanya memuat yang benar-benar terkirim, dan daftar bersifat pasif.** Tidak ada satu pun baris yang dibuat tanpa pengiriman sungguhan. Halaman kosong adalah keadaan yang sah dan harus tampil sebagai halaman kosong, bukan diisi contoh. Sebaliknya, pemberitahuan yang push-nya tertunda, tertahan, atau tidak mungkin dikirim **tetap tercatat pada daftar**: daftar tidak pernah membangunkan siapa pun, sehingga mencatatnya tidak merugikan, sedangkan menghilangkannya membuat pengguna kehilangan hal yang sebenarnya sudah menjadi miliknya.
3. **BR-NOTIF-3 — Bahasa pemberitahuan bersifat mengundang.** Larangan `BR-REM-5` berlaku penuh di sini. Pusat pemberitahuan tidak pernah menyebut jumlah pengingat yang terlewat, tidak pernah menghitung hari kegagalan, dan tidak pernah membandingkan pengguna dengan pengguna lain.
4. **BR-NOTIF-4 — Pemberitahuan tidak memuat data sensitif.** Larangan `BR-REM-7` berlaku penuh. Judul, badan, dan rujukan sumbernya tidak pernah memuat isi catatan tadabbur, refleksi pribadi, atau alasan jeda. Nama rencana khatam dikecualikan meskipun milik pengguna sendiri, karena ia teks bebas yang akan tampil di layar kunci.
5. **BR-NOTIF-5 — Mutiara ayat adalah satu ayat per tanggal lokal.** Ayat dipilih sistem, bukan pengguna, dan pada satu tanggal lokal seluruh pembaca menerima ayat yang sama persis. Ayat yang sama tidak terpilih lagi sampai seluruh putaran kandidat habis, dan pilihan yang sudah terbit tidak pernah dihitung ulang.
6. **BR-NOTIF-6 — Mutiara ayat mengikuti zona waktu pembaca.** Tanggal yang dimaksud adalah tanggal lokal pengguna, sebagaimana `BR-REM-9`. Dua pengguna di zona waktu berbeda karena itu dapat menerima ayat berbeda pada saat yang sama, dan itu memang benar: masing-masing sedang menjalani harinya sendiri.
7. **BR-NOTIF-7 — Pencapaian dirayakan tepat sekali.** Setiap pencapaian dikirim satu kali per pengguna, dan pengiriman ulang atas pencapaian yang sama tidak pernah terjadi, termasuk bila permintaan diulang atau mesin pengirim berjalan berkali-kali. Rentetan hari yang putus tidak pernah menghasilkan pemberitahuan apa pun.
8. **BR-NOTIF-8 — Pencapaian dan mutiara ayat adalah kelas frekuensi terpisah, dengan batas atasnya sendiri.** Keduanya tidak memakan jatah harian `BR-REM-2` dan tidak pernah menggantikan pengingat bacaan pengguna; batas Gratis satu per hari dan Pro tiga per hari tetap hanya mengikat pengingat. Karena terpisah, kelas ini wajib punya batasnya sendiri: **paling banyak satu push sistem per hari lokal**, di luar pengingat. Pencapaian yang tidak kebagian jatah tetap muncul di daftar, hanya push-nya yang ditahan.
9. **BR-NOTIF-9 — Jam tenang mengikat semua push.** Tidak ada push kategori apa pun yang tiba di dalam jam tenang pengguna. Mutiara ayat dijadwalkan ulang ke waktu terdekat yang diizinkan; pencapaian ditahan sampai jam tenang berakhir dan barunya dikirim, bukan dibuang.
10. **BR-NOTIF-10 — Mutiara ayat aktif secara bawaan.** Berbeda dari pengingat, mutiara ayat menyala sendiri sejak pengguna memasang aplikasi, dan pengguna mematikannya bila tidak menginginkannya.

> **Ini pengecualian yang disengaja atas `BR-REM-1` dan prinsip §2.1 nomor 3.** Alasannya: mutiara ayat bukan pengingat tugas, melainkan isi yang berdiri sendiri, dan satu ayat sehari dinilai cukup ringan untuk hadir tanpa diminta. Karena pengecualian ini membebani pengguna tanpa persetujuannya lebih dulu, tiga syarat menyertainya dan bersifat wajib. Pertama, mutiara ayat tunduk pada jam tenang (`BR-NOTIF-9`), sehingga ia tidak pernah tiba saat pengguna tidur. Kedua, ia terhitung pada batas atas push sistem (`BR-NOTIF-8`), sehingga kehadirannya tidak menumpuk dengan pencapaian di hari yang sama. Ketiga, ia dapat dimatikan dalam satu langkah dari dalam pemberitahuannya sendiri, mengikuti pola `BR-REM-6`. Bila metrik §3.2 menunjukkan pemadaman yang tinggi, pengecualian ini ditinjau ulang sebelum fitur berikutnya dikerjakan.

11. **BR-NOTIF-11 — Tidak ada tawaran dan tidak ada perbandingan di dalam pemberitahuan sistem.** Pencapaian dan mutiara ayat tidak pernah memuat ajakan berlangganan, tidak pernah menyebut pengguna lain, dan tidak pernah menampilkan angka yang memeringkat. Momen pencapaian adalah momen perhatian tinggi, dan justru karena itu ia dilarang dipakai untuk berjualan.

12. **BR-NOTIF-12 — Status dibaca milik masing-masing pengguna, dan catatannya berumur terbatas.** Menandai satu pesan terbaca tidak pernah mengubah apa pun bagi pengguna lain, termasuk pada mutiara ayat yang isinya sama untuk semua orang. Baris pemberitahuan disimpan untuk jangka waktu terbatas lalu dibuang; pembuangan itu tidak pernah menyentuh riwayat bacaan, catatan, refleksi, maupun catatan kegunaan pengingat `BR-REM-11`, yang seluruhnya di luar jangkauannya.

### 12.5 Kriteria penerimaan

- ✓ Seluruh isi pusat pemberitahuan berasal dari pemberitahuan yang benar-benar terkirim, dan halaman tampil kosong sebelum ada apa pun.
- ✓ Pengguna dapat menyaring pemberitahuan menurut jenisnya: pengingat, pencapaian, atau mutiara ayat.
- ✓ Pengguna dapat menandai satu pemberitahuan terbaca, dan menandai seluruhnya terbaca dalam satu langkah; keduanya aman diulang.
- ✓ Pada satu tanggal lokal, mutiara ayat yang tiba identik bagi seluruh pembaca yang menjalani tanggal itu.
- ✓ Ayat yang sama tidak terpilih kembali sampai seluruh putaran kandidat habis.
- ✓ Setiap pencapaian tiba tepat satu kali, walau mesin pengirim berjalan berkali-kali; rentetan hari yang putus tidak menghasilkan pemberitahuan apa pun.
- ✓ Tidak ada push kategori apa pun yang tiba pada jam tenang pengguna.
- ✓ Pengguna tidak pernah menerima lebih dari satu push sistem dalam satu hari lokal, dan pencapaian yang tertahan tetap muncul di daftar.
- ✓ Pengguna dapat mematikan mutiara ayat dalam satu langkah dari dalam pemberitahuannya sendiri.
- ✓ Pencapaian dan mutiara ayat tidak pernah mengurangi jatah pengingat harian pengguna.
- ✓ Tidak ada teks pemberitahuan yang menyebut jumlah yang terlewat, memakai bahasa yang menghakimi, memuat ajakan berlangganan, atau membandingkan pengguna dengan orang lain.
- ✓ Membuang catatan pemberitahuan yang sudah lama tidak pernah menghapus riwayat bacaan, catatan, refleksi, atau catatan kegunaan pengingat.

### 12.6 Paket

Pusat pemberitahuan tersedia penuh di paket Gratis: riwayat pengingat, pencapaian, dan mutiara ayat tanpa batas maupun penahan. Yang bukan kemampuan berbayar adalah hak melihat apa yang sudah dikatakan Qurafy kepada pengguna, dan menahannya akan melanggar prinsip bahwa perjalanan gratis harus tetap utuh. Rincian pembagian paket ada di `docs/core/subscription-feature-spec.md` §6.

### 12.7 Risiko dan metrik

Risiko utama: mutiara ayat yang menyala sendiri menambah satu notifikasi harian yang tidak diminta, dan pengguna yang merasa dibanjiri akan mematikan notifikasi aplikasi di tingkat sistem operasi — pemadaman yang jauh lebih sulit dipulihkan daripada sekadar mematikan satu jenis pengingat. Risiko ini nyata terutama karena kelas ini terpisah dari batas `BR-REM-2`: tanpa batasnya sendiri, satu hari dapat berisi tiga pengingat ditambah mutiara ayat ditambah rentetan pencapaian yang kebetulan jatuh bersamaan. Mitigasi: batas atas push sistem `BR-NOTIF-8`, jam tenang yang mengikat semua push `BR-NOTIF-9`, tombol matikan satu langkah dari dalam pemberitahuannya sendiri, dan peninjauan ulang pengecualian `BR-NOTIF-10` bila tingkat pemadaman tinggi.

Risiko kedua: pencapaian yang terlalu sering dikirim akan kehilangan maknanya. Mitigasi: ambang yang jarang tercapai, dan aturan satu kali per pencapaian.

Risiko ketiga: momen pencapaian dipakai untuk berjualan. Mitigasi: larangan tegas pada `BR-NOTIF-11`, yang ditulis sebagai aturan dan bukan sekadar imbauan, karena justru momen perhatian tinggi yang paling menggoda.

Metrik: tingkat pembukaan mutiara ayat, jumlah pemadaman mutiara ayat, jumlah khatam kedua per pengguna, dan jumlah pembukaan aplikasi di luar jam pengingat. Seluruhnya dihitung dari catatan yang sudah ada tanpa menambah permukaan yang menghadap pengguna, mengikuti semangat `BR-REM-11`.

---

## 13. Risiko Bisnis Menyeluruh

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Fitur baru terasa menekan pengguna | Pengguna memadamkan pengingat atau berhenti memakai Qurafy | Prinsip §2.1 dan aturan bahasa pada setiap fitur |
| Data ibadah hilang akibat perubahan fitur | Kepercayaan rusak permanen | Larangan §2.3, diuji pada setiap fitur sebelum rilis |
| Tampilan hari terlewat terasa menghakimi | Pengguna enggan kembali | BR-REM-5 dan §7.4 butir 4 |
| Konten ayat salah pada kartu berbagi | Reputasi rusak dan tersebar luas | BR-SHARE-1 sampai BR-SHARE-4 dan BR-SHARE-8 |
| Tekanan sosial pada Khatam Bareng | Pengguna merasa diawasi saat beribadah | BR-GROUP-1, BR-GROUP-3, BR-GROUP-6 |
| Pengguna Ramadan hilang setelah Ramadan | Pertumbuhan semu | BR-RMD-8 dirancang bersama mode Ramadan |
| Semua fase dikerjakan sekaligus | Tidak ada yang selesai dengan baik | Urutan §4.1 dan prasyarat §15.2 dipatuhi |
| Mutiara ayat terasa memaksa karena menyala sendiri | Pengguna mematikan notifikasi aplikasi di tingkat sistem operasi, dan pemulihan itu jauh lebih sulit | `BR-NOTIF-9` beserta dua syarat wajibnya; peninjauan ulang bila pemadaman tinggi |

---

## 14. Definisi Berhasil per Fase

- **Fase A berhasil jika:** pengguna yang pernah terlewat kembali membaca, pembatalan rencana menurun, rentetan hari tidak lagi menjadi sumber rasa bersalah, dan perjalanan khatam lebih sering tuntas. **Bukan** diukur dari banyaknya pengingat yang terkirim.
- **Fase B berhasil jika:** pengguna membuka Qurafy di luar kewajiban harian karena ingin, dan ayat yang dibagikan mendatangkan pengguna baru.
- **Fase C berhasil jika:** perjalanan khatam dijalani bersama orang lain, dan gelombang pengguna Ramadan masih bersama Qurafy setelah Ramadan berakhir.
- **Fase E berhasil jika:** halaman pemberitahuan dibuka kembali di luar kewajiban harian, mutiara ayat dibuka cukup sering untuk layak dipertahankan, dan tingkat pemadaman mutiara ayat rendah. **Bukan** diukur dari banyaknya pemberitahuan yang terkirim.

---

# BAGIAN II — RENCANA RILIS DAN KONTROL

---

## 15. Urutan Rilis dan Prasyarat

### 15.1 Fase

| Fase | Isi | Hasil bisnis |
| --- | --- | --- |
| **A** | Pengingat, Mode Jeda, Arsip Khatam | Pengguna tidak berhenti di tengah perjalanan |
| **B** | Kartu Ayat untuk Berbagi | Nilai harian dan jalur pertumbuhan |
| **C** | Khatam Bareng, Mode Ramadan | Komunitas dan musim permintaan tertinggi |
| **D** | Qurafy Pro (`docs/core/subscription-feature-spec.md`) | Pendapatan berkelanjutan. **Dirilis bersamaan dengan rilis perdana**, sehingga Fase A menjadi penghalang rilis |
| **E** | Pusat Pemberitahuan | Alasan kembali membuka aplikasi di luar kewajiban harian |

> **Fase E hanya bergantung pada Fase A**, karena ia memakai ulang mesin pengiriman Pengingat. Posisinya di urutan huruf tidak mengikat: ia boleh ditarik lebih awal begitu Fase A selesai, dan urutan rilis sebenarnya tetap menjadi keputusan pemilik produk.

### 15.2 Prasyarat masuk tiap fase

| Fase | Prasyarat |
| --- | --- |
| **A** | Dokumen ini disetujui; keputusan §16.1 nomor 1 sampai 3 diambil; cara pengukuran metrik §3.2 tersedia |
| **B** | Minimal tiga fitur Fase A berjalan; pemeriksaan kebenaran teks dan sumber kartu ayat sudah disiapkan |
| **C** | Fase A selesai seluruhnya; Mode Jeda dan Pengingat terbukti dipakai; aturan kerahasiaan kelompok disetujui |
| **D** | Fase A selesai (Pengingat, Mode Jeda, Arsip Khatam) karena Pro dirilis bersamaan rilis perdana; keputusan paket dan harga diambil (`docs/core/subscription-feature-spec.md` §12) |
| **E** | Fase A selesai; penyaring panjang ayat dan sumber terjemahannya sudah diperiksa terhadap `BR-NOTIF-4` |

### 15.3 Peluncuran bertahap

Satu fitur, ukur, lalu lanjut. Merilis beberapa fitur sekaligus membuat penyebab keberhasilan atau kegagalan tidak dapat diketahui, dan membuat kesalahan pada fitur yang sensitif — terutama kartu ayat — tidak terdeteksi lebih awal.

---

## 16. Keputusan

### 16.1 Keputusan yang masih terbuka

| No | Keputusan | Rekomendasi |
| --- | --- | --- |
| 1 | Apakah seluruh isi dokumen ini resmi masuk cakupan produk, menggantikan daftar non-goal MVP | Ya |
| 2 | Mekanisme dan batas keringanan bagi yang tidak mampu | Tetapkan sekali, jalankan konsisten, catat kriterianya |
| 3 | Apakah program sponsor dijalankan bersamaan dengan peluncuran Pro atau setelahnya | Setelah Pro stabil |
| 4 | Apakah arsip khatam dan laporan perjalanan menjadi bagian gratis atau berbayar | Sudah dijawab: daftar gratis, laporan Pro (`docs/core/subscription-feature-spec.md` §6.1) |
| 5 | Kebijakan kelompok tidak aktif | Sudah dijawab: arsip otomatis setelah 90 hari (BR-GROUP-9) |

### 16.2 Log keputusan atas pertentangan antar dokumen

Sebelas pertentangan berikut ditemukan antara dokumen sumber dan keadaan produk saat ini. Semuanya sudah diputuskan, dan keputusannya mengikat.

| No | Pertentangan | Putusan |
| --- | --- | --- |
| 1 | Pengingat: satu kali per hari sebagai aturan mengikat, sementara rencana Pro menjual pengingat berlipat | Batas atas 1 per hari untuk Gratis dan 3 per hari untuk Pro, dan setiap pengingat tambahan wajib dinyalakan satu per satu. Pro membeli pengingat **kontekstual**, bukan lebih banyak |
| 2 | Qadha: roadmap menyatakan ketiga cara menyusul gratis, rencana Pro mengunci dua di antaranya | **Qadha ditunda seluruhnya** — pemulihan otomatis dianggap cukup, dan menambah tiga pilihan berisiko membingungkan (§7) |
| 3 | Batas jeda: belum diputuskan vs sudah ditetapkan angka | Gratis 3 hari per jeda dan 2 kali per rencana; Pro sampai 30 hari, 6 kali, pergeseran target maksimal 90 hari (BR-PAUSE-5) |
| 4 | Rentetan hari saat jeda: belum diputuskan vs sudah ditetapkan | Dibekukan, dan berlaku sama untuk semua paket — bukan kemampuan berbayar (BR-PAUSE-7) |
| 5 | Batas kelompok: belum diputuskan vs sudah ditetapkan | Gratis 1 kelompok dikelola sampai 5 anggota; Pro sampai 50 anggota dan boleh beberapa kelompok. Bergabung selalu gratis (BR-GROUP-6, BR-GROUP-7) |
| 6 | Arsip khatam gratis atau berbayar | Daftar dan ringkasan dasar gratis selamanya tanpa batas; Pro adalah statistik lanjutan dan laporan (BR-ARCH-2) |
| 7 | Ramadan: mode gratis, tetapi sasaran tersimpan Ramadan di paket Pro | Mode Ramadan dan sasaran Ramadan gratis penuh tanpa batas pemakaian; Pro adalah sasaran lain di luar Ramadan (BR-RMD-1, BR-RMD-6) |
| 8 | Cakupan langganan: dokumen lama mengecualikannya, dokumen Pro seluruhnya tentang langganan | Dokumen ini dan `docs/core/subscription-feature-spec.md` menggantikan daftar non-goal MVP untuk langganan, catatan dan favorit, serta wawasan lanjutan |
| 9 | Batas catatan: catatan bersifat rahasia dan dapat diekspor, rencana Pro membatasi 50 simpanan | Yang dibatasi hanya penambahan simpanan tadabbur baru. Favorit, penanda, dan refleksi harian tanpa batas. Catatan lama tidak pernah dihapus (`docs/core/subscription-feature-spec.md` §7.2) |
| 10 | Wawasan Pro melawan kemampuan yang sudah berjalan gratis | **Aplikasi belum rilis dan belum punya pengguna, jadi tidak ada hak lama yang mengikat.** Pemisahnya dibuat atas dasar fungsi: angka yang mengarahkan bacaan hari ini tetap gratis, wawasan mendalam menjadi Pro (`docs/core/subscription-feature-spec.md` §6.4) |
| 11 | Mutiara ayat aktif tanpa diminta melawan `BR-REM-1` ("pengingat tidak pernah aktif dengan sendirinya") dan prinsip §2.1 nomor 3 | **Diputuskan tetap aktif secara bawaan**, dan dicatat sebagai pengecualian eksplisit pada `BR-NOTIF-9`. Syarat wajibnya dua: tunduk pada jam tenang, dan dapat dimatikan satu langkah dari dalam pemberitahuannya sendiri. Pengecualian ditinjau ulang bila tingkat pemadaman tinggi |

---

## 17. Dampak dan Sinkronisasi Dokumen Lain

### 17.1 Dokumen produk

`docs/prd-mvp.md`, `docs/business-roadmap-post-mvp.md`, `docs/prd-post-mvp.md`, dan `docs/qurafy-pro-plan.md` sudah dihapus dan digantikan oleh tiga dokumen: `docs/core/prd-core.md` (aturan inti produk), dokumen ini (fitur fase berikutnya), dan `docs/core/subscription-feature-spec.md` (langganan). Seluruh rujukan pada dokumen lain sudah diarahkan ke tiga dokumen itu.

### 17.2 Dokumen roadmap teknis

`docs/core/backend-roadmap.md` menunjuk dokumen ini dan `docs/core/prd-core.md` sebagai acuan produk, dan mencatat sisa utang teknis MVP.

### 17.3 Dokumen teknis yang menyusul

Dokumen ini berhenti pada batas bisnis. Segala rincian pelaksanaan — bentuk data, aturan teknis, dan bentuk antarmuka antar sistem — menjadi rumah aturan teknis yang sudah ada, yaitu `docs/core/backend-requirements.md`, beserta `docs/core/api-contract.md`.

**Satu dokumen kebutuhan teknis pasca-MVP**, bukan satu dokumen per fitur. Dokumen terpisah per fitur adalah cara daftar non-goal lama menjadi basi.

---

## 18. Register Aturan Bisnis

### 18.1 Aturan lintas fitur

| ID | Aturan | Sumber |
| --- | --- | --- |
| BR-CORE-1 … BR-CORE-9 | Aturan inti produk | `docs/core/prd-core.md` §8 dan §2.2 dokumen ini |

### 18.2 Indeks aturan per fitur

| Fitur | ID | Jumlah | Lokasi teks |
| --- | --- | --- | --- |
| Pengingat | BR-REM-1 … BR-REM-11 | 11 | §5.4 |
| Mode Jeda | BR-PAUSE-1 … BR-PAUSE-12 | 12 | §6.4 |
| Arsip Khatam | BR-ARCH-1 … BR-ARCH-8 | 8 | §8.4 |
| Kartu Ayat | BR-SHARE-1 … BR-SHARE-10 | 10 | §9.4 |
| Khatam Bareng | BR-GROUP-1 … BR-GROUP-11 | 11 | §10.4 |
| Mode Ramadan | BR-RMD-1 … BR-RMD-11 | 11 | §11.4 |
| Pusat Pemberitahuan | BR-NOTIF-1 … BR-NOTIF-12 | 12 | §12.4 |

> **Aturan hanya ditulis satu kali**, yaitu pada fitur yang memilikinya. Register ini adalah indeks, bukan salinan. Perubahan sebuah aturan belum selesai sebelum register ini diperbarui pada perubahan yang sama. Aturan monetisasi dan garis merah ada di `docs/core/subscription-feature-spec.md`.

---

## 19. Skenario Wajib Lulus

Skenario berikut bersifat lintas sistem. Kriteria penerimaan per fitur ada pada masing-masing §x.5, dan tidak diulang di sini.

- ✓ **Riwayat tidak pernah hilang.** Setelah menjeda, hari terlewat, mengulang rencana, membatalkan rencana, mengubah target, dan berhenti berlangganan — tidak ada satu pun riwayat bacaan yang hilang atau berubah.
- ✓ **Satu rencana aktif selamanya.** Dalam keadaan apa pun, termasuk saat rencana dijeda, pengguna tidak dapat memiliki dua rencana aktif.
- ✓ **Jadwal lampau tidak tersentuh.** Tidak ada proses apa pun yang mengubah jadwal yang tanggalnya sudah lewat.
- ✓ **Perjalanan tidak berhenti karena langganan.** Pengguna yang langganannya berakhir di tengah rencana tetap dapat menyelesaikan rencananya sampai khatam.
- ✓ **Data tidak pernah disandera.** Seluruh catatan, refleksi, dan arsip tetap dapat dibuka, dibaca, dan diekspor tanpa biaya dan tanpa syarat.
- ✓ **Kemampuan gratis saat rilis tidak ditarik.** Kemampuan yang dibuka gratis pada rilis perdana tetap gratis pada rilis-rilis berikutnya.
- ✓ **Tidak ada peringkat antar pengguna.** Tidak ada tampilan yang membandingkan kemajuan seorang pengguna dengan pengguna lain.
- ✓ **Catatan pribadi tetap pribadi.** Catatan tadabbur dan refleksi tidak muncul pada statistik, kartu berbagi, maupun tampilan kelompok.
- ✓ **Batas pengingat dipatuhi.** Tidak ada pengguna yang menerima pengingat melebihi batas paketnya, dan tidak ada pengingat yang tiba pada jam tenang.
- ✓ **Teks ayat tidak pernah berubah.** Ayat pada kartu berbagi sama persis dengan ayat pada pembaca, lengkap dengan sumbernya.
- ✓ **Penyelesaian divalidasi.** Tidak ada kemajuan, baik pribadi maupun kelompok, yang tercatat atas dasar klaim tanpa bukti bacaan.
- ✓ **Permintaan berulang aman.** Mengirimkan permintaan yang sama dua kali tidak menghasilkan pencatatan ganda.
- ✓ **Bahasa tidak menghakimi.** Tidak ada satu pun teks yang menyebut kegagalan, keterlambatan, atau kemalasan pengguna.
- ✓ **Zona waktu dihormati.** Pengingat, jadwal, dan rentetan hari mengikuti zona waktu pengguna.
- ✓ **Ramadan tidak memaksa.** Tidak ada rencana pengguna yang berubah menjadi target Ramadan tanpa persetujuannya.
- ✓ **Tawaran tidak muncul pada momen yang dilarang.** Tidak ada tawaran langganan saat pengguna menjalani hari terlewat, baru menjeda, atau membuka catatannya (`docs/core/subscription-feature-spec.md` §9.1).
- ✓ **Pemberitahuan tidak pernah dikarang.** Pusat pemberitahuan kosong sebelum ada pengiriman sungguhan, dan tidak ada satu pun baris di dalamnya yang tidak pernah terkirim.
- ✓ **Mutiara ayat sama untuk semua.** Pada tanggal yang sama, seluruh pengguna menerima pemberitahuan mutiara ayat dengan ayat yang identik.
- ✓ **Pencapaian tidak pernah berulang.** Pencapaian yang sama tidak pernah dikirim dua kali kepada pengguna yang sama, walau mesin pengirim berjalan berkali-kali.
- ✓ **Kelas frekuensi tidak saling makan.** Pencapaian dan mutiara ayat tidak pernah mengurangi atau menggantikan jatah pengingat harian pengguna.

---

## 20. Urutan Pengerjaan

```
1. Persetujuan dokumen ini dan keputusan §16.1
2. Cara pengukuran metrik §3.2
3. Aturan bisnis Fase A (BR-REM, BR-PAUSE, BR-ARCH) beserta uji kepatuhannya
4. Kriteria penerimaan Fase A diuji sebelum dirilis
5. Rilis Fase A → ukur → evaluasi
6. Fase B: Kartu Ayat — pemeriksaan kebenaran teks dan sumber lebih dulu daripada tampilan
7. Fase C: Khatam Bareng dan Mode Ramadan, dengan aturan kerahasiaan disetujui lebih dulu
8. Fase D: Qurafy Pro, setelah isi paket benar-benar ada dan dipakai
9. Fase E: Pusat Pemberitahuan, boleh dikerjakan begitu Fase A selesai karena ia hanya bergantung pada mesin pengiriman Pengingat
```

Prinsipnya: **aturan dan pengukuran lebih dulu daripada tampilan**, dan **pemeriksaan kebenaran lebih dulu daripada kenyamanan** pada fitur yang menyentuh teks Al-Qur'an.

---

## 21. Definition of Done

### 21.1 Daftar bersama (berlaku untuk setiap fitur)

- [ ] Masalah, tujuan bisnis, dan nilai pengguna jelas serta tidak bertentangan dengan aturan inti produk
- [ ] Seluruh aturan bisnis fitur punya ID dan tercatat pada register §18
- [ ] Kriteria penerimaan §x.5 terverifikasi pada perangkat nyata
- [ ] Kasus data historis diuji: jeda, hari terlewat, ulang rencana, batal rencana, dan langganan berakhir tidak menghapus apa pun
- [ ] Batas paket Gratis dan Pro diuji, termasuk penolakan yang jelas saat batas dilampaui
- [ ] Teks yang tampil ke pengguna diperiksa agar tidak memakai bahasa yang menghakimi
- [ ] Cara pengukuran metrik fitur berjalan sebelum rilis
- [ ] Kemampuan yang sebelumnya gratis dipastikan tidak menjadi tertutup
- [ ] Rincian teknis sudah diserahkan ke rumah aturan teknis (§17.3)

### 21.2 Tambahan khusus per fitur

| Fitur | Tambahan yang wajib diuji |
| --- | --- |
| Kartu Ayat (§9) | Teks ayat, nomor ayat, dan sumber terjemahan benar sebelum gambar keluar dari perangkat; tidak ada catatan pribadi yang ikut terbawa |
| Mode Jeda (§6) | Riwayat lampau tidak berubah sedikit pun setelah jeda dilakukan |
| Khatam Bareng (§10) | Kemajuan anggota tidak terlihat sebelum disetujui; tidak ada peringkat; keluar kelompok tidak menghapus riwayat pribadi |
| Pusat Pemberitahuan (§12) | Tidak ada satu pun pemberitahuan yang tampil tanpa pengiriman sungguhan, termasuk pada pemasangan baru; mutiara ayat pada tanggal yang sama identik untuk seluruh pengguna; tombol matikan satu langkah benar-benar menghentikan pengiriman berikutnya |
| Mode Ramadan (§11) | Rencana berjalan tidak berubah tanpa persetujuan; perpindahan masuk dan keluar tidak menghapus apa pun |

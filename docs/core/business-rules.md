# Register Aturan Bisnis — Qurafy

**Status:** **Satu-satunya sumber kebenaran (single source of truth) untuk seluruh aturan bisnis Qurafy.** Semua aturan bisnis produk ditulis **lengkap satu kali** di dokumen ini. Dokumen lain (`prd-core.md`, `prd-next-phase.md`, `subscription-feature-spec.md`) adalah dokumen **latar** (masalah, tujuan bisnis, nilai pengguna, metrik, kriteria penerimaan) dan **merujuk** ke dokumen ini untuk teks aturannya.

**Aturan pemeliharaan:**
1. **Aturan hanya ditulis satu kali**, yaitu di dokumen ini. Tidak ada dokumen lain yang boleh menyalin teks aturan (`BR-*`/`MR-*`) — dokumen lain hanya boleh menyebut **ID** dan merujuk ke sini.
2. **Presedensi:** bila ada pertentangan antara dokumen ini dan dokumen lain, dokumen ini yang menang, kecuali dinyatakan lain di §7.
3. Mengubah sebuah aturan belum selesai sebelum dokumen ini (dan hanya dokumen ini) diperbarui; dokumen yang merujuk tidak perlu disentuh selama ia hanya menyebut ID.

**Dokumen terkait:**
- `docs/core/prd-core.md` — PRD MVP (latar, target pengguna, alur inti, fitur inti, arsitektur). Aturan intinya ada di dokumen ini §2.
- `docs/core/prd-next-phase.md` — PRD fitur fase berikutnya (pengingat, mode jeda, arsip, kartu ayat, khatam bareng, Ramadan, pusat pemberitahuan). Aturannya ada di dokumen ini §3–§5.
- `docs/core/subscription-feature-spec.md` — spesifikasi paket Free vs Pro (matriks, harga). Garis merah langganannya ada di dokumen ini §6.
- `docs/features/khatam-group.md` — spesifikasi teknis Khatam Bareng (algoritma, skema DB, wire shape API). Aturan bisnisnya ada di dokumen ini §5.5.
- `docs/core/backend-requirements.md` — aturan teknis & Clean Architecture.

---

## 1. Cara Membaca Register Ini

- **ID aturan** memakai prefix domain: `BR-CORE` (inti produk), `BR-REM` (pengingat), `BR-PAUSE` (mode jeda), `BR-ARCH` (arsip khatam), `BR-SHARE` (kartu ayat), `BR-GROUP` (khatam bareng), `BR-RMD` (mode Ramadan), `BR-NOTIF` (pusat pemberitahuan), `MR` (garis merah langganan).
- **Angka** setelah prefix adalah nomor urut aturan yang **tidak pernah didaur ulang**. Aturan yang dipensiunkan ditandai *(dipensiunkan)*, bukan dihapus, agar rujukan lama tetap jelas.
- Setiap aturan **wajib punya pengujian** pada kode (definition of done ada di masing-masing PRD).

---

## 2. Aturan Inti Produk (`BR-CORE`)

Aturan mengikat untuk **seluruh fitur**, termasuk fitur fase berikutnya. Diperluas dari `prd-core.md` §8 dan dipakai lintas fitur pada `prd-next-phase.md` §2.2.

**Latar prinsip (§2 dokumen PRD pasca-MVP):** (1) Ibadah lebih dulu, aplikasi kemudian — tidak ada fitur yang membuat pengguna merasa ditegur/dipermalukan/dihakimi; (2) Tidak ada data ibadah yang hilang; (3) Nilai dulu, permintaan kemudian; (4) Kesederhanaan sebagai bentuk penghormatan; (5) Keberhasilan diukur sampai khatam, bukan sampai membuka aplikasi.

| ID | Aturan | Catatan lintas fitur |
|---|---|---|
| **BR-CORE-1** | Satu pengguna hanya memiliki **satu rencana khatam aktif**. | Rencana yang dijeda **tetap** rencana aktif. |
| **BR-CORE-2** | Riwayat bacaan **tidak pernah dihapus atau diubah**. | Berlaku mutlak untuk Mode Jeda, pemulihan hari terlewat, Khatam Bareng, dan berakhirnya langganan. |
| **BR-CORE-3** | Jadwal yang sudah lampau **tidak pernah diubah**. | Mengubah target dan pemulihan hanya menyentuh hari ini ke depan. |
| **BR-CORE-4** | Status jadwal hanya **selesai atau terlewat**. | Mode jeda tidak menambah status baru. |
| **BR-CORE-5** | **Penyelesaian divalidasi sistem**, bukan klaim pengguna. | Berlaku juga untuk kemajuan kelompok. |
| **BR-CORE-6** | Layanan ini **sumber kebenaran** atas kemajuan dan penyelesaian. | Berlaku juga untuk kemajuan kelompok. |
| **BR-CORE-7** | Penyelesaian berjalan **utuh**: berhasil seluruhnya atau tidak sama sekali. | Tidak berubah. |
| **BR-CORE-8** | Permintaan yang **diulang tidak menghasilkan pencatatan ganda**. | Berlaku untuk pencatatan dari pengingat, kartu ayat, dan kelompok. |
| **BR-CORE-9** | Kesalahan wajar dikembalikan sebagai **pesan yang jelas**. | Berlaku untuk seluruh fitur baru. |
| **BR-CORE-10** | Setiap sesi baca menyimpan **sumber pencatatannya**: `app` (dibaca di aplikasi) atau `physical` (dibaca dari Quran fisik, dicatat lewat timer). Flag ini **hanya penanda dan filter** — validasi penyelesaian, streak, milestone, analitik, dan kemajuan kelompok tetap menghitung seluruh sesi tanpa membedakan sumber. Klien **wajib** mengirim `readingSource`; baris historis yang asalnya tidak tercatat bernilai `unknown` dan nilai itu tidak dapat dikirim klien. | Berlaku untuk sesi personal maupun sesi grup. |

### 2.1 Larangan mengubah atau menghapus masa lalu

1. **Dilarang menghapus** riwayat bacaan, jadwal lampau, catatan, atau refleksi — termasuk saat menjeda, mengulang, membatalkan, atau berhenti berlangganan.
2. **Dilarang menimpa** catatan atau refleksi pengguna, termasuk untuk memperbaiki tampilan.
3. **Dilarang menahan** data pengguna sebagai syarat pembayaran.

> **Catatan asal:** `prd-core.md` §8 menulis sepuluh butir aturan inti tanpa ID. Butir-butir itu dipetakan ke `BR-CORE-1..9` di dokumen ini; butir "jadwal selesai hanya jika seluruh target hari tuntas divalidasi layanan" dan "penyesuaian menghitung ulang dari posisi bacaan nyata terakhir" tercakup oleh `BR-CORE-5`/`BR-CORE-6`/`BR-CORE-3` dan tetap berlaku sebagai rincian turunan.

### 2.2 Hapus akun permanen (`BR-ACCT`)

1. **BR-ACCT-1 — Pengguna dapat menghapus akunnya sendiri secara permanen.** Seluruh data miliknya terhapus tanpa pemulihan: rencana khatam, jadwal, sesi bacaan, habit, simpanan ayat, pengaturan, langganan, milestone, pengingat, perangkat, notifikasi, dan refresh token. Record Firebase Auth pengguna juga dihapus.
2. **BR-ACCT-2 — Pengecualian `BR-CORE-2` dan §2.1 butir 1.** Penghapusan akun atas permintaan pengguna adalah **satu-satunya** jalur yang boleh menghapus riwayat bacaan. Tidak ada operasi lain (jeda, regenerate, batal, arsip, berhenti berlangganan) yang boleh menghapus riwayat.
3. **BR-ACCT-3 — Dampak ke grup.** Grup yang di-host pengguna ikut terhapus permanen untuk seluruh anggota. Keanggotaan pengguna di grup orang lain hilang; grup dan riwayat anggota lain tidak disentuh.
4. **BR-ACCT-4 — Konfirmasi eksplisit.** Penghapusan hanya dijalankan bila klien mengirim `confirm=true`; tanpa itu permintaan ditolak dan tidak ada data yang dihapus.

---

## 3. Aturan Fitur Fase A

### 3.1 Pengingat Harian (`BR-REM`)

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

### 3.2 Mode Jeda (`BR-PAUSE`)

1. **BR-PAUSE-1 — Jeda tidak menghapus apa pun.** Riwayat bacaan, jadwal lampau, catatan, dan refleksi tetap utuh.
2. **BR-PAUSE-2 — Rencana yang dijeda tetap rencana aktif.** Jeda adalah penanda pada rencana yang sama, bukan status baru, sehingga pengguna tetap tidak dapat membuat rencana kedua.
   > Dengan aturan ini, aturan inti tentang satu rencana aktif (`BR-CORE-1`) tidak dilanggar, dan tidak ada celah untuk menjalankan dua perjalanan sekaligus.
3. **BR-PAUSE-3 — Saat jeda berakhir, jadwal dilanjutkan dari posisi bacaan terakhir yang benar-benar terekam**, bukan dari posisi yang seharusnya menurut jadwal.
4. **BR-PAUSE-4 — Jeda wajib menyebut tanggal selesainya.** Jeda tanpa tanggal akhir adalah pembatalan yang menyamar, dan tidak diizinkan.
5. **BR-PAUSE-5 — Batas jeda per paket.** Gratis: maksimal 3 hari per jeda, 2 kali per rencana. Pro: maksimal 30 hari per jeda, 6 kali per rencana, dengan total pergeseran target tidak melebihi 90 hari.
6. **BR-PAUSE-6 — Memperpanjang jeda dihitung sebagai jeda baru**, sehingga batas pada BR-PAUSE-5 tetap berlaku.
7. **BR-PAUSE-7 — Rentetan hari dibekukan selama jeda, untuk semua paket.** Hari di dalam rentang jeda tidak memutus rentetan dan tidak menambahnya; rentetan dilanjutkan dari nilai sebelum jeda.
   > Pembekuan rentetan berlaku sama untuk Gratis dan Pro. Ini bukan fitur berbayar. Cara mencegah penyalahgunaan jeda adalah batas pada BR-PAUSE-5, bukan menjadikan rentetan sebagai barang dagangan.
8. **BR-PAUSE-8 — Selama jeda, pengguna tetap dapat membaca lebih awal bila ingin.** Bacaan itu tetap tercatat dan menggeser posisi lanjutan.
9. **BR-PAUSE-9 — Jeda tidak mengubah status jadwal yang sudah lampau.** Jadwal yang sudah terlewat tetap terlewat dan tetap tersimpan pada riwayat; penanganannya mengikuti pemulihan otomatis yang sudah berjalan.
10. **BR-PAUSE-10 — Pengguna tetap dapat membatalkan rencana saat dijeda.** Jeda tidak boleh menjadi jebakan yang mengunci pengguna.
11. **BR-PAUSE-11 — Selama jeda, pengingat harian dihentikan** dan diganti satu pesan saat jeda berakhir, kecuali pengguna memilih untuk tetap diingatkan. Jeda berakhir pada batas tanggal (`plan_pauses.end_date`, bertipe `DATE`), dan rentang jeda berlaku **inklusif**: bila jeda mulai 1 dan selesai 5, maka tanggal 1 sampai 5 adalah hari jeda dan pengguna kembali pada tanggal **6**. Karena itu pesan kembali dikirim pada hari setelah `end_date`, bukan pada `end_date` itu sendiri — pada hari itu pengguna masih cuti. Pesan **tidak** dikirim tepat tengah malam: ia ditahan sampai pukul **04:00** waktu lokal (`entity.ResumeSendHour`) agar terbaca sebagai ajakan memulai, bukan push yang membangunkan. Bila proses sempat mati, pesan menyusul pada tick pertama setelah pukul 04:00 selama masih di dalam jendela 72 jam (`entity.ResumeWindow`). Pesan dikirim sekali per jeda, dikunci oleh `reminder_logs.pause_ended_on` yang menyimpan `end_date`.
12. **BR-PAUSE-12 — Target tanggal bergeser, dan pengguna diberi tahu.** Tidak ada pergeseran target tanpa sepengetahuan pengguna.

### 3.3 Arsip Khatam dan Statistik per Khatam (`BR-ARCH`)

1. **BR-ARCH-1 — Arsip bersifat permanen.** Riwayat khatam tidak pernah hilang, termasuk bila pengguna mengulang, menjeda, mengganti rencana, atau berhenti berlangganan.
2. **BR-ARCH-2 — Daftar khatam dan ringkasan dasarnya gratis selamanya**, tanpa batas jumlah dan tanpa batas usia.
   > **Daftar riwayat khatam tidak boleh dipindahkan ke paket berbayar, dibatasi jumlahnya, atau dikunci dengan alasan apa pun.** Melihat kembali perjalanan ibadah sendiri adalah hak pengguna, bukan fitur.
3. **BR-ARCH-3 — Statistik hanya berisi pencapaian pengguna sendiri.** Tidak ada perbandingan dengan pengguna lain di seluruh produk.
4. **BR-ARCH-4 — Statistik tidak menampilkan catatan pribadi pengguna**, termasuk catatan tadabbur dan refleksi harian.
5. **BR-ARCH-5 — Pengguna dapat mengekspor riwayat khatamnya** kapan saja, tanpa biaya dan tanpa syarat.
6. **BR-ARCH-6 — Cap "khatam" hanya muncul pada perjalanan yang benar-benar selesai.** Rencana yang belum selesai boleh memiliki ringkasan, tetapi tidak boleh terlihat seolah sudah khatam.
7. **BR-ARCH-7 — Arsip tidak dapat terhapus secara tidak sengaja.** Bila pengguna memang ingin menghapus data pribadinya, jalurnya harus disengaja dan akibatnya dijelaskan.
8. **BR-ARCH-8 — Setiap entri arsip menyimpan asal muasal perjalanan**: posisi awal, tanggal mulai, tanggal selesai, dan berapa kali rencana itu diubah.

---

## 4. Aturan Fitur Fase B

### 4.1 Kartu Ayat untuk Berbagi (`BR-SHARE`)

Bagian ini paling sensitif: kesalahan pada teks atau makna ayat yang menyebar luas merusak reputasi secara permanen.

1. **BR-SHARE-1 — Ayat tidak boleh dipotong sebagian.** Yang dibagikan adalah ayat utuh sesuai nomor ayatnya.
2. **BR-SHARE-2 — Sumber selalu tercantum.** Nama surah dan nomor ayat wajib tampil pada gambar.
3. **BR-SHARE-3 — Teks Arab tidak boleh diubah, ditambah, atau dihias ulang** dengan cara yang mengubah bacaannya. Hiasan visual diperbolehkan; perubahan teks tidak.
4. **BR-SHARE-4 — Terjemahan wajib mencantumkan sumber resminya.** Tidak ada terjemahan yang berasal dari pengguna.
5. **BR-SHARE-5 — Pesan pribadi tidak boleh menempel pada teks ayat.** Bila pengguna menambahkan pesan, pesan itu tampil terpisah dan jelas bukan bagian dari ayat.
6. **BR-SHARE-6 — Catatan pribadi pengguna tidak ikut terbawa ke gambar**, termasuk catatan tadabbur dan refleksi.
7. **BR-SHARE-7 — Gambar tidak boleh menyerupai fatwa, nasihat keagamaan resmi, atau atribusi kepada tokoh tertentu.**
8. **BR-SHARE-8 — Ayat dibaca langsung dari sumber data resmi Qurafy, bukan diketik pengguna.**
9. **BR-SHARE-9 — Identitas Qurafy tampil wajar pada kartu versi gratis**, sebagai tanda asal, bukan iklan yang mengganggu.
10. **BR-SHARE-10 — Kartu tidak boleh menampilkan angka kemajuan pribadi yang bersifat memamerkan**, kecuali pengguna secara sadar memilih membagikan ringkasan perjalanannya (lihat `BR-ARCH`).

---

## 5. Aturan Fitur Fase C

### 5.1 Mode Ramadan (`BR-RMD`)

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

### 5.5 Khatam Bareng (`BR-GROUP`)

> **Spesifikasi teknis** (dua mode: algoritma estafet & khatam bersama, skema DB, wire shape API) ada di `docs/features/khatam-group.md`. Aturan bisnisnya di bawah ini berlaku untuk **kedua mode**.

1. **BR-GROUP-1 — Kemajuan terlihat secara bawaan, dapat disembunyikan.** Kemajuan anggota hanya terlihat oleh anggota kelompok yang bersangkutan. Saat bergabung, kemajuan anggota **terlihat secara bawaan** (tidak ada yang disembunyikan); anggota yang menginginkannya privat dapat **menyembunyikannya kapan saja** lewat Setelan Privasi grup setelah bergabung. **Pengecualian: host.** Host grup selalu melihat kemajuan seluruh anggotanya (angka, bacaan, dan nama pemegang porsi) tanpa peduli pilihan privasi anggota — host memerlukan gambaran penuh untuk mengelola kelompok. Flag `hasConsent` tetap tampil apa adanya di wire, dan pengecualian ini **tidak** berlaku antar-anggota biasa maupun untuk host di grup yang bukan miliknya. **Pengecualian kedua: diri sendiri.** Pilihan menyembunyikan kemajuan mengatur apa yang **orang lain** lihat, bukan apa yang anggotanya sendiri lihat tentang dirinya. Anggota yang menyembunyikan kemajuannya **tetap** melihat `progressPercent`, bacaan, dan angka kontribusinya sendiri di seluruh endpoint (Detail, riwayat, analitik, dan respons sesi) — angka diri sendiri **tidak pernah** dikirim `null` karena pilihan privasinya sendiri. **Pengecualian ketiga: grup yang sudah berakhir.** Setelah grup `completed`/`archived`, analitik grup bersifat historis dan read-only; progres seluruh anggota ditampilkan tanpa disaring consent, karena tidak ada lagi yang bisa disembunyikan atau dikejar. Consent tetap berlaku pada Detail/papan selama grup berjalan.
2. **BR-GROUP-2 — Anggota dapat keluar kapan saja**, tanpa merusak kelompok dan tanpa kehilangan riwayat bacaan pribadinya.
3. **BR-GROUP-3 — Dilarang menampilkan peringkat yang mempermalukan.** Tidak ada daftar anggota paling lambat, tidak ada perbandingan antar pengguna, dan tidak ada pemberitahuan yang menyoroti anggota yang tertinggal.
4. **BR-GROUP-4 — Kelompok tidak memiliki kuasa atas rencana pribadi seseorang.** Rencana pribadi tetap utuh dan tidak dapat diubah, dijeda, atau dibatalkan oleh kelompok.
5. **BR-GROUP-5 — Konten pribadi tidak dibagikan ke kelompok**, termasuk catatan tadabbur dan refleksi. Yang terlihat hanya angka kemajuan.
6. **BR-GROUP-6 — Bergabung ke kelompok selalu gratis, tanpa batas.** Yang dibatasi adalah jumlah kelompok yang dikelola dan kapasitas anggotanya.
7. **BR-GROUP-7 — Batas kapasitas kelompok.** Gratis: satu kelompok yang dikelola, sampai 5 anggota. Pro: sampai 50 anggota dan boleh mengelola beberapa kelompok sekaligus.
8. **BR-GROUP-8 — Mengikuti kelompok tidak mewajibkan mengikuti rencana kelompok.** Anggota yang sudah punya rencana pribadi tetap dapat bergabung tanpa mengubah rencananya.
9. **BR-GROUP-9 — Kelompok tidak aktif diarsipkan otomatis setelah 90 hari tanpa kegiatan**, dapat dipulihkan, dan tidak pernah dihapus. Riwayat kemajuan anggota tetap tersimpan.
10. **BR-GROUP-10 — Anggota baru yang bergabung di tengah perjalanan mengikuti bagian yang tersisa**, bukan bagian yang sudah selesai. Bagian yang belum tersentuh dihitung ulang agar tidak ada yang terlewat. Porsi yang sudah selesai tidak pernah diubah; rekalkulasi dimulai dari porsi belum-selesai paling awal, dibagi rata ke anggota yang belum mendapat bagian ditambah anggota baru, tanpa mengubah urutan anggota. Bergabung hanya terbuka pada **7 hari pertama sejak kelompok mulai**; setelah itu undangan ditutup permanen dan komposisi kelompok terkunci sampai khatam selesai.
10b. **BR-GROUP-10b — Host dapat memicu rekalkulasi papan giliran secara manual.** Rekalkulasi otomatis hanya berjalan saat anggota **bertambah**; saat anggota **berkurang** (keluar), porsi yang ditinggalkan terbuka untuk relay tetapi jumlah porsi per hari tidak menyusut sehingga tersisa porsi terbuka menggantung di hari-hari berikutnya. Host berwenang membangun ulang papan giliran **besok ke atas** dengan komposisi anggota **aktif terkini** lewat aksi regenerate, sehingga porsi terbuka masa depan kembali terisi dan jumlah porsi/hari menyesuaikan jumlah anggota aktif. Cakupan mengikuti `BR-GROUP-10`: porsi **hari ini dan lampau tidak disentuh** dan porsi `done` tidak pernah diubah; porsi besok+ berstatus `taken` **ikut dibangun ulang** (slot masa depan belum punya bacaan berjalan).
11. **BR-GROUP-11 — Kemajuan kelompok dihitung dari kemajuan pribadi yang sah**, bukan dari klaim anggota. Aturan validasi penyelesaian tetap berlaku penuh.
12. **BR-GROUP-12 — Data kemajuan kelompok dan data pribadi terisolasi total.** Sesi baca boleh dicatat sekali dengan penanda tujuan yang terpisah, tetapi kemajuan kelompok tidak pernah masuk ke statistik pribadi dan sebaliknya. Riwayat sesi bertujuan kelompok tetap tersimpan sebagai kontribusi historis kelompok meski anggota tersebut keluar, dan tidak ikut dihitung pada kemajuan pribadinya.
13. **BR-GROUP-13 — Kelompok tidak memaksa, tetapi boleh menawarkan pilihan atas rencana pribadi.** Saat bergabung, anggota yang punya rencana pribadi aktif boleh memilih untuk menjeda rencananya atau membiarkannya berjalan; keputusan itu milik anggota, bukan kelompok (menegaskan `BR-GROUP-4`). Jeda yang dipilih dengan cara ini dihitung sebagai jeda biasa dan tunduk pada kuota paketnya, sehingga tidak menjadi celah jeda tanpa batas.
14. **BR-GROUP-14 — Turun paket host tidak pernah memangkas yang sudah ada.** Saat host turun dari Pro ke Gratis dengan lebih dari satu kelompok atau kelompok beranggota lebih dari batas Gratis, seluruh kelompok **tetap berjalan** dan **tidak ada anggota yang dikeluarkan atau diarsipkan otomatis**. Yang dibekukan hanya **pertumbuhan**: host tidak dapat membuat kelompok baru selama jumlah kelompok yang dikelolanya melebihi batas Gratis, dan kelompok yang anggotanya sudah melebihi batas Gratis **dikunci kapasitasnya pada jumlah anggota saat turun paket** (*high-water mark*) sehingga tidak menerima anggota baru sampai jumlahnya turun di bawah kunci itu. Batas hanya ditegakkan pada **aksi penambahan**, bukan secara retroaktif (menegaskan `MR-11`, `MR-12`).

---

### 5.6 Kalender & Agenda Harian (`BR-CAL`)

> **Spesifikasi teknis** (tiga endpoint, wire shape, matriks kemungkinan) ada di `docs/features/calendar.md`. Wire shape API di `api-contract.md` §11.

Kalender adalah **peta jadwal yang masih berjalan**, bukan riwayat. Aturan di bawah menjelaskan kenapa sesuatu tampil atau tidak tampil — bukan sekadar bagaimana ia diserialisasi.

1. **BR-CAL-1 — Kalender hanya memetakan yang masih berjalan.** Plan personal `cancelled` dan `completed` serta grup `completed` dan `archived` **tidak pernah** dipancarkan, dalam keadaan apa pun. Alasannya: kalender menjawab "apa yang harus kubaca sekarang", sedangkan riwayat menjawab "apa yang sudah kulakukan". Mencampur keduanya membuat sel kalender penuh tanda yang tidak bisa ditindaklanjuti. Riwayat tetap lengkap dan tidak berkurang di `GET /tracker/khatam/plans` (arsip), `GET /analytics`, dan `GET /khatam/groups/history` — tidak ada data yang hilang, hanya tidak muncul di kalender.
2. **BR-CAL-2 — Porsi yang sudah tuntas tetap milik pembacanya, termasuk setelah keluar grup.** Setelah anggota keluar dari sebuah grup, porsi `done` miliknya **tetap tampil** di kalender sebagai jejak karyanya, sedangkan porsi yang belum selesai **hilang** karena sudah dilepas ke anggota lain lewat `OpenSlotsByAssignee`. Aturan ini menegaskan `BR-GROUP-2` (keluar tidak menghapus riwayat bacaan pribadi) tanpa memberi kesan bahwa porsi yang belum dibaca masih menjadi tanggungannya.
3. **BR-CAL-3 — Status hari diturunkan dari tanggal, kalender tidak menunggu scheduler.** Jadwal personal yang belum punya status tersimpan dinilai dari tanggalnya: tanggal lampau → `missed`, hari ini → `today`, tanggal depan → `upcoming`. Kalender tidak boleh menampilkan hari lampau sebagai "belum dibaca" hanya karena job penjadwal belum berjalan. Konsekuensinya status `missed` di kalender adalah **penilaian waktu**, bukan tuduhan: ia berubah otomatis begitu pembaca menuntaskan jadwal itu.
4. **BR-CAL-4 — Status grup mencerminkan keadaan porsinya.** Grup yang belum dimulai → `paused` (tidak ada yang tertinggal, tidak ada yang bisa dibaca); seluruh porsi hari itu `done` → `completed`; sebagian `done` → `partial`; tanggal lampau dengan porsi yang belum tuntas → `missed`; hari ini → `today`; depan → `upcoming`.
5. **BR-CAL-5 — Jeda bukan kelalaian.** Tanggal yang jatuh di dalam rentang `plan_pauses` berstatus `paused` dan **menimpa** `missed`. Ini menegaskan semangat Mode Jeda (`BR-PAUSE`): jeda yang dipilih sadar tidak boleh tercatat sebagai hari yang terlewat. Aturan ini berlaku tanpa memandang apakah jeda itu dipilih sendiri atau akibat mengikuti kelompok (`BR-GROUP-13`).
6. **BR-CAL-6 — Yang tampil hanya porsi yang relevan bagi pembaca.** Sebuah porsi grup dipancarkan bila **milik pembaca** (`assignee_id` = dirinya) **atau** porsi itu **terbuka untuk relay**. Porsi milik anggota lain yang tidak terbuka tidak pernah muncul — kalender tidak membocorkan papan giliran anggota lain. `isMine` = `assignee_id == user`, dan klien wajib memakai `isMine` untuk menentukan "giliranmu", **bukan** `status`.
7. **BR-CAL-7 — Strip juz menandai posisi ayat, bukan batas juz.** Strip `Juz N` dipancarkan untuk **ayat mana pun**, dan menunjuk juz yang memuat ayat awal slot itu. Slot yang mulai di tengah juz **tetap** mendapat strip — pembaca justru perlu tahu ia sedang berada di juz berapa. Strip hanya kosong (`null`) bila posisi slot tidak diketahui (porsi grup yang belum dibagi ayat) atau ayatnya di luar mushaf. Catatan riwayat: aturan ini semula berbunyi "hanya bila slot dimulai tepat di ayat pertama sebuah juz"; diubah karena pada plan yang dibagi per halaman/ayat, hampir semua hari tidak pernah dimulai di batas juz sehingga strip nyaris tidak pernah muncul.
8. **BR-CAL-8 — Kalender tidak mengarang waktu.** Slot personal **tidak pernah** membawa `startTime`/`endTime` karena memang tidak ada kolomnya; yang dikirim hanya `prayerWindow` berupa **key** (`subuh`…`night`). Label interval (`Ba'da Subuh`) dan jam sholat tidak dikirim server — keduanya butuh perhitungan falak dan preferensi tampilan yang menjadi tanggung jawab klien. Kalender lebih baik diam daripada menebak.
9. **BR-CAL-9 — Kalender tidak pernah menulis.** Ketiga endpoint kalender murni baca. `Idempotency-Key` tidak diberi efek apa pun, tidak ada rollup yang diperbarui, tidak ada status yang dipersist saat kalender dibaca. Membuka kalender seratus kali tidak mengubah satu baris pun.
10. **BR-CAL-10 — Zona waktu tidak pernah menggagalkan permintaan.** Zona efektif diambil berurutan: header `X-Timezone` → `users.timezone` → `Asia/Jakarta`. Header yang tidak valid atau tidak dikenal **diabaikan** dan jatuh ke sumber berikutnya, bukan menghasilkan `400`. Kalender adalah layar pertama yang dibuka pengguna; menggagalkannya karena header opsional yang salah akan membuat aplikasi tampak rusak padahal hanya zona waktunya yang tidak dikenali.

---

### 5.7 Milestone & Trofi (`BR-MILESTONE`)

> **Spesifikasi teknis** (katalog kode, wire shape, aturan overlay) ada di `docs/features/milestone.md`. Kontrak API final di `api-contract.md` §13.

1. **BR-MILESTONE-1 — Milestone selalu gratis.** Seluruh metrik, tangga trofi, dan koleksi langka tersedia untuk pengguna Free tanpa gating Pro. `GET /milestones` tidak boleh mengembalikan `ANALYTICS_PRO_REQUIRED`; pemisahan dari analytics Pro adalah alasan endpoint ini ada.
2. **BR-MILESTONE-2 — Angka milestone bersifat seumur hidup dan tidak pernah turun.** `juzCompleted`, `schedulesCompleted`, `khatamCount`, dan `longestStreakDays` hanya boleh naik. Membatalkan, mengarsipkan, atau meregenerasi plan tidak mengurangi angka yang sudah tercapai.
3. **BR-MILESTONE-3 — Kode lencana adalah kontrak permanen.** Kode yang sudah dirilis tidak boleh diubah atau dihapus; menambah kode baru diperbolehkan. Klien mengabaikan kode yang tidak dikenal, dan backend tidak mengirim judul, tier, bentuk, atau warna.
4. **BR-MILESTONE-4 — Juz tuntas diukur dari cakupan ayat.** Satu juz dianggap tuntas hanya bila seluruh ayat dalam rentang juz tercakup jadwal personal berstatus `completed`, dihitung lintas plan dan dideduplikasi per nomor juz. Sesi parsial, field `juz` pada satu posisi, atau pembagian halaman tidak cukup.
5. **BR-MILESTONE-5 — Hanya aktivitas personal yang dihitung.** Sesi dan porsi Khatam Bareng tidak menambah juz, jadwal, khatam, streak, atau koleksi langka. Ini menegaskan `BR-GROUP-12`.
6. **BR-MILESTONE-6 — `schedulesCompleted` menghitung jadwal, bukan sesi.** Satu jadwal yang dituntaskan menambah satu, berapa pun jumlah sesinya. Plan batal atau regenerasi tidak menghapus hitungan jadwal yang sudah selesai.
7. **BR-MILESTONE-7 — `khatamCount` menghitung khatam penuh, termasuk pengulangan.** Satu plan dihitung khatam hanya bila jadwal `completed` dalam plan itu menutup seluruh 30 juz. Plan yang hanya membaca Juz 20–An-Nas tidak menambah `khatamCount`, meskipun juz 20–30 tetap masuk koleksi juz. Khatam berulang menambah angka ini tanpa menambah juz unik.
8. **BR-MILESTONE-8 — Trofi Istiqamah memakai rekor streak, bukan streak berjalan.** Metriknya `longestStreakDays` (hari berturut-turut dengan aktivitas bacaan personal), mengikuti batas hari `X-Timezone`. Memakai `current_streak` akan membuat trofi yang sudah diraih hilang saat streak putus.
9. **BR-MILESTONE-9 — Koleksi langka permanen dan dievaluasi di server.** Setiap kode disimpan unik per `user_id + code` beserta `unlocked_at`; event berulang tidak membuat duplikat. Jendela fajar, sepertiga malam, dan Ramadan ditentukan server, memakai `startedAt` sesi untuk trofi waktu dan waktu lokal pengguna.
10. **BR-MILESTONE-10 — Overlay hanya mengirim delta.** Response `POST /schedules/:id/sessions` dan `POST /schedules/:id/complete` boleh membawa `milestone.newlyUnlocked` berisi lencana yang baru terbuka pada aksi itu. Snapshot penuh tetap milik `GET /milestones`; backend tidak mengirim `achieved[]` atau boolean per trofi.
11. **BR-MILESTONE-11 — Evaluasi milestone atomik dan idempoten.** Rollup dan trofi diperbarui dalam transaksi yang sama dengan sesi/penyelesaian jadwal. Replay `requestId` yang sama wajib mengembalikan `newlyUnlocked: []` dan tidak boleh memunculkan overlay dua kali.
12. **BR-MILESTONE-12 — Milestone tidak memakai pusat pemberitahuan.** Trofi tidak membuat baris `notification_items`, tidak mengirim push, dan tidak memakai kuota kategori `pencapaian`. Notifikasi pencapaian yang sudah ada tetap berjalan terpisah tanpa saling menekan.
13. **BR-MILESTONE-13 — Perintis Qurafy terbuka pada bacaan pertama, bukan saat mendaftar.** `pioneer_qurafy` hanya untuk akun yang dibuat pada tahun rilis Qurafy (konstanta server, saat ini 2026 UTC), dan baru terbuka saat aksi baca personal pertama (sesi baca atau penyelesaian jadwal). Backfill sebelum rilis menghitung metrik dari riwayat yang ada dan hanya memberikan `pioneer_qurafy` kepada akun tahun rilis yang sudah memiliki aktivitas baca personal; akun tanpa aktivitas belum mendapatkannya. Nama trofi adalah "Perintis Qurafy"; kode `pioneer_qurafy` permanen dan tidak berubah.

---

## 6. Garis Merah Langganan (`MR`)

**Prinsip dasar:** Qurafy menganut model freemium berkeadilan — **tidak menjual ibadah dan tidak menjual isi Al-Qur'an.**
- **Isi (selalu gratis selamanya):** seluruh teks Al-Qur'an, terjemahan, tafsir, audio murottal, pencarian ayat, pengaturan tampilan.
- **Kemampuan (boleh Pro):** kelonggaran tanpa kuota (pause), wawasan historis mendalam, ketepatan pengingat kontekstual, alat berbagi/ekspor arsip, skala kolaborasi kelompok. Smart Recovery **tidak** termasuk: pemulihan jadwal tertinggal gratis untuk semua paket.

### 6.1 Garis merah payung (`MR-1` s/d `MR-21`)

1. **MR-1 s/d MR-10 (Hak Ibadah Pengguna):**
   - Menjalankan satu active KhatamPlan sampai selesai, mencatat bacaan, dan melihat jadwal hari ini tidak boleh di-paywall.
   - Mode jeda wajib tersedia di Free sebagai jalan keluar saat sakit/berhalangan. Pemulihan jadwal tertinggal (Smart Recovery) **gratis dan tanpa kuota untuk semua paket** — pembatasan kuota recovery adalah pelanggaran garis merah ini.
   - Daftar dan detail riwayat khatam yang sudah selesai (arsip) dapat dibuka gratis selamanya tanpa batas jumlah atau usia arsip.
   - Catatan pribadi, refleksi harian, dan tadabbur selalu milik pengguna dan tidak boleh dikunci saat langganan berakhir.
2. **MR-11 s/d MR-17 (Siklus Hidup Langganan):**
   - Berakhirnya langganan Pro tidak pernah membatalkan plan aktif atau menghapus session yang sudah tercatat.
   - Downgrade tidak membatalkan jeda yang sedang aktif. Batas Free hanya berlaku untuk aksi jeda *berikutnya*.
   - Satu langganan berlaku untuk satu akun pengguna dan tersinkronisasi di seluruh perangkat pengguna.
3. **MR-18 s/d MR-21 (Larangan Penyanderaan Data):**
   - Fitur yang gratis pada rilis perdana tidak boleh ditarik atau dipindahkan ke paket berbayar di kemudian hari.
   - Data ibadah tidak boleh dijadikan alat negosiasi, tidak boleh ada ancaman kehilangan data, dan dilarang menampilkan pesan paywall yang menakut-nakuti pada saat pengguna sedang berhalangan/tertinggal.

### 6.2 Detail aturan siklus hidup langganan

| ID | Aturan Mengikat |
|---|---|
| **MR-11** | Langganan yang berakhir tidak menghentikan apa pun. Pengguna tetap membaca, mencatat, dan menyelesaikan rencana yang sedang berjalan. |
| **MR-12** | Penurunan paket tidak menghapus data. Simpanan, catatan, dan refleksi yang sudah ada tetap utuh dan dapat dibuka. Yang berlaku adalah batas penambahan baru. |
| **MR-13** | Tidak ada penagihan otomatis mendadak. Uji coba gratis wajib mengirim pemberitahuan sebelum berakhir. |
| **MR-14** | Pembatalan renewal bersifat satu langkah, mudah ditemukan, tanpa perlu menghubungi dukungan. |
| **MR-15** | Masa tenggang 7 hari setelah gagal bayar sebelum hak Pro ditangguhkan. |
| **MR-16** | Pengembalian dana mengikuti ketentuan toko aplikasi; Qurafy tidak mempersulit permintaan yang wajar. |
| **MR-17** | Satu langganan berlaku untuk satu pengguna dan aktif di seluruh perangkat pengguna tersebut. |
| **MR-18** | Kemampuan yang gratis pada rilis perdana tetap gratis. Tidak boleh dikunci, dibatasi, atau dipindahkan ke paket berbayar di kemudian hari. |
| **MR-19** | Batas simpanan hanya berlaku untuk penambahan baru; pengguna diberi tahu sebelum batas tercapai, dan tidak ada simpanan lama yang dihapus. |
| **MR-20** | Pengguna yang berhenti berlangganan tetap dapat membuka seluruh catatan dan refleksinya; hanya penambahan baru yang tertahan. |
| **MR-21** | Data ibadah pengguna tidak pernah menjadi alat negosiasi. Qurafy tidak menahan riwayat, catatan, refleksi, atau arsip khatam untuk mendorong perpanjangan, dan tidak menampilkan ancaman kehilangan data sebagai cara menagih. |

---

## 7. Aturan Fitur Fase E — Pusat Pemberitahuan (`BR-NOTIF`)

1. **BR-NOTIF-1 — Lima kategori.** Pusat pemberitahuan memuat pengingat, pencapaian, mutiara ayat, recap mingguan, dan **kelompok**. Tidak ada kategori keenam tanpa perubahan pada dokumen ini lebih dulu. Recap menjadi kategori sendiri meski hari ini berbagi sakelar dengan pencapaian, karena hanya Pro yang menerimanya; memisahkan kategorinya membuat filter aplikasi dapat menyembunyikannya untuk pengguna Gratis tanpa menyembunyikan pencapaian. Kategori **kelompok** juga berdiri sendiri karena ia menyangkut kegiatan bersama — pengguna harus dapat mematikannya tanpa mematikan pengingat bacaan pribadinya.
2. **BR-NOTIF-2 — Riwayat hanya memuat yang benar-benar terkirim, dan daftar bersifat pasif.** Tidak ada satu pun baris yang dibuat tanpa pengiriman sungguhan. Halaman kosong adalah keadaan yang sah dan harus tampil sebagai halaman kosong, bukan diisi contoh. Sebaliknya, pemberitahuan yang push-nya tertunda, tertahan, atau tidak mungkin dikirim **tetap tercatat pada daftar**: daftar tidak pernah membangunkan siapa pun, sehingga mencatatnya tidak merugikan, sedangkan menghilangkannya membuat pengguna kehilangan hal yang sebenarnya sudah menjadi miliknya.
3. **BR-NOTIF-3 — Bahasa pemberitahuan bersifat mengundang.** Larangan `BR-REM-5` berlaku penuh di sini. Pusat pemberitahuan tidak pernah menyebut jumlah pengingat yang terlewat, tidak pernah menghitung hari kegagalan, dan tidak pernah membandingkan pengguna dengan pengguna lain. Kejujuran adalah bagian dari aturan ini: teks khatam selesai hanya mengklaim "halaman pertama sampai halaman terakhir Al-Qur'an" bila rencananya memang dimulai di Al-Fatihah 1:1, dan menyebut surah mulainya bila tidak — kalimat yang benar tentang apa yang dicapai, bukan pujian yang melebih-lebihkan.
4. **BR-NOTIF-4 — Pemberitahuan tidak memuat data sensitif.** Larangan `BR-REM-7` berlaku penuh. Judul, badan, dan rujukan sumbernya tidak pernah memuat isi catatan tadabbur, refleksi pribadi, atau alasan jeda. Nama rencana khatam dikecualikan meskipun milik pengguna sendiri, karena ia teks bebas yang akan tampil di layar kunci.
5. **BR-NOTIF-5 — Mutiara ayat adalah satu ayat per tanggal lokal.** Ayat dipilih sistem, bukan pengguna, dan pada satu tanggal lokal seluruh pembaca menerima ayat yang sama persis. Ayat yang sama tidak terpilih lagi sampai seluruh putaran kandidat habis, dan pilihan yang sudah terbit tidak pernah dihitung ulang.
6. **BR-NOTIF-6 — Mutiara ayat mengikuti zona waktu pembaca.** Tanggal yang dimaksud adalah tanggal lokal pengguna, sebagaimana `BR-REM-9`. Dua pengguna di zona waktu berbeda karena itu dapat menerima ayat berbeda pada saat yang sama, dan itu memang benar: masing-masing sedang menjalani harinya sendiri.
7. **BR-NOTIF-7 — Pencapaian dirayakan tepat sekali.** Setiap pencapaian dikirim satu kali per pengguna, dan pengiriman ulang atas pencapaian yang sama tidak pernah terjadi, termasuk bila permintaan diulang atau mesin pengirim berjalan berkali-kali. Rentetan hari yang putus tidak pernah menghasilkan pemberitahuan apa pun.
8. **BR-NOTIF-8 — Pencapaian dan mutiara ayat adalah kelas frekuensi terpisah, dengan batas atasnya sendiri.** Keduanya tidak memakan jatah harian `BR-REM-2` dan tidak pernah menggantikan pengingat bacaan pengguna; batas Gratis satu per hari dan Pro tiga per hari tetap hanya mengikat pengingat. Karena terpisah, kelas ini wajib punya batasnya sendiri: **paling banyak satu push sistem per hari lokal**, di luar pengingat. Kelas sistem ini mencakup pencapaian, mutiara ayat, dan recap; kategori **kelompok** punya kuota harian tersendiri (lihat `BR-NOTIF-14`) dan tidak dihitung ke dalam batas ini. Pencapaian yang tidak kebagian jatah tetap muncul di daftar, hanya push-nya yang ditahan.
9. **BR-NOTIF-9 — Jam tenang mengikat semua push.** Tidak ada push kategori apa pun yang tiba di dalam jam tenang pengguna. Mutiara ayat dijadwalkan ulang ke waktu terdekat yang diizinkan; pencapaian ditahan sampai jam tenang berakhir dan barunya dikirim, bukan dibuang.
10. **BR-NOTIF-10 — Mutiara ayat aktif secara bawaan.** Berbeda dari pengingat, mutiara ayat menyala sendiri sejak pengguna memasang aplikasi, dan pengguna mematikannya bila tidak menginginkannya.
    > **Ini pengecualian yang disengaja atas `BR-REM-1` dan prinsip lima §2.1 nomor 3.** Alasannya: mutiara ayat bukan pengingat tugas, melainkan isi yang berdiri sendiri, dan satu ayat sehari dinilai cukup ringan untuk hadir tanpa diminta. Tiga syarat wajib menyertainya: (1) tunduk pada jam tenang (`BR-NOTIF-9`); (2) terhitung pada batas atas push sistem (`BR-NOTIF-8`); (3) dapat dimatikan dalam satu langkah dari dalam pemberitahuannya sendiri, mengikuti pola `BR-REM-6`. Bila metrik menunjukkan pemadaman tinggi, pengecualian ini ditinjau ulang sebelum fitur berikutnya dikerjakan.
11. **BR-NOTIF-11 — Tidak ada tawaran dan tidak ada perbandingan di dalam pemberitahuan sistem.** Pencapaian dan mutiara ayat tidak pernah memuat ajakan berlangganan, tidak pernah menyebut pengguna lain, dan tidak pernah menampilkan angka yang memeringkat. Momen pencapaian adalah momen perhatian tinggi, dan justru karena itu ia dilarang dipakai untuk berjualan.
12. **BR-NOTIF-12 — Status dibaca milik masing-masing pengguna, dan catatannya berumur terbatas.** Menandai satu pesan terbaca tidak pernah mengubah apa pun bagi pengguna lain, termasuk pada mutiara ayat yang isinya sama untuk semua orang. Baris pemberitahuan disimpan untuk jangka waktu terbatas lalu dibuang; pembuangan itu tidak pernah menyentuh riwayat bacaan, catatan, refleksi, maupun catatan kegunaan pengingat `BR-REM-11`, yang seluruhnya di luar jangkauannya.
13. **BR-NOTIF-13 — Recap mingguan hanya untuk Pro, dan pekan yang kosong tidak diumumkan.** Recap dikirim pada Senin pukul 06:00 waktu lokal dan hanya kepada pengguna Pro; pengguna Gratis tidak menerimanya sama sekali. Isinya hanya ringkasan angka pekan sebelumnya — hari aktif, halaman, dan menit — dan **tidak pernah** menyebut hari yang tidak dibaca. Bila pekan sebelumnya tidak memiliki satu hari membaca pun, tidak ada baris dan tidak ada push: recap melaporkan apa yang terjadi, dan bila tidak ada yang terjadi memang tidak ada laporan. Satu pekan dikirim tepat sekali, dijaga kunci dedup bertanggal Senin pekan itu.
14. **BR-NOTIF-14 — Pemberitahuan kelompok punya kategori sendiri dan satu sakelar kategori.** Kegiatan kelompok (giliran hari ini, porsi dibuka untuk relay, anggota baru bergabung, undangan diterima, kelompok selesai) memakai kategori **kelompok** dengan satu sakelar kategori (**`groupEnabled`**, menyala bawaan, tersedia untuk semua paket). Seluruhnya tunduk pada jam tenang (`BR-NOTIF-9`) dan **kuota kelompok tersendiri: paling banyak sepuluh push kelompok per hari lokal** (tidak dihitung ke batas push sistem `BR-NOTIF-8`); yang tertahan tetap tercatat pada daftar. Pemberitahuan kelompok **tidak pernah** menyoroti anggota yang tertinggal, tidak menyebut siapa yang belum membaca, dan tidak menampilkan perbandingan antar anggota (`BR-GROUP-3`).

---

## 8. Indeks Cepat per Fitur

| Domain | ID | Jumlah | Bagian | PRD latar |
|---|---|---|---|---|
| Inti produk | BR-CORE-1 … BR-CORE-10 | 10 | §2 | `prd-core.md`, `prd-next-phase.md` §2 |
| Hapus akun | BR-ACCT-1 … BR-ACCT-4 | 4 | §2.2 | `api-contract.md` §6.4 |
| Pengingat | BR-REM-1 … BR-REM-11 | 11 | §3.1 | `prd-next-phase.md` §5 |
| Mode Jeda | BR-PAUSE-1 … BR-PAUSE-12 | 12 | §3.2 | `prd-next-phase.md` §6 |
| Arsip Khatam | BR-ARCH-1 … BR-ARCH-8 | 8 | §3.3 | `prd-next-phase.md` §8 |
| Kartu Ayat | BR-SHARE-1 … BR-SHARE-10 | 10 | §4.1 | `prd-next-phase.md` §9 |
| Khatam Bareng | BR-GROUP-1 … BR-GROUP-14 | 14 | §5.5 | `prd-next-phase.md` §10 · `features/khatam-group.md` |
| Kalender & Agenda Harian | BR-CAL-1 … BR-CAL-10 | 10 | §5.6 | `features/calendar.md` · `api-contract.md` §11 |
| Milestone & Trofi | BR-MILESTONE-1 … BR-MILESTONE-13 | 13 | §5.7 | `features/milestone.md` · `api-contract.md` §13 |
| Mode Ramadan | BR-RMD-1 … BR-RMD-11 | 11 | §5.1 | `prd-next-phase.md` §11 |
| Pusat Pemberitahuan | BR-NOTIF-1 … BR-NOTIF-14 | 14 | §7 | `prd-next-phase.md` §12 |
| Garis merah langganan | MR-1 … MR-21 | 21 | §6 | `subscription-feature-spec.md` |

**Skenario wajib lulus tingkat sistem** (lintas fitur) ada di `docs/core/prd-next-phase.md` §19; **daftar bersama + tambahan per fitur** ada di §21 dokumen yang sama.

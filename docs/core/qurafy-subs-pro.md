# Qurafy Subscriptions & Pro — Rencana Monetisasi dan Pembagian Paket

**Versi:** 3.0 (konsolidasi)
**Status:** Menunggu persetujuan pemilik produk
**Sifat dokumen:** Kebutuhan bisnis. Tidak membahas teknologi, gerbang pembayaran, atau bentuk data.
**Rujukan:** `docs/core/prd-core.md` (aturan inti produk) · `docs/core/prd-next-phase.md` (fitur fase berikutnya)
**Prasyarat:** dokumen ini mengandaikan fitur pada `docs/core/prd-next-phase.md` sudah tersedia. Pembagian paket disusun untuk kondisi itu, bukan kondisi hari ini.

Dokumen ini menggantikan `docs/qurafy-pro-plan.md` dan bagian langganan pada `docs/prd-post-mvp.md` yang sudah dihapus. **Ia adalah satu-satunya sumber kebenaran untuk pembagian paket, harga, dan aturan langganan.**

> **Konteks yang menentukan seluruh dokumen ini: aplikasi belum dirilis dan belum memiliki pengguna.** Karena itu tidak ada hak lama yang perlu dilindungi dan tidak ada kebiasaan pengguna yang perlu dijaga — pembagian paket masih bebas digambar. Yang membatasi bukan keadaan pengguna, melainkan dua hal yang tetap berlaku: **jangan menjual ibadah** dan **jangan menjual isi Al-Qur'an** (§2, §3).

---

## 1. Ringkasan dan Posisi

Model langganan bulanan dan tahunan: **ya, dan tahunan adalah jalur utama**.

Model lifetime: **ya, tetapi terbatas, di jendela waktu tertentu, dan dengan harga yang tidak merugikan jangka panjang**. Lifetime tanpa batas untuk produk yang biayanya berjalan terus adalah utang yang dibayar di masa depan.

Yang paling menentukan seluruh dokumen: **Qurafy tidak menjual ibadah dan tidak menjual isi Al-Qur'an.** Membaca Al-Qur'an, membuat rencana khatam, mencatat bacaan, dan menyelesaikannya tetap gratis selamanya. Yang dijual adalah kenyamanan, kedalaman, dan skala.

Alasannya bukan hanya moral, tetapi juga bisnis:

1. Pengguna akan menolak, dan penolakan itu menyebar lebih cepat daripada fitur apa pun yang kami buat.
2. Pesaing aplikasi Al-Qur'an gratis sangat banyak. Membatasi bacaan membuat Qurafy kalah di titik paling dasar.
3. Pengguna yang lebih dulu mendapat manfaat akan membayar untuk kenyamanan. Pengguna yang dihalangi di langkah pertama akan pergi dan tidak kembali.

---

## 2. Prinsip Monetisasi

1. **Ibadah gratis, selamanya.** Akses membaca Al-Qur'an, rencana khatam, pencatatan, dan penyelesaian tidak pernah dibatasi jumlah, waktu, atau isi.
2. **Isi Al-Qur'an tidak dijual.** Teks, terjemahan, tafsir, audio murottal, dan pencarian ayat berasal dari sumber terbuka yang disalin ke sistem Qurafy. Isi itu bukan karya Qurafy dan gratis bagi siapa pun. Pemisahnya adalah **isi versus kemampuan**: isi selalu gratis, kemampuan boleh Pro.
3. **Yang dijual adalah kemudahan, bukan izin.** Pro membuat perjalanan lebih nyaman, lebih dalam, dan lebih personal — bukan membuat perjalanan gratis menjadi tidak mungkin.
4. **Data ibadah pengguna selalu milik pengguna.** Riwayat khatam, catatan pribadi, dan refleksi tetap dapat diakses walau langganan berakhir.
5. **Langganan tidak pernah memutus perjalanan khatam.** Jika langganan berakhir di tengah rencana, perjalanan tetap berjalan. Yang hilang hanya kemudahan tambahan.
6. **Tanpa jebakan.** Tidak ada tagihan tersembunyi, tidak ada pembatalan yang dipersulit, tidak ada penawaran yang menakut-nakuti.
7. **Harga harus masuk akal untuk pengguna Indonesia**, bukan hasil konversi dari harga negara lain.
8. **Yang gratis saat rilis, tetap gratis sesudahnya.** Kemampuan yang dibuka gratis pada rilis perdana tidak boleh ditarik, dibatasi, atau dipindahkan ke paket berbayar di kemudian hari. Ini janji ke depan, bukan perbaikan masa lalu — aplikasi belum punya pengguna lama.

---

## 3. Isi versus Kemampuan

Pemisah ini berlaku untuk seluruh kategori paket:

| | Contoh | Paket | Alasan |
| --- | --- | --- | --- |
| **Isi** | Teks, terjemahan, tafsir, audio murottal, pencarian ayat | Gratis selamanya | Isi berasal dari sumber terbuka, bukan karya Qurafy, dan tidak menambah biaya baru setiap kali dipakai |
| **Kemampuan** | Pemutaran latar, pemutar lanjutan, statistik mendalam, laporan, skala kelompok | Boleh Pro | Menambah biaya berjalan atau menuntut pengembangan yang dibayar sebagian pengguna saja |

> **Qurafy tidak menjual isi yang bukan buatannya.** Menaruh isi Al-Qur'an di balik pembayaran berarti menjual karya orang lain yang memang bebas dipakai — tidak dapat dibenarkan secara etika, dan tidak dapat dipertahankan bila pengguna memeriksanya.

Unduhan untuk luring **tidak direncanakan**: aplikasi belum memilikinya, dan menambahkannya berarti membangun kemampuan baru yang hanya berguna bagi sebagian kecil pengguna (`docs/core/prd-next-phase.md` §1.4).

---

## 4. Garis Merah — yang Tidak Boleh Dibayar

Daftar ini mengikat dan tidak dapat diubah tanpa keputusan pemilik produk yang dicatat.

| ID | Yang wajib gratis, selamanya |
| --- | --- |
| **MR-1** | Seluruh isi Al-Qur'an: teks, semua terjemahan yang tersedia, tafsir, audio murottal seluruh qari, dan pencarian ayat — tanpa batas jumlah, waktu, atau versi |
| **MR-2** | Membuat rencana khatam, menerima jadwal harian, dan melihat jadwal hari ini |
| **MR-3** | Mencatat bacaan dan menyelesaikan target harian |
| **MR-4** | Melihat seluruh riwayat khatam sendiri, termasuk daftar khatam yang sudah selesai |
| **MR-5** | Membuka catatan pribadi dan refleksi sendiri, selamanya, walau langganan berakhir atau tidak pernah ada |
| **MR-6** | Mode jeda, sebagai jalan keluar ketika pengguna sakit atau berhalangan |
| **MR-7** | Pengingat bacaan dasar, satu kali sehari |
| **MR-8** | Mengetahui bacaan yang tertinggal dan membereskan jadwalnya tanpa biaya |
| **MR-9** | Mengeluarkan data pribadi sendiri |
| **MR-10** | Menjalani rencana khatam yang sudah berjalan sampai selesai, tanpa gangguan, apa pun status langganan |

Aturan langganan bernomor **MR-11 sampai MR-21** ada di §7.

---

## 5. Tipe Langganan dan Harga

| Tipe | Harga yang disarankan | Peran |
| --- | --- | --- |
| **Bulanan** | Rp29.000 per bulan (rentang wajar Rp25.000–Rp39.000) | Pintu masuk berisiko rendah dan harga acuan. Tidak disorot |
| **Tahunan** | Rp199.000 per tahun (setara sekitar Rp16.600 per bulan, potongan sekitar 43%) | **Penawaran utama.** Siklusnya cocok dengan durasi khatam |
| **Lifetime** | Rp699.000 sekali bayar, terbatas 2.000 pembeli pertama dalam jendela 3 bulan | Modal awal dan pengguna awal. Ditutup setelah kuota habis |

Ketentuan tambahan:

- **Uji coba gratis 7 hari** pada paket tahunan, dengan pemberitahuan sebelum berakhir dan tanpa penagihan yang mengejutkan.
- Harga sudah memperhitungkan potongan toko aplikasi sebesar 15–30%.
- Harga disesuaikan per wilayah mengikuti ketentuan toko.

### 5.1 Perbandingan keputusan

| Tipe | Kelebihan | Kekurangan | Putusan |
| --- | --- | --- | --- |
| Bulanan | Risiko pengguna rendah, menjadi harga acuan | Berhenti paling cepat, biaya akuisisi sulit kembali | Sediakan, jangan disorot |
| Tahunan | Pendapatan stabil, cocok dengan durasi khatam | Perlu nilai yang jelas sejak awal | **Penawaran utama** |
| Lifetime | Modal awal, pengguna awal, kesan eksklusif | Beban biaya berjalan selamanya | Terbatas, berjendela, berharga tinggi |

### 5.2 Ketentuan lifetime

1. **Harganya minimal 3,5 kali harga tahunan**, karena sekitar 15–30% dipotong toko aplikasi.
2. **Kuantitasnya dibatasi dan jendelanya ditutup.** Setelah kuota habis, tawaran ditutup dan tidak dibuka lagi tanpa keputusan baru.
3. **Kewajibannya dinyatakan jujur di halaman pembelian.** Isi paket lifetime adalah seluruh kemampuan Pro yang tersedia saat pembelian, ditambah perbaikan dan pembaruan tanpa batas. Layanan baru yang biayanya besar per pengguna dapat diposisikan di luar paket lifetime, **dan hal ini dinyatakan sejak awal, bukan setelah pembelian**.

> Perkirakan pembeli lifetime adalah pengguna yang paling loyal dan paling lama bersama Qurafy. Batas kuota justru melindungi Qurafy dari kerugian terbesar tepat pada pengguna yang paling setia.

---

## 6. Matriks Paket

Matriks ini **satu-satunya sumber kebenaran** pembagian paket. Dokumen lain hanya menyebut pembagiannya sekilas.

Aturan perubahan: angka pada kolom Gratis **tidak dapat diturunkan** setelah rilis; angka pada kolom Pro dapat ditambah tetapi tidak dapat dikurangi untuk pengguna yang sudah berlangganan; setiap perubahan memperbarui §6.7.

### 6.1 Perjalanan khatam

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Rencana khatam aktif | 1 rencana | 1 rencana (sama, aturan inti tidak berubah) |
| Jadwal harian, pencatatan, penyelesaian | Penuh | Penuh |
| Riwayat khatam dan arsip | Daftar dan ringkasan dasar, tanpa batas | **Statistik lanjutan, laporan perjalanan per khatam, laporan tahunan** |
| Mode jeda | 3 hari per jeda, 2 kali per rencana | **Sampai 30 hari per jeda, 6 kali per rencana, total pergeseran target maksimal 90 hari** |
| Pemulihan hari terlewat | Otomatis, tersedia penuh | Otomatis, tersedia penuh (sama) |
| Rentetan hari saat jeda | Dibekukan | Dibekukan (sama, bukan fitur berbayar) |
| Sasaran tersimpan | Sasaran Ramadan tanpa batas pemakaian | **Beberapa sasaran lain di luar Ramadan** |

### 6.2 Pengingat

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Pengingat harian | 1 kali per hari | 1 kali per hari |
| Pengingat kontekstual (menjelang akhir pekan, saat bacaan mulai tertinggal) | — | **Tersedia, wajib dinyalakan satu per satu** |
| Batas atas pengingat per hari | 1 | **3** |
| Jam tenang | Berlaku | Berlaku (sama) |
| Nada dan tampilan pengingat | Bawaan | **Pilihan** |

### 6.3 Bacaan dan pembelajaran

**Isi — gratis, tanpa pengecualian:**

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Teks Al-Qur'an | Penuh | Penuh (sama) |
| Terjemahan — semua versi yang tersedia | Penuh | Penuh (sama) |
| Tafsir | Penuh | Penuh (sama) |
| Audio murottal — seluruh qari, aliran langsung | Penuh | Penuh (sama) |
| Ikut-tandai ayat saat audio berjalan, termasuk gulir otomatis | Tersedia | Tersedia (sama) |
| Pencarian ayat | Tersedia | Tersedia (sama) |
| Pengaturan tampilan bacaan (huruf, ukuran, tema) | Penuh | Penuh (sama) |

**Kemampuan — boleh Pro:**

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Pemutaran latar dan kontrol dari layar kunci | — | **Tersedia** |
| Pemutar lanjutan: jeda otomatis, kecepatan, rentang berulang, antrean antar surah atau juz | — | **Tersedia** |

> Seluruh isi pada tabel pertama berasal dari sumber terbuka yang sudah disalin ke sistem Qurafy, dan **tidak pernah masuk paket berbayar**. Yang boleh dibayar hanya kemampuan yang menambah biaya berjalan atau menuntut pengembangan.

### 6.4 Wawasan

**Angka yang mengarahkan bacaan hari ini — gratis:**

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Kemajuan khatam: persentase, sisa hari, kalender konsistensi | Tersedia | Tersedia (sama) |
| Rentetan hari dan grafik mingguan | Tersedia | Tersedia (sama) |
| Pencapaian target dan riwayat bacaan | Tersedia | Tersedia (sama) |

**Wawasan mendalam — Pro:**

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Perbandingan mingguan dan bulanan | — | **Tersedia** |
| Waktu baca terbaik dan kecepatan baca | — | **Tersedia** |
| Rincian per surah | — | **Tersedia** |
| Perkiraan tanggal selesai khatam dari kebiasaan nyata | — | **Tersedia** |
| Laporan perjalanan dan laporan tahunan | — | **Tersedia** |

> **Pemisahnya adalah fungsi, bukan jumlah.** Angka yang memberi tahu pengguna **apa yang harus dibaca hari ini** tetap gratis, karena tanpa itu paket gratis tidak dapat dijalani sampai khatam. Angka yang menjawab **bagaimana ia selama ini** — perbandingan, kebiasaan, kecepatan, rincian, dan laporan — menjadi milik Pro. Ini satu-satunya kategori Pro yang lengkap sejak rilis, karena wawasan sudah berjalan sebelum Pro ada.
>
> Bila kelak data menunjukkan pengguna gratis berhenti karena kekurangan wawasan, baris pada tabel pertama dapat ditambah. Arah sebaliknya — memindahkan baris dari tabel pertama ke Pro — melanggar prinsip §2.8.

### 6.5 Berbagi dan komunitas

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Kartu ayat untuk dibagikan | Tersedia, dengan tanda Qurafy | **Tanpa tanda Qurafy, pilihan tampilan lebih banyak** |
| Simpanan tadabbur (penambahan baru) | Sampai 50 simpanan | **Tanpa batas** |
| Favorit, penanda bacaan, refleksi harian | Tanpa batas | Tanpa batas (sama) |
| Bergabung ke kelompok khatam | Tersedia | Tersedia (sama) |
| Membuat kelompok khatam | 1 kelompok dikelola, sampai 5 anggota | **Sampai 50 anggota, boleh beberapa kelompok sekaligus** |
| Laporan kemajuan kelompok | Ringkasan bersama | **Rincian per anggota dan laporan periode** |
| Mode Ramadan | Penuh | Penuh (sama) |
| Sasaran Ramadan dipakai ulang | Tanpa batas | Tanpa batas (sama) |

### 6.6 Dukungan dan lain-lain

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Dukungan | Standar | **Diprioritaskan** |
| Gangguan tampilan promosi | Muncul | **Tidak ada** |
| Ekspor data sendiri | Tersedia | Tersedia (sama) |

### 6.7 Batas angka

**Sudah mengikat** (tidak dapat diturunkan setelah rilis):

| Batas | Gratis |
| --- | --- |
| Rencana aktif | 1 |
| Pengingat per hari | 1 |
| Panjang jeda | 3 hari per jeda |
| Jumlah jeda | 2 kali per rencana |
| Kelompok yang dikelola | 1 |
| Anggota kelompok | 5 |
| Simpanan tadabbur baru | 50 |
| Daftar riwayat khatam | Tanpa batas |
| Refleksi harian | Tanpa batas |
| Ekspor data sendiri | Tanpa batas |

**Masih dapat disesuaikan** (§12): harga final ketiga tipe, kuota dan jendela lifetime, dan waktu rilis kemampuan audio lanjutan.

---

## 7. Aturan Bisnis Langganan

### 7.1 Siklus hidup

```
Pengguna mencapai kebutuhan Pro
   ↓
Tawaran muncul hanya pada momen yang diizinkan (§9.1)
   ↓
Uji coba 7 hari / berlangganan tahunan
   ↓
Hak Pro aktif
   ↓
Langganan berakhir di tengah rencana khatam
   ↓
Perjalanan tetap berjalan, data utuh, hanya kemudahan tambahan yang berhenti
```

1. **MR-11 — Langganan yang berakhir tidak menghentikan apa pun.** Pengguna tetap dapat membaca, mencatat, dan menyelesaikan rencana yang sedang berjalan.
2. **MR-12 — Penurunan paket tidak menghapus data.** Simpanan, catatan, dan refleksi yang sudah ada tetap utuh dan tetap dapat dibuka. Yang berlaku adalah batas penambahan baru.
3. **MR-13 — Tidak ada penagihan otomatis mendadak.** Uji coba gratis wajib mengirim pemberitahuan sebelum berakhir.
4. **MR-14 — Pembatalan satu langkah**, mudah ditemukan, tanpa perlu menghubungi dukungan.
5. **MR-15 — Masa tenggang 7 hari setelah gagal bayar** sebelum hak Pro ditangguhkan.
6. **MR-16 — Pengembalian dana mengikuti ketentuan toko aplikasi**, dan Qurafy tidak mempersulit permintaan yang wajar.
7. **MR-17 — Satu langganan berlaku untuk satu pengguna**, dan berlaku di semua perangkat pengguna tersebut.

### 7.2 Janji kepada pengguna sejak rilis

Aplikasi belum memiliki pengguna, sehingga aturan berikut bukan perbaikan masa lalu melainkan **komitmen yang mulai berlaku pada rilis perdana**:

1. **MR-18 — Kemampuan yang gratis saat rilis tetap gratis.** Kemampuan yang dibuka tanpa biaya pada rilis perdana tidak boleh dikunci, dibatasi, atau dipindahkan ke paket berbayar di kemudian hari.
2. **MR-19 — Batas simpanan hanya berlaku untuk penambahan baru.** Pengguna diberi tahu sebelum batas tercapai, dan tidak ada simpanan lama yang dihapus.
3. **MR-20 — Pengguna yang berhenti berlangganan tetap dapat membuka seluruh catatan dan refleksinya.** Catatan yang melebihi batas gratis tetap dapat dibaca; hanya penambahan baru yang tertahan.

### 7.3 Larangan menjadikan data ibadah sebagai sandera

> **MR-21 — Data ibadah pengguna tidak pernah menjadi alat negosiasi.** Qurafy tidak menahan riwayat, catatan, refleksi, atau arsip khatam untuk mendorong perpanjangan langganan, dan tidak menampilkan ancaman kehilangan data sebagai cara menagih.

Larangan turunan:

1. Dilarang menampilkan hitungan waktu yang menakut-nakuti menjelang berakhirnya langganan.
2. Dilarang menyembunyikan catatan atau riwayat di balik pesan peningkatan paket.
3. Dilarang mempersulit ekspor data bagi pengguna yang tidak berlangganan.

---

## 8. Program Khusus

### 8.1 Anggota Pendiri

Pembeli pada 2.000 kuota lifetime pertama mendapat penanda khusus pada profil dan arsip khatamnya, serta hak suara atas arah fitur. Biaya tambahannya hampir nol, dan penanda ini tidak pernah diberikan lagi setelah jendela ditutup.

### 8.2 Sponsor dan sedekah langganan

Sediakan jalur bagi pengguna yang mampu untuk **membiayai langganan Pro bagi pengguna lain** yang tidak mampu.

Aturan:

1. **Penerima tidak pernah diumumkan**, tidak masuk daftar terbuka, dan tidak diberi penanda yang menandai keadaannya.
2. **Pemberi tidak menerima keuntungan fungsional apa pun** selain catatan pribadi bahwa ia telah bersedekah — tanpa penanda publik yang bersifat pamer.
3. Program ini tidak boleh menjadi cara tidak langsung untuk mendiskon harga paket.

### 8.3 Keringanan bagi yang tidak mampu

Sediakan mekanisme permohonan keringanan, termasuk untuk penuntut ilmu. Kriteria dan batasnya diputuskan sekali dan dijalankan konsisten, bukan dinilai kasus per kasus tanpa pedoman (§12).

---

## 9. Momen Penawaran, Kanal, dan Harga

### 9.1 Kapan menawarkan, dan momen yang dilarang

**Momen yang diizinkan:**

- Setelah pengguna menyelesaikan target hariannya.
- Setelah pengguna menyelesaikan satu khatam.
- Setelah pengguna memakai Qurafy dengan tekun selama beberapa pekan.
- Saat pengguna menyentuh batas paket gratis, dengan penjelasan tenang dan pilihan untuk tidak melanjutkan.

**Momen yang dilarang:**

> Dilarang menawarkan langganan saat pengguna sedang menjalani hari terlewat, saat pengguna baru saja menjeda rencananya, atau saat pengguna sedang membuka catatan dan refleksinya. Menawarkan pada momen itu adalah memanfaatkan kesulitan.

Aturan tambahan:

1. Tawaran selalu dapat ditutup, dan penutupan itu dihormati untuk jangka waktu yang wajar.
2. Tawaran tidak pernah muncul sebagai penghalang yang menutupi bacaan.
3. Tawaran tidak pernah muncul lebih dari satu kali dalam satu sesi.

### 9.2 Kanal penjualan dan potongan biaya

1. **Di aplikasi ponsel, pembelian digital mengikuti ketentuan toko aplikasi.** Potongan 15–30% sudah diperhitungkan dalam harga §5.
2. **Di web, Qurafy dapat memakai kanal pembayaran sendiri**, dengan potongan lebih kecil dan metode pembayaran lokal yang lebih akrab bagi pengguna Indonesia.
3. Harga di setiap kanal dijaga tetap wajar satu sama lain.

### 9.3 Penyesuaian harga per wilayah

Harga disesuaikan per wilayah mengikuti ketentuan toko aplikasi. Prinsipnya: **harga harus masuk akal bagi pengguna Indonesia**, bukan hasil konversi dari harga negara lain.

---

## 10. Metrik Monetisasi

| Metrik | Arti | Sasaran awal |
| --- | --- | --- |
| Tingkat konversi ke Pro | Pengguna aktif yang berlangganan | 2–5% pada tahun pertama |
| Bauran paket | Perbandingan tahunan terhadap bulanan | Tahunan di atas 60% dari pembeli |
| Tingkat berhenti tahunan | Perpanjangan yang tidak dilanjutkan | Di bawah 35% per tahun |
| Nilai seumur pengguna | Pendapatan rata-rata per pengguna | Melebihi biaya akuisisi minimal 3 kali |
| Rasio pembatalan di tengah khatam | Pembatalan saat rencana berjalan | Dipantau ketat sebagai indikator ketidaknyamanan |
| Tingkat penggunaan kemampuan Pro | Kemampuan Pro yang benar-benar dipakai | Kemampuan dengan pemakaian rendah dievaluasi, bukan ditambah |

Angka di atas adalah titik awal, bukan janji; sesuaikan setelah ada data nyata.

---

## 11. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
| --- | --- | --- |
| Pengguna menilai Qurafy menjual ibadah atau isi Al-Qur'an | Kepercayaan rusak, ulasan buruk menyebar | Garis merah §4 dan pemisah isi-versus-kemampuan §3 dipatuhi tanpa pengecualian |
| Lifetime menggerus pendapatan jangka panjang | Biaya berjalan tanpa pemasukan | Kuota 2.000, jendela 3 bulan, harga 3,5 kali tahunan |
| Tawaran muncul pada momen yang salah | Pengguna merasa ditekan | Larangan momen §9.1 |
| Kemampuan Pro tidak dipakai | Pembeli merasa tertipu dan tidak memperpanjang | Evaluasi pemakaian setiap kuartal |
| Pengguna gratis merasa menjadi warga kelas dua | Ulasan buruk dan kehilangan pengguna | Perjalanan gratis dijaga tetap utuh (`docs/core/prd-next-phase.md` §4.4) |
| Pesaing gratis meniru seluruh kemampuan Pro | Tekanan harga | Bersaing pada kedalaman perjalanan khatam dan komunitas, bukan daftar kemampuan |
| Data terkesan disandera saat langganan habis | Kepercayaan rusak permanen | MR-11, MR-12, dan §7.3 dijalankan mutlak |
| Kemampuan gratis pada rilis ditarik ke berbayar di kemudian hari | Kepercayaan rusak, dan janji §2.8 dilanggar | MR-18 dan uji kesetaraan paket sebelum setiap rilis |

### 11.1 Catatan tentang beban nilai Pro

Setelah seluruh isi Al-Qur'an dinyatakan gratis, kemampuan Pro bertumpu pada empat pilar: **wawasan mendalam dan laporan perjalanan**, **pengingat kontekstual**, **skala kelompok**, dan **kemampuan audio lanjutan**.

> Bila konversi ke Pro rendah, kemungkinan besar penyebabnya bukan harga, melainkan pilar-pilar ini belum cukup kuat. Laporan perjalanan per khatam adalah kandidat wajah utama Pro: ia satu-satunya kemampuan yang tidak dapat ditiru aplikasi Al-Qur'an lain, karena hanya Qurafy yang memiliki data perjalanan khatam pengguna.

**Risiko urutan rilis.** Pro dirilis bersamaan dengan rilis perdana (§12). Karena itu fitur Fase A pada `docs/core/prd-next-phase.md` — Pengingat, Mode Jeda, dan Arsip Khatam — **menjadi penghalang rilis, bukan fase sesudahnya**. Bila Pro dirilis sementara fitur-fitur itu belum ada, isi Pro hanya wawasan dan pengingat: tipis, dan pengguna pertama akan menilai Qurafy sebagai aplikasi berbayar yang belum ada isinya.

---

## 12. Keputusan yang Dibutuhkan

1. **Harga final** untuk ketiga tipe, dan apakah angka di §5 dipakai apa adanya. Karena belum ada pengguna dan belum ada data, harga ini murni perkiraan — siapkan peninjauan setelah tiga bulan pertama.
2. **Apakah lifetime benar-benar dijual**, dan jika ya, berapa kuota serta berapa lama jendelanya.
3. **Bentuk program sponsor** — dijalankan sekarang atau menunggu Pro stabil.
4. **Kebijakan keringanan bagi yang tidak mampu** — mekanisme dan batasnya.
5. **Kanal pembayaran di web** — dipakai atau tidak, dan kapan.
6. **Waktu rilis kemampuan audio lanjutan** (pemutaran latar dan pemutar lanjutan) — bersamaan dengan Pro atau setelahnya.
7. **Apakah penawaran dilakukan bertahap** atau sekaligus saat peluncuran Pro.

### 12.1 Di luar cakupan dokumen ini

Paket keluarga, paket lembaga atau sekolah, kerja sama dengan masjid atau majelis, pemecahan Pro menjadi beberapa tingkat, dan mekanisme teknis pembayaran. Semuanya menunggu keputusan tersendiri, dan tidak ditambahkan sebelum Pro dasar terbukti dipakai dan diperpanjang.

---

## 13. Definisi Berhasil

**Pro berhasil jika:** pengguna yang membayar merasa mendapat kemudahan yang nyata, perpanjangan tahunan sehat, dan **tidak ada satu pun pengguna gratis yang merasa Qurafy menghalangi ibadahnya**.

Ukuran kegagalan yang paling penting bukan pendapatan yang rendah, melainkan munculnya kesan bahwa Qurafy mengunci Al-Qur'an di balik pembayaran. Jika kesan itu muncul, seluruh nilai produk ini ikut runtuh.

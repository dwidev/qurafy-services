# Alur Data Quran di Qurafy

Dokumen ini menjelaskan satu hal: **bagaimana teks Al-Qur'an dan audio sampai ke layar pengguna.**

Kalau Anda baru bergabung dan bertanya "dari mana ayat yang saya lihat di aplikasi berasal?", jawabannya ada di sini, dari ujung ke ujung.

Terakhir diperbarui: 2026-10-30, setelah migrasi Langkah 9 (tabel legacy `public.verses`/`public.surahs`/`public.surah_audio_timings` dimusnahkan).

---

## 1. Gambaran Singkat

Data quran mengalir dalam tiga tahap. Gambar ini yang perlu Anda pegang sebelum masuk ke detail:

```
        Quran Foundation (QF) API
                  │
                  │  ① Content Sync (worker, tiap hari 00:00 WIB)
                  ▼
        ┌──────────────────┐
        │  qf_raw.*        │  Layer A — cermin mentah QF
        │  (JSON asli)     │
        └──────────────────┘
                  │
                  │  ② Builder Layer B (setelah tiap sync)
                  ▼
        ┌──────────────────┐
        │  quran.*         │  Layer B — read model siap pakai
        │  (kolom bertipe) │
        └──────────────────┘
                  │
                  │  ③ HTTP API
                  ▼
              Flutter App
```

**Kenapa dua layer, bukan satu?**

Karena dua pekerjaan ini punya kebutuhan yang berbeda:

- **Layer A (`qf_raw`)** menyimpan apa adanya dari QF. Bentuknya JSON, tidak diubah. Tujuannya supaya kalau suatu saat kita salah menafsirkan data QF, **data aslinya masih ada** dan bisa dirakit ulang tanpa perlu memanggil QF lagi.
- **Layer B (`quran`)** dirakit dari Layer A menjadi tabel yang bisa di-query cepat dengan kolom bertipe jelas.

Pemisahan ini penting: kalau builder punya bug, cukup perbaiki builder dan jalankan ulang — tidak perlu membongkar data mentah.

**Satu hal yang harus jelas sejak awal:** setelah Langkah 9, `qf_raw` adalah **satu-satunya** sumber kebenaran teks quran. Kalau `qf_raw` hilang, semuanya harus di-bootstrap ulang dari QF.

---

## 2. Sumber Data: Quran Foundation

Qurafy tidak menyimpan teks quran yang ditulis tangan. Semuanya dari **Content Sync API** Quran Foundation.

### 2.1 Daftar resource yang disinkronkan

Daftar ini tersimpan di tabel `qf_raw.sync_subscription`, bukan di kode. Untuk mengubah apa yang disinkronkan, Anda mengubah baris di tabel itu — **bukan** mengubah kode.

Saat ini ada **14 langganan aktif**:

| Resource | ID | Isi | Dipakai untuk |
|---|---|---|---|
| `quran_core` | `1` | Teks ayat, kata, data surah | `quran.verses`, `quran.surahs` |
| `mushafs` | `2` | Pemetaan halaman (QCF V1 / Mushaf Madinah 1405 H) | kolom `page_number` |
| `translations` | `33` | **Kemenag (Indonesia)** | `translation_id` |
| `translations` | `20` | **Saheeh International (Inggris)** | `translation_en` |
| `chapter_recitations` | `2,3,4,6,7,9,12` | Audio per surah, 7 qari | `quran.surah_audio_timings` |
| `word_by_word_translations` | `59`, `100` | Terjemahan per kata (Inggris, Indonesia) | kolom `words` |
| `word_by_word_transliterations` | `60` | Transliterasi per kata | kolom `transliteration` |

> ### ⚠️ Satu kesalahan yang pernah ada, dan sudah diperbaiki
>
> Resource **33 = Kemenag (Indonesia)** dan **20 = Saheeh International (Inggris)**.
>
> Sebelumnya komentar di `0043_qf_raw_subscription.sql` menulis kebalikannya (33 = Inggris). Yang benar adalah versi di tabel ini, sesuai `internal/quran/build/translations.go` dan definisi `quran.v_verses`. Kalau Anda menemukan dokumen lain yang menyebut sebaliknya, dokumen itu yang salah.

### 2.2 Tabel-tabel di `qf_raw`

| Tabel | Isi |
|---|---|
| `qf_raw.sync_subscription` | Daftar resource yang mau disinkronkan. PK `(resource_group, resource_id)`. |
| `qf_raw.sync_state` | Checkpoint per environment (`production` / `prelive`). Menyimpan `sync_token`, `last_success_at`, `last_error`. |
| `qf_raw.sync_run` | Riwayat tiap percobaan sync: mode, status (`running`/`ok`/`failed`), jumlah halaman, perubahan, snapshot, error. |
| `qf_raw.resource` | Status tiap resource: `active`/`deleted`, kapan snapshot terakhir, berapa record. |
| `qf_raw.record` | **Isi sebenarnya.** Satu baris = satu record QF, `data` bertipe `jsonb`. PK `(resource_group, resource_id, record_type, record_key)`. |
| `qf_raw.change_log` | Jejak audit perubahan. Bukan sumber kebenaran — boleh kedaluwarsa. |

Kolom `qf_raw.record.synced_at` adalah penanda waktu. **Kolom inilah yang dipakai builder untuk tahu apa yang berubah** (lihat §5.3).

---

## 3. Worker Sync: Alur Lengkap

Binary: `cmd/quran_sync` → service terpisah `quran-sync` di UAT.

### 3.1 Kenapa worker terpisah dari API

Karena sync berjalan sekali sehari dan bisa memakan waktu menit-an. Kalau ia hidup di dalam proses API, setiap deploy API akan memutus sync yang sedang berjalan, dan setiap sync berat akan mengganggu latency request pengguna.

Dengan dipisah: menyalakan ulang API **tidak** menghentikan sync, dan sebaliknya.

### 3.2 Urutan saat worker start

```
1. godotenv.Load(".env.local", ".env.uat", ".env")
2. Kalau DATABASE_URL_MIGRATOR ada → TIMPA DATABASE_URL
3. Parse flag: -status, -at
4. config.Load()  ← wajib sukses
5. Buka koneksi pool
6. Kalau -status → cetak status, keluar (tanpa menyentuh jaringan)
7. Kalau QURAN_DATA_ENABLED bukan true → keluar dengan error
8. Buat klien QF (foundation.New)
9. Buat worker sync
10. Cek MappedReciters == 7
      ├─ ya   → pasang builder Layer B
      └─ tidak → log WARN, sync JALAN TANPA build
11. Kalau -at diisi: tunggu sampai jam itu, sync, ulangi. Kalau tidak: satu siklus lalu keluar
```

**Poin nomor 2 perlu dijelaskan.** `DATABASE_URL_MIGRATOR` sengaja menimpa `DATABASE_URL`. Alasannya: user `appuser` hanya diberi izin **membaca** `qf_raw`. Kalau memakai koneksi biasa, sync akan gagal dengan `permission denied for table record` — pesan yang menyesatkan, seolah-olah masalahnya hak akses tabel, padahal cuma salah koneksi.

**Poin nomor 10 adalah jebakan yang mudah terlewat.** Kalau `public.reciters` tidak punya tepat 7 baris dengan `qf_chapter_recitation_id`, builder **tidak dipasang sama sekali**. Sync tetap sukses, `qf_raw` tetap terisi, tapi `quran.*` tidak pernah diperbarui dan **tidak ada error apa pun**. Kalau Anda melihat `qf_raw` segar tapi aplikasi menampilkan data lama, periksa ini lebih dulu.

### 3.3 Flag yang tersedia

| Flag | Default | Arti |
|---|---|---|
| `-status` | `false` | Cetak status sync lalu keluar. Tidak memanggil QF sama sekali. |
| `-at` | `""` (kosong) | Jam sync harian waktu **WIB**, format `HH:MM`. Kosong = satu siklus lalu keluar. |

Di UAT, `-at` diisi dari `QURAN_SYNC_DAILY_AT` lewat compose:

```
command: ["./qurafy-quran-sync", "-at", "${QURAN_SYNC_DAILY_AT}"]
```

Dengan `QURAN_SYNC_DAILY_AT=00:00`, worker sync **tepat tengah malam WIB** setiap hari.

> **Kenapa jadwal, bukan interval.** Dengan interval, sync jalan 24 jam setelah container start — bukan tengah malam. Setiap restart menggeser jadwalnya. Dengan `-at`, worker menghitung "kapan tengah malam berikutnya" dari jam dinding, jadi deploy pukul 15:00 tetap sync pukul 00:00.
>
> **Container berjalan di UTC**, bukan WIB. Karena itu konversi zona dilakukan di kode (`WIBTimeZone`), bukan mengandalkan `TZ` container. Tanpa konversi, `00:00` akan jatuh pukul 07:00 WIB.
>
> **Siklus pertama sengaja menunggu.** Kalau container di-restart pukul 15:00 dan worker langsung sync, jadwalnya bergeser. Data lama tetap dipakai aplikasi selama menunggu — tidak ada halaman kosong. Untuk sync sekarang juga, jalankan binary tanpa `-at`.

### 3.4 Bootstrap vs Incremental

Worker memilih mode sendiri. Anda tidak perlu menentukannya.

```
state  := LoadState(environment)          // baca qf_raw.sync_state
filter := BuildFilter(subscriptions)      // hash dari daftar resource aktif
bootstrap := state.SyncToken kosong  ATAU  state.FilterHash != filter.Hash
```

Jadi **bootstrap terjadi otomatis** kalau:

1. Belum pernah ada sync sukses (token kosong), atau
2. Daftar resource berubah (mis. Anda menambah `translations:131`)

Selain itu → **incremental**.

Ada satu jalur darurat: kalau siklus incremental gagal karena QF menolak token (HTTP **410** atau **400**), worker menjalankan bootstrap **sekali** untuk siklus itu. Ini menangani kasus QF menganggap token kita terlalu tua.

### 3.5 Bootstrap — mengambil seluruh isi

Perhatikan satu detail yang tidak intuitif:

> **Bootstrap bukan satu request besar. Ia 14 request, satu per resource.**

Alasannya adalah perilaku QF yang ditemukan saat pengujian: dalam satu request `bootstrap=true`, QF hanya mengembalikan `RESOURCE_CREATE` untuk resource **terakhir** dalam daftar, walaupun `has_more=false`. Kalau digabung, 13 resource lain tidak akan pernah terkirim.

Karena itu `fetchBootstrap` memecahnya:

```
untuk setiap subscription:
    GET /resources/sync?resources=<satu resource>&per_page=100&bootstrap=true
    ikuti next_page_url sampai has_more = false
    kumpulkan mutasi
    simpan token terakhir yang tidak kosong
```

Ada satu lagi: parameter `resources` **harus diulang** (`?resources=a&resources=b`), bukan digabung koma (`?resources=a,b`). Versi koma ditolak QF dengan `422 invalid_resource_id`.

**Kalau satu resource gagal, seluruh bootstrap gagal.** Ini disengaja — lebih baik tidak ada data sama sekali daripada data setengah jadi yang terlihat lengkap.

### 3.6 Incremental — mengambil perubahan saja

Satu rantai halaman, dimulai dari `sync_token` tersimpan:

```
GET /resources/sync?resources=...&per_page=100&sync_token=<token>
  ↓
ikuti next_page_url selama has_more = true
  ↓
token baru = next_sync_token dari halaman TERAKHIR
```

### 3.7 Bagaimana perubahan dideteksi

QF mengirim **dua mekanisme sekaligus**, dan keduanya dipakai:

**(a) Change log** — daftar `mutations[]`. Tiap mutasi punya `type` dan diterapkan satu per satu:

| Tipe mutasi | Yang terjadi di `qf_raw` |
|---|---|
| `ROW_CREATE`, `ROW_UPDATE` | Upsert satu baris `qf_raw.record` |
| `ROW_DELETE` | `DELETE` satu baris |
| `RESOURCE_CREATE`, `RESOURCE_INVALIDATE` | Tandai resource `active`; kalau ada `snapshot_url`, jadwalkan snapshot |
| `RESOURCE_UPDATE` | Hanya perbarui `last_change_at`. Record tidak disentuh. |
| `RESOURCE_DELETE` | Tandai `deleted`, **hapus seluruh** record resource itu |
| Tipe tak dikenal | Dicatat sebagai `UNKNOWN:<TYPE>` di `change_log`. **Tidak** menggagalkan siklus. |

**(b) Snapshot** — untuk mutasi yang membawa `snapshot_url`, isi resource diganti seluruhnya:

```sql
DELETE FROM qf_raw.record WHERE resource_group = $1 AND resource_id = $2;
COPY ... INTO qf_raw.record;   -- isi ulang dari snapshot
UPDATE qf_raw.resource SET snapshot_at = now(), record_count = $n, status = 'active';
```

**Snapshot selalu menang.** Ia diterapkan **setelah** semua mutasi dalam satu siklus, jadi ia menimpa hasil `ROW_*`. Ini masuk akal: isi snapshot adalah kondisi terkini, bukan hasil perubahan berurutan.

Snapshot ganda untuk resource yang sama dalam satu siklus dideduplikasi — hanya diambil sekali.

### 3.8 Urutan penerapan, dan kenapa transaksi itu penting

```
1. runs.Start()                     ← INSERT sync_run, status 'running' (DI LUAR transaksi)
2. fetchAll()                       ← HTTP, DI LUAR transaksi (jangan tahan koneksi saat nunggu jaringan)
3. sort.SliceStable(changes, Sequence)   ← WAJIB: urutan halaman QF tidak dijamin
4. BEGIN
5.    untuk tiap mutasi → Apply()
6.    untuk tiap snapshot → Fetch + ApplySnapshot()
7.    SaveSuccess(token)            ← token disimpan PALING AKHIR, di transaksi yang sama
8. COMMIT
9. runs.Finish(status ok)           ← DI LUAR transaksi
```

Tiga keputusan di sini yang perlu Anda pahami:

**Langkah 3 — pengurutan.** QF tidak menjamin mutasi datang berurutan. Kalau `ROW_DELETE` untuk sebuah record datang sebelum `ROW_UPDATE`-nya, urutan mentah akan menghasilkan record yang seharusnya terhapus tapi masih ada. `sort.SliceStable` berdasarkan `Sequence` memperbaikinya.

**Langkah 7 — token disimpan terakhir.** Ini yang membuat sync aman diulang. Kalau proses mati di tengah jalan, token **belum** tersimpan, sehingga siklus berikutnya mengambil ulang rentang yang sama. Lebih baik memproses ulang mutasi yang sudah diterapkan daripada kehilangan mutasi.

**Langkah 1 dan 9 — di luar transaksi.** Catatan percobaan harus tetap ada walaupun transaksi datanya gagal. Kalau `sync_run` ikut ter-rollback, kita tidak akan punya bukti pernah mencoba.

### 3.9 Kalau terjadi kegagalan

| Kejadian | Akibat |
|---|---|
| Mutasi/snapshot/token gagal | Seluruh transaksi **rollback**. Tidak ada data parsial. `sync_state.last_error` diisi, **token tidak berubah**. `sync_run.status = 'failed'`. |
| Proses mati (SIGKILL) | PostgreSQL rollback otomatis. Token tetap lama. Baris `sync_run` **tetap** `status='running'` dengan `finished_at` NULL. |
| SIGTERM | Context dibatalkan, kegagalan tetap dicatat lewat `context.WithoutCancel`. |
| Mode jadwal harian | Error **tidak menghentikan** proses. Siklus berikutnya mencoba lagi besok. |
| Siklus jalan saat siklus lain masih jalan | Advisory lock gagal → `ErrAlreadyRunning`. **Tidak dianggap kegagalan.** |

**Soal baris `running` yang menggantung:** ini **tidak dibersihkan otomatis**, dan itu disengaja — ia adalah sinyal untuk alarm. Tapi ketahuilah bahwa `/healthz/quran` **tidak** menghitungnya sebagai kegagalan (health hanya menghitung baris `failed`). Jadi cron yang mati di tengah jalan bisa luput dari pemantauan sampai sync sukses berikutnya tidak pernah datang.

### 3.10 Setelah sync sukses: build Layer B

Kalau sync berhasil, worker langsung memanggil builder:

```
kalau builder != nil DAN (changes > 0 ATAU snapshots > 0):
    build.Build()
kalau tidak:
    log "tidak ada perubahan; build Layer B dilewati"
```

Ini berarti **builder menempel pada siklus sync**, bukan jadwal terpisah. Tidak ada CLI `build` tersendiri.

---

## 4. Builder Layer B: Merakit `quran.*`

### 4.1 Empat langkah berurutan

| # | Langkah | Sumber `qf_raw.record` | Tujuan |
|---|---|---|---|
| 1 | `buildSurahsStep` | `record_type='chapter'` | `quran.surahs` |
| 2 | `buildVersesStep` | `word`, `verse`, `mushaf_page`, transliterasi, terjemahan kata | `quran.verses`, `quran.surahs.start_page/end_page` |
| 3 | `buildTranslationsStep` | `translations` resource 33 **dan** 20 | `quran.translation_resources`, `quran.translations` |
| 4 | `buildAudioStep` | `chapter_audio_file`, `audio_segment` | `quran.surah_audio_timings` |

Lalu selalu diakhiri:

| 5 | `ensureView` | — | `quran.v_verses` (view) |

**Berurutan, tidak paralel.** Karena itu build tidak bisa mempercepat dirinya sendiri.

### 4.2 Tiap langkah punya transaksi sendiri

`inTx` membungkus: jalankan `fn` → catat `quran.build_log` → simpan watermark → `COMMIT`.

Konsekuensi yang **perlu Anda sadari**:

> **Build tidaklah atomik secara keseluruhan.** Kalau langkah 2 (`verses`) sukses lalu langkah 3 (`translations`) gagal, Anda mendapat **ayat baru** dengan **terjemahan lama**.

Ini bukan bug — tiap langkah memang unit yang terpisah. Tapi artinya "isi lama tetap utuh" hanya berlaku **per langkah**, bukan untuk seluruh `Run()`. Kalau build terputus, jalankan sync lagi sampai semua langkah sukses.

### 4.3 Kunci yang membedakan sync dan build

| Proses | Advisory lock |
|---|---|
| Worker sync | `7261726001` |
| Builder | `7734219001` |

**Berbeda dengan sengaja**, supaya sync dan build bisa berjalan bersamaan. Sync mengisi `qf_raw` sementara build membaca — keduanya tidak saling mengunci.

### 4.4 Mode penuh vs delta: peran watermark

Watermark adalah cara builder tahu "sejak kapan saya terakhir membangun".

Tersimpan di `quran.build_watermark` per langkah:

| Kunci | Isi saat ini |
|---|---|
| `quran_core:1` | 6236 |
| `translations:33` | 12472 |
| `chapter_recitations:*` | 798 |
| `quran:v_verses` | 0 |

**Aturan pemilihan mode** — build jadi **penuh** kalau salah satu benar:

1. Tidak ada watermark untuk `quran_core:1`
2. `count(*) quran.verses = 0`
3. Watermark lebih tua dari **10 tahun**
4. Ayat yang berubah `> 30%` dari 6236 (= 1870 ayat)

Selain itu → **delta**, yaitu hanya ayat yang `synced_at > watermark`.

**Kenapa ada ambang 30%?** Jaring pengaman. Kalau sebagian besar ayat berubah, menjalankan 6236 `UPDATE` satu per satu lebih lambat dan lebih berisiko daripada `DELETE` lalu `INSERT` ulang.

**Kenapa watermark disimpan waktu MULAI, bukan selesai?**

Ini detail yang mudah salah dan akibatnya serius. Bayangkan build berjalan 09:00:00–09:00:30. Ada record masuk pukul 09:00:05. Kalau watermark disimpan sebagai waktu **selesai** (09:00:30), record pukul 09:00:05 dianggap "sudah tercakup" — padahal ia masuk setelah builder membaca. **Record itu hilang permanen.**

Dengan menyimpan waktu **mulai** (09:00:00), record pukul 09:00:05 akan ikut di build berikutnya. Paling buruk terjadi duplikasi kerja, bukan kehilangan data.

**Watermark tidak pernah diturunkan.** Kalau jam server mundur, watermark lama dipertahankan dan sebuah peringatan ditulis ke `build_log`. Build tetap dianggap sukses.

### 4.5 Cara builder memetakan perubahan ke ayat

`changedVerseKeys` mengubah record yang berubah menjadi daftar `verse_key`:

| Sumber record | Cara memetakan ke ayat |
|---|---|
| `verse` | `data->>'verse_key'` langsung |
| `word` | `data->>'verse_key'` |
| `word_by_word_transliterations` | lewat `data->>'word_id'` → cari di record `word` |
| `word_by_word_translations` | idem |
| `mushaf_page` | **seluruh** ayat dalam `first_verse_id..last_verse_id` |

Untuk transliterasi dan terjemahan kata, pencarian lewat `word_id` dilakukan **tanpa** mensyaratkan record `word`-nya juga berubah. Kalau tidak begitu, perbaikan satu transliterasi akan terlewat.

### 4.6 Detail penting: cara `id` ayat dihitung

Ini bagian paling kritis di seluruh dokumen. Baca pelan-pelan.

`quran.verses.id` **bukan** id dari QF. Id itu dihitung:

```sql
row_number() OVER (ORDER BY chapter_id, verse_number)
```

Hasilnya **harus** berupa bilangan 1..6236 yang berurutan tanpa lubang.

**Kenapa harus begitu?** Karena hampir semua perhitungan progress memakai selisih id:

```
jumlah ayat = id_akhir - id_awal + 1
```

Contoh: `GlobalVerseIndex(2,255) = 262`, `GlobalVerseIndex(2,257) = 264`, jadi `264 - 262 + 1 = 3` ayat. Ini bekerja **hanya karena** id = indeks global.

**Jebakan yang harus dihindari:** `row_number()` harus dihitung atas **seluruh 6236 ayat**, lalu filter `verse_key = ANY($2)` diterapkan **setelah** penomoran.

Kalau filter dipasang lebih dulu, `1:2` akan mendapat `id=1` (karena ia ayat pertama dalam hasil filter), padahal seharusnya `id=2`. Seluruh penomoran bergeser, dan **semua angka progress jadi salah tanpa satu pun error**. Ini kegagalan senyap yang paling berbahaya di sistem ini.

### 4.7 Verifikasi yang dipasang builder

Builder sengaja gagal keras kalau hasilnya tidak masuk akal:

| Pemeriksaan | Kalau gagal |
|---|---|
| `quran.surahs` = 114 dan `quran.verses` = 6236 | Build ditolak |
| Tidak ada `text_uthmani` kosong | Build ditolak |
| Tidak ada `page_number` NULL | Build ditolak |
| Tidak ada `jsonb_array_length(words) = 0` | Build ditolak |
| Terjemahan tidak mengandung `%<%` | Build ditolak |
| Tiap ayat punya terjemahan 33 **dan** 20 | Build ditolak |
| Audio penuh = 798 (7 × 114) | Build ditolak |

> **Catatan:** pemeriksaan `798` **hanya ada di mode penuh**. Delta tidak memeriksanya. Artinya kalau terjadi masalah pada audio di mode delta, tidak ada yang menangkapnya sampai build penuh berikutnya.

---

## 5. Struktur `quran.*`

### 5.1 Tabel

```
quran.surahs
  id (smallint PK)              1..114
  name_arabic, name_simple, name_complex, name_en, name_id
  revelation_place, revelation_order, bismillah_pre
  verses_count, start_page, end_page
        ▲
        │ FK ON DELETE CASCADE
        │
quran.verses
  id (smallint PK)              1..6236 — indeks global, BUKAN id QF
  surah_id, verse_number        UNIQUE (surah_id, verse_number)
  verse_key (varchar 10) UNIQUE "2:255"
  juz_number, page_number
  text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei
  transliteration, words (jsonb)
  synced_at

quran.translation_resources
  resource_id (int PK)          33 = Kemenag, 20 = Saheeh International
  name, language, author, attribution, enabled
        ▲
        │ FK ON DELETE CASCADE
        │
quran.translations
  resource_id, verse_key        PK (resource_id, verse_key)
  text, footnotes (jsonb)
  — verse_key TIDAK ber-FK ke quran.verses

quran.surah_audio_timings
  reciter_id, surah_id          PK (reciter_id, surah_id)
  audio_url, duration_ms, verse_timings (jsonb)
  — tanpa FK lintas schema

quran.build_watermark           checkpoint per langkah
quran.build_log                 riwayat build
```

### 5.2 View `quran.v_verses`

Hampir semua pembacaan memakai view ini, bukan tabelnya:

```sql
CREATE OR REPLACE VIEW quran.v_verses AS
SELECT v.id, v.surah_id, v.verse_number, v.verse_key, v.juz_number, v.page_number,
       v.text_uthmani, v.text_uthmani_tajweed, v.text_indopak, v.text_imlaei,
       tid.text AS translation_id,     -- resource 33 = Kemenag (Indonesia)
       ten.text AS translation_en,     -- resource 20 = Saheeh (Inggris)
       v.transliteration, v.words,
       v.synced_at AS created_at
FROM quran.verses v
LEFT JOIN quran.translations tid ON tid.verse_key = v.verse_key AND tid.resource_id = 33
LEFT JOIN quran.translations ten ON ten.verse_key = v.verse_key AND ten.resource_id = 20;
```

View ini dibuat ulang **setiap build** (`ensureView`). Jadi mengubah definisinya cukup dengan mengubah kode builder lalu menjalankan build — tidak perlu migrasi.

`LEFT JOIN` (bukan `INNER`) berarti ayat tetap muncul walau terjemahannya belum ada. Kolom terjemahan akan `NULL`, dan aplikasi menampilkannya sebagai string kosong.

### 5.3 Bukti bahwa `quran.verses.id` cocok dengan QF

Ini asumsi paling kritis di seluruh sistem, dan **sudah dibuktikan untuk seluruh 6236 ayat** pada 2026-10-30.

QF mengirim `id` pada setiap record `verse` di `qf_raw.record`. Nilai itu bisa dibandingkan langsung dengan `quran.verses.id` lewat `verse_key`:

```sql
SELECT count(*) AS total,
       count(*) FILTER (WHERE (r.data->>'id')::int = v.id) AS id_cocok,
       count(*) FILTER (WHERE (r.data->>'id')::int <> v.id) AS id_beda
FROM qf_raw.record r
JOIN quran.verses v ON v.verse_key = (r.data->>'verse_key')
WHERE r.resource_group = 'quran_core' AND r.resource_id = '1'
  AND r.record_type = 'verse';
```

Hasil:

| Pemeriksaan | Hasil |
|---|---|
| Total ayat | 6236 |
| `id` cocok dengan QF | **6236 (100%)** |
| `id` berbeda | **0** |
| `juz_number` cocok | **6236 (100%)** |
| Rentang `quran.verses.id` | 1..6236, tanpa lubang, 6236 nilai unik |

**Sejarah catatan ini:** sebelum database terisi penuh, verifikasi hanya bisa dilakukan untuk 293 ayat pertama (surah 1–2), karena record `translations:33` saat itu hanya mencakup dua surah. Setelah sync penuh, `quran_core:1` menyediakan seluruh 6236 record, sehingga pembuktian bisa diselesaikan tanpa menunggu snapshot tambahan.

**Yang perlu diingat:** pembuktian ini berlaku untuk **kondisi data saat ini**. Kalau QF suatu saat mengubah penomoran, id bisa bergeser. Jalankan query di atas lagi setelah sync besar atau bootstrap ulang.

### 5.4 Bukti pemetaan halaman mushaf

Pemetaan halaman juga sudah diverifikasi penuh pada 2026-10-30:

| Pemeriksaan | Hasil |
|---|---|
| `page_number` NULL | **0** |
| Rentang halaman | 1..604 |
| Jumlah halaman unik | **604** (lengkap) |
| Halaman awal juz 1 | 1 ✓ |
| Halaman awal juz 15 | 282 ✓ |
| Halaman awal juz 30 | 582 ✓ |

Angka juz sesuai acuan **Mushaf Madinah** (604 halaman). Ini mengonfirmasi bahwa resource `mushafs:2` — QCF V1 — benar-benar menghasilkan tata letak yang dipakai produk, bukan mushaf lain.

Query pembuktian:

```sql
SELECT count(*) AS total,
       count(*) FILTER (WHERE page_number IS NULL) AS page_null,
       min(page_number), max(page_number),
       count(DISTINCT page_number) AS halaman_unik
FROM quran.verses;
```

### 5.5 Bukti kelengkapan terjemahan

| Pemeriksaan | Hasil |
|---|---|
| Resource 33 (Kemenag, Indonesia) | **6236 baris**, 0 kosong |
| Resource 20 (Saheeh, Inggris) | **6236 baris**, 0 kosong |
| Ayat yang kehilangan salah satunya | **0** |

Query pembuktian:

```sql
SELECT count(*) AS ayat_kurang FROM quran.verses v
WHERE NOT EXISTS (SELECT 1 FROM quran.translations t
                  WHERE t.verse_key = v.verse_key AND t.resource_id = 33)
   OR NOT EXISTS (SELECT 1 FROM quran.translations t
                  WHERE t.verse_key = v.verse_key AND t.resource_id = 20);
```

Hasil `0` berarti setiap ayat punya **kedua** terjemahan. Ini penting karena `quran.v_verses` memakai `LEFT JOIN` — kalau ada yang hilang, kolomnya `NULL` dan aplikasi menampilkan teks kosong **tanpa error**.

---

## 6. Cara Aplikasi Membaca Data

### 6.1 Endpoint yang tersedia

Semua di bawah `/api/v1/quran/`:

| Endpoint | Membaca | Cache |
|---|---|---|
| `GET /metadata` | **tidak baca DB** — statis dari `pkg/quran` | — |
| `GET /chapters` | `quran.surahs` | 24 jam |
| `GET /chapters/{c}/verses` | `quran.v_verses` + `surah_audio_timings` | 24 jam |
| `GET /juz/{j}/verses` | `quran.v_verses` + `surah_audio_timings` | 24 jam |
| `GET /schedules/{id}/verses` 🔒 | `quran.v_verses` (rentang id) + audio | 6 jam |
| `GET /groups/{g}/relay-slots/{s}/verses` 🔒 | `quran.v_verses` (rentang id) + audio | 6 jam |
| `GET /recitations` | `public.reciters` | 24 jam |
| `GET /recitations/{r}/chapters/{c}` | `quran.surah_audio_timings` | 24 jam |
| `GET /recitations/{r}/verses/{key}` | **tidak baca DB** — URL dibentuk | 24 jam |

🔒 = wajib login

Selain itu ada endpoint operasional terpisah: `GET /healthz/quran` (lihat §8).

### 6.2 Alur satu request: "ambil ayat untuk schedule X"

```
Handler  →  usecase.VersesBySchedule(scheduleID, userID, audio)
                │
                ├─ 1. FindScheduleForUser(scheduleID, userID)
                │      └─ tidak ada / bukan miliknya → 404
                │
                ├─ 2. startIdx = GlobalVerseIndex(surah, ayat)
                │      endIdx   = GlobalVerseIndex(surah, ayat)
                │      └─ posisi invalid → 400
                │
                ├─ 3. Ambil SATU ayat ekstra setelah endIdx,
                │      untuk dijadikan "nextVerse" di response
                │
                ├─ 4. VersesByRange(fromKey, toKey)
                │      ├─ Redis HIT  → pakai JSON tersimpan
                │      └─ Redis MISS → ListVersesByGlobalRange(startIdx, endIdx)
                │                       └─ SELECT ... FROM quran.v_verses
                │                            WHERE id >= $1 AND id <= $2
                │                            ORDER BY id ASC
                │
                └─ 5. Filter di Go: hanya id dalam [startIdx, endIdx]
                       ayat ke-(endIdx+1) → nextVerse
                       tambahkan nama surah, juz, page, timing audio
```

**Yang perlu diperhatikan:** `GlobalVerseIndex`, `JuzForGlobalIndex`, `PageForGlobalIndex`, dan `SurahByNumber` semuanya dari **`pkg/quran` — tabel statis di dalam kode**, bukan dari database.

### 6.3 Rumus progress

```
GlobalVerseIndex(surah, ayat) = jumlah_kumulatif_ayat[surah-1] + ayat

jumlah ayat = endIdx - startIdx + 1
```

Contoh:

| Rentang | startIdx | endIdx | Jumlah |
|---|---|---|---|
| `2:255` → `2:257` | 262 | 264 | **3** |
| `1:6` → `2:3` | 6 | 10 | **5** (1:6, 1:7, 2:1, 2:2, 2:3) |
| `114:6` → `114:6` | 6236 | 6236 | **1** |

Rumus ini dipakai di **empat tempat berbeda** yang harus selalu konsisten:

| Lokasi | Bentuk |
|---|---|
| `pkg/quran.VersesBetween` | `endIdx - startIdx + 1` |
| `internal/group/usecase/helper.go` `verseCount` | sama |
| `db/queries/group.sql` | `GREATEST(ve.id - vs.id + 1, 0)` |
| `internal/analytics/repository` | sama |

Kalau salah satunya menyimpang, gejalanya adalah "progress grup berbeda dengan progress personal" — bug yang sulit dilacak karena tidak muncul sebagai error.

### 6.4 Siapa membaca apa

| Fitur | Objek |
|---|---|
| Konten quran | `quran.surahs`, `quran.v_verses`, `quran.surah_audio_timings`, `public.reciters` |
| Saved verses (bookmark) | `quran.v_verses` — 6 query dengan `LEFT JOIN` |
| Khatam personal (arsip) | `quran.surahs` — 4 query `LEFT JOIN`, ambil `name_simple` |
| Khatam bareng (statistik) | `quran.verses` **langsung** — satu-satunya di jalur runtime |
| Notifikasi hikmah | `quran.v_verses` + `quran.surahs` (lewat adapter) |
| Analytics | **tidak** baca DB — pakai `pkg/quran` |

### 6.5 Kenapa `public.reciters` tidak ikut dipindah

Karena tabel itu juga menyimpan **qari pilihan Qurafy** (nama, gaya, sampel audio), bukan hanya pemetaan ke QF. Kolom `qf_chapter_recitation_id` adalah tambahan untuk menautkan ke resource QF — bukan alasan untuk memindahkan seluruh tabel.

Hanya **7 baris** dengan `qf_chapter_recitation_id` yang dipakai builder audio. Kalau jumlah itu bukan 7, builder tidak dipasang (§3.2).

---

## 7. Tabel yang Sudah Dimusnahkan

Sejak Langkah 9, tiga tabel legacy **tidak ada lagi**:

| Tabel | Status |
|---|---|
| `public.verses` | **Dihapus** (`0048`) |
| `public.surahs` | **Dihapus** (`0048`) |
| `public.surah_audio_timings` | **Dihapus** (`0048`) |
| `public.reciters` | **Dipertahankan** |

**`daily_verses` tetap ada, datanya utuh.** Constraint `daily_verses_verse_id_fkey` dilepas (`0047`) karena selama FK itu ada, `DROP TABLE public.verses` tidak akan bisa jalan.

**Kenapa tidak dibuat FK baru ke `quran.verses`?** Karena sync ulang dari QF bisa mengganti isi `quran.verses`. Kalau ada FK:

- Tanpa CASCADE → sync gagal karena melanggar constraint
- Dengan CASCADE → data `daily_verses` ikut terhapus

Jadi `daily_verses.verse_id` adalah **referensi lemah**: nilainya berarti, tapi tidak dijaga database. Judul dan isi notifikasi sudah dibekukan di `push_title`/`push_body`, sehingga referensi yang menunjuk ayat tak ada lagi **tidak menimbulkan error apa pun**.

**Rollback `0048` sengaja kosong.** Isi tabel berasal dari sync dan seeder yang sudah dihapus — rollback tidak bisa membangunnya kembali. Membuat tabel kosong dengan struktur sama justru menyesatkan: aplikasi akan membacanya tanpa error. Satu-satunya jalan kembali adalah **restore dari backup**.

---

## 8. Pemantauan

### 8.1 Endpoint health

`GET /healthz/quran`

**Yang dibaca: `qf_raw.sync_run`** — bukan `quran.*`.

| Kondisi | Severity | HTTP |
|---|---|---|
| Belum pernah sync sukses | `critical` | **503** |
| Data > 120 jam (batas keras QF 168 jam) | `critical` | **503** |
| Data > 72 jam | `warning` | **429** |
| Gagal ≥ 2 kali berturut-turut | `warning` | **429** |
| Normal | `ok` | **200** |
| Gagal baca DB | — | **500** |

**Kenapa `warning` memakai 429?** Supaya tidak bentrok dengan 5xx. Load balancer dan monitoring biasanya menganggap 5xx sebagai "layanan mati", padahal di sini layanan masih hidup — hanya datanya mulai menua.

### 8.2 Celah yang perlu Anda tahu

> **Health melaporkan kesegaran sync, bukan kesegaran `quran.*`.**

Kalau sync sukses jam 10:00 tapi builder gagal, `qf_raw.sync_run` tetap `ok` — health melaporkan **200 sehat**, padahal `quran.verses` bisa kosong dan aplikasi menampilkan halaman kosong.

Jenis kegagalan ini (Layer A sukses, Layer B gagal) **tidak tertangkap** health check. Untuk sementara, periksa `quran.build_log` secara manual kalau ada kecurigaan.

### 8.3 Perintah operasional

```bash
# Status sync terakhir
docker compose exec quran-sync ./qurafy-quran-sync -status

# Lihat riwayat build
psql -c "SELECT * FROM quran.build_log ORDER BY built_at DESC LIMIT 20;"

# Lihat watermark
psql -c "SELECT * FROM quran.build_watermark;"
```

---

## 9. Hal-Hal yang Sering Salah Dipahami

Bagian ini yang paling sering menimbulkan kebingungan. Saya kumpulkan di sini supaya tidak perlu ditemukan ulang.

### 9.1 "Data apa yang dihapus saat sync?"

**Ada tujuh titik di mana data dihapus**, dan semuanya disengaja:

| # | Lokasi | Yang dihapus |
|---|---|---|
| 1 | `ROW_DELETE` | Satu baris `qf_raw.record` |
| 2 | `RESOURCE_DELETE` | Seluruh record satu resource |
| 3 | `ApplySnapshot` | Seluruh record resource, lalu diisi ulang |
| 4 | `buildVerses` (penuh) | `DELETE FROM quran.verses` |
| 5 | `buildSurahs` | `DELETE FROM quran.surahs` |
| 6 | `buildTranslations` (penuh) | `DELETE FROM quran.translations` |
| 7 | `buildAudioTimings` (penuh) | `DELETE FROM quran.surah_audio_timings` |

Yang **tidak** dihapus: `change_log`, `sync_run`, `sync_state`, `quran.build_log`, `quran.build_watermark`.

### 9.2 "Kalau ayat dihapus di QF, apakah hilang dari aplikasi?"

**Tidak — tidak otomatis.**

`ROW_DELETE` menghapus baris dari `qf_raw.record`. Tapi builder **tidak punya logika** "hapus ayat yang tidak ada lagi di `qf_raw`". `buildVerses` hanya `ON CONFLICT DO UPDATE`.

Akibatnya: **ayat yang dihapus di QF tetap tampil di aplikasi** sampai build **penuh** terjadi.

Cara memicu build penuh: hapus baris `quran.build_watermark` untuk `quran_core:1`, lalu jalankan sync.

Ini kemungkinan besar bukan masalah nyata — teks Al-Qur'an tidak berubah — tapi penting diketahui kalau suatu saat ada koreksi data dari QF.

### 9.3 "Bagaimana konflik diselesaikan?"

| Situasi | Penyelesaian |
|---|---|
| Dua mutasi menyentuh record sama | Mutasi dengan `Sequence` lebih besar menang |
| Snapshot vs change log | Snapshot **selalu** menang (diterapkan terakhir) |
| Dua snapshot resource sama | Diduplikasi, hanya diambil sekali |
| Tipe mutasi tak dikenal | Dicatat `UNKNOWN:<TYPE>`, **tidak** menggagalkan siklus |
| Token ditolak QF (410/400) | Bootstrap ulang otomatis, sekali |
| Sync jalan bersamaan | Advisory lock → `ErrAlreadyRunning`, bukan antre |

### 9.4 "Kalau sync terputus di tengah jalan?"

| Terputus saat | Akibat |
|---|---|
| Fetch (HTTP) | Tidak ada transaksi terbuka. `sync_run` tetap `running`. Token tidak berubah. |
| Apply mutasi | Transaksi rollback. Tidak ada data parsial. |
| Simpan token | Token tidak tersimpan → siklus berikutnya mengulang. **Aman.** |
| Build Layer B | Langkah yang sedang jalan rollback; langkah sebelumnya tetap tersimpan. Bisa terjadi campuran data baru + lama antar langkah. |

### 9.5 "Apakah cache diperbarui setelah sync?"

**Tidak.**

Redis menyimpan `quran:*` dengan TTL 6–24 jam, dan **tidak ada mekanisme invalidasi**. Setelah sync memperbarui data:

- Endpoint chapter/juz: data lama bertahan **sampai 24 jam**
- Endpoint schedule/relay: **sampai 6 jam**

Kalau Anda perlu data baru segera muncul, hapus key `quran:*` di Redis secara manual. Ini konsekuensi desain yang perlu diingat saat menguji perubahan data.

### 9.6 "Metadata dari mana?"

`GET /quran/metadata` **tidak membaca database**. Ia mengembalikan tabel statis dari `pkg/quran/metadata.go`.

Artinya ada **dua sumber kebenaran**:

| Sumber | Dipakai untuk |
|---|---|
| `quran.surahs` (DB) | `/chapters`, arsip khatam |
| `pkg/quran` (statis) | `/metadata`, indeks global, juz, halaman, nama surah di response ayat |

Kalau keduanya berbeda (mis. nama surah berubah di DB), response akan **tidak konsisten**: `/chapters` menampilkan versi DB, label `surahName` di response ayat menampilkan versi statis.

`pkg/quran` hanya memvalidasi dirinya sendiri saat start (`panic` kalau total ≠ 6236), bukan terhadap DB.

### 9.7 "Total ayat harus 6236 — dari mana angka itu?"

Dari `pkg/quran.TotalVerses`. Nilai ini muncul di banyak tempat: validasi builder, batas `nextVerse`, ambang build penuh (30% × 6236).

Kalau QF mengubah jumlah ayat (tidak akan terjadi untuk teks Al-Qur'an), nilai ini harus diubah di kode dan di-build ulang.

---

## 10. Konfigurasi

### 10.1 Environment variable `QURAN_*`

| Variable | Default | Wajib? |
|---|---|---|
| `QURAN_DATA_ENABLED` | `false` | Harus `true` agar worker mau sync |
| `QURAN_SYNC_DAILY_AT` | `00:00` | Jam sync harian waktu WIB. **Dibaca compose** sebagai `-at`, bukan worker langsung |
| `QURAN_API_BASE_URL` | — | **Wajib** kalau enabled |
| `QURAN_API_AUTH_URL` | — | **Wajib** kalau enabled |
| `QURAN_CLIENT_ID` | — | **Wajib** kalau enabled |
| `QURAN_CLIENT_SECRET` | — | **Wajib** kalau enabled |

**Validasi saat `QURAN_DATA_ENABLED=true`:**

- `QURAN_API_BASE_URL` harus berakhiran `/content/api/v4` — bukan API biasa
- Host harus berakhiran `.quran.foundation`
- Base URL dan Auth URL harus environment yang sama (prelive / production)

**Jebakan:** `QURAN_DATA_ENABLED` dibaca dengan `optionalBool`. Nilai yang tidak terbaca (mis. `"ya"`, `"1"`) **diam-diam jatuh ke `false`**, dan worker keluar tanpa sync. Kalau worker tidak melakukan apa-apa, periksa nilai ini lebih dulu.

### 10.2 Variable non-`QURAN_` yang wajib

`config.Load()` mewajibkan banyak variable yang **tidak dipakai** worker sync:

```
DATABASE_URL, APP_VERSION, PORT, REDIS_URL, JWT_SECRET,
FIREBASE_PROJECT_ID, BASIC_AUTH_USER, BASIC_AUTH_PASSWORD,
SHUTDOWN_TIMEOUT, ACCESS_TOKEN_TTL_SECONDS,
REFRESH_TOKEN_TTL_SECONDS, REMINDER_*, NOTIFICATION_*
```

Artinya worker sync **gagal start** kalau salah satunya tidak ada, walaupun ia tidak memakainya. Ini pernah menjadi penyebab masalah di UAT: `QURAN_DATA_ENABLED` tidak ada di `.env.uat`, sehingga worker menolak start.

---

## 11. Hal yang Belum Selesai

Daftar ini sengaja tidak dihapus dari dokumen. Yang belum selesai harus terlihat, bukan tersembunyi.

| Item | Dampak |
|---|---|
| **Health tidak mendeteksi kegagalan builder** | Sync sukses + build gagal = health tetap 200. Periksa `quran.build_log` manual. |
| **Build penuh tidak terjadwal** | Record yang dihapus di QF tetap ada di `quran.*` sampai ada yang memicu build penuh manual. |
| **Tidak ada retensi `change_log`** | Tabel tumbuh terus. Index sudah disiapkan, pekerjaan pembersihan belum ada. |
| **Baris `sync_run` berstatus `running` menggantung** | Tidak dibersihkan otomatis, tidak dihitung health. |
| **Tidak ada invalidasi cache** | Data baru butuh 6–24 jam untuk muncul. |
| **Dua sumber kebenaran metadata** | `quran.surahs` (DB) vs `pkg/quran` (statis) bisa berbeda. |
| **Gerbang 8 belum ditutup** | Butuh 7 hari uptime di UAT. |
| **Eksekusi Langkah 9 di UAT belum** | Wajib setelah Gerbang 8 lulus. |

**Sudah selesai:** verifikasi `quran.verses.id` terhadap QF untuk seluruh 6236 ayat (§5.3) — 100% cocok, nol perbedaan. Ini sebelumnya tercatat sebagai risiko terbuka terbesar.

---

## 12. Peta File

Kalau perlu membaca kodenya langsung:

| Bagian | File |
|---|---|
| **Worker** | |
| Entry point | `cmd/quran_sync/main.go` |
| Mesin sync | `internal/quran/sync/worker.go`, `worker_bootstrap.go` |
| Penerapan mutasi | `internal/quran/sync/apply.go` |
| Model mutasi QF | `internal/quran/sync/mutation.go` |
| Checkpoint | `internal/quran/sync/state.go` |
| Snapshot | `internal/quran/sync/snapshot.go` |
| Riwayat run | `internal/quran/sync/run.go` |
| Filter & hash | `internal/quran/sync/filter.go` |
| Pembentuk URL | `internal/quran/sync/url.go` |
| Klien QF | `internal/quran/foundation/` |
| **Builder** | |
| Orkestrator | `internal/quran/build/builder.go` |
| Watermark | `internal/quran/build/watermark.go` |
| Ayat | `internal/quran/build/verses.go` |
| Surah | `internal/quran/build/surahs.go` |
| Terjemahan | `internal/quran/build/translations.go` |
| Audio | `internal/quran/build/audio.go` |
| **Pembacaan** | |
| Repository | `internal/quran/repository/` |
| Usecase | `internal/quran/usecase/` |
| Handler | `internal/quran/handler/` |
| SQL | `db/queries/quran.sql`, `saved_verses.sql`, `khatam.sql`, `group.sql` |
| Metadata statis | `pkg/quran/` |
| Health | `internal/quran/health/` |
| **Migrasi** | |
| Schema `qf_raw` | `migrations/0042_qf_raw_schema.sql` |
| Langganan resource | `migrations/0043_qf_raw_subscription.sql` |
| Schema `quran` | `migrations/0044_quran_schema.sql` |
| Lepas FK daily_verses | `migrations/0047_daily_verses_drop_fk.sql` |
| Hapus tabel legacy | `migrations/0048_drop_legacy_quran_tables.sql` |
| **Operasional** | |
| Runbook | `docs/ops/qf-sync-runbook.md` |
| Compose UAT | `deploy/uat/docker-compose.yaml` |

---

## 13. Ringkasan Satu Halaman

Kalau Anda hanya punya dua menit:

1. **Sumber tunggal:** Quran Foundation Content Sync API. 14 resource aktif, didaftarkan di tabel `qf_raw.sync_subscription` — bukan di kode.

2. **Tiga layer:** QF → `qf_raw.*` (JSON mentah) → `quran.*` (tabel bertipe) → HTTP API → app.

3. **Worker** (`cmd/quran_sync`) jalan tiap hari pukul 00:00 WIB sebagai service terpisah. Bootstrap kalau token kosong atau daftar resource berubah; incremental kalau tidak.

4. **Bootstrap = 14 request terpisah**, karena QF hanya mengirim satu `RESOURCE_CREATE` per request.

5. **Perubahan dideteksi** lewat change log (`ROW_*`) **dan** snapshot. Snapshot selalu menang.

6. **Token disimpan paling akhir** di transaksi yang sama. Ini yang membuat sync aman diulang setelah gagal.

7. **Builder menempel pada siklus sync**, tidak terjadwal sendiri. Empat langkah berurutan, masing-masing transaksi sendiri.

8. **Watermark disimpan waktu MULAI** build, bukan selesai — supaya record yang masuk di tengah build tidak hilang permanen.

9. **`quran.verses.id` = 1..6236 berurutan**, hasil `row_number()` atas seluruh ayat. Semua rumus progress bergantung pada ini. **Sudah dibuktikan 100% cocok dengan QF untuk seluruh 6236 ayat** (§5.3), dan id 1..6236 tanpa lubang.

10. **Tabel legacy sudah dihapus.** `public.reciters` dipertahankan. `daily_verses.verse_id` jadi referensi lemah tanpa FK.

---

*Dokumen ini disusun dari pembacaan langsung kode pada 2026-10-30. Kalau Anda menemukan bagian yang tidak sesuai kode, kode yang benar — perbaiki dokumen ini.*

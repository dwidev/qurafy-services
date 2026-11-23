# Runbook — Sync Data Quran Gagal

Dokumen ini dipakai saat data quran di aplikasi mulai menua atau sync berhenti.
Tujuannya: siapa pun yang bertugas bisa memulihkan sync **tanpa harus menulis
kodenya**, dan tahu kapan harus menghubungi pihak lain.

## Kenapa ini mendesak

Quran Foundation membatasi penyimpanan data di luar Content Sync selama
**7 hari (168 jam)**. Melewati batas itu berarti pelanggaran ketentuan layanan,
bukan sekadar data usang.

Data yang berhenti diperbarui **tidak menimbulkan error apa pun**. Aplikasi tetap
berjalan normal, hanya menampilkan ayat dan terjemahan yang makin lama makin
tidak sesuai. Karena itu alarm dipasang jauh sebelum batas 7 hari.

## Cara mengetahui ada masalah

Periksa endpoint kesehatan:

```bash
curl -s -o /dev/null -w "%{http_code}\n" https://<host>/healthz/quran
```

| Kode | Arti | Tindakan |
| :-- | :-- | :-- |
| `200` | Data segar | Tidak ada |
| `429` | Data > 72 jam, atau sync gagal 2× berturut-turut | Tangani hari ini |
| `503` | Data > 120 jam, atau belum pernah sync | Tangani **sekarang** |
| `500` | Tidak bisa membaca database | Periksa database, bukan sync |

Untuk melihat detailnya:

```bash
curl -s https://<host>/healthz/quran | jq .data
```

Contoh jawaban saat data berumur 80 jam:

```json
{
  "severity": "warning",
  "message": "data berumur 80 jam, melewati batas peringatan 72 jam",
  "ageHours": 80.0,
  "lastSuccessAt": "2026-10-27T06:28:00+07:00",
  "consecutiveFailures": 0
}
```

- `ageHours` — umur data dalam jam.
- `consecutiveFailures` — berapa kali sync gagal berturut-turut sejak sukses
  terakhir. Angka ≥ 2 sudah memicu peringatan meski data masih terlihat segar.
- `lastRun.error` — pesan galat dari putaran terakhir, kalau ada.

## Urutan penanganan

Kerjakan berurutan. Berhenti begitu sync berhasil lagi — tidak perlu lanjut ke
langkah berikutnya.

### 1. Lihat galat terakhir

```bash
docker compose -f deploy/uat/docker-compose.yaml logs quran-sync --tail=100
```

Cari baris `siklus sync gagal` atau `level=ERROR`. Pesannya biasanya menunjuk
langsung ke penyebabnya.

### 2. Kalau galat menyebut token atau 401/403

Token OAuth QF punya masa berlaku. Worker mengambil token baru sendiri, jadi
kegagalan di sini biasanya berarti **client ID atau secret salah atau dicabut**.

1. Buka Developer Console Quran Foundation.
2. Periksa apakah aplikasi masih aktif dan kredensialnya belum dirotasi.
3. Kalau sudah dirotasi, perbarui `QURAN_CLIENT_ID` dan `QURAN_CLIENT_SECRET`
   di `.env` server.
4. Nyalakan ulang worker:

```bash
docker compose -f deploy/uat/docker-compose.yaml up -d --force-recreate quran-sync
```

### 3. Kalau galat menyebut jaringan, DNS, atau timeout

Periksa dari dalam server:

```bash
docker compose -f deploy/uat/docker-compose.yaml exec quran-sync \
  wget -q -O /dev/null -w "%{http_code}\n" https://apis.quran.foundation
```

Kalau tidak ada jawaban, masalahnya di jaringan server, bukan di aplikasi.

### 4. Kalau sync berjalan tapi tidak pernah selesai

Putaran yang tertinggal berstatus `running` akan menghalangi putaran berikutnya
(worker menolak berjalan ganda dan mengembalikan `ErrAlreadyRunning`).

Lihat dulu apakah memang macet atau sedang berjalan lama:

```sql
SELECT id, mode, status, started_at, now() - started_at AS sudah_berjalan
FROM qf_raw.sync_run
ORDER BY id DESC
LIMIT 5;
```

Build penuh memang bisa memakan puluhan menit. Kalau `sudah_berjalan` sudah
lebih dari 2 jam, kemungkinan prosesnya mati di tengah jalan. Tutup barisnya
secara manual, lalu jalankan ulang:

```sql
UPDATE qf_raw.sync_run
SET status = 'failed',
    finished_at = now(),
    error = 'ditutup manual: proses dianggap mati'
WHERE status = 'running'
  AND started_at < now() - interval '2 hours';
```

### 5. Kalau ingin memaksa build ulang Layer B

Kalau data di `quran.*` terlanjur salah sementara `qf_raw` masih utuh, rakit
ulang langsung dari `qf_raw`:

```bash
docker compose exec quran-sync ./qurafy-quran-sync -build
```

Perintah ini **tidak memanggil Content Sync** — ia hanya membaca `qf_raw` dan
merakit ulang Layer B. Satu-satunya panggilan jaringan adalah `/chapters` untuk
nama surah, yang memang tidak pernah dikirim Content Sync.

Mode dipilih otomatis dari watermark: tanpa watermark → build penuh (beberapa
detik), dengan watermark → hanya yang berubah.

**Jangan pakai `DELETE FROM quran.build_watermark` untuk memicu build ulang.**

Cara itu tidak bekerja. Worker memanggil builder hanya kalau siklus sync
melaporkan perubahan:

```
sync incremental → QF jawab "tidak ada perubahan" (perubahan: 0)
                 → build dilewati sebelum builder berjalan
                 → watermark tidak pernah dibaca, tidak pernah diisi
```

Watermark dibaca **di dalam** builder. Selama builder tidak dipanggil, menghapus
watermark tidak berpengaruh apa pun — gejalanya `DELETE 0` diikuti log
`tidak ada perubahan; build Layer B dilewati`.

Hapus watermark hanya kalau memang ingin build **penuh** pada `-build`
berikutnya, bukan sebagai cara memicu build.

**Ini tidak memperbaiki sync yang gagal.** Kalau masalahnya token atau jaringan,
yang perlu diperbaiki tetap langkah 2 dan 3.

### 6. Kalau semua langkah di atas gagal

Hubungi Quran Foundation di **developers@quran.com**. Sertakan:

- Waktu kejadian dan zona waktu.
- `lastSuccessAt` dari endpoint kesehatan.
- Pesan galat dari log.
- Client ID aplikasi.
- Langkah yang sudah dicoba.

## Setelah sync pulih

1. Pastikan endpoint kembali `200`:

```bash
curl -s https://<host>/healthz/quran | jq -r .data.severity
```

2. Periksa bahwa data baru benar-benar masuk:

```sql
SELECT id, mode, status, started_at, changes_count
FROM qf_raw.sync_run
ORDER BY id DESC
LIMIT 3;
```

3. Catat penyebabnya di laporan insiden, supaya kalau terulang penanganannya
   lebih cepat.

## Hal yang mudah salah

**Jangan menyalakan dua worker sync sekaligus.** Worker kedua akan gagal dengan
`ErrAlreadyRunning` dan mengotori log, tetapi lebih penting: kalau keduanya
sempat berjalan bersamaan, data bisa tertulis ganda.

**Jangan mengubah `started_at` atau `status` di `qf_raw.sync_run` untuk
"menghilangkan alarm".** Endpoint kesehatan membaca tabel itu, jadi mengubahnya
hanya menyembunyikan gejala — sementara data di `quran.*` tetap usang.

**Jangan menghapus `quran.build_watermark` tanpa alasan.** Menghapusnya
memaksa build penuh pada `-build` berikutnya. Itu bukan cara memperbaiki sync
yang gagal; yang perlu diperbaiki adalah sync-nya sendiri.

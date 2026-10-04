# Mobile Implementation Guide: Pengingat Harian (Daily Reminder)

Panduan untuk sisi Flutter. Backend sudah selesai; dokumen ini menjelaskan apa yang perlu dibangun di aplikasi: model data, panggilan API, penanganan payload push, dan tampilan pengaturan pengingat.

**Rujukan:** `docs/core/api-contract.md` §4 (kontrak endpoint), `docs/features/post-mvp-technical-requirements.md` §2 (keputusan teknis), `docs/core/business-rules.md` §3.1 (aturan bisnis `BR-REM-1`…`BR-REM-11`).

---

## 1. Konsep Utama

Pengingat adalah **preferensi tingkat-pengguna**, bukan bagian dari rencana. Yang terikat pada rencana adalah **pengirimannya**: tidak ada pengingat yang dikirim tanpa rencana aktif.

Lima hal yang membentuk perilakunya:

1. **Pengingat tidak pernah aktif sendiri** (`BR-REM-1`). Penawaran baru muncul setelah pengguna punya rencana khatam, dan menyalakannya selalu aksi eksplisit pengguna.
2. **Satu jam kirim untuk semua pengingat**, bukan satu jam per jenis. Pengguna memilih "jam 8 malam", bukan jam terpisah untuk tiap jenis.
3. **Jam tenang bisa menggeser jam kirim.** Server memindahkan pengiriman ke waktu terdekat yang diizinkan, dan memberi tahu aplikasi lewat `effectiveSendTime` + `shifted` sehingga UI dapat menjelaskan kenapa jamnya berbeda dari yang dipilih.
4. **Satu pengingat per hari.** Bila beberapa jenis jatuh tempo di hari yang sama, server hanya mengirim satu — yang paling informatif. Ini yang membuat paket Pro berarti "tepat sasaran", bukan "lebih banyak".
5. **Jam custom adalah fitur Pro, dan pilihannya tidak hilang saat downgrade** (`MR-12`). Free memakai jam default server; bila pengguna pernah Pro dan memilih jam lain, pilihan itu tetap tersimpan dan berlaku lagi setelah upgrade. Response membawa `sendHour` (berlaku) dan `storedSendHour` (tersimpan) secara terpisah — lihat §2.2.

### Empat jenis pengingat

| Jenis | Paket | Bisa dimatikan | Kapan dikirim |
| --- | --- | --- | --- |
| `daily` | Gratis | Ya | Setiap hari, kecuali pengguna sudah membaca hari itu |
| `weekend` | Pro | Ya | Hari Jumat, menjelang akhir pekan |
| `behind` | Pro | Ya | Bila ada hari lampau yang belum dibaca |
| `resume` | Semua | **Tidak** | Tepat sekali saat jeda berakhir |

`resume` bukan pengingat yang bisa dipilih pengguna. Ia pemberitahuan keadaan yang dijanjikan `BR-PAUSE-11`: selama jeda pengingat harian berhenti, dan diganti satu pesan saat jeda berakhir.

---

## 2. Perubahan Model Data (Dart)

### 2.1 `ReminderSettings`

Bentuknya persis payload `GET /api/v1/reminders` (§3.1 di bawah).

```dart
class ReminderSettings {
  final bool offerAvailable;
  final String tier;            // "free" | "pro"
  final int maxPerDay;
  final String timezone;
  final int sendHour;           // 0..23, jam yang BERLAKU  (JSON: sendHour)
  final bool sendHourIsCustom;  // jam berlaku != default server (JSON: sendHourIsCustom)
  final int storedSendHour;     // 0..23, jam yang TERSIMPAN  (JSON: storedSendHour)
  final bool storedIsCustom;    // jam tersimpan != default server (JSON: storedSendHourIsCustom)
  final String effectiveSendTime; // "21:59", jam yang benar-benar dipakai
  final bool shifted;           // true bila berbeda dari sendHour
  final QuietHours quietHours;
  final List<ReminderKindState> kinds;
}

class QuietHours {
  final bool enabled;
  final int startMinutes;       // menit dari tengah malam lokal
  final int endMinutes;
  final String startTime;       // "22:00"
  final String endTime;         // "04:30"
}

class ReminderKindState {
  final String kind;            // daily | weekend | behind
  final bool isActive;
  final bool requiresPro;
  final bool availableInTier;
  final DateTime? nextSendAt;   // null bila tidak ada jadwal berikutnya
}
```

Empat field yang paling mudah disalahpahami:

- **`effectiveSendTime` bukan `sendHour`.** Ini jam yang benar-benar akan dipakai hari ini. Tampilkan yang ini pada layar, dan pakai `shifted` untuk menjelaskan bila berbeda dari pilihan pengguna.
- **`nextSendAt` bisa `null`** walau `isActive` true. Itu artinya tidak ada rencana aktif, jadi pengingatnya sedang menunggu. Jangan tampilkan sebagai error.
- **`sendHour` adalah jam yang berlaku, bukan yang dipilih.** Untuk pengguna Free, nilainya selalu default server — bahkan bila pengguna pernah memilih jam lain saat Pro. Pakai `sendHour` untuk menentukan jam mana yang aktif di pemilih jam.
- **`storedSendHour` adalah yang dipilih dan tersimpan.** Ia bisa berbeda dari `sendHour` (§2.2). Pakai `storedSendHour` untuk menampilkan "pilihanmu tersimpan", bukan untuk menghitung kapan pengingat tiba.

### 2.2 Penanganan `sendHour`

`sendHour` adalah bilangan bulat 0–23. Server menolak nilai di luar itu, dan menolak jam yang jatuh di dalam jam tenang bila tidak ada waktu layak dalam 120 menit (`422 REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS`).

**Mengubah `sendHour` ke jam selain default server memerlukan Pro** (`422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`). Di paket Gratis, pemilih jam sebaiknya dinonaktifkan atau diarahkan ke penawaran Pro, bukan dibiarkan menghasilkan error.

#### Kapan `sendHour` berbeda dari `storedSendHour`

Keduanya sama untuk hampir semua pengguna. Perbedaannya hanya muncul saat **pengguna turun dari Pro ke Free**:

| | Pengguna Free biasa | Pro | Free yang turun dari Pro |
| --- | --- | --- | --- |
| `sendHour` (berlaku) | default server | pilihan pengguna | default server |
| `sendHourIsCustom` | `false` | `true` bila custom | `false` |
| `storedSendHour` (tersimpan) | default server | pilihan pengguna | pilihan lama yang tersimpan |
| `storedIsCustom` | `false` | `true` bila custom | `true` |

Ini disengaja: server **tidak menghapus** pilihan custom pengguna saat downgrade (`MR-12` — downgrade tidak menghapus data). Pilihan itu hanya berhenti berlaku, dan akan langsung dipakai kembali bila pengguna berlangganan Pro lagi.

Konsekuensi untuk UI:

- **Tentukan jam yang aktif di pemilih dari `sendHour`**, bukan `storedSendHour`. Pemilih harus menunjukkan jam yang benar-benar berlaku.
- **Bila `storedIsCustom && !sendHourIsCustom`** — pengguna turun dari Pro dan pilihan lama masih tersimpan. Tampilkan catatan, jangan diamkan:

  > Pengingatmu sementara dikirim pada jam 20:00. Pilihan jam 23:00-mu tetap tersimpan dan akan aktif lagi bila kamu berlangganan Pro.

- **Jangan kirim `sendHour` = `storedSendHour` saat Free.** Server menolak jam non-default untuk Free dengan `422`, termasuk saat nilainya sama dengan yang tersimpan. Untuk Free, hanya kirim `sendHour` yang sama dengan default server (nilai idempoten), atau jangan kirim field itu sama sekali.

#### Jam kirim di dalam jam tenang

Jam kirim di dalam jam tenang bisa tidak punya waktu layak sama sekali. Dengan jam tenang bawaan 22:00–04:30, memilih jam 02:00 ditolak — maju ke 04:30 berjarak 150 menit, melewati batas 120 menit; mundur ke 21:59 berjarak 241 menit. Jadi UI sebaiknya tidak menyediakan jam yang mustahil, atau menampilkan penolakannya dengan jelas dan menawarkan waktu terdekat.

### 2.3 Payload push — model baru

```dart
class ReminderPushPayload {
  final String kind;          // daily | weekend | behind | resume
  final String reminderLogId; // dikirim balik saat notifikasi diketuk
  final String? planId;
}
```

Payload tiba pada `data` pesan FCM, dengan `notification.title` dan `notification.body` berisi teks lengkap. **Teks tidak boleh disusun ulang di aplikasi.** Kalimatnya dijaga server agar tidak pernah menyalahkan pembaca (`BR-REM-5`), dan satu-satunya cara menjaga itu adalah membiarkannya di satu tempat.

---

## 3. Integrasi API

Semua endpoint memerlukan header keamanan API dan `Authorization: Bearer <accessToken>` seperti area lain. Sertakan `X-Timezone: <IANA>` pada setiap permintaan — nilainya dipakai untuk menghitung jam kirim.

### 3.1 `GET /api/v1/reminders`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "offerAvailable": true,
    "tier": "free",
    "maxPerDay": 1,
    "timezone": "Asia/Jakarta",
    "sendHour": 20,
    "sendHourIsCustom": false,
    "storedSendHour": 23,
    "storedSendHourIsCustom": true,
    "effectiveSendTime": "20:00",
    "shifted": false,
    "quietHours": {
      "enabled": true,
      "startMinutes": 1320,
      "endMinutes": 270,
      "startTime": "22:00",
      "endTime": "04:30"
    },
    "kinds": [
      { "kind": "daily", "isActive": true, "requiresPro": false, "availableInTier": true, "nextSendAt": "2026-09-29T13:00:00Z" },
      { "kind": "weekend", "isActive": false, "requiresPro": true, "availableInTier": false, "nextSendAt": null },
      { "kind": "behind", "isActive": false, "requiresPro": true, "availableInTier": false, "nextSendAt": null }
    ]
  }
}
```

Contoh di atas adalah pengguna Free yang pernah Pro dan memilih jam 23: jam yang berlaku adalah default 20 (`sendHourIsCustom: false`), sementara pilihan lamanya tetap tersimpan (`storedSendHour: 23`, `storedSendHourIsCustom: true`).

Seluruh endpoint di area ini mengembalikan `data` dengan bentuk yang sama, termasuk `PATCH`.

### 3.2 `PATCH /api/v1/reminders`

Semua field opsional. Field yang tidak dikirim tidak diubah, jadi kirim hanya yang berubah.

```dart
Future<void> updateReminders({
  int? sendHour,
  String? timezone,
  bool? quietHoursEnabled,
  int? quietHoursStartMinutes,
  int? quietHoursEndMinutes,
  Map<String, bool>? kinds, // {"daily": true, "weekend": false}
});
```

Body yang dikirim:

```json
{
  "sendHour": 20,
  "quietHours": { "enabled": true, "startMinutes": 1320, "endMinutes": 270 },
  "kinds": { "daily": true }
}
```

Response memuat seluruh read model, jadi aplikasi tidak perlu `GET` ulang untuk menampilkan `effectiveSendTime` hasil pergeseran.

**Menyalakan jenis Pro di paket Gratis ditolak `422 REMINDER_TIER_REQUIRED`.** Menyalakan pengingat sebelum pengguna pernah membuat rencana ditolak `409 REMINDER_PLAN_REQUIRED`.

**Mengubah `sendHour` ke jam selain default server ditolak `422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` pada paket Gratis.** Ini berlaku juga bila pengguna mengirim ulang jam tersimpannya (`storedSendHour`) yang bukan default — misalnya mantan Pro yang mencoba memilih ulang jam 23 miliknya. Di paket Gratis, pemilih jam sebaiknya tidak mengirim `sendHour` selain default; arahkan pengguna ke penawaran Pro alih-alih mengirim permintaan yang pasti ditolak.

**Jam kirim yang tidak bisa ditempatkan ditolak `422 REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS`, dan `message`-nya sudah memuat semua yang dibutuhkan UI.** Contoh nyata:

> `sendHour 02:00 falls inside quietHours 22:00-04:30 and no allowed time is within 120 minutes; the nearest allowed times are 04:30 and 21:59`

Yang bisa dilakukan aplikasi tanpa menghitung apa pun sendiri:

- **`sendHour 02:00`** — jam pilihan pengguna.
- **`quietHours 22:00-04:30`** — jendela yang menghalanginya.
- **`within 120 minutes`** — batas pergeseran. Sebutkan ini bila pengguna bertanya kenapa 04:30 tidak dipakai otomatis: jaraknya 150 menit, melewati batas.
- **`04:30 and 21:59`** — dua waktu yang bisa dipakai. Tawarkan keduanya sebagai tombol, jangan hanya menampilkan teksnya.

Jangan menyusun kalimat penolakan sendiri di sisi aplikasi. Server yang memegang angka `MaxShift`, lebar jendela tenang, dan aturan tidak-melewati-tengah-malam; kalimat yang disusun ulang di aplikasi akan menyimpang begitu salah satunya berubah.

### 3.3 `POST /api/v1/reminders/disable`

Untuk aksi "matikan" di dalam notifikasi (`BR-REM-6`). Body boleh kosong (mematikan semua jenis) atau menyebut satu jenis:

```json
{ "kind": "daily" }
```

Idempoten: memanggilnya pada pengingat yang sudah padam tetap `200`, bukan error. Fitur ini yang membuat tombol matikan di notifikasi bisa dipakai tanpa membuka aplikasi.

### 3.4 `POST /api/v1/reminders/devices`

Panggil saat aplikasi mendapat token FCM — saat login, dan setiap kali `onTokenRefresh` menyala. Independen dari pilihan pengingat; lihat §4.2.

```json
{
  "token": "eXaMpLe-FCM-registration-token",
  "platform": "android",
  "deviceId": "opsional"
}
```

Token yang sama cukup didaftarkan sekali; panggilan berulang hanya menyegarkan. Batas 10 perangkat aktif per pengguna (`422 REMINDER_DEVICE_LIMIT_EXCEEDED`).

### 3.5 `DELETE /api/v1/reminders/devices`

Panggil saat pengguna keluar dari akun, supaya perangkatnya berhenti menerima pengingat pengguna sebelumnya. Token dikirim pada **body**, bukan query string:

```json
{ "token": "eXaMpLe-FCM-registration-token" }
```

**`DELETE` yang membawa body perlu diaktifkan eksplisit di klien HTTP.** Dio menerimanya lewat `Options(data: ...)`, dan `http` bawaan Dart juga, tetapi sebagian klien dan sebagian proxy membuang body pada `DELETE` tanpa error. Kalau token tidak sampai, endpointnya tetap menjawab `200` (token yang tidak dikenal memang dijawab `200`), jadi kegagalannya senyap — perangkat akan terus menerima pengingat pengguna lama. Uji satu kali dengan token sungguhan dan pastikan barisnya benar-benar tidak aktif.

Token tidak dipindahkan ke query string karena query string ikut tercatat di log akses server.

### 3.6 `POST /api/v1/reminders/{id}/opened`

Panggil saat notifikasi diketuk, dengan `id` = `reminderLogId` dari payload. Ini satu-satunya sumber metrik kegunaan (`BR-REM-11`).

```json
{ "openedAt": "2026-09-29T13:10:00Z", "source": "push_tap" }
```

Kedua field opsional; default waktu server dan `push_tap`. Response selalu **`204 No Content`** — termasuk untuk id yang tidak dikenal atau sudah kedaluwarsa. Jadi aplikasi tidak perlu menangani kasus "terlambat mencatat" dan tidak boleh memakai endpoint ini untuk menebak apa pun. Panggil dan lupakan.

**Jangan kirim `openedAt` kalau tidak yakin.** Penjaga di server menolak stempel waktu yang lebih awal dari `sent_at` — pencatatannya gagal tanpa error, dan metriknya hilang diam-diam. Jam perangkat yang meleset beberapa menit sudah cukup untuk memicunya. Cara paling aman: **kosongkan `openedAt`** dan biarkan server memakai waktunya sendiri saat request tiba. Isi hanya kalau kamu punya stempel waktu tepercaya dari kejadian ketukan itu sendiri.

### 3.7 Error yang mungkin diterima

| HTTP | Code | Arti bagi aplikasi |
| --- | --- | --- |
| `400` | `REMINDER_SEND_HOUR_INVALID` | `sendHour` di luar 0–23 |
| `400` | `REMINDER_TIMEZONE_INVALID` | `timezone` bukan nama IANA yang sah |
| `400` | `REMINDER_QUIET_HOURS_INVALID` | Jam tenang tidak sah, atau awal sama dengan akhir |
| `400` | `REMINDER_KIND_INVALID` | `kind` tidak dikenal |
| `409` | `REMINDER_PLAN_REQUIRED` | Belum pernah membuat rencana; sembunyikan penawaran |
| `422` | `REMINDER_QUIET_HOURS_TOO_LONG` | Jam tenang menyisakan kurang dari 4 jam bebas per hari |
| `422` | `REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS` | Jam kirim tidak punya waktu layak dalam 120 menit |
| `422` | `REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` | Mengubah `sendHour` ke non-default di paket Gratis; tampilkan penawaran Pro |
| `422` | `REMINDER_TIER_REQUIRED` | Jenis Pro di paket Gratis; tampilkan penawaran Pro |
| `422` | `REMINDER_DAILY_LIMIT_EXCEEDED` | Jumlah jenis yang dinyalakan melampaui batas paket |
| `422` | `REMINDER_DEVICE_LIMIT_EXCEEDED` | Perangkat aktif sudah mencapai batas |

Semua pesan penolakan menyebut batas beserta angkanya. Pakai `message` dari server bila perlu menampilkan alasannya, jangan menyusun kalimat penolakan sendiri.

---

## 4. Penanganan Notifikasi

### 4.1 Izin notifikasi

**Izin notifikasi sudah diminta saat pengguna memasang aplikasi, jadi tidak ada langkah izin di alur pengingat.** Aplikasi tinggal memakai izin yang sudah ada.

Yang perlu dijaga: **izin sistem bukan pilihan produk.** `BR-REM-1` menuntut pengingat menjadi pilihan pengguna, dan izin dari sistem operasi tidak dihitung sebagai pilihan itu. Karena itu:

- Punya izin tidak boleh membuat pengingat menyala. Hanya `PATCH /reminders` dengan `{"kinds": {"daily": true}}` yang boleh melakukannya, dan itu selalu berasal dari ketukan pengguna.
- Server sudah menegakkan ini: tidak ada jalur lain yang membuat baris pengingat. Jadi tidak ada yang perlu dijaga khusus di aplikasi selain tidak memanggil `PATCH` atas kemauan sendiri.

Urutan yang dianjurkan saat pengguna menyalakan pengingat:

1. Pengguna menekan tombol "Nyalakan pengingat" pada layar pengaturan.
2. Ambil token FCM dan panggil `POST /reminders/devices` bila tokennya berubah.
3. Panggil `PATCH /reminders` dengan `{"kinds": {"daily": true}}`.

Bila pengguna menolak izin notifikasi pada level sistem saat pemasangan, tombol "Nyalakan pengingat" tetap ada, tetapi arahkan ke pengaturan notifikasi sistem alih-alih memanggil `PATCH`. Menyalakan pengingat yang tidak mungkin tiba adalah janji yang tidak bisa ditepati.

### 4.2 Token FCM

Daftarkan token begitu didapat — saat login dan setiap kali berubah. Ini **independen dari pilihan pengingat**: mendaftarkan token tidak menyalakan pengingat apa pun, karena tidak ada yang dikirim sampai ada jenis yang aktif. Mendaftarkannya lebih awal justru membuat langkah "nyalakan pengingat" tinggal satu panggilan.

```dart
FirebaseMessaging.instance.onTokenRefresh.listen((token) async {
  await api.registerDevice(token: token, platform: platformName);
});
```

Dan saat keluar dari akun:

```dart
await api.unregisterDevice(token: await FirebaseMessaging.instance.getToken());
```

Langkah terakhir itu penting: token menandai satu pemasangan aplikasi, jadi bila tidak dicabut, perangkat akan terus menerima pengingat pengguna sebelumnya.

### 4.3 Saat notifikasi diketuk

```dart
FirebaseMessaging.onMessageOpenedApp.listen((message) {
  final logId = message.data['reminderLogId'];
  if (logId != null) {
    api.recordReminderOpened(logId); // tembak dan lupakan, selalu 204
  }
  // lalu arahkan ke layar baca / jadwal hari ini
});
```

`reminderLogId` juga tersedia saat aplikasi diluncurkan dari notifikasi yang belum dibuka, lewat `FirebaseMessaging.instance.getInitialMessage()`.

### 4.4 Tombol matikan di notifikasi

Tambahkan aksi "Matikan pengingat" pada notifikasi Android. Aksinya memanggil `POST /reminders/disable` dengan `kind` dari `data.kind`. Karena endpointnya idempoten, tombolnya aman ditekan dua kali.

---

## 5. UI: Layar Pengaturan Pengingat

### 5.1 Kapan penawaran muncul

Gunakan `offerAvailable`. Selama `false`, jangan tampilkan penawaran pengingat sama sekali — bukan ditampilkan tapi dinonaktifkan. `BR-REM-1` menuntut penawaran muncul setelah rencana pertama dibuat.

### 5.2 Komponen minimum

- **Sakelar utama pengingat harian.** Memanggil `PATCH` dengan `{"kinds": {"daily": true|false}}`.
- **Pemilih jam kirim.** Tampilkan `sendHour` (jam yang berlaku) sebagai nilai terpilih. Di paket Gratis, nonaktifkan pemilih dan arahkan ke penawaran Pro — mengubahnya ke non-default ditolak `422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` (§2.2). Bila `storedIsCustom && !sendHourIsCustom`, tampilkan catatan bahwa pilihan lama masih tersimpan. Bila server menolak dengan `REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS`, `message`-nya sudah menyebut jam pilihan, jendela jam tenang, batas pergeseran, dan dua waktu terdekat yang layak (§3.2). Tawarkan dua waktu itu sebagai pilihan, jangan hanya menampilkan pesannya.
- **Jam tenang.** Sakelar, jam mulai, jam selesai. Kirim dalam menit dari tengah malam, atau konversi dari pemilih jam di sisi aplikasi.
- **Daftar jenis Pro.** Tampilkan `weekend` dan `behind` dengan penanda Pro bila `availableInTier` false. Setiap jenis punya sakelar sendiri (`BR-REM-3`) — tidak ada "nyalakan semua".

### 5.3 Menampilkan pergeseran jam

Bila `shifted` true, jangan tampilkan `sendHour` sebagai jam pengiriman. Tampilkan `effectiveSendTime` sebagai jam yang akan dialami, dan sebutkan asalnya:

> Pengingat dikirim sekitar 21:59, disesuaikan dari jam 23:00 agar tidak masuk jam tenang.

Menampilkan jam yang tidak akan pernah dialami pengguna adalah cara paling mudah membuat fitur ini terasa rusak.

### 5.3.1 Menampilkan pilihan yang tersimpan (mantan Pro)

Bila `storedIsCustom && !sendHourIsCustom`, pengguna pernah Pro dan memilih jam custom, lalu turun ke Free. Jangan diamkan selisihnya — sebut bahwa pilihannya masih ada:

> Pengingatmu sementara dikirim pada jam 20:00. Pilihan jam 23:00-mu tetap tersimpan dan akan aktif lagi bila kamu berlangganan Pro.

Aturan yang perlu dijaga:

- **Nilai terpilih di pemilih = `sendHour`**, bukan `storedSendHour`. Pemilih harus mencerminkan apa yang benar-benar berlaku.
- **Jangan tampilkan `storedSendHour` sebagai jam pengiriman.** Ia hanya menjelaskan pilihan yang disimpan, bukan jadwal.
- **Jangan menyamakan sendiri `storedSendHour` dengan `sendHour`.** Server yang menentukan default; aplikasi tidak perlu mengetahui angkanya.

### 5.4 Menampilkan jadwal berikutnya

`nextSendAt` per jenis adalah field paling berguna pada layar ini. Bila `null` sementara `isActive` true, artinya tidak ada rencana aktif:

> Tidak ada rencana berjalan. Pengingat akan berjalan lagi saat kamu memulai rencana baru.

### 5.5 Yang tidak perlu dibangun

- **Tidak ada layar riwayat pengingat.** Server sengaja tidak menyediakannya: permukaan seperti itu akan membeberkan jumlah pengingat yang terlewat, dan `BR-REM-5` melarang bahasa yang menyalahkan. Jangan membuat hitungannya sendiri dari data lokal.
- **Tidak ada pengingat yang berdiri sendiri di luar rencana.** Ini di luar cakupan (`docs/core/backend-roadmap.md` §8).
- **Tidak ada pilihan nada pengingat.** Ditunda ke fase langganan.

---

## 6. Interaksi dengan Mode Jeda

Sudah ditangani server; aplikasi hanya perlu tahu apa yang diharapkan pengguna.

| Keadaan | Yang terjadi |
| --- | --- |
| Rencana dijeda | Pengingat tidak dikirim sama sekali. Sakelar tetap menyala. |
| Jeda berakhir (sendiri atau di-resume) | Tepat satu pesan `resume` dikirim, menggantikan pengingat harian hari itu. |
| Jeda berakhir lebih dari 72 jam lalu | Tidak ada pesan `resume`. Pesan "selamat kembali" yang tiba berhari-hari kemudian lebih buruk daripada diam. |
| Rencana selesai atau dibatalkan | Pengingat berhenti, sakelar tetap menyala. Memulai rencana baru menghidupkannya kembali. |

Baris terakhir berarti aplikasi **tidak perlu** mematikan pengingat saat rencana selesai, dan **tidak boleh** menampilkan sakelarnya sebagai padam. Yang berhenti adalah pengirimannya, bukan pilihannya.

---

## 7. Urutan Pengerjaan yang Dianjurkan

1. Model data + `GET /reminders` + layar baca saja. Belum ada penulisan.
2. Pendaftaran token FCM + `POST /reminders/devices`. Bisa dikerjakan lebih dulu, sebelum layar pengaturan ada.
3. `PATCH /reminders` untuk sakelar dan jam kirim, termasuk penanganan penolakan jam tenang.
4. Penanganan payload push: ketukan mencatat `opened` dan mengarahkan ke layar baca.
5. Aksi matikan di notifikasi.
6. Jam tenang.
7. Daftar jenis Pro dengan penanda paket.
8. Penanganan jam tersimpan (`storedSendHour`) untuk mantan Pro: catatan "pilihanmu tersimpan", dan penguncian pemilih jam di paket Gratis (§2.2, §5.2, §5.3.1).

Langkah 1–3 sudah menghasilkan fitur yang berguna. Langkah 4 yang membuat metrik `BR-REM-11` terisi, jadi jangan ditunda terlalu lama setelah pengiriman berjalan. Langkah 8 bisa menyusul; ia hanya terasa saat ada pengguna yang downgrade dari Pro, tetapi jangan dihilangkan — tanpa itu, mantan Pro akan melihat pemilih jam yang menolak pilihannya sendiri.

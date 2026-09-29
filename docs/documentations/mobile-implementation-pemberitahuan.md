# Mobile Implementation Guide: Pusat Pemberitahuan (Notification Center)

**Rujukan:** `docs/core/api-contract.md` §5 (kontrak endpoint), `docs/features/post-mvp-technical-requirements.md` §4 (keputusan teknis), `docs/core/prd-next-phase.md` §12 (aturan bisnis `BR-NOTIF-1` … `BR-NOTIF-12`).

Dokumen ini memandu implementasi Pusat Pemberitahuan di aplikasi Qurafy (Flutter): dari mengganti data contoh yang sekarang ada, menyambung ke API, sampai menangani semua keadaan tepi.

**Prasyarat backend:** migration `0018`, endpoint `/api/v1/notifications`, dan job pengirim pemberitahuan harus sudah berjalan. Halaman ini tidak dapat dikerjakan lebih dulu.

---

## 1. Keadaan Sekarang dan Apa yang Harus Berubah

Halaman `Pemberitahuan` sudah ada dan sudah dirutekan, tetapi **isinya palsu**. `lib/features/notification/presentation/pages/notification_page.dart:28-64` menulis empat item literal di `initState()`, dan tidak ada satu pun panggilan jaringan di seluruh folder itu.

Yang harus berubah:

| Sekarang | Menjadi |
| --- | --- |
| Empat item contoh di `initState` | Daftar dari `GET /api/v1/notifications` |
| Status dibaca di memori, hilang saat keluar halaman | Status dibaca dari server lewat `PATCH /api/v1/notifications/:id` |
| Filter: Semua, Rencana Khatam, Waktu Sholat, Hikmah | Filter: Semua, Rencana Khatam, Pencapaian, Hikmah |
| Tidak ada lapisan data | `data/` dan `domain/` lengkap, mengikuti bentuk `lib/features/reminders/` |
| Tidak ada lencana lonceng | Lencana dari `GET /api/v1/notifications/unread-count` |

**Kategori `prayer` (Waktu Sholat) dibuang seluruhnya.** Tidak ada backend yang mengirimnya, dan menampilkannya berarti menjanjikan notifikasi yang tidak pernah datang (`BR-NOTIF-1`).

---

## 2. Perubahan Model Data (Dart)

### 2.1 `NotificationCategory`

`lib/features/notification/domain/entities/notification_item.dart:3` sekarang berbunyi:

```dart
enum NotificationCategory { khatam, prayer, milestone, wisdom }
```

Menjadi, mengikuti idiom `wireValue` + `tryParse` yang sudah dipakai `ReminderKind` (`lib/features/reminders/domain/entities/reminder_kind.dart:7-42`):

```dart
enum NotificationCategory {
  reminder('reminder'),
  pencapaian('pencapaian'),
  hikmah('hikmah');

  const NotificationCategory(this.wireValue);

  final String wireValue;

  static const List<NotificationCategory> filterable = [
    reminder,
    pencapaian,
    hikmah,
  ];

  static NotificationCategory? tryParse(String? value) {
    // ...
  }
}
```

Nama wire-nya sengaja `pencapaian` dan `hikmah`, bukan `milestone` dan `wisdom`. Server yang menentukan kosakata ini, dan menamainya ulang di aplikasi akan membuat dua bahasa untuk satu hal.

### 2.2 `NotificationItem`

Tambahkan `kind` dan `payload`, dan ubah `id` agar berasal dari server:

```dart
class NotificationItem extends Equatable {
  final String id;
  final NotificationCategory category;
  final String kind;
  final String title;
  final String body;
  final Map<String, dynamic> payload;
  final bool isRead;
  final DateTime createdAt;
  final DateTime? readAt;
  // ...
}
```

Dua hal yang berubah sifatnya:

- **`targetRoute` hilang.** Tujuan navigasi sekarang diturunkan dari `payload`, bukan disimpan sebagai string rute. Alasannya ada di §4.3.
- **`createdAt` berasal dari server**, bukan `DateTime.now()` yang dikurangi durasi seperti pada data contoh. Selisih waktu yang ditampilkan (`25 mnt lalu`) akan benar untuk perangkat yang jamnya melenceng.

Model `NotificationItemModel extends NotificationItem` tinggal di `data/models/`, dengan `fromJson`, meniru `ReminderSettingsModel` (`lib/features/reminders/data/models/reminder_settings_model.dart:8`).

### 2.3 `NotificationPageResult`

Model untuk respons terpaginasikan, meniru `SavedVersesPagination` (`lib/features/saved_verses/domain/entities/saved_verses_pagination.dart:5`):

```dart
class NotificationPageResult extends Equatable {
  final List<NotificationItem> items;
  final int page;
  final int limit;
  final int totalItems;
  final int totalPages;
  final bool hasNextPage;
  // ...
}
```

### 2.4 `NotificationUnreadCount`

```dart
class NotificationUnreadCount extends Equatable {
  final int total;
  final Map<NotificationCategory, int> byCategory;
  // ...
}
```

`byCategory` dibutuhkan karena layar menampilkan tiga tab dengan lencana masing-masing, bukan hanya satu angka.

---

## 3. Integrasi API

### 3.1 Endpoint di `ApiEndpoints`

`lib/core/constants/api_endpoints.dart` sekarang berhenti di bagian analytics (baris 66). Tambahkan:

```dart
// Notifications
static const String notifications = '/api/v1/notifications';
static const String notificationsUnreadCount = '/api/v1/notifications/unread-count';
static const String notificationsReadAll = '/api/v1/notifications/read-all';
static const String notificationPreferences = '/api/v1/notifications/preferences';
static String notification(String id) => '/api/v1/notifications/$id';
```

### 3.2 `GET /api/v1/notifications`

Query parameter: `page`, `limit` (bawaan 10, maksimum 50), `category` (opsional), `unreadOnly` (opsional).

Datasource memakai `DioClient.get` dengan `queryParameters`, meniru `saved_verses_remote_data_source.dart:47-65`:

```dart
final queryParams = <String, dynamic>{'page': page, 'limit': limit};
if (category != null) queryParams['category'] = category.wireValue;
if (unreadOnly) queryParams['unreadOnly'] = true;

final response = await _dioClient.get(
  ApiEndpoints.notifications,
  queryParameters: queryParams,
);
return NotificationPageResultModel.fromJson(response.data as Map<String, dynamic>);
```

Perhatikan bahwa respons terpaginasikan memuat `pagination` **di samping** `data`, bukan di dalamnya. Itu berbeda dari endpoint non-paginated, dan `httpresponse.Paginated` di server sudah menanganinya.

### 3.3 `PATCH /api/v1/notifications/:id`

Body `{"isRead": true}`. Server menjawab `204` **tanpa syarat**, termasuk untuk id yang tidak dikenal. Jangan menambahkan penanganan galat "tidak ditemukan" — tidak akan pernah datang, dan `BR-NOTIF-12` menjamin id yang tidak ada bukan kasus istimewa.

### 3.4 `POST /api/v1/notifications/read-all`

Body boleh kosong. Responsnya memuat `updatedCount` dan `unreadCount`, sehingga lencana dapat diperbarui dari respons yang sama tanpa permintaan lanjutan.

`updatedCount` bernilai `0` pada pemanggilan kedua. Itu benar dan bukan kegagalan — endpoint ini idempoten, dan angka `0` adalah cara jujur melaporkannya.

### 3.5 `GET /api/v1/notifications/unread-count`

Dipanggil saat aplikasi dibuka dan saat kembali ke depan, **sebelum** pengguna membuka layar pemberitahuan. Inilah sumber lencana pada ikon lonceng di `dashboard_header.dart:107`.

Jangan menurunkan lencana dari daftar yang sudah dimuat: halaman pertama hanya memuat 10 baris, sehingga angkanya akan salah begitu ada lebih dari 10 yang belum dibaca.

### 3.6 `GET` dan `PATCH /api/v1/notifications/preferences`

Sakelar mutiara ayat dan pencapaian. Semua field opsional pada `PATCH`.

Bentuk responsnya memuat `hikmahEnabled`, `hikmahSendHour`, `hikmahEffectiveSendTime`, `pencapaianEnabled`, dan `quietHours`. Perhatikan:

- **`hikmahEnabled` berdefault `true`.** Mutiara ayat menyala sendiri sejak pemasangan, berbeda dari pengingat (`BR-NOTIF-10`). Layar pengaturan harus menampilkan keadaan sebenarnya, bukan mengasumsikan mati.
- **`hikmahEffectiveSendTime` dapat berbeda dari `hikmahSendHour`.** Jam tenang dapat menggesernya, persis seperti `effectiveSendTime` pada pengingat. Tampilkan `hikmahEffectiveSendTime` sebagai jam yang akan dialami pengguna, dan jelaskan pergeserannya bila berbeda — pola yang sudah ada di `reminder_shift_notice.dart`.
- **`quietHours` berasal dari pengaturan pengingat yang sama.** Layar ini tidak boleh menawarkan pengubahan jam tenang; ia hanya menampilkannya.

### 3.7 Error yang mungkin diterima

| HTTP | Code | Penanganan di aplikasi |
| --- | --- | --- |
| `400` | `NOTIFICATION_CATEGORY_INVALID` | Bug aplikasi, bukan masukan pengguna. Kirim kategori hanya dari `NotificationCategory.wireValue`. |
| `400` | `NOTIFICATION_SEND_HOUR_INVALID` | Batasi pemilih jam ke 0–23. |
| `422` | `NOTIFICATION_SEND_HOUR_CONFLICTS_QUIET_HOURS` | Tampilkan sebagai lembar pilihan, seperti `send_hour_conflict_sheet.dart`. Pesannya sudah memuat dua jam terdekat yang akan diterima — tawarkan keduanya, jangan menyusun ulang kalimatnya. |

Tidak ada `404` untuk pemberitahuan, dan itu disengaja. Jangan menulis penanganannya.

---

## 4. Penanganan Notifikasi

### 4.1 Push mutiara ayat dan pencapaian

Payload-nya di `docs/core/api-contract.md` §5.7. Bentuk `data`-nya:

```json
{
  "category": "hikmah",
  "kind": "daily_verse",
  "notificationId": "a74e1b30-1234-5678-90ab-cdef12345678",
  "verseKey": "3:133"
}
```

`ReminderPushPayload` di `lib/features/reminders/domain/entities/reminder_push_payload.dart` sekarang hanya mengenal `kind` dan `reminderLogId`. Ia perlu diperluas — atau dilengkapi payload kedua — agar mengenal `category`, `notificationId`, dan `verseKey`.

Perhatikan bahwa **pengingat dan pemberitahuan sistem memakai dua pengenal berbeda**: pengingat memakai `reminderLogId` (dilaporkan lewat `POST /reminders/:id/opened`), pemberitahuan sistem memakai `notificationId` (dilaporkan lewat `PATCH /notifications/:id`). Keduanya jalur terpisah dan tidak boleh tertukar.

### 4.2 Menandai terbaca saat notifikasi diketuk

Ketika pemberitahuan sistem diketuk, panggil `PATCH /api/v1/notifications/:id` dengan `isRead: true`, lalu navigasikan sesuai `payload`.

`PushNotificationService.onNotificationOpened` (`lib/core/services/push_notification_service.dart:70-72`) sekarang memetakan ke `ReminderPushPayload`. Ia memerlukan cara untuk membedakan kedua jenis, dan pembedanya adalah ada tidaknya `category` pada `data`.

### 4.3 Tautan dalam dari `payload`, bukan dari rute

Data contoh menyimpan `targetRoute` sebagai string rute langsung (`AppRouter.planPath`). Itu harus berhenti: rute adalah urusan aplikasi, sedangkan `payload` adalah kontrak server.

Turunkan tujuan navigasi dari `payload`:

| `category` | `payload` | Tujuan |
| --- | --- | --- |
| `reminder` | — | Layar rencana aktif |
| `pencapaian` | `planId` | Layar rencana, atau arsip bila rencananya sudah selesai |
| `hikmah` | `verseKey` | Pembaca Al-Qur'an, pada ayat itu |

Manfaat sampingannya: logika navigasi untuk daftar dan untuk ketukan notifikasi menjadi kode yang sama, sehingga keduanya tidak dapat menyimpang.

### 4.4 Tombol "matikan" pada notifikasi mutiara ayat

Mengikuti pola tombol "Matikan pengingat" yang sudah ada (`reminder_notification_presenter.dart:93-135`), tambahkan aksi yang memanggil `PATCH /api/v1/notifications/preferences` dengan `{"hikmahEnabled": false}`.

`category` pada payload itulah yang membuat aksi ini bekerja tanpa membaca keadaan lebih dulu. Ini syarat wajib `BR-NOTIF-10`, bukan pelengkap: push harian ke semua pengguna tanpa pembisuan di tempat adalah cara paling mungkin fitur ini menghasilkan uninstalasi permanen.

### 4.5 Pesan yang tiba saat aplikasi di depan

`ReminderPushBloc._onForegroundMessage` (`reminder_push_bloc.dart:163`) merender notifikasi sendiri agar tombol aksi dapat dipasang. Pemberitahuan sistem memerlukan perlakuan yang sama, dan teksnya dipakai apa adanya dari server — jangan menyusun ulang kalimatnya di aplikasi, karena bahasa yang mengundang dijaga di satu tempat (`BR-NOTIF-3`).

### 4.6 Handler latar belakang belum ada

Saat ini **tidak ada** `FirebaseMessaging.onBackgroundMessage` yang terdaftar di mana pun. Akibatnya, pesan yang tiba saat aplikasi mati hanya tertangani oleh sistem operasi, dan aplikasi tidak pernah mengetahuinya sampai dibuka.

Untuk pusat pemberitahuan, ini tidak masalah: barisnya sudah dibuat server, jadi daftarnya tetap lengkap saat aplikasi dibuka. Yang perlu dipastikan adalah **lencana dan daftar di-refresh saat aplikasi kembali ke depan**, bukan hanya saat pertama dibuka. Gunakan `AppLifecycleState.resumed`.

---

## 5. UI: Layar Pemberitahuan

### 5.1 Struktur yang harus dibangun

Folder `lib/features/notification/` sekarang hanya berisi tiga berkas. Lengkapi mengikuti bentuk `lib/features/reminders/`:

```
lib/features/notification/
├── data/
│   ├── datasources/notification_remote_data_source.dart
│   ├── models/{notification_item_model,notification_page_result_model,
│   │           notification_unread_count_model}.dart
│   ├── models/requests/{update_notification_request_model,
│   │                     update_notification_preferences_request_model}.dart
│   └── repositories/notification_repository_impl.dart
├── domain/
│   ├── entities/{notification_item,notification_category,
│   │             notification_page_result,notification_unread_count,
│   │             notification_preferences}.dart
│   ├── repositories/notification_repository.dart
│   └── usecases/{get_notifications,mark_notification_read,mark_all_read,
│                 get_unread_count,get_notification_preferences,
│                 update_notification_preferences}_use_case.dart
└── presentation/
    ├── bloc/{notification_list_bloc,notification_badge_bloc}.{dart,event,state}
    ├── pages/notification_page.dart
    └── widgets/notification_item_card.dart
```

Anotasi DI mengikuti yang sudah ada: `@injectable` pada usecase dan bloc, `@LazySingleton(as: ...)` pada datasource dan repository impl. Jalankan `build_runner` setelahnya.

### 5.2 Filter

Empat chip, mengikuti `_buildFilterChip` yang sudah ada di halaman itu:

- **Semua** — tanpa parameter `category`
- **Rencana Khatam** — `category=reminder`
- **Pencapaian** — `category=pencapaian`
- **Hikmah** — `category=hikmah`

Chip "Waktu Sholat" dihapus.

Kirim `category` ke server, jangan menyaring di sisi aplikasi. Menyaring lokal hanya benar untuk halaman yang sudah dimuat, sehingga tab akan menampilkan hasil yang salah begitu isinya melebihi satu halaman.

### 5.3 Paginasi

Ikuti pola `bookmarks_page.dart`:

- `ScrollController` dengan pendengar yang memicu muat-tambah pada 200 piksel dari dasar.
- State `Loaded` membawa `currentPage`, `hasNextPage`, dan `isLoadingMore`.
- Kegagalan muat-tambah **ditelan** — cukup matikan `isLoadingMore` — karena mengganggu daftar yang sudah tampil demi satu halaman tambahan adalah pertukaran yang buruk.
- `RefreshIndicator` memuat ulang dari halaman pertama.

### 5.4 Lencana dan "Tandai Dibaca"

- Lencana pada ikon lonceng berasal dari `GET /notifications/unread-count`, disegarkan saat aplikasi kembali ke depan dan setelah setiap perubahan status dibaca.
- Tombol "Tandai Dibaca" di app bar memanggil `POST /notifications/read-all`, lalu menyetel lencana dari `unreadCount` pada responsnya.
- Setelah menandai satu item terbaca, kurangi lencana secara optimistis lalu rekonsiliasi bila permintaannya gagal. Menunggu satu putaran jaringan sebelum kartu berubah akan terasa lambat pada aksi yang sesederhana ini.

### 5.5 Layar kosong, memuat, dan galat

Halaman ini sekarang hanya punya keadaan kosong (`notification_page.dart:185-226`). Tambahkan:

- **Memuat** — `QfShimmer` dengan kerangka kartu, seperti `bookmarks_page.dart:120-164`.
- **Galat** — ikon, pesan, dan tombol "Coba Lagi".
- **Kosong** — pertahankan yang sudah ada, tetapi perbaiki teksnya. Kalimat sekarang menyebut "waktu ibadah", yang mengacu pada kategori Waktu Sholat yang sudah dibuang.

### 5.6 Yang tidak perlu dibangun

- **Layar riwayat terpisah per kategori.** Tiga chip sudah cukup.
- **Penghapusan pemberitahuan oleh pengguna.** Server memangkasnya sendiri setelah 90 hari, dan menambahkannya berarti menambah satu keadaan yang harus dijaga di dua sisi.
- **Papan pencapaian atau deretan lencana.** `BR-NOTIF-11` melarang perbandingan dan angka yang memeringkat, dan halaman terpisah untuk pencapaian akan mengundang keduanya.
- **Penghitung "berapa yang terlewat".** Dilarang `BR-NOTIF-3`.

---

## 6. Interaksi dengan Fitur Lain

### 6.1 Pengingat harian

Riwayat pengingat muncul pada kategori `reminder`, dan barisnya berasal dari pengingat yang benar-benar terkirim. Pengingat yang dilewati karena jam tenang, batas paket, atau sudah dibaca **tidak pernah muncul** — pengguna tidak perlu tahu tentang pengingat yang tidak jadi dikirim.

Perhatikan bahwa status "sudah dibaca" pada daftar **berbeda** dari `opened_at` yang dilaporkan ke `POST /reminders/:id/opened`. Yang pertama berarti pengguna melihatnya di daftar; yang kedua adalah pengukuran kegunaan dengan jendela 24 jam. Keduanya memang boleh berbeda, dan pengingat berumur lebih dari sehari tetap dapat ditandai terbaca di daftar.

### 6.2 Mode Jeda

Jeda **tidak** membungkam mutiara ayat maupun pencapaian. Keduanya bukan dorongan tugas: mutiara ayat adalah isi, dan pencapaian tentang sesuatu yang sudah dikerjakan. Jangan menyembunyikan kategori ini saat rencana sedang dijeda.

### 6.3 Jam tenang

Jam tenang berlaku untuk semua push. Akibatnya, pencapaian yang jatuh di dalam jam tenang tiba **setelah** jendelanya berakhir, tetapi barisnya sudah ada di daftar sejak awal. Jangan menampilkan apa pun yang menyiratkan keterlambatan — bagi pengguna, tidak ada yang terlambat.

### 6.4 Sakelar di layar Pengaturan

Sakelar mutiara ayat dan pencapaian sebaiknya muncul di layar pengaturan pemberitahuan yang dapat dicapai dari `reminderSettingsPath` (`lib/features/reminders/presentation/pages/reminder_settings_page.dart`), karena pengguna mencari keduanya di tempat yang sama: pengaturan tentang notifikasi.

Tampilkan juga jam tenang yang berlaku di sana sebagai informasi, tanpa kendali pengubahan, karena ia milik pengaturan pengingat.

---

## 7. Urutan Pengerjaan yang Dianjurkan

Fase backend harus selesai lebih dulu; halaman ini tidak berarti apa-apa tanpa endpoint-nya.

```
1.  Ganti enum NotificationCategory; buang prayer; perbaiki model NotificationItem
2.  ApiEndpoints + datasource + repository + model respons
3.  Usecase daftar; bloc daftar; paginasi
4.  Halaman: hapus mock, sambungkan ke bloc, perbaiki chip filter
5.  Tandai satu terbaca; tandai semua terbaca
6.  Lencana lonceng dari unread-count; segarkan saat aplikasi kembali ke depan
7.  Layar pengaturan: sakelar mutiara ayat dan pencapaian, jam kirim, tampilan jam tenang
8.  Payload push: category, notificationId, verseKey; penandaan terbaca saat diketuk
9.  Tombol "matikan" pada notifikasi mutiara ayat
10. Navigasi dari payload, menggantikan targetRoute
11. Keadaan memuat, galat, dan kosong
```

Tiga hal yang paling mudah terlewat, dan paling mahal bila terlewat:

1. **`hikmahEnabled` berdefault `true`.** Layar pengaturan yang mengasumsikan mati akan menampilkan keadaan yang salah kepada setiap pengguna baru.
2. **Lencana tidak boleh diturunkan dari daftar yang sudah dimuat.** Ia harus datang dari `unread-count`.
3. **Pengingat dan pemberitahuan sistem memakai pengenal yang berbeda.** Menukar `reminderLogId` dengan `notificationId` akan menghasilkan pelaporan yang tampak berhasil padahal tidak mencatat apa pun — server menjawab `204` untuk keduanya.

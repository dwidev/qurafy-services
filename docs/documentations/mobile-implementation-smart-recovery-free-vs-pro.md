# Mobile Implementation Guide: Smart Recovery (Gratis untuk Semua Paket)

Dokumen ini memandu implementasi **Smart Recovery** di aplikasi Qurafy (Flutter). Melengkapi `docs/documentations/mobile-implementation-smart-recovery.md` (alur dasar missed schedule & lock) dengan dua hal yang belum ada di dokumen lama: field `operation` yang wajib, dan kenyataan bahwa **Smart Recovery kini gratis tanpa kuota untuk semua paket**.

> **Perubahan kebijakan terbaru:** Smart Recovery **tidak lagi dibatasi kuota** untuk paket Gratis. Sebelumnya Free dibatasi 1x per rolling 7 hari; pembatasan itu **dicabut** karena pemulihan jadwal tertinggal adalah hak ibadah (`MR-1`…`MR-10`) dan karena `target_change` memakai mesin jadwal yang sama, sehingga kuota recovery tidak bermakna. Lihat `docs/core/smart-recovery-pause-free-tier-policy.md`.

Rujukan kontrak: `docs/core/api-contract.md` §3.6. Rujukan aturan bisnis: `docs/core/subscription-feature-spec.md` §2, §3.1, §10.2.

Backend sudah selesai dan teruji (`internal/khatam/usecase/regenerate.go`). Yang dibutuhkan dari sisi mobile: kirim `operation` yang benar dan tangani alur recovery dengan tenang.

---

## 1. Konsep Utama

Smart Recovery adalah **satu endpoint, dua operasi**. Keduanya memakai mesin jadwal yang sama, dan **keduanya gratis tanpa kuota untuk semua paket**. Yang membedakan hanya semantik niat pengguna.

| Aspek | Paket Gratis | Paket Pro |
| --- | --- | --- |
| Kuota Smart Recovery | **Tanpa kuota** | **Tanpa kuota** |
| Penolakan karena kuota | Tidak ada | Tidak ada |
| Counter `smartRecoveryCount` | Naik (telemetri) | Naik (telemetri) |
| `target_change` (ubah target biasa) | Bebas | Bebas |
| Penegakan kuota recovery | **Tidak ada** | **Tidak ada** |

Poin penting untuk mobile:

1. **`operation` wajib.** Request tanpa `operation` ditolak `400 INVALID_REQUEST`. Ini penyebab umum kegagalan di mobile yang masih memakai payload lama.
2. **Tidak ada error kuota.** Kode `SMART_RECOVERY_LIMIT_EXCEEDED` sudah dihapus dari backend. Jangan menulis logika client untuk menanganinya.
3. **Jeda tetap Pro-unggul.** Yang masih membedakan paket bukan recovery, melainkan **jeda**: Gratis dibatasi 5 hari/jeda, 2x/plan, total 10 hari; Pro unmetered. Angka ini dibaca dari `limits` di `GET /me/entitlements`, bukan konstanta klien. Lihat `mobile-implementation-mode-jeda.md`.

### User flow

```
[Plan Detail / Dashboard: hasMissedSchedule == true]
        │
        ▼
[Bottom sheet Smart Recovery]
  - tampilkan sisa ayat & posisi aktual terakhir
  - pilih targetDate (Opsi A undur tanggal / Opsi B target tetap)
        │
        ▼
POST /plans/:id/regenerate  { targetDate, operation: "smart_recovery" }
        │
        ▼ (200; tidak ada penolakan kuota)
[Refresh: hasMissedSchedule -> false, isLocked -> false]
  snackbar "Jadwal berhasil disesuaikan!"
```

---

## 2. Integrasi API

### 2.1 Melakukan Smart Recovery

```http
POST /api/v1/tracker/khatam/plans/{planId}/regenerate
Content-Type: application/json
```

```json
{
  "targetDate": "2026-10-15",
  "operation": "smart_recovery"
}
```

- `targetDate`: format **`YYYY-MM-DD` saja**. Jangan kirim ISO8601 dengan jam (`2026-10-15T00:00:00Z`) — server menolaknya sebagai format salah (`400 INVALID_REQUEST`).
- `operation`: **wajib**. Nilai sah: `"smart_recovery"` atau `"target_change"`.
  - `"smart_recovery"`: dipakai saat membuka gembok karena jadwal terlewat.
  - `"target_change"`: dipakai saat pengguna mengubah target tanggal sebagai keputusan biasa (bukan karena missed).

> Dokumen lama (`mobile-implementation-smart-recovery.md` §3.2) menampilkan payload **tanpa** `operation`. Itu sudah tidak berlaku — payload tanpa `operation` selalu ditolak `400`. Selalu sertakan `operation`.

### 2.2 Kapan mengirim `smart_recovery` vs `target_change`

| Konteks di UI | `operation` |
| --- | --- |
| Tombol "Atur Ulang Jadwal" pada banner/modal missed schedule | `smart_recovery` |
| Menyetujui dialog "Jadwal Terlewat Ditemukan" (tombol baca terkunci) | `smart_recovery` |
| Edit target tanggal dari Plan Detail (tanpa missed) | `target_change` |

Keduanya kini setara secara kemampuan. Pilih berdasarkan **niat pengguna**, bukan untuk menghindari kuota (tidak ada kuota untuk dihindari).

### 2.3 Response `200 OK`

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "targetDate": "2026-10-15T00:00:00Z",
      "lastRegeneratedAt": "2026-09-15T09:12:00Z",
      "smartRecoveryCount": 2,
      "lastSmartRecoveryAt": "2026-09-15T09:12:00Z"
    },
    "schedules": []
  }
}
```

`smartRecoveryCount` dan `lastSmartRecoveryAt` adalah **telemetri**. Jangan dipakai untuk menghitung sisa kuota (tidak ada kuota) maupun untuk memutuskan boleh/tidaknya recovery.

Setelah sukses, minimum yang harus disegarkan: `GET /plans/active` (atau `/overview`), daftar `schedules`, dan `today`.

### 2.4 Error yang mungkin diterima

| HTTP | Code | Arti untuk UI |
| --- | --- | --- |
| `400` | `INVALID_REQUEST` | Body bukan JSON valid, `targetDate` bukan `YYYY-MM-DD`, atau `operation` hilang/tidak dikenal. Periksa payload — ini bug klien, bukan kondisi pengguna. |
| `404` | `KHATAM_PLAN_NOT_FOUND` | Plan tidak ada atau bukan milik user. |

Tidak ada `422` untuk Smart Recovery lagi.

---

## 3. Lapisan Data di Mobile

```dart
enum RegenerateOperation {
  smartRecovery('smart_recovery'),
  targetChange('target_change');

  const RegenerateOperation(this.wire);
  final String wire;
}

class RegenerateResult {
  final KhatamPlan plan;
  final List<PlanSchedule> schedules;

  RegenerateResult({required this.plan, required this.schedules});
}

abstract class KhatamRepository {
  Future<RegenerateResult> regenerate({
    required String planId,
    required DateTime targetDate,
    required RegenerateOperation operation,
  });
}
```

Implementasi Dio:

```dart
@override
Future<RegenerateResult> regenerate({
  required String planId,
  required DateTime targetDate,
  required RegenerateOperation operation,
}) async {
  final response = await _dio.post(
    '/api/v1/tracker/khatam/plans/$planId/regenerate',
    data: {
      'targetDate': _dateOnly(targetDate), // YYYY-MM-DD, tanpa jam
      'operation': operation.wire,
    },
  );

  final data = response.data['data'] as Map<String, dynamic>;
  return RegenerateResult(
    plan: KhatamPlan.fromJson(data['plan'] as Map<String, dynamic>),
    schedules: (data['schedules'] as List<dynamic>? ?? const [])
        .map((e) => PlanSchedule.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

String _dateOnly(DateTime value) =>
    '${value.year.toString().padLeft(4, '0')}-'
    '${value.month.toString().padLeft(2, '0')}-'
    '${value.day.toString().padLeft(2, '0')}';
```

---

## 4. UI

### 4.1 Smart Recovery tidak perlu gating paket

Karena recovery gratis untuk semua, bottom sheet recovery **sama** untuk Gratis dan Pro:

- Tidak ada info kuota.
- Tidak ada penanganan error kuota.
- Tidak ada perbedaan alur Free vs Pro.

```dart
Widget buildRecoverySheet() {
  return Column(
    children: [
      // ... info sisa ayat & posisi terakhir
      // ... pilihan targetDate (Opsi A undur tanggal / Opsi B target tetap)
      // ... tombol konfirmasi
    ],
  );
}
```

### 4.2 Momen missed tetap bukan momen jualan

Meski tidak ada lagi penolakan kuota, aturan produk tetap berlaku: **dilarang menawarkan langganan saat pengguna sedang menjalani hari terlewat** (`subscription-feature-spec.md` §10.2). Karena itu, di seluruh alur Smart Recovery:

- **Tidak boleh** ada paywall, banner upgrade, atau ajakan berlangganan.
- Momen yang boleh menawarkan Pro adalah setelah pengguna **berhasil** pulih dan kembali normal (`§10.1`), bukan di tengah alur recovery.

---

## 5. Kasus Tepi

| Kasus | Perilaku yang benar di mobile |
| --- | --- |
| Payload tanpa `operation` | Ditolak `400 INVALID_REQUEST`. Selalu sertakan `operation`. |
| `targetDate` dikirim ISO8601 penuh | Ditolak `400`. Kirim `YYYY-MM-DD` saja. |
| Pengguna recovery berkali-kali | Server selalu menerima; counter naik untuk telemetri. Tidak ada pesan khusus. |
| `lastSmartRecoveryAt` null | Normal (belum pernah recovery). Tidak memengaruhi apa pun. |
| Double-tap tombol konfirmasi | Nonaktifkan tombol selama request berjalan. |

---

## 6. Checklist QA Mobile

- [ ] Request regenerate **selalu** memuat `operation` (`smart_recovery` atau `target_change`).
- [ ] Pembukaan gembok dari kondisi missed mengirim `smart_recovery`.
- [ ] Ubah target biasa (tanpa missed) mengirim `target_change`.
- [ ] `targetDate` terkirim sebagai `YYYY-MM-DD` tanpa komponen jam.
- [ ] Bottom sheet recovery **tidak** menampilkan info kuota apa pun.
- [ ] Tidak ada logika client yang menangani `SMART_RECOVERY_LIMIT_EXCEEDED` (kode ini sudah tidak ada).
- [ ] Pengguna Gratis dapat recovery berulang kali tanpa pesan penolakan.
- [ ] Setelah sukses: snackbar sukses, `hasMissedSchedule -> false`, tombol baca terbuka.
- [ ] Setelah sukses: plan aktif, schedules, dan today disegarkan.
- [ ] Tidak ada paywall/upsell di alur recovery.
- [ ] Tidak ada teks yang menyalahkan pengguna pada seluruh alur.

---

## 7. Di Luar Cakupan Versi Ini

- **Kuota Smart Recovery.** Tidak ada lagi; jangan diimplementasikan.
- **Pembedaan Free vs Pro pada recovery.** Tidak ada; satu alur untuk semua paket.
- **Pembedaan Free vs Pro pada jeda.** Ada dan tetap berlaku — lihat `mobile-implementation-mode-jeda.md` (Free 5 hari/jeda, 2x/plan, total 10 hari).
- **Telemetri Smart Recovery di analytics.** Belum dibahas di dokumen ini.

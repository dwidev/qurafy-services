# Mobile Implementation Guide: Pembelian IAP (Google Play & App Store)

Dokumen ini memandu implementasi pembelian langganan Qurafy Pro di aplikasi (Flutter) memakai penagihan toko. Rujukan kontrak: `docs/core/api-contract.md` §9.1 (§9.1.1 entitlement, §9.1.3 plans, §9.1.4 verify). Rujukan aturan: `docs/core/subscription-feature-spec.md` §5.

Backend sudah selesai dan teruji. Yang dibutuhkan sisi mobile: menampilkan katalog, menjalankan pembelian SDK toko, mengirim bukti ke server, lalu menyegarkan entitlement.

---

## 1. Prinsip Utama

| Prinsip | Konsekuensi untuk mobile |
| --- | --- |
| Server otoritatif | Setelah pembelian SDK sukses, **wajib** panggil `POST /subscriptions/verify`. Jangan mengaktifkan Pro langsung dari status SDK. |
| Harga dari toko | Tampilkan harga dari `ProductDetails` (Play) / `Product` (StoreKit). `GET /subscriptions/plans` hanya memberi fitur, nama, SKU, urutan. |
| Copy fitur dari server | Render daftar fitur dari `featureItems` (`title` + `subtitle`) apa adanya. **Jangan** simpan salinan copy di mobile agar perubahan kata cukup lewat deploy server. |
| SKU dari server | Ambil `productIds` dari katalog; jangan hardcode SKU di mobile. |
| Feature key, bukan tier | Untuk gating UI, baca `features` dari `GET /me/entitlements`, bukan `tier`. |
| Idempoten | Verifikasi boleh diulang (restore, retry). Server menyerap pengulangan; aman memanggil lagi. |

---

## 2. Alur Pembelian

```
[Paywall: muat katalog + harga]
  GET /api/v1/subscriptions/plans        → fitur, SKU, urutan
  Play Billing / StoreKit queryProducts  → harga & judul lokal
        │
        ▼
[User menekan "Langganan"]
  SDK purchase(productId)
        │
   ┌────┴────────────────────────────┐
   │ hasil SDK: purchased / pending  │──pending──▶ [Tunggu; jangan aktifkan Pro]
   └────┬────────────────────────────┘
        │ purchased (dapat purchaseToken / transactionId)
        ▼
POST /api/v1/subscriptions/verify
  { provider, productId, purchaseToken|transactionId }
        │
   ┌────┴──────────────────────────┐
   │ 200 → EntitlementsView        │──▶ [Simpan entitlement baru, tutup paywall]
   │ 422 RECEIPT_INVALID           │──▶ [Tampilkan pesan; jangan aktifkan Pro]
   │ 422 PRODUCT_UNKNOWN           │──▶ [Bug SKU; log + laporkan]
   │ 503 PROVIDER_UNAVAILABLE      │──▶ [Tawarkan coba lagi; entitlement belum berubah]
   └───────────────────────────────┘
        │ setelah 200
        ▼
  SDK acknowledge / finishTransaction  (Play: acknowledge; Apple: finishTransaction)
```

**Penting:** verifikasi server dulu, baru `finishTransaction`. Bila aplikasi menutup transaksi sebelum server mencatat, entitlement tidak akan pernah aktif dan toko menganggap pembelian selesai.

---

## 3. Endpoint yang Dipakai

| Endpoint | Kapan | Catatan |
| --- | --- | --- |
| `GET /api/v1/subscriptions/plans` | Saat membuka paywall | Auth. Kembalikan `plans[]` (`id`, `tier`, `displayName`, `billingPeriod`, `productIds`, `features`, `featureItems`, `sortOrder`, `highlighted`). Render daftar fitur dari `featureItems`. |
| `POST /api/v1/subscriptions/verify` | Setelah pembelian SDK | Auth. Body `{ provider, productId, purchaseToken }` (Play) atau `{ provider, productId, transactionId }` (Apple). Balikan `EntitlementsView`. |
| `GET /api/v1/me/entitlements` | Saat start & setelah verify | Auth. Sumber kebenaran gating. |

`provider` bernilai `play_store` atau `app_store`.

---

## 4. Restore Pembelian

Saat user menekan "Pulihkan pembelian" (atau setelah reinstall / ganti perangkat):

- **Android:** `BillingClient.queryPurchasesAsync` → untuk tiap `Purchase` yang aktif, panggil `verify`.
- **iOS:** `AppStore.sync()` → `Transaction.currentEntitlements` → untuk tiap transaksi, panggil `verify` dengan `transactionId`.

Verifikasi ulang aman: server menyerap pengulangan lewat `(provider, transactionId, environment)`. Setelah semua dikirim, segarkan `GET /me/entitlements`.

---

## 5. Menangani Keadaan Tepi

| Keadaan | Perilaku yang benar |
| --- | --- |
| Pembelian `pending` (mis. menunggu persetujuan orang tua) | Jangan aktifkan Pro. Tunggu callback SDK; saat `purchased`, kirim `verify`. |
| User membatalkan di tengah | Tidak ada yang dikirim; jangan tampilkan error keras. |
| `verify` mengembalikan `503` | Retry dengan backoff. Entitlement belum berubah; user tetap pada paket sebelumnya. Simpan bukti pembelian untuk dicoba lagi. |
| `verify` mengembalikan `422 RECEIPT_INVALID` | Tampilkan pesan gagal; jangan buka Pro. Untuk Play, pastikan SKU cocok dengan yang ada di katalog. |
| Transaksi sudah dimiliki (Play: `ITEM_ALREADY_OWNED`) | Jalankan alur restore, bukan pembelian baru. |
| Langganan habis di sisi toko | Webhook server akan menurunkan entitlement; mobile hanya perlu menyegarkan `GET /me/entitlements` saat app aktif. |
| Ganti akun store | `verify` tetap menulis untuk sesi backend yang login; pastikan user menyelesaikan pembelian dengan akun store yang benar sebelum verify. |

---

## 6. Menguji

- **Sandbox/test:** gunakan akun uji Play License Testing dan StoreKit Configuration/TestFlight. Server memverifikasi ke sandbox berdasar `environment` provider.
- **SKU:** pastikan SKU di Play Console dan App Store Connect **persis** sama dengan `productIds` di katalog (`qurafy_pro_monthly`, `qurafy_pro_yearly`, `qurafy.pro.monthly`, `qurafy.pro.yearly`).
- **DoD mobile:** pembelian sukses → Pro aktif dalam satu putaran (verify 200); restore berfungsi; `pending` tidak mengaktifkan Pro; `503` tidak menurunkan paket.

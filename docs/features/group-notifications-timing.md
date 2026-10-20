# Notifikasi Kelompok (Khatam Bareng) — Kapan, ke Siapa, Realtime vs Scheduler

Dokumen ini menjawab tiga pertanyaan operasional tentang notifikasi kelompok:

1. **Kapan** sebuah notifikasi dibuat?
2. **Ke siapa** notifikasi dikirim?
3. Apakah pembuatannya **realtime (inline)** atau lewat **scheduler (job)** — dan kapan push-nya benar-benar keluar?

Dokumen ini adalah ringkasan observasional; spesifikasi lengkap dan keputusan desain tetap di `docs/features/group-notifications.md`.

---

## 1. TL;DR

| Kind | Kapan dipicu | Pemicu | Realtime / Scheduler | Penerima |
|------|--------------|--------|----------------------|----------|
| `group_turn_today` | Porsi estafet jatuh pada **hari ini** (TZ host) | **Scheduler** — group job (tiap 5 menit) | Scheduler | Pemegang porsi itu saja |
| `group_relay_opened` | Ada porsi **baru terbuka untuk relay** | **Scheduler** (porsi lewat tenggat) **+ Realtime** (saat anggota keluar) | Campuran | Semua anggota aktif |
| `group_member_joined` | Anggota baru bergabung **saat grup sudah berjalan** (join by code / accept) | **Realtime (inline)** | Realtime | Host + anggota aktif lain (kecuali anggota baru) |
| `group_invite_accepted` | Undangan **diterima saat grup BELUM mulai** | **Realtime (inline)** — accept invitation | **Realtime (push langsung)** | **Host saja** |
| `group_completed` | Porsi **terakhir** dituntaskan (transisi active → completed) | **Realtime (inline)** — pada sesi baca terakhir | Realtime | Semua anggota aktif |

> **Penting:** "Realtime" di sini berarti **baris notifikasi dibuat segera** (inline, dalam request handler, best-effort di goroutine). Untuk hampir semua jenis, **push ke perangkat tidak dikirim langsung** — baris masuk `notification_items` dengan `PushStatus = pending`, lalu **notification job (tiap 60 detik)** yang mengirim. **Pengecualian tunggal: `group_invite_accepted`** (join sebelum grup mulai), yang mengirim push FCM **langsung** ke host (lihat §3.3b) — tanpa jam tenang, tanpa kuota kelompok, dan status push-nya diselesaikan saat itu juga.

---

## 2. Dua Job yang Terlibat

Ada **dua job terpisah**, masing-masing dengan lock Redis sendiri (`group-notifications.md` §10, §11.3):

| Job | Lokasi | Interval default | Tugas |
|-----|--------|------------------|-------|
| **Group job** | `internal/group/job/` | **5 menit** | Memindai grup aktif: menulis baris `group_turn_today` & `group_relay_opened` (porsi lewat tenggat). **Tidak mengirim push.** |
| **Notification job** | `internal/notification/job/` | **60 detik** | Mengambil baris `pending` (semua kategori, termasuk kelompok), menerapkan quiet hours + kuota, lalu mengirim push ke FCM. |

Alur end-to-end:

```
[Event grup]                              [Group job: 5 mnt]        [Notification job: 60 dtk]
    │                                          │                            │
    ├─ turn today / overdue relay ────────────►│ scan & tulis row           │
    │                                          │ (PushStatus=pending) ─────►│ ambil pending
    │                                          │                            │ cek quiet hours + kuota
    └─ join / leave / completed ──────────────────────────────────────────►│ (row sudah ada)
        (inline, tulis row PushStatus=pending)                              │ kirim push (FCM)
```

**Konsekuensi keterlambatan (worst case):**
- Lolos group job: +5 menit sebelum baris ada.
- Setelah baris ada: +60 detik sebelum push dikirim.
- Ditambah quiet hours + kuota kelompok (maks **10 push kelompok per hari per anggota**, `MaxGroupPushesPerDay`).

Jadi untuk jalur scheduler, ada jeda hingga **~6 menit** antara kondisi terpenuhi dan push benar-benar terkirim (di luar quiet hours/kuota).

---

## 3. Rincian per Jenis Notifikasi

### 3.1 `group_turn_today` — "Giliranmu di {groupName}"

**Kapan:** porsi estafet milik seseorang terjadwal **hari ini** menurut **TZ host**.

**Pemicu:** **scheduler**. `internal/group/job/job.go::scanTurnToday` (dipanggil tiap tick 5 menit):
1. Ambil grup aktif (`ListActiveStartedGroups`).
2. Hitung "hari ini" di **TZ host** grup.
3. Scan porsi yang `scheduled_date = hari ini` dan punya pemegang (`ListSlotsScheduledOnDate`).
4. Untuk tiap porsi, panggil `RecordGroupTurn(pemegang)`.

**Realtime?** Tidak. Baris ditulis saat tick job, dengan `localDate` di **TZ anggota** (bukan host).

**Penerima:** hanya **pemegang porsi** itu.

**Dedup:** per anggota per hari (`group_turn:{groupID}:{userID}:{localDate}`) → tiap anggota maksimal satu "giliran hari ini" per hari.

---

### 3.2 `group_relay_opened` — "Porsi terbuka di {groupName}" (body menyebut "N porsi")

**Kapan:** ada porsi yang **baru** terbuka untuk relay (`open_for_relay = true`).

Ada **dua jalur** yang menulis kind yang sama:

#### (a) Scheduler — porsi lewat tenggat
`internal/group/job/job.go::scanRelayOpened` (tiap tick 5 menit):
1. Ambil porsi grup dengan `scheduled_date < hari ini` dan `status <> 'done'` (`ListOverdueSlotsBefore`).
2. Ambil semua anggota aktif.
3. Panggil `RecordRelayOpened(groupID, groupName, **len(slots)**, memberIDs)` — **satu notif per anggota** dengan jumlah porsi, bukan satu per porsi.

#### (b) Realtime — anggota keluar
`internal/group/usecase/membership.go::Leave`:
1. Hitung jumlah porsi terbuka **sebelum** (`CountOpen`).
2. `OpenSlotsByAssignee` membuka semua porsi belum-selesai milik anggota yang keluar (hanya **membuka**, monoton).
3. Hitung jumlah porsi terbuka **sesudah**.
4. Bila selisih > 0 → `notifyRelayOpened(selisih)` (inline, best-effort di goroutine).

**Realtime?** Campuran: jalur (b) dipicu inline saat `Leave`, tapi push-nya tetap lewat notification job.

**Penerima:** **semua anggota aktif**. Untuk jalur (b), anggota yang keluar **tidak** termasuk.

**Dedup:** per anggota **per hari** (tanpa slot) → batch N porsi di hari yang sama = satu notif; batch di hari berbeda = notif baru.

**Catatan penting:**
- `RegenerateRelay` **tidak** memicu notifikasi ini: regenerate menggantikan porsi future dengan grid baru yang seluruhnya `open_for_relay = false`, jadi ia tak pernah membuka porsi baru.
- Satu batch = **satu** notif per anggota ("N porsi terbuka"), mencegah spam saat puluhan porsi terbuka sekaligus.

---

### 3.3 `group_member_joined` — "Anggota baru di {groupName}"

**Kapan:** ada anggota **baru** bergabung **saat grup sudah berjalan** — entah lewat kode undangan (join by code), entah menerima undangan (accept).

**Pemicu:** **realtime (inline)**, dipanggil dari dua tempat:
- `internal/group/usecase/invite.go::Join` (join via kode undangan) — hanya bila `joinedNew` **dan `record.IsStarted`**.
- `internal/group/usecase/invitations.go::AcceptInvitation` — hanya bila **`record.IsStarted`**.

Keduanya memanggil `s.notifyMemberJoined(...)`, yang menulis baris di goroutine best-effort (context independen, tak menahan request).

**Realtime?** Ya untuk pembuatan baris. Push tetap lewat notification job.

**Penerima:** **host + semua anggota aktif lain**, **kecuali anggota baru itu sendiri** (tidak ada orang yang menotifikasi dirinya sendiri).

**Dedup:** per penerima per event join (`group_member_joined:{groupID}:{newMemberID}:{recipientUserID}`) → sekali per kejadian.

---

### 3.3b `group_invite_accepted` — "Undanganmu diterima" (host saja)

**Kapan:** seseorang bergabung selagi grup **BELUM dimulai** — menerima undangan **atau** join via kode undangan.

**Pemicu:** **realtime (inline)** — `internal/group/usecase/invitations.go::AcceptInvitation` **dan** `internal/group/usecase/invite.go::Join`, keduanya **ketika `!record.IsStarted`**, memanggil `s.notifyInviteAccepted(...)`.

**Kenapa kind terpisah dari `group_member_joined`:** sebelum grup mulai **belum ada porsi**, sehingga body member-joined ("porsi bacaan kelompokmu sudah diperbarui — cek porsi terbarumu") **tidak benar**. Wording kind ini bicara soal kelompok bertambah, bukan porsi.

**Realtime?** Ya, **baris dan push keduanya realtime**. Ini **satu-satunya** notifikasi kelompok yang tidak menunggu notification job: setelah baris ditulis (`internal/notification/usecase/group.go::RecordInviteAccepted`), `deliverImmediate` langsung mengirim push FCM ke perangkat host pada panggilan yang sama. Alasannya: host sedang menunggu orang pertama mengambil undangannya, sehingga jeda flush 60 detik terasa seperti undangan yang rusak.

**Pengecualian aturan:** jalur ini **sengaja mengabaikan jam tenang dan kuota kelompok 10/hari**. Ia bukan broadcast melainkan pemberitahuan operasional satu-ke-satu ke host; melewatkannya saat host menunggu lebih buruk daripada push di jam tenang. `groupEnabled=false` **tetap** dihormati (tidak ada baris, tidak ada push) — BR-NOTIF-14.

**Bila push gagal:** baris **tetap** tercatat di list (produk tetap utuh); status push-nya diselesaikan di sini juga — `sent` (sukses), `skipped` (tanpa perangkat), atau `failed` (error transport / semua token ditolak). Baris **tidak pernah** ditinggalkan `pending`, sehingga job tidak mengambilnya dan mengirim ulang (mencegah push dobel). Tidak ada retry: gagal berarti gagal.

**Penerima:** **host saja** (`record.HostUserID`) — orang yang menunggu konfirmasi bahwa undangannya diambil. Anggota lain tak perlu tahu roster sebelum hari pertama. Bila `newMemberID == hostUserID` (host re-join) tidak ada notif.

**Dedup:** per host per event bergabung (`group_invite_accepted:{groupID}:{newMemberID}:{hostUserID}`) → sekali per kejadian.

> Begitu grup sudah berjalan, baik accept maupun join via kode kembali memakai `group_member_joined` (host + anggota lain) — karena kini porsi memang dibagi ulang.

---

### 3.4 `group_completed` — "Khatam Bareng tuntas!"

**Kapan:** **transisi** grup dari `active` → `completed` (bukan setiap kali persen = 100).

**Pemicu:** **realtime (inline)** — `internal/group/usecase/session.go::CreateGroupSession`. Setelah sesi baca tersimpan, `CompleteIfFinished` dipanggil; hanya bila ia benar-benar melakukan transisi (`justCompleted`) barulah `notifyGroupCompleted` dipanggil. Karena `CompleteIfFinished` sekali jalan (`WHERE status = 'active'`), dua sesi bersamaan pun hanya menghasilkan satu transisi.

**Realtime?** Ya untuk pembuatan baris. Push tetap lewat notification job.

**Penerima:** **semua anggota aktif**.

**Dedup:** per anggota sekali (`group_completed:{groupID}:{userID}`) → grup selesai paling banyak sekali.

---

## 4. Yang Bukan Notifikasi

- **Perubahan porsi (rekalkulasi/regenerate):** sengaja **tidak** memicu push. Cukup badge/tampilan di halaman grup (`group-notifications.md` §1.2). `RegenerateRelay` juga tak pernah membuka porsi, jadi tak ada `group_relay_opened`.

---

## 5. Pengaruh Switch & Batas

Semua broadcast menghormati preferensi per anggota:

| Lapis | Aturan | Efek |
|-------|--------|------|
| `groupEnabled` (switch "kelompok") | `false` → **skip total** | Tidak ada baris, tidak ada push untuk anggota itu (`BR-NOTIF-14`) |
| `localDate` per anggota | TZ anggota sendiri | Push cap & quiet hours dihitung di hari yang dialami anggota |
| Quiet hours (`BR-NOTIF-9`) | Blokir push pada jam tenang | Push ditahan hingga quiet hours berakhir |
| Kuota kelompok (`MaxGroupPushesPerDay = 10`) | Maks 10 push kelompok/anggota/hari | Kuota tersendiri, tak tercampur pencapaian/hikmah (`MaxSystemPushesPerDay = 1`) |

---

## 6. Peta Kode

| Bagian | Lokasi |
|--------|--------|
| Trigger inline (join, leave, completed) | `internal/group/usecase/notify.go` |
| — join by code / accept invitation (grup sudah mulai → member-joined) | `internal/group/usecase/invite.go` + `invitations.go` |
| — join by code / accept invitation (grup belum mulai → invite-accepted, host) | `internal/group/usecase/invite.go` + `invitations.go` + `notify.go::notifyInviteAccepted` |
| — leave (relay opened) | `internal/group/usecase/membership.go:124` |
| — group completed | `internal/group/usecase/session.go:245` |
| Group job (scheduler) | `internal/group/job/job.go` |
| — scan turn today | `internal/group/job/job.go::scanTurnToday` |
| — scan relay opened (overdue) | `internal/group/job/job.go::scanRelayOpened` |
| Emisi baris notifikasi | `internal/notification/usecase/group.go` (`Record*`) |
| Teks/copy | `internal/notification/usecase/copy.go` (`Render*`) |
| Adapter seam | `internal/adapter/notification_group.go` |
| Port interface | `internal/group/usecase/service.go::GroupNotifier` |
| Flush & kirim push | `internal/notification/job/job.go` + `internal/notification/usecase/deliver.go` |

---

## 7. Ringkasan Realtime vs Scheduler

| Dimensi | Realtime (inline) | Scheduler (job) |
|---------|-------------------|-----------------|
| Kind | `group_member_joined`, `group_invite_accepted`, `group_completed`, `group_relay_opened` (saat Leave) | `group_turn_today`, `group_relay_opened` (porsi lewat tenggat) |
| Di mana dipicu | Dalam request handler (join / leave / sesi terakhir) | Group job tick (5 menit) |
| Kapan baris dibuat | Segera (goroutine best-effort) | Saat tick berikutnya |
| Kapan push keluar | Notification job tick (≤60 dtk) | Group job (≤5 mnt) + notification job (≤60 dtk) |
| Ketahanan | Tidak menahan request; gagal ⇒ dicatat di log, request tetap sukses | Idempoten via lock Redis + dedup key; tiap tick tak dobel |

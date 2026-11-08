package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/requestid"
	"qurafy-services/pkg/timeutil"

	"github.com/google/uuid"
)

// MaxSessionsPerSlot membatasi jumlah sesi per porsi, sama dengan batas
// personal per jadwal (MaxSessionsPerSchedule). Mencegah porsi satu hari
// ditulis ulang tanpa henti.
const MaxSessionsPerSlot = 30

// CreateGroupSessionInput adalah input POST /groups/{id}/sessions.
type CreateGroupSessionInput struct {
	GroupID         string
	UserID          string
	SlotID          string
	Start           grouventity.VersePosition
	End             *grouventity.VersePosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	RequestID       *string
}

// CreateGroupSession mencatat satu sesi baca anggota grup (BR-GROUP-11/12).
//
// Aturan:
//   - pemanggil wajib anggota aktif; grup wajib sudah mulai;
//   - porsi (slotId) wajib MILIK pemanggil (assignee_id = pemanggil);
//   - posisi start/end wajib di dalam boundary ayat porsi, dan start ≥ akhir
//     sesi sebelumnya untuk porsi yang sama (tak boleh mundur);
//   - bila sesi menutup SELURUH ayat porsi, porsi ditandai 'done' (atomik) —
//     inilah satu-satunya penulis status 'done';
//   - skala progres kolektif grup bergerak karenanya.
func (s *Service) CreateGroupSession(ctx context.Context, input CreateGroupSessionInput) (grouventity.CreateGroupSessionResult, error) {
	if input.GroupID == "" || input.SlotID == "" {
		return grouventity.CreateGroupSessionResult{}, apperror.ErrInvalidRequest
	}

	record, err := s.memberGroup(ctx, input.GroupID, input.UserID)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, err
	}

	// Grup harus sudah berjalan: porsi baru ada setelah start (§6.5).
	if !record.IsStarted {
		return grouventity.CreateGroupSessionResult{}, apperror.ErrGroupNotStarted
	}

	loc := loadTimezone(record.HostTimezone)

	slot, found, err := s.relaySlots.FindByID(ctx, input.GroupID, input.SlotID)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, err
	}
	if !found {
		return grouventity.CreateGroupSessionResult{}, apperror.ErrRelaySlotNotFound
	}

	// Hanya pemegang porsi saat ini yang boleh mencatat sesi. Porsi lewat tenggat
	// tetap memegang pemilik aslinya (terbuka untuk diambil orang lain), jadi
	// pemilik asli tetap bisa menuntaskannya lewat jalur ini sampai ada yang take.
	if slot.AssigneeID == nil || *slot.AssigneeID != input.UserID {
		return grouventity.CreateGroupSessionResult{}, apperror.ErrNotYourSlot
	}

	if slot.Status == grouventity.RelaySlotDone {
		// Porsi sudah tuntas: sesi tambahan tak bermakna (dan tak boleh
		// menambah `done` kedua). Klien sebaiknya memuat ulang papan.
		return grouventity.CreateGroupSessionResult{}, apperror.ErrRelaySlotAlreadyDone
	}

	if input.Start.Surah <= 0 || input.Start.Verse <= 0 {
		return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "start.surah and start.verse are required")
	}

	startIdx, err := quranpkg.GlobalVerseIndex(input.Start.Surah, input.Start.Verse)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "start is not a valid verse")
	}

	slotStartIdx, _ := quranpkg.GlobalVerseIndex(slot.StartSurah, slot.StartAyah)
	slotEndIdx, _ := quranpkg.GlobalVerseIndex(slot.EndSurah, slot.EndAyah)

	if startIdx < slotStartIdx || startIdx > slotEndIdx {
		return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "start is outside the slot's verse range")
	}

	var endIdx int
	if input.End != nil {
		if input.End.Surah <= 0 || input.End.Verse <= 0 {
			return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end.surah and end.verse are required")
		}
		endIdx, err = quranpkg.GlobalVerseIndex(input.End.Surah, input.End.Verse)
		if err != nil {
			return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end is not a valid verse")
		}
		if endIdx < startIdx {
			return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end must not precede start")
		}
		if endIdx > slotEndIdx {
			return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end is outside the slot's verse range")
		}
	} else {
		// Tanpa end, sesi dianggap kebaca sejauh satu ayat dari start.
		endIdx = startIdx
	}

	// Kelanjutan posisi: start sesi baru harus setelah akhir sesi sebelumnya
	// untuk porsi ini (tak boleh mundur ke ayat yang sudah dibaca).
	previous, err := s.sessions.FindBySlot(ctx, input.GroupID, input.SlotID)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, err
	}

	if len(previous) >= MaxSessionsPerSlot {
		return grouventity.CreateGroupSessionResult{}, apperror.ErrMaxSessionsExceeded
	}

	if len(previous) > 0 {
		maxPrevEnd := slotStartIdx
		for _, sess := range previous {
			if sess.End == nil {
				continue
			}
			idx, idxErr := quranpkg.GlobalVerseIndex(sess.End.Surah, sess.End.Verse)
			if idxErr == nil && idx > maxPrevEnd {
				maxPrevEnd = idx
			}
		}
		if startIdx <= maxPrevEnd {
			return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(
				apperror.ErrInvalidRequest,
				"start must continue after the previous session's end for this slot",
			)
		}
	}

	duration := 0
	if input.DurationSeconds != nil && *input.DurationSeconds >= 0 {
		duration = *input.DurationSeconds
	} else if input.EndedAt != nil && !input.StartedAt.IsZero() {
		if diff := int(input.EndedAt.Sub(input.StartedAt).Seconds()); diff > 0 {
			duration = diff
		}
	}

	// Same floor as a personal session: a group share shorter than a minute is
	// not a reading session. Keeping both paths identical means the recap's
	// per-schedule durations never carry a sub-minute row from either source, and
	// a client that switches between personal and group logging sees one rule.
	const minGroupSessionDurationSeconds = 60
	if duration < minGroupSessionDurationSeconds {
		return grouventity.CreateGroupSessionResult{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"durationSeconds must be at least 60 seconds to end a session",
		)
	}

	startPos := versePosition(input.Start.Surah, input.Start.Verse)
	var endPos *grouventity.VersePosition
	if input.End != nil {
		endPos = versePosition(input.End.Surah, input.End.Verse)
	}

	reqID := resolveRequestID(input.RequestID)

	session := repository.SessionRecord{
		ID:              uuid.NewString(),
		GroupID:         input.GroupID,
		SlotID:          input.SlotID,
		Start:           startPos,
		End:             endPos,
		StartedAt:       input.StartedAt,
		EndedAt:         input.EndedAt,
		DurationSeconds: duration,
		RequestID:       &reqID,
	}

	created, err := s.sessions.Create(ctx, session)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, err
	}

	// Rollup analytics grup (bar stacked). Best-effort: kegagalan mencatat
	// segmen analitik tak boleh menggagalkan sesi yang sudah tersimpan.
	if s.rollup != nil {
		versesRead := endIdx - startIdx + 1
		pagesRead := quranpkg.PageForGlobalIndex(endIdx) - quranpkg.PageForGlobalIndex(startIdx) + 1
		if pagesRead < 1 {
			pagesRead = 1
		}
		windowKey := timeutil.PrayerWindowKey(input.StartedAt, loc)
		activityDate := timeutil.DateOnly(input.StartedAt, ctx)
		_ = s.rollup.RecordGroupSessionRollup(ctx, input.UserID, activityDate, duration, pagesRead, versesRead, windowKey)

		// Rollup ini sumber yang sama dengan yang dibaca `GET /analytics`
		// pemanggil, jadi response ter-cache-nya kini basi. Buang agar kontribusi
		// grup langsung terlihat — pola yang sama dengan khatam pribadi setelah
		// pause/resume. Best-effort: gagal invalidasi tak fatal, cache akan
		// kedaluwarsa sendiri lewat TTL.
		if s.analyticsCache != nil {
			_ = s.analyticsCache.InvalidateAnalytics(ctx, input.UserID)
		}
	}

	// Bila sesi menutup seluruh ayat porsi, tandai porsi tuntas (atomik). Ini
	// satu-satunya penulis status 'done' (BR-GROUP-11).
	finalSlot := slot
	justCompleted := false
	if endIdx >= slotEndIdx {
		done, ok, doneErr := s.relaySlots.MarkDone(ctx, input.GroupID, input.SlotID)
		if doneErr != nil {
			return grouventity.CreateGroupSessionResult{}, doneErr
		}
		if ok {
			finalSlot = done

			// E0 (khatam-group.md §10.4): transisi grup active → completed saat
			// porsi terakhir tuntas. Hanya dicoba bila porsi ini BARU SAJA selesai
			// (ok == true) — tanpa penjaga itu, tiap sesi berikutnya pada grup yang
			// sudah selesai akan mencoba memicunya lagi. CompleteIfFinished sendiri
			// sekali jalan (WHERE status = 'active' AND tak ada porsi <> 'done'),
			// jadi dua sesi bersamaan pun hanya menghasilkan satu transisi; nilai
			// bool-nya menandai apakah transisi itu benar-benar terjadi di sini.
			// Kegagalan di sini tidak menggagalkan sesi yang sudah tersimpan —
			// status hanya turunan; sesi baca anggota tetap sah.
			completed, cErr := s.groups.CompleteIfFinished(ctx, input.GroupID)
			justCompleted = cErr == nil && completed
			if cErr != nil {
				// Best-effort: porsi sudah tuntas, hanya penandaan status yang gagal.
				// Dicatat agar tak senyap; panggilan berikutnya pada grup ini akan
				// mencoba lagi (transisi tetap terjadi paling banyak sekali).
				s.logger.WarnContext(ctx, "group completion marking failed",
					"groupID", input.GroupID, "error", cErr)
			}
		}
	}
	if justCompleted {
		// Transisi active → completed baru saja terjadi pada sesi ini. Trigger
		// notifikasi `group_completed` (group-notifications.md §10.4) menempel di
		// sini: hanya dipanggil pada transisi, bukan setiap kali persen = 100.
		// Best-effort & tidak mengubah response — sama seperti achievement recorder.
		s.logger.InfoContext(ctx, "khatam group completed",
			"groupID", input.GroupID, "userID", input.UserID)

		s.notifyGroupCompleted(ctx, record)
	}

	_ = s.groups.TouchActivity(ctx, input.GroupID)

	percent, err := s.collectivePercent(ctx, input.GroupID)
	if err != nil {
		return grouventity.CreateGroupSessionResult{}, err
	}

	// Progres PRIBADI pemanggil dihitung dengan satu agregat DB (rumus yang sama
	// dengan roster Detail §6.0.2/§6.0.3), sehingga `myProgressPercent` konsisten
	// dengan `progressPercent` anggota itu di layar lain tanpa menarik seluruh
	// papan. Best-effort: bila agregat gagal, angka pribadi tetap nil dan response
	// tetap sah — klien akan menyegarkan saat memuat Detail.
	myPercent := s.myProgressPercent(ctx, input.GroupID, input.UserID)

	// Identitas pemegang = pemanggil sendiri (isMe). Nama pemanggil tak diambil
	// di jalur ini untuk menghindari query roster tambahan; klien menampilkan
	// "Kamu" dan avatar inisial (foto null) — papan penuh (RelaySlots) yang
	// menyajikan foto sebenarnya lewat JOIN users.
	slotView := s.buildRelaySlot(finalSlot, input.UserID, slotHolder{}, loc)
	// Ringkasan sesi porsi: gabungkan riwayat yang sudah dimuat di awal dengan
	// sesi yang baru dibuat — `previous` sudah ada di memori, jadi nol query
	// tambahan. Ringkasan tetap terisi walau porsi kini tuntas (riwayatnya nyata).
	//
	// isOwner selalu true di sini: endpoint menolak sesi pada porsi orang lain
	// (NOT_YOUR_SLOT). `finalSlot.Status` adalah status SETELAH MarkDone, sehingga
	// sesi yang tepat menuntaskan porsi menghasilkan resumePosition null —
	// konsisten dengan ResumeFrom yang juga di-null-kan di bawah.
	slotView.SessionSummary = sessionSummaryFor(finalSlot.Status, true, append(previous, created))
	// Petunjuk lanjut: ujung sesi TERJAUH dari porsi ini + 1. `endIdx` sudah
	// dihitung di atas, jadi tak perlu query ulang. Porsi yang baru saja tuntas
	// tak punya lanjutan — jaga konsisten dengan resumeFromFor.
	if finalSlot.Status != grouventity.RelaySlotDone {
		if next := endIdx + 1; next <= quranpkg.TotalVerses {
			if surah, ayah, vErr := quranpkg.VerseFromGlobalIndex(next); vErr == nil {
				slotView.ResumeFrom = versePosition(surah, ayah)
			}
		}
	}

	return grouventity.CreateGroupSessionResult{
		Session:            s.toGroupSessionView(created, input.UserID, session.Start),
		Slot:               slotView,
		CollectiveProgress: percent,
		MyProgressPercent:  myPercent,
	}, nil
}

// myProgressPercent mengembalikan progres PRIBADI seorang anggota: porsi `done`
// dibagi total porsi yang pernah/ sedang dipegangnya (dibulatkan ke bawah) —
// rumus yang sama dengan progressByUser/buildMemberWithProgress, jadi angka di
// response sesi identik dengan `progressPercent` anggota itu di roster & Detail
// (docs/features/khatam-group.md §6.0.2).
//
// Perhitungan dilakukan di DATABASE (satu baris agregat), bukan dengan menarik
// seluruh papan lalu menghitung di memori: grup bisa punya ribuan porsi, dan
// jalur ini berjalan setiap kali anggota menyimpan sesi baca. Biayanya tetap
// konstan terlepas dari jumlah porsi.
//
// Mengembalikan nil bila anggota belum pernah memegang porsi (bukan 0) atau bila
// agregat gagal dihitung. Bedanya dengan roster: consent TIDAK disaring di sini —
// pemanggil selalu boleh melihat angkanya sendiri (BR-GROUP-1 hanya membatasi
// progres anggota lain).
func (s *Service) myProgressPercent(ctx context.Context, groupID, userID string) *int {
	if groupID == "" || userID == "" {
		return nil
	}

	total, done, err := s.relaySlots.CountHeldByStatus(ctx, groupID, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "count my relay slots failed",
			"groupID", groupID, "userID", userID, "error", err)
		return nil
	}

	if total == 0 {
		// Belum pernah memegang porsi: null, bukan 0.
		return nil
	}

	percent := done * 100 / total

	return &percent
}

// GroupSessionHistory mengembalikan riwayat sesi baca grup. Hormati consent
// (BR-GROUP-1): sesi anggota tanpa progress_visible disembunyikan dari anggota
// lain; host melihat semua; pemanggil selalu melihat sesinya sendiri.
func (s *Service) GroupSessionHistory(ctx context.Context, groupID, userID string) ([]grouventity.GroupSession, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}

	rows, err := s.sessions.FindByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}

	members, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return nil, err
	}

	isHost := record.HostUserID == userID
	consent := consentMap(members)

	// Map slotID→pemegang, agar tiap sesi bisa diatribusikan ke anggotanya
	// (sesi hanya menyimpan group_id + relay_slot_id). Hanya id + assignee yang
	// diambil (filter assignee_id IS NOT NULL di database), bukan seluruh kolom
	// porsi lalu memfilter di memori.
	holderBySlot, err := s.relaySlots.ListSlotHoldersByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}

	out := make([]grouventity.GroupSession, 0, len(rows))
	for _, row := range rows {
		owner := holderBySlot[row.SlotID]

		// Privasi: anggota lain hanya melihat sesi yang consent-nya terbuka.
		if owner != "" && owner != userID && !isHost && !consent[owner] {
			continue
		}

		out = append(out, s.toGroupSessionView(row, owner, row.Start))
	}

	return out, nil
}

// toGroupSessionView merakit payload satu sesi grup.
func (s *Service) toGroupSessionView(rec repository.SessionRecord, ownerID string, fallbackStart *grouventity.VersePosition) grouventity.GroupSession {
	start := rec.Start
	if start == nil {
		start = fallbackStart
	}

	view := grouventity.GroupSession{
		ID:        rec.ID,
		GroupID:   rec.GroupID,
		SlotID:    rec.SlotID,
		UserID:    ownerID,
		Start:     start,
		End:       rec.End,
		StartedAt: formatTimestamp(rec.StartedAt),
		Duration:  grouventity.NewDuration(rec.DurationSeconds),
		CreatedAt: formatTimestamp(rec.CreatedAt),
	}
	if rec.EndedAt != nil {
		ended := formatTimestamp(*rec.EndedAt)
		view.EndedAt = &ended
	}
	return view
}

// formatTimestamp menyandikan waktu sebagai RFC3339 UTC.
func formatTimestamp(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

// resolveRequestID mengembalikan id idempoten (di-generate bila kosong).
//
// Klien mobile mengirim apa pun yang dihasilkan lapisan retry-nya, sering bukan
// UUID (timestamp epoch milidetik, misalnya). Nilai seperti itu di-hash menjadi
// UUID yang deterministik alih-alih diteruskan mentah -- diteruskan mentah akan
// dibuang diam-diam oleh penyimpanan, dan idempotensi hilang tanpa jejak.
func resolveRequestID(raw *string) string {
	return requestid.Resolve(raw)
}

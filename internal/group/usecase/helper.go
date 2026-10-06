package usecase

import (
	"fmt"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	quranpkg "qurafy-services/pkg/quran"
)

// previewMemberCount adalah berapa anggota yang ditampilkan sebagai cuplikan di
// kartu grup (docs/features/khatam-group.md §6.0.1).
const previewMemberCount = 5

// detailSlotCount adalah berapa porsi giliran yang dikirim di potongan Detail
// (§10 butir 16): giliran hari ini/giliranku + beberapa berikutnya.
const detailSlotCount = 4

// openSlotPreviewCount adalah berapa porsi terbuka terdekat di potongan Detail
// (§10 butir 16).
const openSlotPreviewCount = 5

// analyticsPointWindow adalah berapa titik progres harian terakhir (§10 butir 18).
const analyticsPointWindow = 30

// buildGroup merakit entity.Group untuk pemanggil tertentu. Nilai turunan
// (memberCount, collectiveProgressPercent, previewMembers, isHost) dihitung di
// sini supaya repository tetap murni persistence.
func buildGroup(record repository.GroupRecord, viewerID string, members []repository.MemberRow, progressPercent int) grouventity.Group {
	preview := make([]grouventity.GroupMember, 0, previewMemberCount)

	for _, m := range members {
		if len(preview) >= previewMemberCount {
			break
		}
		preview = append(preview, buildMember(m, viewerID, nil))
	}

	return grouventity.Group{
		ID:                        record.ID,
		Name:                      record.Name,
		Mode:                      record.Mode,
		TargetDate:                record.TargetDate.Format("2006-01-02"),
		MemberCount:               len(members),
		CollectiveProgressPercent: progressPercent,
		IsArchived:                record.Status == grouventity.GroupStatusArchived,
		IsHost:                    record.HostUserID == viewerID,
		IsStarted:                 record.IsStarted,
		PreviewMembers:            preview,
	}
}

// buildMember merakit satu anggota. progressPercent hanya diisi ketika consent
// ada; tanpa consent nilai tetap nil sehingga wire shape mengirim `null`, bukan
// `0` (BR-GROUP-1, §6.0.2).
func buildMember(m repository.MemberRow, viewerID string, progress *int) grouventity.GroupMember {
	member := grouventity.GroupMember{
		ID:         m.UserID,
		Name:       m.Name,
		IsHost:     m.Role == grouventity.MemberRoleHost,
		IsMe:       m.UserID == viewerID,
		HasConsent: m.ProgressVisible,
	}

	if m.ProgressVisible && progress != nil {
		p := *progress
		member.ProgressPercent = &p
	}

	return member
}

// buildMemberFull merakit anggota dari roster lengkap lengkap dengan progres
// pribadinya (dipakai Detail & riwayat). Roster untuk layar Detail boleh
// membawa progres; yang dilarang adalah urutan/peringkat (BR-GROUP-3).
func buildMemberFull(m repository.MemberRow, viewerID string, progressByUser map[string]int) grouventity.GroupMember {
	var progress *int
	if p, ok := progressByUser[m.UserID]; ok {
		progress = &p
	}

	return buildMember(m, viewerID, progress)
}

// buildMemberWithProgress merakit anggota dengan persentase progres dihitung
// dari porsi yang dipegangnya sendiri. Hanya bermakna bila consent ada; tanpa
// consent angka tetap nil (BR-GROUP-1).
func buildMemberWithProgress(m repository.MemberRow, viewerID string, held []repository.RelaySlotRecord) grouventity.GroupMember {
	if !m.ProgressVisible {
		return buildMember(m, viewerID, nil)
	}

	done := 0
	total := len(held)
	for _, rec := range held {
		if rec.Status == grouventity.RelaySlotDone {
			done++
		}
	}

	percent := 0
	if total > 0 {
		percent = done * 100 / total
	}

	return buildMember(m, viewerID, &percent)
}

// buildGroupAnalyticsMembers merakit roster analytics. Anggota tanpa consent
// memakai readings kosong + angka 0 (§6.0.5).
func buildMemberDetail(m repository.MemberRow, viewerID string, progressByUser map[string]int, readings []grouventity.MemberReading, portionsTaken, portionsDone, versesRead int) grouventity.MemberDetail {
	member := buildMemberFull(m, viewerID, progressByUser)

	if !m.ProgressVisible {
		// Tanpa consent: jangan bocorkan bacaan atau angka apa pun.
		return grouventity.MemberDetail{
			Member:        member,
			Readings:      []grouventity.MemberReading{},
			PortionsDone:  0,
			PortionsTaken: 0,
			VersesRead:    0,
		}
	}

	return grouventity.MemberDetail{
		Member:        member,
		Readings:      readings,
		PortionsDone:  portionsDone,
		PortionsTaken: portionsTaken,
		VersesRead:    versesRead,
	}
}

// versePosition merakit objek VersePosition dari (surah, ayah), menarik nama
// Latin & Arab, juz, dan halaman dari pkg/quran (§6.0.4).
func versePosition(surah, ayah int) *grouventity.VersePosition {
	if surah < 1 || ayah < 1 {
		return nil
	}

	meta := quranpkg.SurahByNumber(surah)
	idx, err := quranpkg.GlobalVerseIndex(surah, ayah)
	if err != nil {
		return nil
	}

	juz := quranpkg.JuzForGlobalIndex(idx)
	page := quranpkg.PageForGlobalIndex(idx)

	return &grouventity.VersePosition{
		Surah:           surah,
		Verse:           ayah,
		SurahNameID:     meta.NameEn,
		SurahNameArabic: meta.NameAr,
		Juz:             &juz,
		Page:            &page,
	}
}

// verseRangeLabel membentuk label siap tampil, mis. "Al-Baqarah 21 – 141" atau
// "An-Nas 1 – Al-Falaq 5" saat menyeberang surah.
func verseRangeLabel(startSurah, startAyah, endSurah, endAyah int) string {
	startName := quranpkg.SurahByNumber(startSurah).NameEn
	if startSurah == endSurah {
		return fmt.Sprintf("%s %d – %d", startName, startAyah, endAyah)
	}

	endName := quranpkg.SurahByNumber(endSurah).NameEn
	return fmt.Sprintf("%s %d – %s %d", startName, startAyah, endName, endAyah)
}

// buildRelaySlot merakit satu porsi estafet, menerapkan aturan privasi pemegang
// (§6.0.3): nama pemegang hanya muncul bila consent; tanpa consent dan ada
// pemegang → isHidden:true.
func buildRelaySlot(rec repository.RelaySlotRecord, holderName string, holderHasConsent bool) grouventity.RelaySlot {
	slot := grouventity.RelaySlot{
		ID:             rec.ID,
		DayNumber:      rec.DayNumber,
		Date:           rec.ScheduledDate.Format("2006-01-02"),
		TimeRange:      formatTimeRange(rec.SlotStart, rec.SlotEnd),
		VerseRange:     verseRangeLabel(rec.StartSurah, rec.StartAyah, rec.EndSurah, rec.EndAyah),
		Start:          versePosition(rec.StartSurah, rec.StartAyah),
		End:            versePosition(rec.EndSurah, rec.EndAyah),
		VerseCount:     verseCount(rec),
		Status:         rec.Status,
		IsOpenForRelay: rec.OpenForRelay,
	}

	if rec.AssigneeID != nil {
		if holderHasConsent && holderName != "" {
			name := holderName
			slot.HolderName = &name
		} else {
			slot.IsHidden = true
		}
	}

	return slot
}

// verseCount menghitung jumlah ayat porsi dari indeks global.
func verseCount(rec repository.RelaySlotRecord) *int {
	startIdx, err := quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
	if err != nil {
		return nil
	}
	endIdx, err := quranpkg.GlobalVerseIndex(rec.EndSurah, rec.EndAyah)
	if err != nil {
		return nil
	}
	if endIdx < startIdx {
		return nil
	}

	count := endIdx - startIdx + 1
	return &count
}

// formatTimeRange merender "05:00 – 14:00", atau string kosong bila jam tidak ada.
func formatTimeRange(start, end *time.Time) string {
	if start == nil || end == nil {
		return ""
	}

	return fmt.Sprintf("%s – %s", start.Format("15:04"), end.Format("15:04"))
}

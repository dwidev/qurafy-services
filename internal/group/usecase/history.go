package usecase

import (
	"context"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
)

// History mengembalikan daftar ringkasan grup yang pernah/sedang diikuti
// pemanggil selain grup aktif (§6.15), urut paling baru dulu.
//
// Bahan tiap kartu diambil SEKALI untuk seluruh grup lalu dibagi di memori —
// pola yang sama dengan Detail + sessionReader. Membangun kartu per baris dengan
// query sendiri-sendiri membuat biayanya tumbuh 5× jumlah grup (N+1), dan sebuah
// pembaca dengan sepuluh grup riwayat akan menembakkan puluhan query untuk satu
// layar.
func (s *Service) History(ctx context.Context, userID string) ([]grouventity.GroupArchiveSummary, error) {
	if userID == "" {
		return nil, apperror.ErrUnauthorized
	}

	rows, err := s.history.ListHistoryForUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Tanpa riwayat: array kosong, dan tidak ada query batch yang perlu jalan.
	if len(rows) == 0 {
		return []grouventity.GroupArchiveSummary{}, nil
	}

	groupIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		groupIDs = append(groupIDs, row.GroupID)
	}

	// Empat query tetap, berapa pun jumlah grupnya.
	activeByGroup, err := s.members.ListActiveByGroupIDs(ctx, groupIDs)
	if err != nil {
		return nil, err
	}

	historyMembersByGroup, err := s.history.ListHistoryMembersByGroupIDs(ctx, groupIDs)
	if err != nil {
		return nil, err
	}

	slotsByGroup, err := s.relaySlots.ListByGroupIDs(ctx, groupIDs)
	if err != nil {
		return nil, err
	}

	countsByGroup, err := s.relaySlots.CountsByStatusForGroupIDs(ctx, groupIDs)
	if err != nil {
		return nil, err
	}

	out := make([]grouventity.GroupArchiveSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, buildArchiveSummary(
			row,
			userID,
			activeByGroup[row.GroupID],
			historyMembersByGroup[row.GroupID],
			slotsByGroup[row.GroupID],
			countsByGroup[row.GroupID],
		))
	}

	return out, nil
}

// HistoryDetail mengembalikan detail riwayat satu grup untuk peserta (§6.16).
func (s *Service) HistoryDetail(ctx context.Context, groupID, userID string) (grouventity.GroupHistoryDetail, error) {
	if userID == "" {
		return grouventity.GroupHistoryDetail{}, apperror.ErrUnauthorized
	}

	row, found, err := s.history.FindHistoryForUser(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupHistoryDetail{}, err
	}
	if !found {
		// Bukan peserta grup ini → tidak boleh melihat riwayatnya.
		return grouventity.GroupHistoryDetail{}, apperror.ErrNotGroupParticipant
	}

	summary, err := s.historySummary(ctx, row, userID)
	if err != nil {
		return grouventity.GroupHistoryDetail{}, err
	}

	// Roster penuh untuk layar riwayat — termasuk anggota yang sudah keluar
	// (ListHistoryMembers), bukan cuplikan. Dipasang ke group.members.
	membersRows, err := s.history.ListHistoryMembers(ctx, groupID)
	if err != nil {
		return grouventity.GroupHistoryDetail{}, err
	}

	v := viewer{ID: userID, IsHost: row.Group.HostUserID == userID}

	// Roster penuh untuk riwayat membawa progres per-anggota juga (sumber sama
	// dengan summary: porsi yang pernah dipegang).
	all, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		return grouventity.GroupHistoryDetail{}, err
	}
	progress := progressByUser(all)

	members := make([]grouventity.GroupMember, 0, len(membersRows))
	for _, m := range membersRows {
		members = append(members, buildMemberFull(m, v, progress))
	}

	// Bangun ulang Group dengan roster penuh; nilai turunan lain (memberCount,
	// collectiveProgressPercent) sesuai summary, hanya Members yang diisi penuh.
	group := summary.Group
	group.Members = members

	return grouventity.GroupHistoryDetail{
		Group:   group,
		Summary: summary,
	}, nil
}

// historySummary merakit satu kartu riwayat dari baris history. Dipakai
// HistoryDetail, yang memang hanya menyentuh satu grup sehingga tidak punya
// masalah N+1. History (banyak grup) memakai jalur batch + buildArchiveSummary.
func (s *Service) historySummary(ctx context.Context, row repository.HistoryRow, userID string) (grouventity.GroupArchiveSummary, error) {
	record := row.Group

	members, err := s.members.ListActive(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	all, err := s.relaySlots.ListByGroup(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	counts, err := s.relaySlots.CountByStatus(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	allMembers, err := s.history.ListHistoryMembers(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	return buildArchiveSummary(row, userID, members, allMembers, all, counts), nil
}

// buildArchiveSummary adalah inti murni perakitan satu kartu riwayat: tidak
// menyentuh database sama sekali, hanya menyusun bahan yang sudah diambil
// pemanggil. Dipakai jalur batch (History) maupun jalur satu-grup
// (HistoryDetail/historySummary), sehingga keduanya pasti menghasilkan bentuk
// yang sama.
//
//   - activeMembers: roster aktif (untuk group.members)
//   - allMembers: semua yang pernah ikut, aktif + keluar (untuk memberCount)
//   - allSlots: seluruh porsi grup (untuk progres per-anggota)
//   - counts: sebaran status porsi (untuk porsi tuntas vs total)
func buildArchiveSummary(
	row repository.HistoryRow,
	userID string,
	activeMembers []repository.MemberRow,
	allMembers []repository.MemberRow,
	allSlots []repository.RelaySlotRecord,
	counts map[grouventity.RelaySlotStatus]int,
) grouventity.GroupArchiveSummary {
	record := row.Group
	v := viewer{ID: userID, IsHost: record.HostUserID == userID}

	done, total := summarizePortions(counts)

	percent := 0
	if total > 0 {
		percent = done * 100 / total
	}

	group := buildGroup(record, v, activeMembers, percent, progressByUser(allSlots), memberPreviewLimit)

	// Status kartu adalah turunan (§8): 'left' menang bila pemanggil keluar;
	// lalu status grup (archived/completed); selain itu 'active'.
	status := deriveArchiveStatus(record.Status, row.MembershipStatus, percent)

	return grouventity.GroupArchiveSummary{
		Group:         group,
		Status:        status,
		PortionsDone:  done,
		PortionsTotal: total,
		MemberCount:   len(allMembers),
	}
}

// summarizePortions memecah sebaran status porsi menjadi (tuntas, total).
func summarizePortions(counts map[grouventity.RelaySlotStatus]int) (done, total int) {
	for status, n := range counts {
		total += n
		if status == grouventity.RelaySlotDone {
			done = n
		}
	}

	return done, total
}

// deriveArchiveStatus menentukan label kartu riwayat (§8, §6.0.7).
func deriveArchiveStatus(groupStatus grouventity.GroupStatus, membershipStatus grouventity.MembershipStatus, percent int) grouventity.ArchiveStatus {
	if membershipStatus == grouventity.MembershipLeft {
		return grouventity.ArchiveStatusLeft
	}

	switch groupStatus {
	case grouventity.GroupStatusArchived:
		return grouventity.ArchiveStatusArchived
	case grouventity.GroupStatusCompleted:
		return grouventity.ArchiveStatusCompleted
	default:
		return grouventity.ArchiveStatusActive
	}
}

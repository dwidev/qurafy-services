package usecase

import (
	"context"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
)

// History mengembalikan daftar ringkasan grup yang pernah/sedang diikuti
// pemanggil selain grup aktif (§6.15), urut paling baru dulu.
func (s *Service) History(ctx context.Context, userID string) ([]grouventity.GroupArchiveSummary, error) {
	if userID == "" {
		return nil, apperror.ErrUnauthorized
	}

	rows, err := s.history.ListHistoryForUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	out := make([]grouventity.GroupArchiveSummary, 0, len(rows))
	for _, row := range rows {
		summary, sErr := s.historySummary(ctx, row, userID)
		if sErr != nil {
			return nil, sErr
		}
		out = append(out, summary)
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

// historySummary merakit satu kartu riwayat dari baris history.
func (s *Service) historySummary(ctx context.Context, row repository.HistoryRow, userID string) (grouventity.GroupArchiveSummary, error) {
	record := row.Group

	members, err := s.members.ListActive(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	percent, err := s.collectivePercent(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	v := viewer{ID: userID, IsHost: record.HostUserID == userID}

	// Progres per-anggota dari porsi yang mereka pegang (§6.0.6 memakai sumber
	// yang sama dengan papan giliran).
	all, err := s.relaySlots.ListByGroup(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	group := buildGroup(record, v, members, percent, progressByUser(all), memberPreviewLimit)

	// Porsi tuntas vs total dari sebaran status (§6.0.6).
	counts, err := s.relaySlots.CountByStatus(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}
	total := 0
	done := 0
	for status, n := range counts {
		total += n
		if status == grouventity.RelaySlotDone {
			done = n
		}
	}

	// Jumlah anggota yang pernah ikut (aktif + keluar), untuk kartu riwayat.
	allMembers, err := s.history.ListHistoryMembers(ctx, record.ID)
	if err != nil {
		return grouventity.GroupArchiveSummary{}, err
	}

	// Status kartu adalah turunan (§8): 'left' menang bila pemanggil keluar;
	// lalu status grup (archived/completed); selain itu 'active'.
	status := deriveArchiveStatus(record.Status, row.MembershipStatus, percent)

	return grouventity.GroupArchiveSummary{
		Group:         group,
		Status:        status,
		PortionsDone:  done,
		PortionsTotal: total,
		MemberCount:   len(allMembers),
	}, nil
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

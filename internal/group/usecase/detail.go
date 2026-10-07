package usecase

import (
	"context"
	"sort"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

// Detail mengembalikan seluruh data layar Detail dalam satu payload (§6.3):
// group + members + potongan relaySlots + openRelaySlots + openRelayCount.
func (s *Service) Detail(ctx context.Context, groupID, userID string) (grouventity.GroupDetail, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	loc := loadTimezone(record.HostTimezone)

	// Menerapkan tenggat relay: porsi yang lewat hari giliran langsung terbuka
	// (§10 butir 3), supaya payload cermin keadaan sebenarnya.
	s.settleRelayDeadlines(ctx, record, loc)

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	consent := consentMap(membersRows)
	names := nameMap(membersRows)

	v := viewer{ID: userID, IsHost: record.HostUserID == userID}
	// Host melihat semua pemegang porsi; consent map diangkat agar buildRelaySlot
	// tidak menandai isHidden untuk porsi milik anggota tanpa consent.
	holderConsent := effectiveConsent(consent, v.IsHost)

	// Roster diambil sekali; dipakai untuk group.members sekaligus agar tak ada
	// query kedua (groupViewFor akan mengulang ListActive).
	group, err := s.groupViewWithMembers(ctx, record, userID, membersRows)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	detail := grouventity.GroupDetail{
		Group:          group,
		RelaySlots:     []grouventity.RelaySlot{},
		OpenRelaySlots: []grouventity.RelaySlot{},
		OpenRelayCount: 0,
	}

	// Ruang tunggu: belum ada porsi (§6.3 aturan payload).
	if !record.IsStarted {
		return detail, nil
	}

	all, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	detail.RelaySlots = s.upcomingSlots(all, userID, loc, names, holderConsent)
	detail.OpenRelaySlots = s.openSlotPreview(all, userID, names, holderConsent)
	detail.OpenRelayCount = len(openSlots(all))

	return detail, nil
}

// RelaySlots adalah papan giliran penuh, berpaginasi (§6.4).
func (s *Service) RelaySlots(ctx context.Context, groupID, userID string, params pagination.Params, status string, onDate *time.Time) ([]grouventity.RelaySlot, pagination.Meta, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	// Filter status: "open" dipetakan ke porsi terbuka; sisanya diteruskan apa
	// adanya ke query kolom status.
	var statusFilter *string
	openOnly := false
	switch status {
	case "", "all":
	case "open":
		// Porsi terbuka adalah flag turunan, bukan kolom status. Filter ini
		// dikerjakan DI QUERY (openOnly), bukan setelah fetch, supaya satu
		// halaman benar-benar berisi porsi terbuka dan `total` akurat.
		openOnly = true
	case "scheduled", "running", "done", "missed":
		value := status
		statusFilter = &value
	default:
		return nil, pagination.Meta{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be one of: all, scheduled, running, done, missed, open")
	}

	// Limit & offset datang dari handler (bawaan 20/halaman, §3.20.4).
	limit := params.Limit
	records, total, err := s.relaySlots.ListPaged(ctx, groupID, statusFilter, onDate, openOnly, limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	names := nameMap(membersRows)
	consent := consentMap(membersRows)

	// Host melihat semua pemegang porsi: naikkan consent map agar nama pemegang
	// muncul (isHidden:false) untuk seluruh porsi.
	holderConsent := effectiveConsent(consent, record.HostUserID == userID)

	slots := make([]grouventity.RelaySlot, 0, len(records))
	for _, rec := range records {
		slots = append(slots, s.buildSlotWithHolder(rec, userID, names, holderConsent))
	}

	return slots, pagination.NewMeta(params, total), nil
}

// settleRelayDeadlines menandai porsi lewat hari giliran sebagai missed lalu
// membukanya untuk relay (BR-GROUP-9 tenggat, §10 butir 3). Best-effort: error
// hanya memengaruhi tampilan, bukan kebenaran data.
func (s *Service) settleRelayDeadlines(ctx context.Context, record repository.GroupRecord, loc *time.Location) {
	if !record.IsStarted {
		return
	}

	yesterday := s.todayIn(loc)
	_ = s.relaySlots.MarkPastMissed(ctx, record.ID, yesterday)
	_ = s.relaySlots.OpenMissed(ctx, record.ID, yesterday)
}

// upcomingSlots mengambil potongan giliran Detail: porsi pemanggil hari ini +
// beberapa giliran terdekat setelahnya (§10 butir 16).
func (s *Service) upcomingSlots(all []repository.RelaySlotRecord, userID string, loc *time.Location, names map[string]string, consent map[string]bool) []grouventity.RelaySlot {
	today := s.todayIn(loc)

	// Porsi milik pemanggil, urut waktu.
	mine := make([]repository.RelaySlotRecord, 0)
	rest := make([]repository.RelaySlotRecord, 0)

	for _, rec := range all {
		if rec.AssigneeID != nil && *rec.AssigneeID == userID {
			mine = append(mine, rec)
		} else {
			rest = append(rest, rec)
		}
	}

	sortByTime(mine)
	sortByTime(rest)

	out := make([]grouventity.RelaySlot, 0, detailSlotCount+1)

	// Giliran pemanggil pada/ setelah hari ini lebih dulu (hero "giliranku").
	for _, rec := range mine {
		if !rec.ScheduledDate.Before(today) {
			out = append(out, s.buildSlotWithHolder(rec, userID, names, consent))
		}
		if len(out) >= 1 {
			break
		}
	}

	// Beberapa giliran berikutnya (siapa pun pemegangnya).
	for _, rec := range append(mine, rest...) {
		if len(out) >= detailSlotCount+1 {
			break
		}
		// Lewati duplikat yang sudah dimasukkan sebagai giliran pemanggil.
		if containsSlot(out, rec.ID) {
			continue
		}
		if rec.ScheduledDate.Before(today) {
			continue
		}
		out = append(out, s.buildSlotWithHolder(rec, userID, names, consent))
	}

	return out
}

// openSlotPreview mengambil 5 porsi terbuka terdekat (§10 butir 16–17).
func (s *Service) openSlotPreview(all []repository.RelaySlotRecord, viewerUserID string, names map[string]string, consent map[string]bool) []grouventity.RelaySlot {
	open := openSlots(all)
	sortByTime(open)

	limit := openSlotPreviewCount
	if len(open) < limit {
		limit = len(open)
	}

	out := make([]grouventity.RelaySlot, 0, limit)
	for _, rec := range open[:limit] {
		out = append(out, s.buildSlotWithHolder(rec, viewerUserID, names, consent))
	}

	return out
}

// buildSlotWithHolder merakit porsi dengan nama & consent pemegangnya.
func (s *Service) buildSlotWithHolder(rec repository.RelaySlotRecord, viewerUserID string, names map[string]string, consent map[string]bool) grouventity.RelaySlot {
	var holderName string
	var holderConsent bool
	if rec.AssigneeID != nil {
		holderName = names[*rec.AssigneeID]
		holderConsent = consent[*rec.AssigneeID]
	}

	return buildRelaySlot(rec, viewerUserID, holderName, holderConsent)
}

// openSlots menyaring porsi yang terbuka untuk relay.
func openSlots(all []repository.RelaySlotRecord) []repository.RelaySlotRecord {
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range all {
		if rec.OpenForRelay && rec.AssigneeID == nil {
			out = append(out, rec)
		}
	}
	return out
}

// sortByTime mengurutkan porsi menurut hari lalu jam (papan selalu urut waktu).
func sortByTime(records []repository.RelaySlotRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		if !sameDay(records[i].ScheduledDate, records[j].ScheduledDate) {
			return records[i].ScheduledDate.Before(records[j].ScheduledDate)
		}
		return minuteOfDay(records[i].SlotStart) < minuteOfDay(records[j].SlotStart)
	})
}

// nameMap & consentMap meringkas roster untuk lookup nama/consent.
func nameMap(rows []repository.MemberRow) map[string]string {
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.Name
	}
	return out
}

func consentMap(rows []repository.MemberRow) map[string]bool {
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.ProgressVisible
	}
	return out
}

// effectiveConsent mengembalikan consent map yang dipakai buildRelaySlot. Saat
// pemanggil adalah host, seluruh anggota dianggap consent supaya nama pemegang
// porsi tampil (host melihat semua, tidak ada yang disembunyikan). Untuk
// anggota biasa, map dikembalikan apa adanya (BR-GROUP-1 tetap berlaku).
func effectiveConsent(consent map[string]bool, viewerIsHost bool) map[string]bool {
	if !viewerIsHost {
		return consent
	}

	out := make(map[string]bool, len(consent))
	for id := range consent {
		out[id] = true
	}

	return out
}

func containsSlot(slots []grouventity.RelaySlot, id string) bool {
	for _, slot := range slots {
		if slot.ID == id {
			return true
		}
	}
	return false
}

func sameDay(a, b time.Time) bool {
	return timeutil.DateOnly(a).Equal(timeutil.DateOnly(b))
}

func minuteOfDay(t *time.Time) int {
	if t == nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

package repository

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/timeutil"
)

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}

	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func parseUUIDs(values []string) ([]pgtype.UUID, error) {
	parsed := make([]pgtype.UUID, 0, len(values))

	for _, value := range values {
		id, err := parseUUID(value)
		if err != nil {
			return nil, err
		}

		parsed = append(parsed, id)
	}

	return parsed, nil
}

func formatUUID(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return uuid.UUID(value.Bytes).String()
}

func date(value time.Time) pgtype.Date {
	return pgtype.Date{Time: timeutil.DateOnly(value), Valid: true}
}

func text(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func timestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func timestamptzPtr(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func int4(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*value), Valid: true}
}

func int4Value(value pgtype.Int4) int {
	if !value.Valid {
		return 0
	}
	return int(value.Int32)
}

// marshalPosition menyandikan VersePosition menjadi JSONB untuk reading_sessions.
func marshalPosition(value *grouventity.VersePosition) []byte {
	if value == nil {
		return nil
	}
	raw, _ := json.Marshal(value)
	return raw
}

func unmarshalPosition(raw []byte) *grouventity.VersePosition {
	if len(raw) == 0 {
		return nil
	}
	var position grouventity.VersePosition
	if err := json.Unmarshal(raw, &position); err != nil {
		return nil
	}
	return &position
}

func timePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}

// textPtr mengubah kolom TEXT nullable menjadi *string. Dipakai untuk foto
// profil pengguna, yang memang boleh kosong: klien membedakan "tak punya foto"
// (nil) dari URL kosong.
func textPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

// timeOfDayPtr mengubah pgtype.Time (mikrodetik sejak tengah malam) menjadi
// *time.Time pada tanggal acuan yang diberikan.
func timeOfDayPtr(value pgtype.Time, onDate time.Time) *time.Time {
	if !value.Valid {
		return nil
	}
	result := time.Date(onDate.Year(), onDate.Month(), onDate.Day(), 0, 0, 0, 0, onDate.Location()).
		Add(time.Duration(value.Microseconds) * time.Microsecond)
	return &result
}

// groupRecord adalah view persistence dari khatam_groups yang dipakai usecase
// untuk keputusan (bukan payload): memuat field yang tidak ada di entity.Group.
type groupRecord struct {
	ID           string
	HostUserID   string
	Name         string
	Mode         grouventity.GroupMode
	HostTimezone string
	StartDate    time.Time
	TargetDate   time.Time
	IsStarted    bool
	// IsScheduled: niat host saat create — grup dijadwalkan mulai otomatis
	// (startDate di masa depan) vs "mulai hari ini" (manual). Dipakai auto-start
	// untuk membedakan keduanya setelah tanggalnya tiba.
	IsScheduled bool
	// RangeStartSurah/Ayah: titik mulai pembagian ayat. 1:1 = seluruh mushaf.
	RangeStartSurah int
	RangeStartAyah  int
	Status          grouventity.GroupStatus
	LastActivity    time.Time
}

func mapGroupRecord(row generated.KhatamGroup) groupRecord {
	return groupRecord{
		ID:              formatUUID(row.ID),
		HostUserID:      formatUUID(row.HostUserID),
		Name:            row.Name,
		Mode:            grouventity.GroupMode(row.Mode),
		HostTimezone:    row.HostTimezone,
		StartDate:       row.StartDate.Time,
		TargetDate:      row.TargetDate.Time,
		IsStarted:       row.IsStarted,
		IsScheduled:     row.IsScheduled,
		RangeStartSurah: int(row.RangeStartSurah),
		RangeStartAyah:  int(row.RangeStartAyah),
		Status:          grouventity.GroupStatus(row.Status),
		LastActivity:    row.LastActivityAt.Time,
	}
}

// memberRecord adalah view persistence dari group_members.
type memberRecord struct {
	ID               string
	GroupID          string
	UserID           string
	Role             grouventity.MemberRole
	ProgressVisible  bool
	MembershipStatus grouventity.MembershipStatus
	JoinedAt         time.Time
	InvitedAt        *time.Time
	LeftAt           *time.Time
}

func mapMemberRecord(row generated.GroupMember) memberRecord {
	return memberRecord{
		ID:               formatUUID(row.ID),
		GroupID:          formatUUID(row.GroupID),
		UserID:           formatUUID(row.UserID),
		Role:             grouventity.MemberRole(row.Role),
		ProgressVisible:  row.ProgressVisible,
		MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
		JoinedAt:         row.JoinedAt.Time,
		InvitedAt:        timePtr(row.InvitedAt),
		LeftAt:           timePtr(row.LeftAt),
	}
}

// memberRow adalah anggota + nama tampil, dipakai untuk payload roster.
type memberRow struct {
	UserID           string
	Role             grouventity.MemberRole
	ProgressVisible  bool
	MembershipStatus grouventity.MembershipStatus
	JoinedAt         time.Time
	InvitedAt        *time.Time
	Name             string
	// Image adalah URL foto profil pengguna, nil bila tak ada (mis. akun Google
	// tanpa foto). Roster grup memakainya untuk avatar; klien menampilkan
	// inisial sebagai gantinya saat nil.
	Image *string
}

// pendingInviteRow adalah satu undangan pending + konteks grup/host-nya (§6.17).
type pendingInviteRow struct {
	GroupID    string
	GroupName  string
	Mode       string
	TargetDate time.Time
	HostID     string
	HostName   string
	InvitedAt  time.Time
}

// pendingMemberRow adalah anggota pending (belum ACC) + nama/gambar tampil,
// dipakai saat start grup memberi tahu host siapa yang belum menyatakan terima.
type pendingMemberRow struct {
	UserID    string
	Name      string
	Image     string
	InvitedAt *time.Time
}

func mapPendingMemberRow(row generated.ListPendingMemberRowsRow) pendingMemberRow {
	var image string
	if row.DisplayImage.Valid {
		image = row.DisplayImage.String
	}
	return pendingMemberRow{
		UserID:    formatUUID(row.UserID),
		Name:      row.DisplayName,
		Image:     image,
		InvitedAt: timePtr(row.InvitedAt),
	}
}

func mapPendingInviteRow(row generated.ListPendingInvitationsForUserRow) pendingInviteRow {
	return pendingInviteRow{
		GroupID:    formatUUID(row.GroupID),
		GroupName:  row.GroupName,
		Mode:       row.GroupMode,
		TargetDate: row.TargetDate.Time,
		HostID:     formatUUID(row.HostUserID),
		HostName:   row.HostName,
		InvitedAt:  row.InvitedAt.Time,
	}
}

func mapMemberRow(row generated.ListActiveMemberRowsRow) memberRow {
	return memberRow{
		UserID:           formatUUID(row.UserID),
		Role:             grouventity.MemberRole(row.Role),
		ProgressVisible:  row.ProgressVisible,
		MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
		JoinedAt:         row.JoinedAt.Time,
		InvitedAt:        timePtr(row.InvitedAt),
		Name:             row.DisplayName,
		Image:            textPtr(row.DisplayImage),
	}
}

// mapActiveMemberRowBatch memetakan baris roster dari query batch
// (ListActiveMemberRowsByGroupIDs). Terpisah dari mapMemberRow karena sqlc
// menghasilkan tipe baris berbeda per query; isinya sengaja identik agar jalur
// batch dan jalur satu-grup menghasilkan record yang sama.
func mapActiveMemberRowBatch(row generated.ListActiveMemberRowsByGroupIDsRow) memberRow {
	return memberRow{
		UserID:           formatUUID(row.UserID),
		Role:             grouventity.MemberRole(row.Role),
		ProgressVisible:  row.ProgressVisible,
		MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
		JoinedAt:         row.JoinedAt.Time,
		InvitedAt:        timePtr(row.InvitedAt),
		Name:             row.DisplayName,
		Image:            textPtr(row.DisplayImage),
	}
}

// mapHistoryMemberRowBatch memetakan baris roster riwayat dari query batch
// (ListGroupMembersAllByGroupIDs) — semua anggota yang pernah ikut, aktif
// maupun keluar.
func mapHistoryMemberRowBatch(row generated.ListGroupMembersAllByGroupIDsRow) memberRow {
	return memberRow{
		UserID:           formatUUID(row.UserID),
		Role:             grouventity.MemberRole(row.Role),
		ProgressVisible:  row.ProgressVisible,
		MembershipStatus: grouventity.MembershipStatus(row.MembershipStatus),
		JoinedAt:         row.JoinedAt.Time,
		Name:             row.Name,
	}
}

// ---------------------------------------------------------------------------
// Pengelompokan hasil query batch.
//
// Query batch mengembalikan baris BANYAK grup dalam satu hasil; bagian ini
// memecahnya kembali per group_id. Sengaja dipisah sebagai fungsi murni atas
// baris mentah: pengelompokan adalah tempat paling rawan salah (baris grup B
// nyasar ke grup A, dan kartu riwayat menampilkan angka grup lain) tetapi tidak
// butuh database untuk diuji.
// ---------------------------------------------------------------------------

// groupActiveMemberRows memecah baris roster aktif/pending per group_id. Urutan
// dalam tiap grup dipertahankan apa adanya (query sudah mengurutkan
// group_id, joined_at).
func groupActiveMemberRows(rows []generated.ListActiveMemberRowsByGroupIDsRow) map[string][]memberRow {
	out := make(map[string][]memberRow)
	for _, row := range rows {
		groupID := formatUUID(row.GroupID)
		out[groupID] = append(out[groupID], mapActiveMemberRowBatch(row))
	}
	return out
}

// groupHistoryMemberRows memecah baris roster riwayat (aktif + keluar) per
// group_id.
func groupHistoryMemberRows(rows []generated.ListGroupMembersAllByGroupIDsRow) map[string][]memberRow {
	out := make(map[string][]memberRow)
	for _, row := range rows {
		groupID := formatUUID(row.GroupID)
		out[groupID] = append(out[groupID], mapHistoryMemberRowBatch(row))
	}
	return out
}

// groupRelaySlots memecah porsi per group_id, memakai mapper porsi yang sudah ada.
func groupRelaySlots(rows []generated.GroupRelaySlot) map[string][]RelaySlotRecord {
	out := make(map[string][]RelaySlotRecord)
	for _, rec := range mapRelaySlots(rows) {
		out[rec.GroupID] = append(out[rec.GroupID], rec)
	}
	return out
}

// groupRelaySlotCounts memecah sebaran status porsi per group_id.
func groupRelaySlotCounts(rows []generated.CountRelaySlotsByStatusForGroupIDsRow) map[string]map[grouventity.RelaySlotStatus]int {
	out := make(map[string]map[grouventity.RelaySlotStatus]int)
	for _, row := range rows {
		groupID := formatUUID(row.GroupID)
		if out[groupID] == nil {
			out[groupID] = make(map[grouventity.RelaySlotStatus]int)
		}
		out[groupID][grouventity.RelaySlotStatus(row.Status)] = int(row.Total)
	}
	return out
}

// relaySlotRecord adalah view persistence dari group_relay_slots.
type relaySlotRecord struct {
	ID            string
	GroupID       string
	AssigneeID    *string
	DayNumber     int
	ScheduledDate time.Time
	SlotStart     *time.Time
	SlotEnd       *time.Time
	StartSurah    int
	StartAyah     int
	EndSurah      int
	EndAyah       int
	Status        grouventity.RelaySlotStatus
	OpenForRelay  bool
	CompletedAt   *time.Time
	// AssigneeName & AssigneeImage adalah identitas pemegang porsi, di-JOIN dari
	// users pada query yang membutuhkannya (mis. papan giliran berpaginasi).
	// Kosong bila porsi belum punya pemegang atau query tidak menyertakannya.
	AssigneeName  *string
	AssigneeImage *string
}

func mapRelaySlotRecord(row generated.GroupRelaySlot) relaySlotRecord {
	rec := relaySlotRecord{
		ID:            formatUUID(row.ID),
		GroupID:       formatUUID(row.GroupID),
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		StartSurah:    int(row.StartSurah),
		StartAyah:     int(row.StartAyah),
		EndSurah:      int(row.EndSurah),
		EndAyah:       int(row.EndAyah),
		Status:        grouventity.RelaySlotStatus(row.Status),
		OpenForRelay:  row.OpenForRelay,
		CompletedAt:   timePtr(row.CompletedAt),
	}
	if row.AssigneeID.Valid {
		id := formatUUID(row.AssigneeID)
		rec.AssigneeID = &id
	}
	rec.SlotStart = timeOfDayPtr(row.SlotStart, row.ScheduledDate.Time)
	rec.SlotEnd = timeOfDayPtr(row.SlotEnd, row.ScheduledDate.Time)
	return rec
}

// mapRelaySlotPagedRow memetakan baris papan giliran berpaginasi. Ia sama dengan
// mapRelaySlotRecord, tetapi barisnya juga membawa identitas pemegang hasil
// LEFT JOIN users (assignee_name, assignee_image) — jadi satu halaman penuh
// cukup SATU query, tanpa menarik roster grup.
//
// Nama pemegang yang NULL di DB (mis. baris users tak ada — seharusnya tak
// terjadi berkat FK) diterjemahkan menjadi nil, sama seperti foto profil yang
// memang boleh kosong.
func mapRelaySlotPagedRow(row generated.ListRelaySlotsPagedRow) relaySlotRecord {
	rec := relaySlotRecord{
		ID:            formatUUID(row.ID),
		GroupID:       formatUUID(row.GroupID),
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		StartSurah:    int(row.StartSurah),
		StartAyah:     int(row.StartAyah),
		EndSurah:      int(row.EndSurah),
		EndAyah:       int(row.EndAyah),
		Status:        grouventity.RelaySlotStatus(row.Status),
		OpenForRelay:  row.OpenForRelay,
		CompletedAt:   timePtr(row.CompletedAt),
		AssigneeName:  textPtr(row.AssigneeName),
		AssigneeImage: textPtr(row.AssigneeImage),
	}
	if row.AssigneeID.Valid {
		id := formatUUID(row.AssigneeID)
		rec.AssigneeID = &id
	}
	rec.SlotStart = timeOfDayPtr(row.SlotStart, row.ScheduledDate.Time)
	rec.SlotEnd = timeOfDayPtr(row.SlotEnd, row.ScheduledDate.Time)
	return rec
}

// mapRelaySlotBoardRow memetakan baris potongan papan Detail
// (ListBoardRelaySlotsOnOrAfter). Sama seperti mapRelaySlotPagedRow: barisnya
// membawa identitas pemegang hasil LEFT JOIN users, supaya porsi 'done' milik
// pemegang yang sudah keluar tetap bisa menampilkan namanya.
func mapRelaySlotBoardRow(row generated.ListBoardRelaySlotsOnOrAfterRow) relaySlotRecord {
	rec := relaySlotRecord{
		ID:            formatUUID(row.ID),
		GroupID:       formatUUID(row.GroupID),
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		StartSurah:    int(row.StartSurah),
		StartAyah:     int(row.StartAyah),
		EndSurah:      int(row.EndSurah),
		EndAyah:       int(row.EndAyah),
		Status:        grouventity.RelaySlotStatus(row.Status),
		OpenForRelay:  row.OpenForRelay,
		CompletedAt:   timePtr(row.CompletedAt),
		AssigneeName:  textPtr(row.AssigneeName),
		AssigneeImage: textPtr(row.AssigneeImage),
	}
	if row.AssigneeID.Valid {
		id := formatUUID(row.AssigneeID)
		rec.AssigneeID = &id
	}
	rec.SlotStart = timeOfDayPtr(row.SlotStart, row.ScheduledDate.Time)
	rec.SlotEnd = timeOfDayPtr(row.SlotEnd, row.ScheduledDate.Time)
	return rec
}

// mapRelaySlotUpcomingRow memetakan baris pelengkap papan Detail
// (ListMyUpcomingRelaySlots). Barisnya juga membawa identitas pemegang
// (LEFT JOIN users).
func mapRelaySlotUpcomingRow(row generated.ListMyUpcomingRelaySlotsRow) relaySlotRecord {
	rec := relaySlotRecord{
		ID:            formatUUID(row.ID),
		GroupID:       formatUUID(row.GroupID),
		DayNumber:     int(row.DayNumber),
		ScheduledDate: row.ScheduledDate.Time,
		StartSurah:    int(row.StartSurah),
		StartAyah:     int(row.StartAyah),
		EndSurah:      int(row.EndSurah),
		EndAyah:       int(row.EndAyah),
		Status:        grouventity.RelaySlotStatus(row.Status),
		OpenForRelay:  row.OpenForRelay,
		CompletedAt:   timePtr(row.CompletedAt),
		AssigneeName:  textPtr(row.AssigneeName),
		AssigneeImage: textPtr(row.AssigneeImage),
	}
	if row.AssigneeID.Valid {
		id := formatUUID(row.AssigneeID)
		rec.AssigneeID = &id
	}
	rec.SlotStart = timeOfDayPtr(row.SlotStart, row.ScheduledDate.Time)
	rec.SlotEnd = timeOfDayPtr(row.SlotEnd, row.ScheduledDate.Time)
	return rec
}

// inviteRecord adalah view persistence dari group_invites.
type inviteRecord struct {
	ID        string
	GroupID   string
	Code      string
	ExpiresAt time.Time
	IsClosed  bool
	ClosedAt  *time.Time
	CreatedAt time.Time
}

func mapInviteRecord(row generated.GroupInvite) inviteRecord {
	return inviteRecord{
		ID:        formatUUID(row.ID),
		GroupID:   formatUUID(row.GroupID),
		Code:      row.Code,
		ExpiresAt: row.ExpiresAt.Time,
		IsClosed:  row.IsClosed,
		ClosedAt:  timePtr(row.ClosedAt),
		CreatedAt: row.CreatedAt.Time,
	}
}

// dateOnlyString merender tanggal sebagai "YYYY-MM-DD".
func dateOnlyString(value time.Time) string {
	return value.Format("2006-01-02")
}

// mapHistoryGroup merakit groupRecord dari kolom grup pada baris history (yang
// memuat kolom khatam_groups yang sama, plus kolom keanggotaan).
func mapHistoryGroup(id, hostUserID pgtype.UUID, name, mode, timezone string, startDate, targetDate time.Time, isStarted bool, status string, lastActivity time.Time) groupRecord {
	return groupRecord{
		ID:           formatUUID(id),
		HostUserID:   formatUUID(hostUserID),
		Name:         name,
		Mode:         grouventity.GroupMode(mode),
		HostTimezone: timezone,
		StartDate:    startDate,
		TargetDate:   targetDate,
		IsStarted:    isStarted,
		Status:       grouventity.GroupStatus(status),
		LastActivity: lastActivity,
	}
}

// relaySlotUpdate adalah satu perubahan porsi yang belum selesai saat
// rekalkulasi komposisi (BR-GROUP-10). Mengubah pemegang dan rentang ayat,
// melepas flag terbuka, dan mengembalikan status ke scheduled.
type relaySlotUpdate struct {
	ID           string
	AssigneeID   *string
	StartSurah   int
	StartAyah    int
	EndSurah     int
	EndAyah      int
	OpenForRelay bool
	Status       grouventity.RelaySlotStatus
	UpdatedAt    time.Time
}

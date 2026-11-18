package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/pkg/readingsource"
	"qurafy-services/pkg/requestid"
)

// sessionRepository adalah akses storage sesi baca grup (reading_sessions
// scope='group'). Riwayat dibaca lewat group_id/relay_slot_id; BR-GROUP-12.
type sessionRepository struct {
	pool *pgxpool.Pool
}

// NewSessionRepository builds the group reading session store.
func NewSessionRepository(pool *pgxpool.Pool) SessionRepository {
	return &sessionRepository{pool: pool}
}

func (r *sessionRepository) Create(ctx context.Context, session SessionRecord) (SessionRecord, error) {
	id, err := parseUUID(session.ID)
	if err != nil {
		return SessionRecord{}, err
	}
	groupID, err := parseUUID(session.GroupID)
	if err != nil {
		return SessionRecord{}, err
	}
	slotID, err := parseUUID(session.SlotID)
	if err != nil {
		return SessionRecord{}, err
	}

	var requestID pgtype.UUID
	if session.RequestID != nil {
		// Sebelumnya nilai non-UUID dibuang diam-diam (kolom jadi NULL), yang
		// membuat retry klien kehilangan idempotensinya tanpa error. Sekarang
		// di-hash menjadi UUID deterministik, sama seperti domain khatam.
		if canonical, ok := requestid.Canonical(*session.RequestID); ok {
			if parsed, err := parseUUID(canonical); err == nil {
				requestID = parsed
			}
		}
	}

	row, err := generated.New(r.pool).InsertGroupReadingSession(ctx, generated.InsertGroupReadingSessionParams{
		ID:              id,
		GroupID:         groupID,
		RelaySlotID:     slotID,
		StartPosition:   marshalPosition(session.Start),
		EndPosition:     marshalPosition(session.End),
		StartedAt:       timestamptz(session.StartedAt),
		EndedAt:         timestamptzPtr(session.EndedAt),
		DurationSeconds: int4(&session.DurationSeconds),
		ReadingSource:   string(session.ReadingSource),
		RequestID:       requestID,
	})
	if err != nil {
		return SessionRecord{}, err
	}

	return mapSessionRecord(row), nil
}

func (r *sessionRepository) FindByGroup(ctx context.Context, groupID string) ([]SessionRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindGroupReadingSessionsByGroup(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapSessionRecords(rows), nil
}

func (r *sessionRepository) FindByGroupRange(ctx context.Context, groupID string, from, to time.Time) ([]SessionRecord, error) {
	parsed, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindGroupReadingSessionsByGroupRange(ctx, generated.FindGroupReadingSessionsByGroupRangeParams{
		GroupID: parsed,
		Column2: timestamptz(from),
		Column3: timestamptz(to),
	})
	if err != nil {
		return nil, err
	}

	return mapSessionRecords(rows), nil
}

func (r *sessionRepository) FindBySlot(ctx context.Context, groupID, slotID string) ([]SessionRecord, error) {
	parsedGroup, err := parseUUID(groupID)
	if err != nil {
		return nil, err
	}
	parsedSlot, err := parseUUID(slotID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindGroupReadingSessionsBySlot(ctx, generated.FindGroupReadingSessionsBySlotParams{
		GroupID:     parsedGroup,
		RelaySlotID: parsedSlot,
	})
	if err != nil {
		return nil, err
	}

	return mapSessionRecords(rows), nil
}

func mapSessionRecords(rows []generated.ReadingSession) []SessionRecord {
	out := make([]SessionRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapSessionRecord(row))
	}
	return out
}

func mapSessionRecord(row generated.ReadingSession) SessionRecord {
	rec := SessionRecord{
		ID:              formatUUID(row.ID),
		GroupID:         formatUUID(row.GroupID),
		SlotID:          formatUUID(row.RelaySlotID),
		Start:           unmarshalPosition(row.StartPosition),
		End:             unmarshalPosition(row.EndPosition),
		StartedAt:       row.StartedAt.Time,
		EndedAt:         timePtr(row.EndedAt),
		DurationSeconds: int4Value(row.DurationSeconds),
		ReadingSource:   readingsource.Source(row.ReadingSource),
		CreatedAt:       row.CreatedAt.Time,
	}
	if row.RequestID.Valid {
		id := formatUUID(row.RequestID)
		rec.RequestID = &id
	}
	return rec
}

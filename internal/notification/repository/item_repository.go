package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/notification/entity"
)

type itemRepository struct {
	pool *pgxpool.Pool
}

// NewItemRepository builds the notification list store over the connection pool.
func NewItemRepository(pool *pgxpool.Pool) ItemRepository {
	return &itemRepository{pool: pool}
}

func (r *itemRepository) Create(ctx context.Context, item entity.Item) (entity.Item, bool, error) {
	parsedUser, err := parseUUID(item.UserID)
	if err != nil {
		return entity.Item{}, false, err
	}

	row, err := generated.New(r.pool).CreateNotificationItem(ctx, generated.CreateNotificationItemParams{
		UserID:     parsedUser,
		Category:   string(item.Category),
		Kind:       string(item.Kind),
		LocalDate:  date(item.LocalDate),
		Title:      item.Title,
		Body:       item.Body,
		Payload:    encodePayload(item.Payload),
		SourceID:   optionalUUID(item.SourceID),
		DedupKey:   item.DedupKey,
		PushStatus: string(item.PushStatus),
		PushedAt:   optionalTimestamptz(item.PushedAt),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// The dedup key was already taken, so this emission already happened.
			return entity.Item{}, false, nil
		}

		return entity.Item{}, false, err
	}

	return mapItem(row), true, nil
}

func (r *itemRepository) CreateDailyVerseRows(ctx context.Context, userIDs []string, verse entity.DailyVerse, localDate time.Time, payload map[string]string, dedupKey string) (int, error) {
	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return 0, err
	}

	affected, err := generated.New(r.pool).CreateDailyVerseRows(ctx, generated.CreateDailyVerseRowsParams{
		UserIds:   parsed,
		Category:  string(entity.CategoryHikmah),
		Kind:      string(entity.KindDailyVerse),
		LocalDate: date(localDate),
		Title:     verse.PushTitle,
		Body:      verse.PushBody,
		Payload:   encodePayload(payload),
		DedupKey:  dedupKey,
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *itemRepository) CreateGroupTurnRows(ctx context.Context, params CreateGroupTurnRowsParams) (int, error) {
	userIDs, err := parseUUIDs(groupTurnUserIDs(params.Rows))
	if err != nil {
		return 0, err
	}

	localDates := make([]pgtype.Date, 0, len(params.Rows))
	dedupKeys := make([]string, 0, len(params.Rows))

	for _, row := range params.Rows {
		localDates = append(localDates, date(row.LocalDate))
		dedupKeys = append(dedupKeys, row.DedupKey)
	}

	affected, err := generated.New(r.pool).CreateGroupTurnRows(ctx, generated.CreateGroupTurnRowsParams{
		Category:   string(params.Category),
		Kind:       string(params.Kind),
		Title:      params.Title,
		Body:       params.Body,
		Payload:    encodePayload(params.Payload),
		SourceID:   optionalUUID(&params.SourceID),
		UserIds:    userIDs,
		LocalDates: localDates,
		DedupKeys:  dedupKeys,
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *itemRepository) List(ctx context.Context, userID string, filter ListFilter) ([]entity.Item, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListNotificationItems(ctx, generated.ListNotificationItemsParams{
		UserID:     parsed,
		Category:   categoryValue(filter.Category),
		UnreadOnly: filter.UnreadOnly,
		Limit:      int32(filter.Limit),
		Offset:     int32(filter.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]entity.Item, 0, len(rows))

	for _, row := range rows {
		items = append(items, mapItem(row))
	}

	return items, nil
}

func (r *itemRepository) Count(ctx context.Context, userID string, filter ListFilter) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountNotificationItems(ctx, generated.CountNotificationItemsParams{
		UserID:     parsed,
		Category:   categoryValue(filter.Category),
		UnreadOnly: filter.UnreadOnly,
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *itemRepository) MarkRead(ctx context.Context, id string, userID string, at time.Time) (int, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return 0, err
	}

	parsedUser, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	affected, err := generated.New(r.pool).MarkNotificationRead(ctx, generated.MarkNotificationReadParams{
		ID:     parsedID,
		UserID: parsedUser,
		ReadAt: timestamptz(at),
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *itemRepository) MarkUnread(ctx context.Context, id string, userID string) (int, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return 0, err
	}

	parsedUser, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	affected, err := generated.New(r.pool).MarkNotificationUnread(ctx, generated.MarkNotificationUnreadParams{
		ID:     parsedID,
		UserID: parsedUser,
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *itemRepository) MarkAllRead(ctx context.Context, userID string, at time.Time, category *entity.Category) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	affected, err := generated.New(r.pool).MarkAllNotificationsRead(ctx, generated.MarkAllNotificationsReadParams{
		UserID:   parsed,
		ReadAt:   timestamptz(at),
		Category: categoryValue(category),
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *itemRepository) CountUnread(ctx context.Context, userID string) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountUnreadNotifications(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *itemRepository) CountUnreadByCategory(ctx context.Context, userID string) (map[entity.Category]int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountUnreadNotificationsByCategory(ctx, parsed)
	if err != nil {
		return nil, err
	}

	counts := make(map[entity.Category]int, len(entity.FilterableCategories()))

	for _, category := range entity.FilterableCategories() {
		counts[category] = 0
	}

	for _, row := range rows {
		counts[entity.Category(row.Category)] = int(row.Unread)
	}

	return counts, nil
}

func (r *itemRepository) ListPendingPush(ctx context.Context, limit int) ([]entity.Item, error) {
	rows, err := generated.New(r.pool).ListPendingPushItems(ctx, int32(limit))
	if err != nil {
		return nil, err
	}

	items := make([]entity.Item, 0, len(rows))

	for _, row := range rows {
		items = append(items, mapItem(row))
	}

	return items, nil
}

func (r *itemRepository) CountSystemPushesByUserAndDate(ctx context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error) {
	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountSystemPushesByUserAndDate(ctx, generated.CountSystemPushesByUserAndDateParams{
		Column1:   parsed,
		LocalDate: date(from),
	})
	if err != nil {
		return nil, err
	}

	counts := make(map[string]map[string]int, len(rows))

	for _, row := range rows {
		userID := formatUUID(row.UserID)

		if counts[userID] == nil {
			counts[userID] = map[string]int{}
		}

		counts[userID][row.LocalDate.Time.Format("2006-01-02")] = int(row.Sent)
	}

	return counts, nil
}

func (r *itemRepository) CountGroupPushesByUserAndDate(ctx context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error) {
	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).CountGroupPushesByUserAndDate(ctx, generated.CountGroupPushesByUserAndDateParams{
		Column1:   parsed,
		LocalDate: date(from),
	})
	if err != nil {
		return nil, err
	}

	counts := make(map[string]map[string]int, len(rows))

	for _, row := range rows {
		userID := formatUUID(row.UserID)

		if counts[userID] == nil {
			counts[userID] = map[string]int{}
		}

		counts[userID][row.LocalDate.Time.Format("2006-01-02")] = int(row.Sent)
	}

	return counts, nil
}

func (r *itemRepository) MarkPushed(ctx context.Context, id string, providerMessageID string, deviceCount int, at time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	var messageID *string
	if providerMessageID != "" {
		messageID = &providerMessageID
	}

	return generated.New(r.pool).MarkNotificationPushed(ctx, generated.MarkNotificationPushedParams{
		ID:                parsed,
		PushedAt:          timestamptz(at),
		ProviderMessageID: text(messageID),
		DeviceCount:       int32(deviceCount),
	})
}

func (r *itemRepository) MarkPushFailed(ctx context.Context, id string) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).MarkNotificationPushFailed(ctx, parsed)
}

func (r *itemRepository) MarkPushTerminal(ctx context.Context, id string, status entity.PushStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).MarkNotificationPushTerminal(ctx, generated.MarkNotificationPushTerminalParams{
		ID:         parsed,
		PushStatus: string(status),
	})
}

func (r *itemRepository) DeleteOlderThan(ctx context.Context, before time.Time, limit int) (int, error) {
	affected, err := generated.New(r.pool).DeleteNotificationItemsOlderThan(ctx, generated.DeleteNotificationItemsOlderThanParams{
		CreatedAt: timestamptz(before),
		Limit:     int32(limit),
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

// categoryValue turns an optional category into the nullable text the query
// expects. A nil category means "every category", which the SQL expresses as a
// NULL comparison rather than as an empty string.
func categoryValue(category *entity.Category) pgtype.Text {
	if category == nil {
		return pgtype.Text{}
	}

	return pgtype.Text{String: string(*category), Valid: true}
}

// optionalUUID maps a soft reference onto the nullable uuid column. A reference
// that will not parse is stored as absent rather than failing the insert: the
// row is a list entry, and losing it over a bad pointer would be worse than
// losing the pointer.
func optionalUUID(value *string) pgtype.UUID {
	if value == nil || *value == "" {
		return pgtype.UUID{}
	}

	parsed, err := parseUUID(*value)
	if err != nil {
		return pgtype.UUID{}
	}

	return parsed
}

// groupTurnUserIDs extracts the readers from a batch of turn rows, in order.
func groupTurnUserIDs(rows []GroupTurnRow) []string {
	userIDs := make([]string, 0, len(rows))

	for _, row := range rows {
		userIDs = append(userIDs, row.UserID)
	}

	return userIDs
}

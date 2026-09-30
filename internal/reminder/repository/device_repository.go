package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/reminder/entity"
)

type deviceRepository struct {
	pool *pgxpool.Pool
}

// NewDeviceRepository builds the push device store over the connection pool.
func NewDeviceRepository(pool *pgxpool.Pool) DeviceRepository {
	return &deviceRepository{pool: pool}
}

func (r *deviceRepository) Upsert(ctx context.Context, device entity.UserDevice) (entity.UserDevice, error) {
	parsed, err := parseUUID(device.UserID)
	if err != nil {
		return entity.UserDevice{}, err
	}

	row, err := generated.New(r.pool).UpsertUserDevice(ctx, generated.UpsertUserDeviceParams{
		UserID:   parsed,
		Token:    device.Token,
		Platform: string(device.Platform),
		DeviceID: text(device.DeviceID),
	})
	if err != nil {
		return entity.UserDevice{}, err
	}

	return mapDevice(row), nil
}

func (r *deviceRepository) Deactivate(ctx context.Context, userID string, token string) error {
	parsed, err := parseUUID(userID)
	if err != nil {
		return err
	}

	_, err = generated.New(r.pool).DeactivateUserDevice(ctx, generated.DeactivateUserDeviceParams{
		UserID: parsed,
		Token:  token,
	})

	return err
}

func (r *deviceRepository) FindActiveByUserID(ctx context.Context, userID string) ([]entity.UserDevice, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindActiveUserDevices(ctx, parsed)
	if err != nil {
		return nil, err
	}

	devices := make([]entity.UserDevice, 0, len(rows))

	for _, row := range rows {
		devices = append(devices, mapDevice(row))
	}

	return devices, nil
}

func (r *deviceRepository) FindActiveByUserIDs(ctx context.Context, userIDs []string) (map[string][]entity.UserDevice, error) {
	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListActiveUserDevicesByUserIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	devices := make(map[string][]entity.UserDevice, len(rows))

	for _, row := range rows {
		userID := formatUUID(row.UserID)
		devices[userID] = append(devices[userID], mapDevice(row))
	}

	return devices, nil
}

func (r *deviceRepository) MarkInvalid(ctx context.Context, tokens []string) (int, error) {
	if len(tokens) == 0 {
		return 0, nil
	}

	affected, err := generated.New(r.pool).MarkUserDevicesInvalid(ctx, tokens)
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

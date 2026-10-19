-- +goose Up
CREATE INDEX IF NOT EXISTS idx_plan_schedules_scheduled_date
    ON plan_schedules(scheduled_date);

-- +goose Down
DROP INDEX IF EXISTS idx_plan_schedules_scheduled_date;

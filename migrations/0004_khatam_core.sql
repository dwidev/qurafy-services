-- +goose Up
CREATE TABLE khatam_plans (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT,
    start_position JSONB NOT NULL,
    start_source TEXT NOT NULL DEFAULT 'manual' CHECK (start_source IN ('manual', 'scan')),
    start_date DATE NOT NULL,
    target_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_khatam_plans_one_active_per_user
    ON khatam_plans(user_id)
    WHERE status = 'active';

CREATE INDEX idx_khatam_plans_user_id ON khatam_plans(user_id);

CREATE TABLE plan_schedules (
    id UUID PRIMARY KEY,
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    day_number INTEGER NOT NULL,
    scheduled_date DATE NOT NULL,
    start_position JSONB NOT NULL,
    end_position JSONB NOT NULL,
    status TEXT CHECK (status IN ('completed', 'missed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (plan_id, day_number)
);

CREATE INDEX idx_plan_schedules_plan_date ON plan_schedules(plan_id, scheduled_date);

CREATE TABLE reading_sessions (
    id UUID PRIMARY KEY,
    schedule_id UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    start_position JSONB NOT NULL,
    end_position JSONB,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at TIMESTAMPTZ,
    duration_seconds INTEGER,
    request_id UUID UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reading_sessions_schedule_id ON reading_sessions(schedule_id);
CREATE INDEX idx_reading_sessions_request_id ON reading_sessions(request_id);

CREATE TABLE idempotency_keys (
    request_id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint TEXT NOT NULL,
    response_body JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_idempotency_keys_created_at ON idempotency_keys(created_at);

-- +goose Down
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS reading_sessions;
DROP TABLE IF EXISTS plan_schedules;
DROP TABLE IF EXISTS khatam_plans;

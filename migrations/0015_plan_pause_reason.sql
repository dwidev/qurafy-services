-- +goose Up
-- +goose StatementBegin
ALTER TABLE plan_pauses
ADD COLUMN IF NOT EXISTS reason_code TEXT NULL;

ALTER TABLE plan_pauses
ADD COLUMN IF NOT EXISTS reason_note TEXT NULL;

ALTER TABLE plan_pauses
ADD CONSTRAINT ck_plan_pauses_reason_code
CHECK (reason_code IS NULL OR reason_code IN ('sick', 'travel', 'postpartum', 'work', 'other'));

ALTER TABLE plan_pauses
ADD CONSTRAINT ck_plan_pauses_reason_note_length
CHECK (reason_note IS NULL OR char_length(reason_note) <= 280);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE plan_pauses
DROP CONSTRAINT IF EXISTS ck_plan_pauses_reason_note_length;

ALTER TABLE plan_pauses
DROP CONSTRAINT IF EXISTS ck_plan_pauses_reason_code;

ALTER TABLE plan_pauses
DROP COLUMN IF EXISTS reason_note;

ALTER TABLE plan_pauses
DROP COLUMN IF EXISTS reason_code;
-- +goose StatementEnd

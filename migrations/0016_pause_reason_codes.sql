-- +goose Up
-- +goose StatementBegin
ALTER TABLE plan_pauses
DROP CONSTRAINT IF EXISTS ck_plan_pauses_reason_code;

ALTER TABLE plan_pauses
ADD CONSTRAINT ck_plan_pauses_reason_code
CHECK (
    reason_code IS NULL
    OR reason_code IN ('sick', 'travel', 'work', 'menstruation', 'family', 'rest', 'other', 'postpartum')
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE plan_pauses
DROP CONSTRAINT IF EXISTS ck_plan_pauses_reason_code;

ALTER TABLE plan_pauses
ADD CONSTRAINT ck_plan_pauses_reason_code
CHECK (reason_code IS NULL OR reason_code IN ('sick', 'travel', 'postpartum', 'work', 'other'));
-- +goose StatementEnd

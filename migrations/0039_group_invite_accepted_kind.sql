-- +goose Up
-- +goose StatementBegin
-- Notifikasi "undangan diterima" (group_invite_accepted). Berbeda dari
-- group_member_joined: event ini khusus ketika anggota MENERIMA undangan saat
-- grup BELUM dimulai, dan hanya dikirim ke HOST. Wording-nya pun beda — join
-- biasa mengabarkan "porsi bacaan sudah diperbarui", yang tidak masuk akal saat
-- grup belum berjalan (belum ada porsi). Detail: docs/features/group-notifications.md §10.3.
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap',
    'group_turn_today', 'group_relay_opened',
    'group_member_joined', 'group_completed',
    'group_invite_accepted'
));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap',
    'group_turn_today', 'group_relay_opened',
    'group_member_joined', 'group_completed'
));
-- +goose StatementEnd

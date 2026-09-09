-- +goose Up
ALTER TABLE users RENAME COLUMN google_id TO firebase_uid;

-- +goose Down
ALTER TABLE users RENAME COLUMN firebase_uid TO google_id;

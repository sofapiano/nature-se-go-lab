-- +goose Up
ALTER TABLE notifier.inbox ADD COLUMN traceparent text;

-- +goose Down
ALTER TABLE notifier.inbox DROP COLUMN IF EXISTS traceparent;
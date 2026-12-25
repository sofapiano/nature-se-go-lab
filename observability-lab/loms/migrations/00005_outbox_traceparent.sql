-- +goose Up
ALTER TABLE loms.outbox ADD COLUMN traceparent text;

-- +goose Down
ALTER TABLE loms.outbox DROP COLUMN IF EXISTS traceparent;
-- +goose Up
ALTER TABLE notifier.inbox ADD COLUMN sequence bigint;

-- +goose StatementBegin
WITH numbered AS (
    SELECT event_id,
           row_number() OVER (PARTITION BY order_id ORDER BY created_at, event_id) AS rn
    FROM notifier.inbox
)
UPDATE notifier.inbox i
SET sequence = n.rn
FROM numbered n
WHERE i.event_id = n.event_id;
-- +goose StatementEnd

ALTER TABLE notifier.inbox ALTER COLUMN sequence SET NOT NULL;
CREATE UNIQUE INDEX inbox_order_sequence ON notifier.inbox (order_id, sequence);

-- +goose Down
DROP INDEX IF EXISTS notifier.inbox_order_sequence;
ALTER TABLE notifier.inbox DROP COLUMN IF EXISTS sequence;
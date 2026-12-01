-- +goose Up
ALTER TABLE loms.outbox ADD COLUMN sequence bigint;

-- +goose StatementBegin
WITH numbered AS (
    SELECT event_id,
           row_number() OVER (PARTITION BY order_id ORDER BY created_at, event_id) AS rn
    FROM loms.outbox
)
UPDATE loms.outbox o
SET sequence = n.rn
FROM numbered n
WHERE o.event_id = n.event_id;
-- +goose StatementEnd

ALTER TABLE loms.outbox ALTER COLUMN sequence SET NOT NULL;
CREATE UNIQUE INDEX outbox_order_sequence ON loms.outbox (order_id, sequence);

-- +goose Down
DROP INDEX IF EXISTS loms.outbox_order_sequence;
ALTER TABLE loms.outbox DROP COLUMN IF EXISTS sequence;
-- +goose Up
ALTER TABLE outbox ADD COLUMN sequence bigint;

-- +goose StatementBegin
WITH numbered AS (
    SELECT event_id,
           row_number() OVER (PARTITION BY order_id ORDER BY event_id) AS rn
    FROM outbox
)
UPDATE outbox o
SET sequence = n.rn
FROM numbered n
WHERE o.event_id = n.event_id;
-- +goose StatementEnd

ALTER TABLE outbox ALTER COLUMN sequence SET NOT NULL;
CREATE UNIQUE INDEX outbox_order_sequence ON outbox (order_id, sequence);

-- +goose Down
DROP INDEX IF EXISTS outbox_order_sequence;
ALTER TABLE outbox DROP COLUMN IF EXISTS sequence;
package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/db"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

type postgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *postgresRepository {
	return &postgresRepository{pool: pool}
}

// isDuplicateSequence: другой event_id занял тот же (order_id, sequence) — это дубль.
func isDuplicateSequence(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "inbox_order_sequence"
}

// Save регистрирует событие. Повтор с тем же event_id и payload — идемпотентный no-op;
// тот же event_id с другим payload — конфликт. Другой event_id с тем же
// (order_id, sequence) — конфликт слота.
// sequence == 0 (legacy gRPC-вход) → номер назначает БД как MAX+1 по заказу.
//
// traceparent пишется один раз при вставке и НЕ участвует в проверке конфликта:
// повтор того же события с другим контекстом трассировки остаётся идемпотентным.
func (r *postgresRepository) Save(ctx context.Context, e entity.InboxEvent) error {
	exec := db.GetExecutor(ctx, r.pool)
	tag, err := exec.Exec(ctx, `
		INSERT INTO notifier.inbox (event_id, order_id, user_id, status, state, sequence, traceparent)
		VALUES ($1, $2, $3, $4, 'pending',
			COALESCE(NULLIF($5::bigint, 0),
				(SELECT COALESCE(MAX(sequence), 0) + 1 FROM notifier.inbox WHERE order_id = $6::varchar)),
			NULLIF($7::text, ''))
		ON CONFLICT (event_id) DO UPDATE
		SET event_id = EXCLUDED.event_id
		WHERE LOWER(notifier.inbox.order_id) = LOWER(EXCLUDED.order_id)
		  AND LOWER(notifier.inbox.user_id) = LOWER(EXCLUDED.user_id)
		  AND LOWER(notifier.inbox.status) = LOWER(EXCLUDED.status)
		  AND (notifier.inbox.sequence = EXCLUDED.sequence OR NULLIF($5::bigint, 0) IS NULL)
	`, e.EventID, e.OrderID, e.UserID, e.Status, e.Sequence, e.OrderID, obs.Traceparent(ctx))
	if err != nil {
		if isDuplicateSequence(err) {
			return fmt.Errorf("%w: sequence already taken", entity.ErrConflict)
		}
		return fmt.Errorf("save inbox event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrConflict
	}
	return nil
}

// SaveSkipped регистрирует событие, у которого на момент приёма нет привязки:
// оно сразу попадает в processed, поэтому последующее появление чата не приведёт
// к запоздалой доставке. Повтор с тем же payload остаётся идемпотентным.
func (r *postgresRepository) SaveSkipped(ctx context.Context, e entity.InboxEvent) error {
	exec := db.GetExecutor(ctx, r.pool)
	tag, err := exec.Exec(ctx, `
		INSERT INTO notifier.inbox (event_id, order_id, user_id, status, state, sequence, traceparent)
		VALUES ($1, $2, $3, $4, 'processed',
			COALESCE(NULLIF($5::bigint, 0),
				(SELECT COALESCE(MAX(sequence), 0) + 1 FROM notifier.inbox WHERE order_id = $2::varchar)),
			NULLIF($6::text, ''))
		ON CONFLICT (event_id) DO UPDATE
		SET event_id = EXCLUDED.event_id
		WHERE LOWER(notifier.inbox.order_id) = LOWER(EXCLUDED.order_id)
		  AND LOWER(notifier.inbox.user_id) = LOWER(EXCLUDED.user_id)
		  AND LOWER(notifier.inbox.status) = LOWER(EXCLUDED.status)
		  AND (notifier.inbox.sequence = EXCLUDED.sequence OR NULLIF($5::bigint, 0) IS NULL)
	`, e.EventID, e.OrderID, e.UserID, e.Status, e.Sequence, obs.Traceparent(ctx))
	if err != nil {
		if isDuplicateSequence(err) {
			return fmt.Errorf("%w: sequence already taken", entity.ErrConflict)
		}
		return fmt.Errorf("save inbox event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrConflict
	}
	return nil
}

// Claim захватывает пакет задач и ставит lease. SKIP LOCKED позволяет нескольким
// воркерам разбирать разные события без блокировок. Просроченный lease возвращается в работу.
//
// Порядок доставки: событие готово, только если все предыдущие sequence своего
// заказа уже processed. Пропущенный номер «ждём», перепрыгнуть через него нельзя.
// Условие correlated по order_id, поэтому заказы независимы: застрявший заказ A
// не блокирует заказ B.
func (r *postgresRepository) Claim(ctx context.Context, limit int) ([]entity.InboxEvent, error) {
	exec := db.GetExecutor(ctx, r.pool)
	rows, err := exec.Query(ctx, `
		UPDATE notifier.inbox
		SET state = 'in_progress',
		    lease_until = NOW() + INTERVAL '30 seconds',
		    attempts = attempts + 1,
		    updated_at = NOW()
		WHERE event_id IN (
			SELECT i.event_id FROM notifier.inbox i
			WHERE i.state <> 'processed'
			  AND (i.lease_until IS NULL OR i.lease_until < NOW())
			  AND i.sequence = (
					SELECT count(*) FROM notifier.inbox p
					WHERE p.order_id = i.order_id
					  AND p.state = 'processed'
					  AND p.sequence < i.sequence
			  ) + 1
			ORDER BY i.created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING event_id, order_id, user_id, status, lease_until, attempts, sequence,
			COALESCE(traceparent, '')
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("claim inbox events: %w", err)
	}
	defer rows.Close()

	var events []entity.InboxEvent
	for rows.Next() {
		var e entity.InboxEvent
		if err := rows.Scan(&e.EventID, &e.OrderID, &e.UserID, &e.Status, &e.LeaseUntil,
			&e.Attempts, &e.Sequence, &e.Traceparent); err != nil {
			return nil, fmt.Errorf("scan inbox event: %w", err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}
	return events, nil
}

// MarkProcessed закрывает задачу. lease_until — fencing-токен.
func (r *postgresRepository) MarkProcessed(ctx context.Context, eventID string, lease time.Time) error {
	exec := db.GetExecutor(ctx, r.pool)
	_, err := exec.Exec(ctx, `
		UPDATE notifier.inbox
		SET state = 'processed', lease_until = NULL, updated_at = NOW()
		WHERE event_id = $1 AND lease_until = $2 AND state = 'in_progress'
	`, eventID, lease)
	return err
}

// MarkRetry планирует повтор: возвращает задачу в pending с отложенным lease.
func (r *postgresRepository) MarkRetry(ctx context.Context, eventID string, lease time.Time, backoffSec int, errMsg string) error {
	exec := db.GetExecutor(ctx, r.pool)
	_, err := exec.Exec(ctx, `
		UPDATE notifier.inbox
		SET state = 'pending',
		    lease_until = NOW() + make_interval(secs => $2),
		    last_error = $3,
		    updated_at = NOW()
		WHERE event_id = $1 AND lease_until = $4 AND state = 'in_progress'
	`, eventID, backoffSec, errMsg, lease)
	return err
}

// PendingCount — сколько сообщений ещё не доставлено (state <> 'processed').
// Сигнал Saturation для доставки: во время инцидента у Алисы он растёт,
// а после восстановления возвращается к нулю.
func (r *postgresRepository) PendingCount(ctx context.Context) (float64, error) {
	exec := db.GetExecutor(ctx, r.pool)

	var pending float64
	err := exec.QueryRow(ctx, `
		SELECT count(*)::float8 FROM notifier.inbox WHERE state <> 'processed'
	`).Scan(&pending)
	if err != nil {
		return 0, fmt.Errorf("inbox pending count: %w", err)
	}
	return pending, nil
}

package inbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/db"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

const testTraceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func newCtx(t *testing.T) (context.Context, pgxmock.PgxPoolIface) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	t.Cleanup(mock.Close)
	return db.ContextWithTx(context.Background(), mock), mock
}

func withTestSpan(t *testing.T, ctx context.Context) context.Context {
	t.Helper()
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	tid, err := trace.TraceIDFromHex("0af7651916cd43dd8448eb211c80319c")
	require.NoError(t, err)
	sid, err := trace.SpanIDFromHex("b7ad6b7169203331")
	require.NoError(t, err)

	return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
	}))
}

func TestPostgresSave(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Седьмой параметр — traceparent; span в ctx нет → "" → NULL.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, "").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_WritesTraceparentFromContext(t *testing.T) {
	ctx, mock := newCtx(t)
	ctx = withTestSpan(t, ctx)

	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Контекст пришёл из Kafka headers через ctx консьюмера и пишется отдельной колонкой.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, testTraceparent).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_Error(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, "").
		WillReturnError(errors.New("db down"))
	err := NewPostgres(nil).Save(ctx, ev)
	require.ErrorContains(t, err, "save inbox event")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_IdempotentSamePayload(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Совпадающий payload: ON CONFLICT DO UPDATE (no-op) затрагивает 1 строку.
	// traceparent в проверке конфликта НЕ участвует.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, "").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_IdempotentWithDifferentTraceparent(t *testing.T) {
	ctx, mock := newCtx(t)
	ctx = withTestSpan(t, ctx)

	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Тот же бизнес-payload, другой контекст трассировки: дедупликация обязана
	// остаться идемпотентной — WHERE сравнивает только бизнес-поля.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, testTraceparent).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_ConflictChangedPayload(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Другой payload под тем же event_id: WHERE не совпал -> 0 строк -> конфликт.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, ev.OrderID, "").
		WillReturnResult(pgxmock.NewResult("INSERT", 0))
	err := NewPostgres(nil).Save(ctx, ev)
	require.ErrorIs(t, err, entity.ErrConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSaveSkipped(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.InboxEvent{EventID: "e-1", OrderID: "o-1", UserID: "u-1", Status: "paid"}
	// Путь intake: привязки ещё нет → сразу processed. Здесь шесть параметров:
	// подзапрос по sequence переиспользует $2 (order_id), $6 — traceparent.
	mock.ExpectExec("INSERT INTO notifier.inbox").
		WithArgs(ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence, "").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	require.NoError(t, NewPostgres(nil).SaveSkipped(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresClaim(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("UPDATE notifier.inbox").WithArgs(5).
		WillReturnRows(pgxmock.NewRows(
			[]string{"event_id", "order_id", "user_id", "status", "lease_until", "attempts", "sequence",
				"traceparent"}).
			AddRow("e-1", "o-1", "u-1", "paid", lease, 2, 3, ""))

	events, err := NewPostgres(nil).Claim(ctx, 5)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, 2, events[0].Attempts)
	require.Empty(t, events[0].Traceparent, "старое сообщение без контекста доставляется как раньше")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresClaim_ReturnsTraceparent(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("UPDATE notifier.inbox").WithArgs(5).
		WillReturnRows(pgxmock.NewRows(
			[]string{"event_id", "order_id", "user_id", "status", "lease_until", "attempts", "sequence",
				"traceparent"}).
			AddRow("e-1", "o-1", "u-1", "paid", lease, 2, 3, testTraceparent))

	events, err := NewPostgres(nil).Claim(ctx, 5)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, testTraceparent, events[0].Traceparent,
		"воркер доставки продолжит тот же трейс, что и checkout")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresClaim_QueryError(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("UPDATE notifier.inbox").WithArgs(5).WillReturnError(errors.New("db down"))
	_, err := NewPostgres(nil).Claim(ctx, 5)
	require.ErrorContains(t, err, "claim inbox events")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresMarkProcessed(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE notifier.inbox").
		WithArgs("e-1", lease).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	require.NoError(t, NewPostgres(nil).MarkProcessed(ctx, "e-1", lease))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresMarkRetry(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectExec("UPDATE notifier.inbox").
		WithArgs("e-1", 10, "telegram down", lease).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	require.NoError(t, NewPostgres(nil).MarkRetry(ctx, "e-1", lease, 10, "telegram down"))
	require.NoError(t, mock.ExpectationsWereMet())
}

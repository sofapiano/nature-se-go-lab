package outbox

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

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/db"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

// testTraceparent — валидный W3C-контекст: кладём в ctx и ждём седьмым параметром SQL.
const testTraceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func newCtx(t *testing.T) (context.Context, pgxmock.PgxPoolIface) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	t.Cleanup(mock.Close)
	return db.ContextWithTx(context.Background(), mock), mock
}

// withTestSpan кладёт в ctx валидный sampled SpanContext и включает W3C-пропагатор.
// Реальный TracerProvider не нужен: Inject читает именно SpanContext из ctx.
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
	ev := entity.OutboxEvent{
		EventID: "e-1", EventType: "order_status_changed", OrderID: "o-1",
		UserID: "u-1", Status: "awaiting_payment", Payload: `{"order_id":"o-1"}`,
	}
	// Седьмой параметр — traceparent. Span в ctx нет → "" → NULLIF превратит в NULL.
	mock.ExpectExec("INSERT INTO loms.outbox").
		WithArgs(ev.EventID, ev.EventType, ev.OrderID, ev.UserID, ev.Status, ev.Payload, "").
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_WritesTraceparentFromContext(t *testing.T) {
	ctx, mock := newCtx(t)
	ctx = withTestSpan(t, ctx)

	ev := entity.OutboxEvent{
		EventID: "e-1", EventType: "order_status_changed", OrderID: "o-1",
		UserID: "u-1", Status: "awaiting_payment", Payload: `{"order_id":"o-1"}`,
	}
	// Контекст трассировки уходит отдельным параметром, а не внутрь payload.
	mock.ExpectExec("INSERT INTO loms.outbox").
		WithArgs(ev.EventID, ev.EventType, ev.OrderID, ev.UserID, ev.Status, ev.Payload, testTraceparent).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	require.NoError(t, NewPostgres(nil).Save(ctx, ev))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresSave_Error(t *testing.T) {
	ctx, mock := newCtx(t)
	ev := entity.OutboxEvent{EventID: "e-1", EventType: "order_status_changed", OrderID: "o-1",
		UserID: "u-1", Status: "awaiting_payment", Payload: `{"order_id":"o-1"}`}
	mock.ExpectExec("INSERT INTO loms.outbox").
		WithArgs(ev.EventID, ev.EventType, ev.OrderID, ev.UserID, ev.Status, ev.Payload, "").
		WillReturnError(errors.New("db down"))
	err := NewPostgres(nil).Save(ctx, ev)
	require.ErrorContains(t, err, "save outbox event")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresFetchAndLock(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("UPDATE loms.outbox").WithArgs(10).
		WillReturnRows(pgxmock.NewRows([]string{
			"event_id", "event_type", "order_id", "user_id", "status",
			"payload", "status_sent", "lease_until", "attempts", "last_error", "sequence",
			"traceparent"}).
			AddRow("e-1", "order_status_changed", "o-1", "u-1", "awaiting_payment",
				`{"order_id":"o-1"}`, "pending", lease, 1, "", 1, ""))

	events, err := NewPostgres(nil).FetchAndLock(ctx, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "e-1", events[0].EventID)
	require.Equal(t, 1, events[0].Attempts)
	require.Equal(t, int64(1), events[0].Sequence)
	require.Empty(t, events[0].Traceparent, "старая строка без контекста читается как пустая и не ломает воркер")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresFetchAndLock_ReturnsTraceparent(t *testing.T) {
	ctx, mock := newCtx(t)
	lease := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery("UPDATE loms.outbox").WithArgs(10).
		WillReturnRows(pgxmock.NewRows([]string{
			"event_id", "event_type", "order_id", "user_id", "status",
			"payload", "status_sent", "lease_until", "attempts", "last_error", "sequence",
			"traceparent"}).
			AddRow("e-1", "order_status_changed", "o-1", "u-1", "paid",
				`{"order_id":"o-1"}`, "pending", lease, 1, "", 2, testTraceparent))

	events, err := NewPostgres(nil).FetchAndLock(ctx, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, testTraceparent, events[0].Traceparent,
		"воркер продолжит трейс того запроса, который создал событие")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresFetchAndLock_QueryError(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("UPDATE loms.outbox").WithArgs(10).WillReturnError(errors.New("db down"))
	_, err := NewPostgres(nil).FetchAndLock(ctx, 10)
	require.ErrorContains(t, err, "fetch and lock outbox events")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresMarkSent(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectExec("UPDATE loms.outbox SET status_sent").
		WithArgs("e-1").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	require.NoError(t, NewPostgres(nil).MarkSent(ctx, "e-1"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresMarkFailed(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectExec("UPDATE loms.outbox").
		WithArgs("e-1", "boom").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	require.NoError(t, NewPostgres(nil).MarkFailed(ctx, "e-1", "boom"))
	require.NoError(t, mock.ExpectationsWereMet())
}

package worker

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const (
	tracerName = "notifier/worker"
	opDeliver  = "notifier.telegram.send"

	maxBackoffSec  = 60
	backoffBaseSec = 1
)

var tracer = otel.Tracer(tracerName)

type inboxRepository interface {
	Claim(ctx context.Context, limit int) ([]entity.InboxEvent, error)
	MarkProcessed(ctx context.Context, eventID string, lease time.Time) error
	MarkRetry(ctx context.Context, eventID string, lease time.Time, backoffSec int, errMsg string) error
}

// delivery — логика доставки (usecase notification.Service): привязка + Telegram.
type delivery interface {
	SendOrderStatusChanged(ctx context.Context, orderID, userID, status string) error
}

type InboxWorker struct {
	repo      inboxRepository
	delivery  delivery
	interval  time.Duration
	batchSize int
}

func NewInboxWorker(repo inboxRepository, delivery delivery, interval time.Duration, batchSize int) *InboxWorker {
	return &InboxWorker{repo: repo, delivery: delivery, interval: interval, batchSize: batchSize}
}

func (w *InboxWorker) Start(ctx context.Context) {
	slog.InfoContext(ctx, "inbox worker started")
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.InfoContext(ctx, "inbox worker stopped gracefully")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *InboxWorker) processBatch(ctx context.Context) {
	events, err := w.repo.Claim(ctx, w.batchSize)
	if err != nil {
		slog.ErrorContext(ctx, "claim inbox events", "op", opDeliver, "result", "error", "error", err)
		return
	}

	for _, ev := range events {
		w.deliver(ctx, ev)
	}
}

// deliver — одна попытка доставки со своим span. Родитель берётся из
// inbox.traceparent, поэтому попытка видна в том же трейсе, что и checkout.
// Во время инцидента попыток будет много — все они лягут в один трейс.
func (w *InboxWorker) deliver(ctx context.Context, ev entity.InboxEvent) {
	ctx, span := tracer.Start(obs.ContextWithTraceparent(ctx, ev.Traceparent), opDeliver,
		trace.WithAttributes(
			attribute.String("order_id", ev.OrderID),
			attribute.String("event_id", ev.EventID),
			attribute.Int64("sequence", ev.Sequence),
			attribute.Int("attempt", ev.Attempts),
		))
	defer span.End()

	// вызов Telegram ВНЕ транзакции БД.
	err := w.delivery.SendOrderStatusChanged(ctx, ev.OrderID, ev.UserID, ev.Status)
	if err != nil {
		// Линейный backoff: 1s, 2s, 3s, ... с потолком 60s.
		// Первый повтор должен происходить быстро (~1s), иначе
		// интеграционные тесты не дождутся ретрая в своём окне ожидания.
		backoff := min(maxBackoffSec, backoffBaseSec*ev.Attempts)

		span.SetStatus(codes.Error, "delivery failed")
		span.SetAttributes(attribute.String("result", "error"), attribute.String("reason", "telegram_failed"))
		slog.WarnContext(ctx, "telegram delivery failed, schedule retry",
			"op", opDeliver, "result", "error", "reason", "telegram_failed",
			"event_id", ev.EventID, "order_id", ev.OrderID, "sequence", ev.Sequence,
			"attempt", ev.Attempts, "backoff_sec", backoff, "error", err)
		_ = w.repo.MarkRetry(ctx, ev.EventID, ev.LeaseUntil, backoff, err.Error())
		return
	}

	// processed ставим ТОЛЬКО после успешного ответа Telegram.
	span.SetAttributes(attribute.String("result", "ok"))
	slog.InfoContext(ctx, "telegram delivered",
		"op", opDeliver, "result", "ok",
		"event_id", ev.EventID, "order_id", ev.OrderID, "sequence", ev.Sequence,
		"attempt", ev.Attempts)
	_ = w.repo.MarkProcessed(ctx, ev.EventID, ev.LeaseUntil)
}

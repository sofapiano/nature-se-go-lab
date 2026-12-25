package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

// sender — узкий интерфейс отправителя outbox (Kafka publisher).
type sender interface {
	SendEvent(ctx context.Context, event entity.OutboxEvent) error
}

// maxBatchConcurrency ограничивает число одновременных отправок в одном пакете.
const maxBatchConcurrency = 16

const (
	tracerName = "loms/worker"
	opPublish  = "loms.outbox.publish"
)

var tracer = otel.Tracer(tracerName)

type outboxRepository interface {
	FetchAndLock(ctx context.Context, limit int) ([]entity.OutboxEvent, error)
	MarkSent(ctx context.Context, eventID string) error
	MarkFailed(ctx context.Context, eventID, errMsg string) error
}

type OutboxWorker struct {
	repo      outboxRepository
	sender    sender
	interval  time.Duration
	batchSize int
}

func NewOutboxWorker(repo outboxRepository, s sender, interval time.Duration, batchSize int) *OutboxWorker {
	return &OutboxWorker{repo: repo, sender: s, interval: interval, batchSize: batchSize}
}

func (w *OutboxWorker) Start(ctx context.Context) {
	slog.InfoContext(ctx, "outbox worker started")
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.InfoContext(ctx, "outbox worker stopped gracefully")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *OutboxWorker) processBatch(ctx context.Context) {
	events, err := w.repo.FetchAndLock(ctx, w.batchSize)
	if err != nil {
		slog.ErrorContext(ctx, "failed to fetch outbox events", "op", opPublish, "result", "error", "error", err)
		return
	}

	// Публикация ВНЕ транзакции БД. Порядок публикации не гарантируем —
	// порядок доставки восстановит notifier по sequence.
	concurrency := min(len(events), maxBatchConcurrency)
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for _, ev := range events {
		sem <- struct{}{}
		wg.Add(1)
		go func(ev entity.OutboxEvent) {
			defer wg.Done()
			defer func() { <-sem }()

			w.publish(ctx, ev)
		}(ev)
	}
	wg.Wait()
}

// publish — одна попытка публикации со своим span. Родитель берётся из колонки
// outbox.traceparent: так публикация становится частью трейса того запроса,
// который создал событие. Пустой/битый контекст → новый корневой трейс.
func (w *OutboxWorker) publish(ctx context.Context, ev entity.OutboxEvent) {
	sendCtx, span := tracer.Start(obs.ContextWithTraceparent(ctx, ev.Traceparent), opPublish,
		trace.WithAttributes(
			attribute.String("order_id", ev.OrderID),
			attribute.String("event_id", ev.EventID),
			attribute.Int64("sequence", ev.Sequence),
		))
	defer span.End()

	if err := w.sender.SendEvent(sendCtx, ev); err != nil {
		span.SetStatus(codes.Error, "publish failed")
		span.SetAttributes(attribute.String("result", "error"))
		slog.WarnContext(sendCtx, "failed to publish notification, will retry",
			"op", opPublish, "result", "error", "reason", "publish_failed",
			"event_id", ev.EventID, "order_id", ev.OrderID, "sequence", ev.Sequence, "error", err)
		_ = w.repo.MarkFailed(sendCtx, ev.EventID, err.Error())
		return
	}

	span.SetAttributes(attribute.String("result", "ok"))
	slog.InfoContext(sendCtx, "notification published successfully",
		"op", opPublish, "result", "ok",
		"event_id", ev.EventID, "order_id", ev.OrderID, "sequence", ev.Sequence)
	_ = w.repo.MarkSent(sendCtx, ev.EventID)
}

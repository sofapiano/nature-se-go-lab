package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

// sender — узкий интерфейс отправителя outbox (теперь это Kafka publisher).
// Принимает событие целиком, чтобы sender видел event_id и sequence из строки БД.
type sender interface {
	SendEvent(ctx context.Context, event entity.OutboxEvent) error
}

// maxBatchConcurrency ограничивает число одновременных отправок в одном пакете.
const maxBatchConcurrency = 16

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
	slog.Info("outbox worker started")
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("outbox worker stopped gracefully")
			return
		case <-ticker.C:
			w.processBatch(ctx)
		}
	}
}

func (w *OutboxWorker) processBatch(ctx context.Context) {
	events, err := w.repo.FetchAndLock(ctx, w.batchSize)
	if err != nil {
		slog.Error("failed to fetch outbox events", "error", err)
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

			if err := w.sender.SendEvent(ctx, ev); err != nil {
				slog.Warn("failed to publish notification, will retry",
					"event_id", ev.EventID, "order_id", ev.OrderID, "error", err)
				_ = w.repo.MarkFailed(ctx, ev.EventID, err.Error())
				return
			}

			slog.Info("notification published successfully", "event_id", ev.EventID, "order_id", ev.OrderID)
			_ = w.repo.MarkSent(ctx, ev.EventID)
		}(ev)
	}
	wg.Wait()
}

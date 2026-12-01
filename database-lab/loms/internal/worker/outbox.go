package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

// notifierClient — узкий интерфейс адаптера Notifier: только то, что нужно воркеру.
// Меняя его, мы не трогаем интерфейсы usecase и их моки.
type notifierClient interface {
	SendEvent(ctx context.Context, eventID, userID, orderID, status string) error
}

// maxBatchConcurrency ограничивает число одновременных gRPC-отправок в одном пакете.
const maxBatchConcurrency = 16

// outboxRepository определяет методы, нужные воркеру.
type outboxRepository interface {
	FetchAndLock(ctx context.Context, limit int) ([]entity.OutboxEvent, error)
	MarkSent(ctx context.Context, eventID string) error
	MarkFailed(ctx context.Context, eventID, errMsg string) error
}

type OutboxWorker struct {
	repo      outboxRepository
	notifier  notifierClient
	interval  time.Duration
	batchSize int
}

func NewOutboxWorker(repo outboxRepository, notifier notifierClient, interval time.Duration, batchSize int) *OutboxWorker {
	return &OutboxWorker{
		repo:      repo,
		notifier:  notifier,
		interval:  interval,
		batchSize: batchSize,
	}
}

// Start запускает бесконечный цикл обработки с заданным интервалом.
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

	// Сетевой вызов ВНЕ транзакции БД. События одного пакета независимы,
	// поэтому отправляем их параллельно: последовательные gRPC-вызовы
	// превращаются в узкое место, когда в outbox скапливается пакет событий.
	// Пул соединений Notifier ограничен, поэтому параллелизм тоже ограничен.
	concurrency := min(len(events), maxBatchConcurrency)
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for _, ev := range events {
		sem <- struct{}{}
		wg.Add(1)
		go func(ev entity.OutboxEvent) {
			defer wg.Done()
			defer func() { <-sem }()

			// SendEvent возвращает только error: воркеру важен факт успеха,
			// а не тело ответа Notifier.
			if err := w.notifier.SendEvent(ctx, ev.EventID, ev.UserID, ev.OrderID, ev.Status); err != nil {
				slog.Warn("failed to send notification, will retry",
					"event_id", ev.EventID, "order_id", ev.OrderID, "error", err)
				_ = w.repo.MarkFailed(ctx, ev.EventID, err.Error())
				return
			}

			slog.Info("notification sent successfully", "event_id", ev.EventID, "order_id", ev.OrderID)
			_ = w.repo.MarkSent(ctx, ev.EventID)
		}(ev)
	}
	wg.Wait()
}

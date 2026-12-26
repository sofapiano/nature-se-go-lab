package app

import (
	"context"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const depKafka = "kafka"

// sender — тот же узкий порт, который ждёт worker.NewOutboxWorker.
type sender interface {
	SendEvent(ctx context.Context, event entity.OutboxEvent) error
}

// measuredSender считает публикации outbox в Kafka. Обёртка живёт на слое
// сборки приложения: конструкторы воркера и publisher не меняются, их тесты
// остаются как есть.
type measuredSender struct {
	inner   sender
	metrics *obs.Metrics
}

func newMeasuredSender(inner sender, metrics *obs.Metrics) *measuredSender {
	return &measuredSender{inner: inner, metrics: metrics}
}

func (m *measuredSender) SendEvent(ctx context.Context, event entity.OutboxEvent) error {
	start := time.Now()
	err := m.inner.SendEvent(ctx, event)

	if m.metrics == nil {
		return err
	}
	if err != nil {
		m.metrics.ObserveDep(depKafka, "error", "publish_failed", time.Since(start).Seconds())
		return err
	}
	m.metrics.ObserveDep(depKafka, "ok", "", time.Since(start).Seconds())
	return nil
}

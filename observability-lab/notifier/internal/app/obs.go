package app

import (
	"context"
	"errors"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const depTelegram = "telegram"

// telegramSender — тот же узкий порт, который ждёт usecase notification.
type telegramSender interface {
	Send(ctx context.Context, chatID, text string) error
}

// measuredTelegram считает РЕАЛЬНЫЕ вызовы Telegram. Попытка (любой результат)
// и доставка (result="ok") — разные факты; именно их разрыв не увидел дежурный.
// Если привязки нет, вызова Telegram не происходит — и в метрику он не попадает.
type measuredTelegram struct {
	inner   telegramSender
	metrics *obs.Metrics
}

func newMeasuredTelegram(inner telegramSender, metrics *obs.Metrics) *measuredTelegram {
	return &measuredTelegram{inner: inner, metrics: metrics}
}

func (m *measuredTelegram) Send(ctx context.Context, chatID, text string) error {
	start := time.Now()
	err := m.inner.Send(ctx, chatID, text)

	if m.metrics == nil {
		return err
	}
	if err != nil {
		m.metrics.ObserveDep(depTelegram, "error", telegramReason(err), time.Since(start).Seconds())
		return err
	}
	m.metrics.ObserveDep(depTelegram, "ok", "", time.Since(start).Seconds())
	return nil
}

// telegramReason — короткий reason низкой кардинальности.
// Ни токена бота, ни chat_id, ни текста сообщения в метрику не попадает.
func telegramReason(err error) string {
	switch {
	case errors.Is(err, entity.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, entity.ErrDependency):
		return "dependency"
	default:
		return "error"
	}
}

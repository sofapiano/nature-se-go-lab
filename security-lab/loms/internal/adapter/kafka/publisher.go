// Package kafka — адаптер публикации событий outbox в Kafka.
package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/segmentio/kafka-go"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

// orderEvent — формат сообщения из TASK.md. Собирается из полей строки outbox,
// а не из старого Payload: event_id и sequence гарантированно те же, что при записи.
type orderEvent struct {
	EventID  string `json:"event_id"`
	UserID   string `json:"user_id"`
	OrderID  string `json:"order_id"`
	Sequence int64  `json:"sequence"`
	Status   string `json:"status"`
}

// messageWriter — узкий интерфейс над kafka.Writer ради тестируемости.
type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

// Publisher — sender outbox: публикует событие и ждёт подтверждения брокера.
type Publisher struct {
	writer messageWriter
}

// NewPublisher создаёт продюсер. Hash-балансировщик гарантирует: один order_id
// (key) всегда попадает в одну и ту же партицию. RequireAll = ждём ack от всех ISR.
func NewPublisher(brokers []string, topic string) *Publisher {
	return newPublisher(&kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
	})
}

func newPublisher(w messageWriter) *Publisher {
	return &Publisher{writer: w}
}

// SendEvent публикует событие. WriteMessages синхронный: возвращает nil только
// после подтверждения брокера. Ошибка → воркер оставит строку pending и повторит.
func (p *Publisher) SendEvent(ctx context.Context, event entity.OutboxEvent) error {
	value, err := json.Marshal(orderEvent{
		EventID:  event.EventID,
		UserID:   event.UserID,
		OrderID:  event.OrderID,
		Sequence: event.Sequence,
		Status:   event.Status,
	})
	if err != nil {
		return fmt.Errorf("marshal outbox event: %w", err)
	}

	if err := p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(event.OrderID),
		Value: value,
	}); err != nil {
		return fmt.Errorf("publish outbox event: %w", err)
	}
	return nil
}

// Close освобождает соединения writer-а.
func (p *Publisher) Close() error {
	return p.writer.Close()
}

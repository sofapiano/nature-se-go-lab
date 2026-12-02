// Package kafka — consumer событий заказов: надёжно кладёт их в inbox.
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

// orderEvent — формат сообщения из TASK.md.
type orderEvent struct {
	EventID  string `json:"event_id"`
	UserID   string `json:"user_id"`
	OrderID  string `json:"order_id"`
	Sequence int64  `json:"sequence"`
	Status   string `json:"status"`
}

type messageReader interface {
	FetchMessage(ctx context.Context) (kafka.Message, error)
	CommitMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

// acceptor — узкий порт usecase: надёжно сохранить или распознать дубль.
type acceptor interface {
	AcceptOrderStatusChanged(ctx context.Context, eventID, orderID, userID, status string, sequence int64) error
}

type Consumer struct {
	reader  messageReader
	accept  acceptor
	backoff time.Duration
}

// NewConsumer: FirstOffset читает события, опубликованные до старта notifier.
// Группа делит партиции между экземплярами notifier.
func NewConsumer(brokers []string, topic, group string, accept acceptor) *Consumer {
	return newConsumer(kafka.NewReader(kafka.ReaderConfig{
		Brokers:     brokers,
		Topic:       topic,
		GroupID:     group,
		StartOffset: kafka.FirstOffset,
	}), accept)
}

func newConsumer(reader messageReader, accept acceptor) *Consumer {
	return &Consumer{reader: reader, accept: accept, backoff: time.Second}
}

func (c *Consumer) Run(ctx context.Context) {
	slog.Info("kafka consumer started")
	for ctx.Err() == nil {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("fetch message failed", "error", err)
			time.Sleep(c.backoff)
			continue
		}
		c.handle(ctx, msg)
	}
}

// handle: коммит offset ТОЛЬКО после успешного сохранения в inbox (или распознанного дубля).
func (c *Consumer) handle(ctx context.Context, msg kafka.Message) {
	var ev orderEvent
	if err := json.Unmarshal(msg.Value, &ev); err != nil {
		slog.Warn("poison message, skip", "error", err, "offset", msg.Offset)
		c.commit(ctx, msg)
		return
	}
	if err := entity.ValidateNotification(ev.EventID, ev.OrderID, ev.UserID, ev.Status); err != nil {
		slog.Warn("invalid message, skip", "error", err, "offset", msg.Offset)
		c.commit(ctx, msg)
		return
	}

	for {
		err := c.accept.AcceptOrderStatusChanged(ctx, ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence)
		if err == nil || errors.Is(err, entity.ErrConflict) {
			break // сохранено или распознан дубль/конфликт — коммитим
		}
		if ctx.Err() != nil {
			return
		}
		slog.Warn("inbox save failed, retry", "event_id", ev.EventID, "error", err)
		time.Sleep(c.backoff)
	}
	c.commit(ctx, msg)
}

func (c *Consumer) commit(ctx context.Context, msg kafka.Message) {
	if err := c.reader.CommitMessages(ctx, msg); err != nil {
		slog.Warn("commit offset failed", "error", err, "offset", msg.Offset)
	}
}

func (c *Consumer) Close() error { return c.reader.Close() }

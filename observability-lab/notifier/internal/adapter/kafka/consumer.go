// Package kafka — consumer событий заказов: надёжно кладёт их в inbox.
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

// orderEvent — формат сообщения из TASK.md. Пять полей, менять нельзя.
type orderEvent struct {
	EventID  string `json:"event_id"`
	UserID   string `json:"user_id"`
	OrderID  string `json:"order_id"`
	Sequence int64  `json:"sequence"`
	Status   string `json:"status"`
}

const (
	tracerName = "notifier/consumer"
	opAccept   = "notifier.inbox.accept"
)

var tracer = otel.Tracer(tracerName)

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
	slog.InfoContext(ctx, "kafka consumer started")
	for ctx.Err() == nil {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.WarnContext(ctx, "fetch message failed", "error", err)
			time.Sleep(c.backoff)
			continue
		}
		c.handle(ctx, msg)
	}
}

// handle: коммит offset ТОЛЬКО после успешного сохранения в inbox (или распознанного дубля).
//
// traceparent читаем из headers. Если его нет или он повреждён — Extract просто
// не добавит родительский span, и начнётся новый корневой трейс. Обработка
// старого сообщения при этом не меняется.
func (c *Consumer) handle(ctx context.Context, msg kafka.Message) {
	var ev orderEvent
	if err := json.Unmarshal(msg.Value, &ev); err != nil {
		slog.WarnContext(ctx, "poison message, skip", "error", err, "offset", msg.Offset)
		c.commit(ctx, msg)
		return
	}
	if err := entity.ValidateNotification(ev.EventID, ev.OrderID, ev.UserID, ev.Status); err != nil {
		slog.WarnContext(ctx, "invalid message, skip", "error", err, "offset", msg.Offset)
		c.commit(ctx, msg)
		return
	}

	ctx = otel.GetTextMapPropagator().Extract(ctx, obs.KafkaCarrier{Headers: &msg.Headers})
	ctx, span := tracer.Start(ctx, opAccept, trace.WithAttributes(
		attribute.String("order_id", ev.OrderID),
		attribute.String("event_id", ev.EventID),
		attribute.Int64("sequence", ev.Sequence),
		attribute.String("status", ev.Status),
	))
	defer span.End()

	for {
		err := c.accept.AcceptOrderStatusChanged(ctx, ev.EventID, ev.OrderID, ev.UserID, ev.Status, ev.Sequence)
		if err == nil || errors.Is(err, entity.ErrConflict) {
			break // сохранено или распознан дубль/конфликт — коммитим
		}
		if ctx.Err() != nil {
			return
		}
		slog.WarnContext(ctx, "inbox save failed, retry",
			"op", opAccept, "result", "error", "reason", "inbox_unavailable",
			"event_id", ev.EventID, "order_id", ev.OrderID, "error", err)
		time.Sleep(c.backoff)
	}

	span.SetAttributes(attribute.String("result", "ok"))
	slog.InfoContext(ctx, "inbox accepted",
		"op", opAccept, "result", "ok",
		"event_id", ev.EventID, "order_id", ev.OrderID, "sequence", ev.Sequence)
	c.commit(ctx, msg)
}

func (c *Consumer) commit(ctx context.Context, msg kafka.Message) {
	if err := c.reader.CommitMessages(ctx, msg); err != nil {
		slog.WarnContext(ctx, "commit offset failed", "error", err, "offset", msg.Offset)
	}
}

func (c *Consumer) Close() error { return c.reader.Close() }

package kafka

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type traceCaptureWriter struct {
	msgs []kafka.Message
}

func (w *traceCaptureWriter) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	w.msgs = append(w.msgs, msgs...)
	return nil
}

func (w *traceCaptureWriter) Close() error { return nil }

func setupTraceGlobals(t *testing.T) {
	t.Helper()
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdktrace.NewTracerProvider())
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
}

func TestSendEvent_TraceparentGoesToHeadersNotPayload(t *testing.T) {
	setupTraceGlobals(t)

	w := &traceCaptureWriter{}
	p := newPublisher(w)

	ctx, span := otel.Tracer("test").Start(context.Background(), "checkout")
	defer span.End()

	ev := entity.OutboxEvent{
		EventID:  "01900000-0000-7000-8000-000000000001",
		OrderID:  "01900000-0000-7000-8000-000000000003",
		UserID:   "01900000-0000-7000-8000-000000000002",
		Status:   "paid",
		Sequence: 2,
	}
	require.NoError(t, p.SendEvent(ctx, ev))
	require.Len(t, w.msgs, 1)

	msg := w.msgs[0]

	// 1. traceparent есть в headers и совпадает с активным span.
	var tp string
	for _, h := range msg.Headers {
		if h.Key == "traceparent" {
			tp = string(h.Value)
		}
	}
	require.NotEmpty(t, tp)
	require.Contains(t, tp, trace.SpanContextFromContext(ctx).TraceID().String())

	// 2. payload — ровно пять полей, никаких новых идентификаторов.
	var payload map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(msg.Value, &payload))
	require.Len(t, payload, 5)
	require.NotContains(t, payload, "traceparent")

	// 3. ключ партиционирования — по-прежнему order_id (порядок по заказу цел).
	require.Equal(t, ev.OrderID, string(msg.Key))
}

func TestSendEvent_WithoutSpanStillPublishes(t *testing.T) {
	setupTraceGlobals(t)

	w := &traceCaptureWriter{}
	p := newPublisher(w)

	require.NoError(t, p.SendEvent(context.Background(), entity.OutboxEvent{
		EventID:  "01900000-0000-7000-8000-000000000001",
		OrderID:  "01900000-0000-7000-8000-000000000003",
		UserID:   "01900000-0000-7000-8000-000000000002",
		Status:   "paid",
		Sequence: 1,
	}))
	require.Len(t, w.msgs, 1)

	var payload map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.msgs[0].Value, &payload))
	require.Len(t, payload, 5)
}

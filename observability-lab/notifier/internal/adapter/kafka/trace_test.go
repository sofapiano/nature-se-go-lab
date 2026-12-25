package kafka

import (
	"context"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	traceTestParent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	traceTestID     = "0af7651916cd43dd8448eb211c80319c"
	traceTestBody   = `{"event_id":"01900000-0000-7000-8000-000000000001",` +
		`"user_id":"01900000-0000-7000-8000-000000000002",` +
		`"order_id":"01900000-0000-7000-8000-000000000003","sequence":1,"status":"paid"}`
)

type traceFakeReader struct {
	committed []kafka.Message
}

func (r *traceFakeReader) FetchMessage(context.Context) (kafka.Message, error) {
	return kafka.Message{}, context.Canceled
}

func (r *traceFakeReader) CommitMessages(_ context.Context, msgs ...kafka.Message) error {
	r.committed = append(r.committed, msgs...)
	return nil
}

func (r *traceFakeReader) Close() error { return nil }

type traceFakeAcceptor struct {
	calls int
	ctx   context.Context
}

func (a *traceFakeAcceptor) AcceptOrderStatusChanged(
	ctx context.Context, _, _, _, _ string, _ int64,
) error {
	a.calls++
	a.ctx = ctx
	return nil
}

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

func TestHandle_ContinuesTraceFromHeaders(t *testing.T) {
	setupTraceGlobals(t)

	accept := &traceFakeAcceptor{}
	reader := &traceFakeReader{}
	c := newConsumer(reader, accept)

	c.handle(context.Background(), kafka.Message{
		Value:   []byte(traceTestBody),
		Headers: []kafka.Header{{Key: "traceparent", Value: []byte(traceTestParent)}},
	})

	require.Equal(t, 1, accept.calls)
	require.Len(t, reader.committed, 1, "offset коммитится после записи в inbox")

	sc := trace.SpanContextFromContext(accept.ctx)
	require.True(t, sc.IsValid())
	require.Equal(t, traceTestID, sc.TraceID().String(), "приём продолжает трейс публикации")
}

func TestHandle_WithoutTraceparentStartsNewTrace(t *testing.T) {
	setupTraceGlobals(t)

	accept := &traceFakeAcceptor{}
	reader := &traceFakeReader{}
	c := newConsumer(reader, accept)

	c.handle(context.Background(), kafka.Message{Value: []byte(traceTestBody)})

	require.Equal(t, 1, accept.calls, "старое сообщение без headers обрабатывается как раньше")
	require.Len(t, reader.committed, 1)

	sc := trace.SpanContextFromContext(accept.ctx)
	require.True(t, sc.IsValid())
	require.NotEqual(t, traceTestID, sc.TraceID().String(), "начинается новый корневой трейс")
}

func TestHandle_CorruptTraceparentIsNotError(t *testing.T) {
	setupTraceGlobals(t)

	accept := &traceFakeAcceptor{}
	reader := &traceFakeReader{}
	c := newConsumer(reader, accept)

	c.handle(context.Background(), kafka.Message{
		Value:   []byte(traceTestBody),
		Headers: []kafka.Header{{Key: "traceparent", Value: []byte("битый-контекст")}},
	})

	require.Equal(t, 1, accept.calls, "повреждённый контекст не ломает обработку")
	require.Len(t, reader.committed, 1)
	require.NotEqual(t, traceTestID, trace.SpanContextFromContext(accept.ctx).TraceID().String())
}

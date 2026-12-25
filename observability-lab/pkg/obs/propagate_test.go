package obs

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const testTraceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func setupPropagator(t *testing.T) {
	t.Helper()
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })
}

func sampledContext(t *testing.T) context.Context {
	t.Helper()
	tid, err := trace.TraceIDFromHex("0af7651916cd43dd8448eb211c80319c")
	require.NoError(t, err)
	sid, err := trace.SpanIDFromHex("b7ad6b7169203331")
	require.NoError(t, err)
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
	})
	return trace.ContextWithSpanContext(context.Background(), sc)
}

func TestTraceparent_Roundtrip(t *testing.T) {
	setupPropagator(t)

	tp := Traceparent(sampledContext(t))
	require.Equal(t, testTraceparent, tp)

	got := trace.SpanContextFromContext(ContextWithTraceparent(context.Background(), tp))
	require.True(t, got.IsValid())
	require.Equal(t, "0af7651916cd43dd8448eb211c80319c", got.TraceID().String())
}

func TestTraceparent_NoSpanReturnsEmpty(t *testing.T) {
	setupPropagator(t)
	require.Empty(t, Traceparent(context.Background()))
}

func TestContextWithTraceparent_EmptyIsNotError(t *testing.T) {
	setupPropagator(t)

	ctx := ContextWithTraceparent(context.Background(), "")
	require.False(t, trace.SpanContextFromContext(ctx).IsValid(),
		"старое сообщение без контекста: нового трейса ещё нет, но и ошибки нет")
}

func TestContextWithTraceparent_CorruptIsNotError(t *testing.T) {
	setupPropagator(t)

	ctx := ContextWithTraceparent(context.Background(), "мусор-не-traceparent")
	require.False(t, trace.SpanContextFromContext(ctx).IsValid(),
		"битый контекст не ломает обработку: начнётся новый корневой трейс")
}

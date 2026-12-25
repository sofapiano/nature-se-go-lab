package obs

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

// makeSpanCtx возвращает контекст с валидным SpanContext (remote=false, sampled=true).
func makeSpanCtx(traceHex, spanHex string) context.Context {
	tid, _ := trace.TraceIDFromHex(traceHex)
	sid, _ := trace.SpanIDFromHex(spanHex)
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    tid,
		SpanID:     sid,
		TraceFlags: trace.FlagsSampled,
	})
	return trace.ContextWithSpanContext(context.Background(), sc)
}

func TestNewLogger_WritesJSONWithServiceReplica(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(LoggerConfig{
		Service: "cart",
		Replica: "cart-1",
		Level:   slog.LevelInfo,
		Output:  &buf,
	})

	l.Info("hello", "op", "test", "result", "ok")

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.Equal(t, "cart", rec["service"])
	assert.Equal(t, "cart-1", rec["replica"])
	assert.Equal(t, "hello", rec["msg"])
	assert.Equal(t, "test", rec["op"])
	assert.Equal(t, "ok", rec["result"])
	assert.Equal(t, "INFO", rec["level"])
	// time присутствует (slog.JSONHandler добавляет его сам)
	assert.Contains(t, rec, "time")
}

func TestCtxHandler_AddsTraceIDFromContext(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(LoggerConfig{Service: "loms", Output: &buf})

	tid := "0af7651916cd43dd8448eb211c80319c"
	sid := "b7ad6b7169203331"
	ctx := makeSpanCtx(tid, sid)

	l.InfoContext(ctx, "reserve", "op", "loms.stocks.reserve")

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.Equal(t, tid, rec["trace_id"])
	assert.Equal(t, sid, rec["span_id"])
}

func TestCtxHandler_NoTraceID_WhenContextEmpty(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(LoggerConfig{Service: "loms", Output: &buf})

	// Контекст без SpanContext.
	l.InfoContext(context.Background(), "reserve")

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.NotContains(t, rec, "trace_id",
		"обратная совместимость: старые вызовы без трейса не должны ломать формат")
}

func TestCtxHandler_InvalidTraceID_DoesNotPanic(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(LoggerConfig{Service: "loms", Output: &buf})

	// trace.TraceID{} — нулевой, IsValid() = false.
	invalid := trace.NewSpanContext(trace.SpanContextConfig{})
	ctx := trace.ContextWithSpanContext(context.Background(), invalid)

	require.NotPanics(t, func() {
		l.InfoContext(ctx, "reserve")
	})

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.NotContains(t, rec, "trace_id")
}

func TestCtxHandler_WithAttrs_PreservesTraceID(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(LoggerConfig{Service: "notifier", Output: &buf}).
		With("chat_id", "41001")

	ctx := makeSpanCtx("0af7651916cd43dd8448eb211c80319c", "b7ad6b7169203331")
	l.InfoContext(ctx, "send")

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.Equal(t, "0af7651916cd43dd8448eb211c80319c", rec["trace_id"])
	assert.Equal(t, "41001", rec["chat_id"])
}

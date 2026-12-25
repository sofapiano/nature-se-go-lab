// Package obs даёт сервисам единый стек наблюдаемости:
// JSON-логи с trace/span из контекста, OTLP-трейсы с семплированием,
// Prometheus-метрики, внутренний HTTP для /metrics и /debug/pprof,
// carrier для передачи traceparent через Kafka headers.
package obs

import (
	"context"
	"io"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
)

// LoggerConfig описывает, какой логгер создавать.
// Все поля необязательны: пустые значения → разумные дефолты.
type LoggerConfig struct {
	Service string      // имя сервиса (cart, loms, notifier)
	Replica string      // идентификатор реплики (loms-1, loms-2)
	Level   slog.Level  // минимальный уровень логов
	Output  io.Writer   // куда писать, по умолчанию os.Stdout
}

// NewLogger возвращает JSON-логгер со служебными полями и авто-подстановкой
// trace_id/span_id из context.Context. Повторный вызов NewLogger создаёт
// независимый логгер — удобно для тестов.
func NewLogger(cfg LoggerConfig) *slog.Logger {
	if cfg.Output == nil {
		cfg.Output = os.Stdout
	}
	base := slog.NewJSONHandler(cfg.Output, &slog.HandlerOptions{Level: cfg.Level})
	h := &ctxHandler{Handler: base}
	l := slog.New(h)
	if cfg.Service != "" {
		l = l.With("service", cfg.Service)
	}
	if cfg.Replica != "" {
		l = l.With("replica", cfg.Replica)
	}
	return l
}

// ctxHandler оборачивает любой slog.Handler и добавляет trace_id/span_id
// в запись, если в контексте есть валидный SpanContext.
type ctxHandler struct {
	slog.Handler
}

func (h *ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, r)
}

// WithGroup и WithAttrs — обязательные методы slog.Handler.
// Без них логгер теряет обёртку при группировке/расширении.
func (h *ctxHandler) WithGroup(name string) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithGroup(name)}
}

func (h *ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithAttrs(attrs)}
}
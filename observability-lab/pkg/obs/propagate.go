package obs

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

// traceparentKey — единственный ключ W3C, который мы переносим через
// Kafka headers и колонки outbox/inbox.
const traceparentKey = "traceparent"

// Traceparent сериализует активный span из ctx в строку W3C traceparent.
// Если span нет или он невалиден — возвращает "" без ошибки: вызывающий
// сохранит пустое значение, и обработка не сломается.
func Traceparent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	return carrier[traceparentKey]
}

// ContextWithTraceparent восстанавливает родительский контекст из строки.
// Пустая или повреждённая строка НЕ является ошибкой: возвращается исходный
// ctx, а следующий tracer.Start начнёт новый корневой трейс.
func ContextWithTraceparent(ctx context.Context, traceparent string) context.Context {
	if traceparent == "" {
		return ctx
	}
	return otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{traceparentKey: traceparent})
}

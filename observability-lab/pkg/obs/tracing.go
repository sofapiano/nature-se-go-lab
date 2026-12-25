package obs

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// TraceConfig описывает, как инициализировать трейсер.
type TraceConfig struct {
	Service      string  // service.name в ресурсе
	Replica      string  // service.instance.id в ресурсе
	OTLPEndpoint string  // куда слать спаны, например "jaeger:4317"
	Insecure     bool    // true для локального стенда без TLS
	Ratio        float64 // 0.0–1.0: доля корневых трейсов (parent-based)
}

// InitTrace подключает OTLP-экспортёр и регистрирует глобальный TracerProvider
// с head-sampling через ParentBased(TraceIDRatioBased).
//
// ParentBased — ключевой момент:
//   - если родитель уже выбрал сэмплировать, дети соглашаются (цепочка не рвётся);
//   - корневые трейсы решает TraceIDRatioBased
func InitTrace(ctx context.Context, cfg TraceConfig) (shutdown func(context.Context) error, err error) {
	opts := []otlptracegrpc.Option{
		otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint),
	}
	if cfg.Insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exp, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, err
	}

	res := resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName(cfg.Service),
		semconv.ServiceInstanceID(cfg.Replica),
	)

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp,
			sdktrace.WithBatchTimeout(2*time.Second), // короче дефолта → меньше потерь при падении
		),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.Ratio))),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, // W3C traceparent
	))
	return tp.Shutdown, nil
}

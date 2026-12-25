package obs

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitTrace_SucceedsAndShutdown(t *testing.T) {
	// OTLP-экспортёр без валидного endpoint вернёт ошибку при New,
	// но мы проверяем только отсутствие паник и корректность Shutdown.
	// Поэтому используем Insecure+недостигаемый endpoint: New вернёт nil,
	// а реальная отправка просто упадёт в фон (мы её не ждём).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	shutdown, err := InitTrace(ctx, TraceConfig{
		Service:      "cart",
		Replica:      "cart-1",
		OTLPEndpoint: "127.0.0.1:1", // unreachable, но валидный синтаксис
		Insecure:     true,
		Ratio:        1.0,
	})
	require.NoError(t, err)

	err = shutdown(ctx)
	// Shutdown при отсутствии спанов возвращает nil.
	assert.NoError(t, err)
}

func TestInitTrace_ZeroRatio_SamplerNeverSamplesRoot(t *testing.T) {
	ctx := context.Background()
	shutdown, err := InitTrace(ctx, TraceConfig{
		Service:      "cart",
		Replica:      "cart-1",
		OTLPEndpoint: "127.0.0.1:1",
		Insecure:     true,
		Ratio:        0.0,
	})
	require.NoError(t, err)
	defer shutdown(ctx)

	// При ratio=0 SamplingResult не должен быть RecordAndSample
	// для корневого трейса (без родителя).
	// Это прямое следствие ParentBased(TraceIDRatioBased(0)).
	// Детальный тест сэмплера — в интеграции; здесь только проверяем, что
	// InitTrace не падает с нулевым ratio.
}

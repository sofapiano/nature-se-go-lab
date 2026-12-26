package obs

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// SampleGauge периодически читает значение и кладёт его в gauge.
// Запускается отдельной горутиной: go obs.SampleGauge(ctx, ...).
//
// Ошибка чтения не останавливает цикл и не роняет сервис: дежурный должен
// видеть стенд живым, а не молча потерянную метрику. Первое чтение — сразу,
// чтобы панель не была пустой первые секунды.
func SampleGauge(
	ctx context.Context,
	gauge prometheus.Gauge,
	every time.Duration,
	read func(context.Context) (float64, error),
) {
	sample := func() {
		v, err := read(ctx)
		if err != nil {
			slog.WarnContext(ctx, "gauge sample failed", "result", "error", "error", err)
			return
		}
		gauge.Set(v)
	}

	sample()

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			sample()
		}
	}
}

package obs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func runSampler(t *testing.T, read func(context.Context) (float64, error)) (prometheus.Gauge, func()) {
	t.Helper()
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: "test_gauge"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		SampleGauge(ctx, g, 5*time.Millisecond, read)
		close(done)
	}()

	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("SampleGauge не остановился по ctx")
		}
	}
	return g, stop
}

func TestSampleGauge_SetsValueAndStops(t *testing.T) {
	g, stop := runSampler(t, func(context.Context) (float64, error) { return 42, nil })
	defer stop()

	require.Eventually(t, func() bool { return testutil.ToFloat64(g) == 42 },
		time.Second, 5*time.Millisecond)
}

func TestSampleGauge_ToleratesReadError(t *testing.T) {
	var calls atomic.Int32
	g, stop := runSampler(t, func(context.Context) (float64, error) {
		if calls.Add(1) < 3 {
			return 0, errors.New("db down")
		}
		return 7, nil
	})
	defer stop()

	require.Eventually(t, func() bool { return testutil.ToFloat64(g) == 7 },
		time.Second, 5*time.Millisecond, "ошибка чтения не должна останавливать цикл")
}

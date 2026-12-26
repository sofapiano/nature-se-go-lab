package app

import (
	"context"
	"fmt"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

type stubTelegram struct{ err error }

func (s stubTelegram) Send(context.Context, string, string) error { return s.err }

func TestMeasuredTelegram_CountsAttemptsAndDeliveries(t *testing.T) {
	m := obs.NewMetrics("notifier")
	ctx := context.Background()

	// две неудачные попытки и одна успешная доставка
	down := newMeasuredTelegram(stubTelegram{err: fmt.Errorf("%w: 500", entity.ErrUnavailable)}, m)
	require.Error(t, down.Send(ctx, "41001", "text"))
	require.Error(t, down.Send(ctx, "41001", "text"))
	require.NoError(t, newMeasuredTelegram(stubTelegram{}, m).Send(ctx, "41001", "text"))

	require.Equal(t, 2.0,
		testutil.ToFloat64(m.DepCall.WithLabelValues("notifier", "telegram", "error", "unavailable")))
	require.Equal(t, 1.0,
		testutil.ToFloat64(m.DepCall.WithLabelValues("notifier", "telegram", "ok", "")))
}

func TestTelegramReason(t *testing.T) {
	require.Equal(t, "unavailable", telegramReason(fmt.Errorf("%w: 503", entity.ErrUnavailable)))
	require.Equal(t, "dependency", telegramReason(fmt.Errorf("%w: bad json", entity.ErrDependency)))
	require.Equal(t, "error", telegramReason(fmt.Errorf("unexpected")))
}

func TestMeasuredTelegram_NilMetricsIsSafe(t *testing.T) {
	require.NoError(t, newMeasuredTelegram(stubTelegram{}, nil).Send(context.Background(), "41001", "text"))
}

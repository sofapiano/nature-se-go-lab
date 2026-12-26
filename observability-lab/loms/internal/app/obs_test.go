package app

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

type stubSender struct{ err error }

func (s stubSender) SendEvent(context.Context, entity.OutboxEvent) error { return s.err }

func TestMeasuredSender_CountsOkAndError(t *testing.T) {
	m := obs.NewMetrics("loms")
	ctx := context.Background()
	ev := entity.OutboxEvent{EventID: "e-1", OrderID: "o-1"}

	require.NoError(t, newMeasuredSender(stubSender{}, m).SendEvent(ctx, ev))
	require.Equal(t, 1.0, testutil.ToFloat64(m.DepCall.WithLabelValues("loms", "kafka", "ok", "")))

	boom := errors.New("broker down")
	require.ErrorIs(t, newMeasuredSender(stubSender{err: boom}, m).SendEvent(ctx, ev), boom)
	require.Equal(t, 1.0,
		testutil.ToFloat64(m.DepCall.WithLabelValues("loms", "kafka", "error", "publish_failed")))
}

func TestMeasuredSender_NilMetricsIsSafe(t *testing.T) {
	require.NoError(t, newMeasuredSender(stubSender{}, nil).
		SendEvent(context.Background(), entity.OutboxEvent{}))
}

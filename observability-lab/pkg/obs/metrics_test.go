package obs

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestObserveOp_CountsByResult(t *testing.T) {
	m := NewMetrics("loms")
	m.ObserveOp("loms.order.create", "ok", "", 0.02)
	m.ObserveOp("loms.order.create", "ok", "", 0.03)
	m.ObserveOp("loms.order.create", "error", "insufficient_stock", 0.01)

	require.Equal(t, 2.0, testutil.ToFloat64(m.OpTotal.WithLabelValues("loms", "loms.order.create", "ok", "")))
	require.Equal(t, 1.0, testutil.ToFloat64(m.OpTotal.WithLabelValues("loms", "loms.order.create", "error", "insufficient_stock")))
}

func TestObserveDep_Counts(t *testing.T) {
	m := NewMetrics("notifier")
	m.ObserveDep("telegram", "error", "unavailable", 0.0)
	require.Equal(t, 1.0, testutil.ToFloat64(m.DepCall.WithLabelValues("notifier", "telegram", "error", "unavailable")))
}

func TestNewMetrics_IsolatedRegistry(t *testing.T) {
	a := NewMetrics("cart")
	b := NewMetrics("cart")
	a.ObserveOp("cart.checkout", "ok", "", 0.01)
	require.Equal(t, 0.0, testutil.ToFloat64(b.OpTotal.WithLabelValues("cart", "cart.checkout", "ok", "")))
}

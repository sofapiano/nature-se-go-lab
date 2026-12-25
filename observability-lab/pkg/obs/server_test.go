package obs

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestServer_HealthAndMetrics(t *testing.T) {
	m := NewMetrics("cart")
	m.ObserveOp("cart.checkout", "ok", "", 0.01)

	srv := NewServer("127.0.0.1:0", m)
	require.NoError(t, srv.Start())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	base := "http://" + srv.Addr()

	res, err := http.Get(base + "/healthz")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	_ = res.Body.Close()

	res, err = http.Get(base + "/metrics")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	_ = res.Body.Close()

	require.Contains(t, string(body), "go_goroutines")
	require.Contains(t, string(body), "app_operations_total")
	require.Contains(t, string(body), `op="cart.checkout"`)
}

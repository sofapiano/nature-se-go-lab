package order

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

// captureLogs подменяет slog.Default на JSON в буфер — тест проверяет лог replay.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestCreateOrder_ReplayLogsReplay(t *testing.T) {
	d := setup(t)
	logs := captureLogs(t)

	existing := entity.OrderRequest{
		UserID:    userID,
		Items:     []entity.Item{{SKU: "SKU-1", Count: 2}},
		RequestID: requestID,
		OrderID:   orderID,
	}
	d.orders.EXPECT().GetRequest(gomock.Any(), requestID).Return(existing, true)

	id, err := d.svc.CreateOrder(context.Background(), userID, requestID,
		[]entity.Item{{SKU: "SKU-1", Count: 2}})
	require.NoError(t, err)
	require.Equal(t, orderID, id)

	require.Contains(t, logs.String(), `"replay":true`)
	require.Contains(t, logs.String(), `"order_id":"`+orderID+`"`)
	require.Contains(t, logs.String(), `"request_id":"`+requestID+`"`)
}

package outbox

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/db/dbtest"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

func TestSaveAssignsSequencePerOrder(t *testing.T) {
	pool := dbtest.NewPool(t, "loms", "../../../migrations")
	repo := NewPostgres(pool)
	ctx := context.Background()

	save := func(eventID, orderID string) {
		t.Helper()
		require.NoError(t, repo.Save(ctx, entity.OutboxEvent{
			EventID: eventID, EventType: "order_status_changed", OrderID: orderID,
			UserID: "u-1", Status: "awaiting_payment", Payload: `{"order_id":"` + orderID + `"}`,
		}))
	}

	// Перемешиваем заказы: номера должны быть непрерывными внутри каждого заказа.
	save("a-1", "order-a")
	save("a-2", "order-a")
	save("b-1", "order-b")
	save("a-3", "order-a")
	save("b-2", "order-b")

	events, err := repo.FetchAndLock(ctx, 10)
	require.NoError(t, err)
	require.Len(t, events, 5)

	got := map[string][]int64{}
	for _, e := range events {
		got[e.OrderID] = append(got[e.OrderID], e.Sequence)
	}
	require.ElementsMatch(t, []int64{1, 2, 3}, got["order-a"])
	require.ElementsMatch(t, []int64{1, 2}, got["order-b"])
}

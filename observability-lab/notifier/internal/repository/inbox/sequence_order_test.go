package inbox

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/db/dbtest"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

func TestClaimDeliversInSequenceOrder(t *testing.T) {
	pool := dbtest.NewPool(t, "notifier", "../../../migrations")
	repo := NewPostgres(pool)
	ctx := context.Background()

	save := func(eventID, orderID string, seq int64) {
		t.Helper()
		require.NoError(t, repo.Save(ctx, entity.InboxEvent{
			EventID: eventID, OrderID: orderID, UserID: "u-1", Status: "paid", Sequence: seq,
		}))
	}

	// Kafka легла не по порядку: сначала seq2, потом seq1. Плюс независимый заказ B.
	save("a-2", "order-a", 2)
	save("a-1", "order-a", 1)
	save("b-1", "order-b", 1)

	got, err := repo.Claim(ctx, 10)
	require.NoError(t, err)
	ids := make([]string, 0, len(got))
	for _, e := range got {
		ids = append(ids, e.EventID)
	}
	require.ElementsMatch(t, []string{"a-1", "b-1"}, ids) // a-2 ждёт своей очереди

	for _, e := range got {
		require.NoError(t, repo.MarkProcessed(ctx, e.EventID, e.LeaseUntil))
	}

	got, err = repo.Claim(ctx, 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "a-2", got[0].EventID)
}

func TestClaimGapDoesNotBlockOtherOrders(t *testing.T) {
	pool := dbtest.NewPool(t, "notifier", "../../../migrations")
	repo := NewPostgres(pool)
	ctx := context.Background()

	save := func(eventID, orderID string, seq int64) {
		t.Helper()
		require.NoError(t, repo.Save(ctx, entity.InboxEvent{
			EventID: eventID, OrderID: orderID, UserID: "u-1", Status: "paid", Sequence: seq,
		}))
	}

	save("a-2", "order-a", 2) // seq1 ещё не приехал — дырка
	save("b-1", "order-b", 1)

	got, err := repo.Claim(ctx, 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "b-1", got[0].EventID) // заказ B не заблокирован дыркой заказа A

	save("a-1", "order-a", 1)
	got, err = repo.Claim(ctx, 10)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "a-1", got[0].EventID)
}

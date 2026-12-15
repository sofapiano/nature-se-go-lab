package tests

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func orderedEvents(t *testing.T, c *config) ([]notificationEvent, string) {
	t.Helper()

	first, chat := inboxFixture(t, c)
	events := make([]notificationEvent, 3)
	for i, state := range []string{"awaiting_payment", "paid", "cancelled"} {
		events[i] = first
		events[i].EventID = uniqueID()
		events[i].Sequence = int64(i + 1)
		events[i].Status = state
	}

	return events, chat
}

func requireOrderedMessages(t *testing.T, c *config, chat string, events ...notificationEvent) {
	t.Helper()

	requireDeliveryCount(t, c, chat, len(events))

	rows := observerRecords(t, c, "messages", chat)
	for i, event := range events {
		require.Equal(
			t,
			fmt.Sprintf(
				"order_id=%s user_id=%s status=%s",
				event.OrderID,
				event.UserID,
				event.Status,
			),
			rows[i].Text,
		)
	}
}

func requireStableCount(
	t *testing.T,
	c *config,
	kind, chat string,
	count int,
	duration time.Duration,
) {
	t.Helper()

	deadline := time.Now().Add(duration)
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		require.Len(t, observerRecords(t, c, kind, chat), count)
		if !time.Now().Before(deadline) {
			return
		}

		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-ticker.C:
		}
	}
}

func TestKafkaReordersPaidBeforeCreated(t *testing.T) {
	d := setupDatabase(t)
	events, chat := orderedEvents(t, d.first)

	publishKafka(t, events[1])
	requireStableCount(t, d.second, "attempts", chat, 0, 600*time.Millisecond)

	publishKafka(t, events[0])
	requireOrderedMessages(t, d.first, chat, events[:2]...)

	// Late replays from both transports must not move the stream backwards.
	publishKafka(t, events[1], events[0], events[1])
	requireNotificationAccepted(t, d.second, events[0])
	requireStableCount(t, d.first, "messages", chat, 2, time.Second)
}

func TestKafkaGapWaitsForMissingSequence(t *testing.T) {
	d := setupDatabase(t)
	events, chat := orderedEvents(t, d.first)

	publishKafka(t, events[0], events[2])
	requireOrderedMessages(t, d.first, chat, events[0])
	requireStableCount(t, d.second, "messages", chat, 1, 600*time.Millisecond)

	publishKafka(t, events[1])
	requireOrderedMessages(t, d.first, chat, events...)
}

func TestKafkaFailedHeadBlocksOnlyItsOrder(t *testing.T) {
	d := setupDatabase(t)
	events, chat := orderedEvents(t, d.first)
	other, otherChat := inboxFixture(t, d.second)
	observerFault(t, d.first, chat, "fail")

	publishKafka(t, events[1], events[0], other)

	require.Eventually(t, func() bool {
		return len(observerRecords(t, d.second, "attempts", chat)) > 0
	}, 5*time.Second, 20*time.Millisecond)
	requireDeliveryCount(t, d.second, otherChat, 1)

	for _, attempt := range observerRecords(t, d.second, "attempts", chat) {
		require.Contains(t, attempt.Text, "status=awaiting_payment")
	}

	require.Empty(t, observerRecords(t, d.first, "messages", chat))

	observerRule(t, d.second, chat, "ok")
	requireOrderedMessages(t, d.first, chat, events[:2]...)
}

func TestKafkaHeldHeadDoesNotAllowNextDelivery(t *testing.T) {
	d := setupDatabase(t)
	events, chat := orderedEvents(t, d.first)
	observerFault(t, d.first, chat, "hold")

	publishKafka(t, events[0])

	require.Eventually(t, func() bool {
		rows := observerRecords(t, d.second, "attempts", chat)

		return len(rows) == 1 && rows[0].Phase == "waiting"
	}, 3*time.Second, 20*time.Millisecond)

	publishKafka(t, events[1], events[0], events[1])
	requireNotificationAccepted(t, d.second, events[1])
	requireStableCount(t, d.first, "attempts", chat, 1, 500*time.Millisecond)

	observerRule(t, d.first, chat, "ok")
	requireOrderedMessages(t, d.first, chat, events[:2]...)
}

func TestKafkaGapDoesNotBlockAnotherOrderAndRejectsSlotConflict(t *testing.T) {
	d := setupDatabase(t)
	events, chat := orderedEvents(t, d.first)
	other, otherChat := inboxFixture(t, d.second)

	publishKafka(t, events[1], other)
	requireDeliveryCount(t, d.first, otherChat, 1)
	require.Empty(t, observerRecords(t, d.first, "attempts", chat))

	// Establish durable admission before checking conflicts through HTTP.
	requireNotificationAccepted(t, d.second, events[1])

	conflict := events[1]
	conflict.EventID = uniqueID()
	d.first.request(t, http.MethodPost, "/v1/notifications", conflict, http.StatusConflict)

	conflict = events[1]
	conflict.Sequence = 3
	d.second.request(t, http.MethodPost, "/v1/notifications", conflict, http.StatusConflict)

	publishKafka(t, events[0])
	requireOrderedMessages(t, d.first, chat, events[:2]...)
}

func TestKafkaSequenceMustBePositiveInteger(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)

	for _, sequence := range []any{0, -1, 1.5, "1", nil} {
		d.first.request(
			t,
			http.MethodPost,
			"/v1/notifications",
			map[string]any{
				"event_id": event.EventID,
				"order_id": event.OrderID,
				"user_id":  event.UserID,
				"status":   event.Status,
				"sequence": sequence,
			},
			http.StatusBadRequest,
		)
	}

	require.Empty(t, observerRecords(t, d.first, "attempts", chat))
}

package tests

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type notificationEvent struct {
	EventID string `json:"event_id"`
	UserID  string `json:"user_id"`
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

func inboxFixture(t *testing.T, c *config) (notificationEvent, string) {
	t.Helper()
	event := notificationEvent{EventID: uniqueID(), UserID: uniqueID(), OrderID: uniqueID(), Status: "paid"}
	n, err := strconv.ParseUint(strings.ReplaceAll(event.UserID, "-", "")[20:], 16, 64)
	require.NoError(t, err)
	chat := strconv.FormatUint(n+1, 10)
	bindTelegram(t, c, event.UserID, chat)
	return event, chat
}

func observerRecords(t *testing.T, c *config, kind, chat string) []observedDelivery {
	t.Helper()
	rows, err := newTelegramClient(c).records(t.Context(), kind, chat)
	require.NoError(t, err)
	for _, record := range rows {
		require.Equal(t, chat, record.ChatID)
		require.NotEmpty(t, record.Text)
	}
	return rows
}

func observerRule(t *testing.T, c *config, chat, mode string) {
	t.Helper()
	require.NoError(t, newTelegramClient(c).rule(t.Context(), chat, mode))
}

func observerFault(t *testing.T, c *config, chat, mode string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := newTelegramClient(c).rule(ctx, chat, "ok"); err != nil {
			t.Errorf("reset notification fixture: %v", err)
		}
	})
	observerRule(t, c, chat, mode)
}

func requireNotificationAccepted(t *testing.T, c *config, event notificationEvent) {
	t.Helper()
	require.Eventually(t, func() bool {
		res, err := c.send(t.Context(), http.MethodPost, "/v1/notifications", event)
		return err == nil && res.Status == http.StatusNoContent
	}, 5*time.Second, 50*time.Millisecond)
}

func requireDeliveryCount(t *testing.T, c *config, chat string, count int) {
	t.Helper()
	require.Eventually(t, func() bool {
		return len(observerRecords(t, c, "messages", chat)) >= count
	}, 5*time.Second, 50*time.Millisecond)
	require.Len(t, observerRecords(t, c, "messages", chat), count)
}

func TestDatabaseInboxReplayAcrossGateways(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	requireNotificationAccepted(t, d.first, event)
	requireDeliveryCount(t, d.first, chat, 1)

	replay := event
	replay.EventID = strings.ToUpper(replay.EventID)
	replay.UserID = strings.ToUpper(replay.UserID)
	replay.OrderID = strings.ToUpper(replay.OrderID)
	for range 3 {
		requireNotificationAccepted(t, d.second, replay)
	}
	requireNever(t, func() bool {
		return len(observerRecords(t, d.first, "messages", chat)) != 1
	}, time.Second, 50*time.Millisecond)

	// A distinct event of the same order must not be suppressed.
	event.EventID = uniqueID()
	event.Status = "cancelled"
	requireNotificationAccepted(t, d.second, event)
	requireDeliveryCount(t, d.first, chat, 2)
}

func TestDatabaseInboxRejectsChangedPayload(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	requireNotificationAccepted(t, d.first, event)
	requireDeliveryCount(t, d.first, chat, 1)

	changed := event
	changed.OrderID = uniqueID()
	d.second.request(t, http.MethodPost, "/v1/notifications", changed, http.StatusConflict)
	requireNotificationAccepted(t, d.second, event)
	require.Len(t, observerRecords(t, d.first, "messages", chat), 1)
}

func TestDatabaseInboxRetryAfterDeliveryFailure(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	observerFault(t, d.first, chat, "fail")
	res, err := d.first.send(t.Context(), http.MethodPost, "/v1/notifications", event)
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, res.Status)
	require.Eventually(t, func() bool {
		return len(observerRecords(t, d.second, "attempts", chat)) > 0
	}, 5*time.Second, 20*time.Millisecond)
	require.Empty(t, observerRecords(t, d.second, "messages", chat))
	require.NotEmpty(t, observerRecords(t, d.second, "attempts", chat))

	observerRule(t, d.second, chat, "ok")
	// Delivery must recover autonomously, without another Notify request.
	requireDeliveryCount(t, d.first, chat, 1)
	requireNotificationAccepted(t, d.first, event)
	require.Len(t, observerRecords(t, d.second, "messages", chat), 1)
}

func TestDatabaseInboxConcurrentDeliveryAcrossGateways(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	observerFault(t, d.first, chat, "hold")
	type result struct {
		response response
		err      error
	}
	first := make(chan result, 1)
	go func() {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		res, err := d.first.send(ctx, http.MethodPost, "/v1/notifications", event)
		first <- result{res, err}
	}()
	require.Eventually(t, func() bool {
		attempts := observerRecords(t, d.second, "attempts", chat)
		return len(attempts) == 1 && attempts[0].Phase == "waiting"
	}, 3*time.Second, 20*time.Millisecond)
	completed := <-first
	require.NoError(t, completed.err)
	require.Equal(t, http.StatusNoContent, completed.response.Status)

	results := make([]result, 8)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			c := d.first
			if i%2 != 0 {
				c = d.second
			}
			results[i].response, results[i].err = c.send(
				ctx,
				http.MethodPost,
				"/v1/notifications",
				event,
			)
		})
	}
	requireNever(t, func() bool {
		return len(observerRecords(t, d.second, "attempts", chat)) > 1
	}, 300*time.Millisecond, 20*time.Millisecond)

	wg.Wait()
	for _, result := range results {
		require.NoError(t, result.err)
		require.Equal(t, http.StatusNoContent, result.response.Status)
	}
	require.Len(t, observerRecords(t, d.second, "attempts", chat), 1)
	observerRule(t, d.second, chat, "ok")
	requireDeliveryCount(t, d.first, chat, 1)
	requireNever(t, func() bool {
		return len(observerRecords(t, d.second, "messages", chat)) != 1
	}, time.Second, 50*time.Millisecond)
}

func TestDatabaseNotificationInputValidation(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	for _, field := range []string{"event_id", "user_id", "order_id", "status"} {
		body := map[string]any{
			"event_id": event.EventID,
			"user_id":  event.UserID,
			"order_id": event.OrderID,
			"status":   event.Status,
		}
		delete(body, field)
		d.first.request(t, http.MethodPost, "/v1/notifications", body, http.StatusBadRequest)
		body[field] = "invalid"
		d.first.request(t, http.MethodPost, "/v1/notifications", body, http.StatusBadRequest)
	}
	d.first.request(t, http.MethodGet, "/v1/notifications", nil, http.StatusMethodNotAllowed)
	require.Empty(t, observerRecords(t, d.second, "attempts", chat))
}

func TestDatabaseInboxRemembersSkipAndCompletedRouting(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)
	event.UserID = uniqueID() // This user has no Telegram binding yet.
	requireNotificationAccepted(t, d.first, event)
	bindTelegram(t, d.second, event.UserID, chat)
	requireNotificationAccepted(t, d.second, event)
	require.Empty(t, observerRecords(t, d.first, "messages", chat))

	event.EventID = uniqueID()
	requireNotificationAccepted(t, d.second, event)
	requireDeliveryCount(t, d.first, chat, 1)
	newChat := "-" + chat
	bindTelegram(t, d.first, event.UserID, newChat)
	requireNotificationAccepted(t, d.first, event)
	require.Empty(t, observerRecords(t, d.second, "messages", newChat))
	require.Len(t, observerRecords(t, d.second, "messages", chat), 1)
}

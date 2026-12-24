package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func telegramMessages(t *testing.T, cfg *config) []observedDelivery {
	t.Helper()
	messages, err := newTelegramClient(cfg).records(t.Context(), "messages", "")

	require.NoError(t, err)

	return messages
}

func countNotifications(t *testing.T, cfg *config, id, user, state, chat string) int {
	t.Helper()
	count := 0
	text := fmt.Sprintf("order_id=%s user_id=%s status=%s", id, user, state)

	for _, message := range telegramMessages(t, cfg) {
		if message.ChatID == chat && strings.Contains(message.Text, text) {
			count++
		}
	}

	return count
}

func TestTelegramOrderTransitions(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 10)

	bindTelegram(t, cfg, user, "1001")
	first := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	cfg.ForOrder(first).request(t, http.MethodPost, orderPath(first)+"/payments", nil, http.StatusNoContent)
	second := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	cfg.ForOrder(second).request(
		t,
		http.MethodPost,
		orderPath(second)+"/cancellations",
		nil,
		http.StatusNoContent,
	)

	require.Eventually(
		t,
		func() bool {
			return countNotifications(t, cfg, first, user, "awaiting_payment", "1001") == 1 &&
				countNotifications(t, cfg, first, user, "paid", "1001") == 1 &&
				countNotifications(t, cfg, second, user, "cancelled", "1001") == 1
		},
		5*time.Second,
		100*time.Millisecond,
	)
}

func TestTelegramRoutingAndRebinding(t *testing.T) {
	cfg := setup(t)
	a, b, unbound := uniqueID(), uniqueID(), uniqueID()

	bindTelegram(t, cfg, a, "2001")
	bindTelegram(t, cfg, b, "2002")
	sku := newProduct(t, cfg, 100, 10)
	first := newOrder(
		t,
		cfg,
		a,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	second := newOrder(
		t,
		cfg,
		b,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	none := newOrder(
		t,
		cfg,
		unbound,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	require.Eventually(
		t,
		func() bool {
			return countNotifications(t, cfg, first, a, "awaiting_payment", "2001") == 1
		},
		5*time.Second,
		100*time.Millisecond,
	)

	bindTelegram(t, cfg, strings.ToUpper(a), "-1002003")
	cfg.AsUser(a).request(
		t,
		http.MethodPut,
		"/v1/users/"+a+"/telegram",
		map[string]string{"chat_id": "0"},
		http.StatusBadRequest,
	)
	updated := newOrder(
		t,
		cfg,
		a,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	expected := map[string]string{
		first:   "2001",
		second:  "2002",
		updated: "-1002003",
	}

	require.Eventually(
		t,
		func() bool {
			seen := map[string]bool{}

			for _, message := range telegramMessages(t, cfg) {
				for id, chat := range expected {
					if message.ChatID == chat && strings.Contains(message.Text, "order_id="+id) {
						seen[id] = true
					}
				}
			}

			return len(seen) == len(expected)
		},
		5*time.Second,
		100*time.Millisecond,
	)

	seen := map[string]int{}

	for _, message := range telegramMessages(t, cfg) {
		require.NotContains(t, message.Text, "order_id="+none)

		for id, chat := range expected {
			if strings.Contains(message.Text, "order_id="+id) {
				require.Equal(t, chat, message.ChatID)

				seen[id]++
			}
		}
	}

	for id := range expected {
		require.Equal(t, 1, seen[id], "order %s", id)
	}
}

func TestTelegramFailureDoesNotRollbackOrder(t *testing.T) {
	cfg := setup(t)
	client := newTelegramClient(cfg)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)

		defer cancel()

		if err := client.failure(ctx, false); err != nil {
			t.Errorf("reset Telegram failure: %v", err)
		}
	})
	require.NoError(t, client.failure(t.Context(), true))

	user, sku := uniqueID(), newProduct(t, cfg, 100, 10)

	bindTelegram(t, cfg, user, "1001")
	id := newOrder(
		t,
		cfg,
		user,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	require.Equal(t, awaitingPayment, getOrder(t, cfg, id).Status)
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
}

func TestTelegramBindingValidation(t *testing.T) {
	cfg := setup(t)

	for _, chat := range []any{"", "not-a-chat", "0", "9223372036854775808", 1001, nil} {
		user := uniqueID()

		cfg.AsUser(user).request(
			t,
			http.MethodPut,
			"/v1/users/"+user+"/telegram",
			map[string]any{"chat_id": chat},
			http.StatusBadRequest,
		)
	}
}

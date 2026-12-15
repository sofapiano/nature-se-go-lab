package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type telegramMessage struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

// Only the external Telegram simulator is inspected directly. All application
// requests, including registration of a chat, go through the gateway.
func telegramMessages(t *testing.T, cfg *config) []telegramMessage {
	t.Helper()
	res, err := cfg.sendTo(t.Context(), http.MethodGet, cfg.TelegramURL+"/messages", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.Status)
	return decode[struct {
		Messages []telegramMessage `json:"messages"`
	}](t, res).Messages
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
	first := newOrder(t, cfg, user, orderItem{SKU: sku, Count: 1})
	cfg.request(t, http.MethodPost, orderPath(first)+"/payments", nil, http.StatusNoContent)
	second := newOrder(t, cfg, user, orderItem{SKU: sku, Count: 1})
	cfg.request(t, http.MethodPost, orderPath(second)+"/cancellations", nil, http.StatusNoContent)
	require.Eventually(t, func() bool {
		return countNotifications(t, cfg, first, user, "awaiting_payment", "1001") == 1 &&
			countNotifications(t, cfg, first, user, "paid", "1001") == 1 &&
			countNotifications(t, cfg, second, user, "cancelled", "1001") == 1
	}, 5*time.Second, 100*time.Millisecond)
}

func TestTelegramRoutingAndRebinding(t *testing.T) {
	cfg := setup(t)
	a, b, unbound := uniqueID(), uniqueID(), uniqueID()
	bindTelegram(t, cfg, a, "2001")
	bindTelegram(t, cfg, b, "2002")
	sku := newProduct(t, cfg, 100, 10)
	first := newOrder(t, cfg, a, orderItem{SKU: sku, Count: 1})
	second := newOrder(t, cfg, b, orderItem{SKU: sku, Count: 1})
	none := newOrder(t, cfg, unbound, orderItem{SKU: sku, Count: 1})
	bindTelegram(t, cfg, strings.ToUpper(a), "-1002003")
	cfg.request(t, http.MethodPut, "/v1/users/"+a+"/telegram", map[string]string{"chat_id": "0"}, http.StatusBadRequest)
	updated := newOrder(t, cfg, a, orderItem{SKU: sku, Count: 1})
	expected := map[string]string{first: "2001", second: "2002", updated: "-1002003"}
	require.Eventually(t, func() bool {
		seen := map[string]bool{}
		for _, message := range telegramMessages(t, cfg) {
			for id, chat := range expected {
				if message.ChatID == chat && strings.Contains(message.Text, "order_id="+id) {
					seen[id] = true
				}
			}
		}
		return len(seen) == len(expected)
	}, 5*time.Second, 100*time.Millisecond)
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
	setFailure := func(fail bool) {
		res, err := cfg.sendTo(t.Context(), http.MethodPost, cfg.TelegramURL+"/fail", map[string]bool{"fail": fail})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.Status)
	}
	setFailure(true)
	defer setFailure(false)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 10)
	bindTelegram(t, cfg, user, "1001")
	id := newOrder(t, cfg, user, orderItem{SKU: sku, Count: 1})
	require.Equal(t, awaitingPayment, getOrder(t, cfg, id).Status)
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
}

func TestTelegramBindingValidation(t *testing.T) {
	cfg := setup(t)
	for _, chat := range []any{"", "not-a-chat", "0", "9223372036854775808", 1001, nil} {
		cfg.request(t, http.MethodPut, "/v1/users/"+uniqueID()+"/telegram", map[string]any{"chat_id": chat}, http.StatusBadRequest)
	}
}

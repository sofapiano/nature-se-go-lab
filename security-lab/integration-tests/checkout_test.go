package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckoutReplayAndPriceSnapshot(t *testing.T) {
	cfg := setup(t)
	user, key, sku := uniqueID(), uniqueID(), newProduct(t, cfg, 350, 10)

	addItem(t, cfg, user, sku, 2)
	path := "/v1/users/" + user + "/checkouts"
	body := map[string]string{"request_id": key}
	first := cfg.AsUser(user).request(t, http.MethodPost, path, body, http.StatusCreated)
	second := cfg.AsUser(user).request(t, http.MethodPost, path, body, http.StatusCreated)

	require.JSONEq(t, string(first.Body), string(second.Body))
	id := decode[orderCreated](t, first).OrderID

	requireID(t, id)
	require.Equal(t, orderPath(id), first.Header.Get("Location"))
	require.Equal(t, first.Header.Get("Location"), second.Header.Get("Location"))
	require.Empty(t, getCart(t, cfg, user).Items)
	cfg.request(
		t,
		http.MethodPut,
		productPath(sku),
		map[string]any{
			"name":   "Changed",
			"price":  900,
			"active": false,
		},
		http.StatusNoContent,
	)
	order := getOrder(t, cfg, id)

	require.EqualValues(t, 700, order.TotalAmountMinor)
	require.EqualValues(t, 350, order.Items[0].Price)
	require.NotEqual(t, "Changed", order.Items[0].Name)
	require.Equal(t, "RUB", order.Currency)
	require.EqualValues(t, 8, stockCount(t, cfg, sku))
}

func TestCheckoutFailurePreservesCart(t *testing.T) {
	cfg := setup(t)
	user, sku := uniqueID(), newProduct(t, cfg, 100, 2)

	addItem(t, cfg, user, sku, 2)
	newOrder(
		t,
		cfg,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 2,
		},
	)
	before := getCart(t, cfg, user)

	cfg.AsUser(user).request(
		t,
		http.MethodPost,
		"/v1/users/"+user+"/checkouts",
		map[string]string{"request_id": uniqueID()},
		http.StatusConflict,
	)
	require.Equal(t, before, getCart(t, cfg, user))
	require.Zero(t, stockCount(t, cfg, sku))
}

func TestEmptyCartCannotBeCheckedOut(t *testing.T) {
	cfg := setup(t)
	user := uniqueID()

	cfg.AsUser(user).request(
		t,
		http.MethodPost,
		"/v1/users/"+user+"/checkouts",
		map[string]string{"request_id": uniqueID()},
		http.StatusConflict,
	)
}

func TestConcurrentCheckoutWithSameKey(t *testing.T) {
	cfg := setup(t)
	user, key, sku := uniqueID(), uniqueID(), newProduct(t, cfg, 100, 10)

	addItem(t, cfg, user, sku, 1)
	results := concurrent(
		t,
		12,
		func(int) (response, error) {
			return cfg.AsUser(user).send(
				t.Context(),
				http.MethodPost,
				"/v1/users/"+user+"/checkouts",
				map[string]string{"request_id": key},
			)
		},
	)

	var id string

	for _, res := range results {
		require.Equal(t, http.StatusCreated, res.Status, string(res.Body))
		value := decode[orderCreated](t, res).OrderID

		if id == "" {
			id = value
		}

		require.Equal(t, id, value)
	}

	requireID(t, id)
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
	require.Empty(t, getCart(t, cfg, user).Items)
}

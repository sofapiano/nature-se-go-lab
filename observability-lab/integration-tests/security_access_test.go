package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func securityRequest(
	t *testing.T,
	cfg *config,
	actor, method, path string,
	body any,
	headers http.Header,
	want int,
) response {
	t.Helper()

	data, err := json.Marshal(body)

	require.NoError(t, err)

	if body == nil {
		data = nil
	}

	req, err := http.NewRequestWithContext(t.Context(), method, cfg.GatewayURL+path, bytes.NewReader(data))

	require.NoError(t, err)
	req.Header = headers.Clone()

	if req.Header == nil {
		req.Header = make(http.Header)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if actor != "" {
		token, err := tokenFor(t.Context(), actor)

		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := cfg.HTTP.Do(req)

	require.NoError(t, err)

	defer res.Body.Close()

	data, err = io.ReadAll(res.Body)

	require.NoError(t, err)
	require.Equal(t, want, res.StatusCode, "%s %s: %s", method, path, data)

	if want == http.StatusUnauthorized {
		require.Equal(t, "Bearer", res.Header.Get("WWW-Authenticate"))
	}

	return response{
		Status: res.StatusCode,
		Header: res.Header.Clone(),
		Body:   data,
	}
}

func TestSecurityAuthenticationAndRoleMatrix(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)

	for _, actor := range []string{"", "alice", "manager-only", "no-role", "service"} {
		t.Run("public catalog/"+actor, func(t *testing.T) {
			securityRequest(t, cfg, actor, http.MethodGet, productPath(sku), nil, nil, http.StatusOK)
		})
	}

	for _, tc := range []struct {
		actor string
		want  int
	}{
		{
			"",
			http.StatusUnauthorized,
		},
		{
			"alice",
			http.StatusForbidden,
		},
		{
			"no-role",
			http.StatusForbidden,
		},
		{
			"service",
			http.StatusForbidden,
		},
		{
			"manager-only",
			http.StatusNoContent,
		},
	} {
		t.Run("stock write/"+tc.actor, func(t *testing.T) {
			securityRequest(
				t,
				cfg,
				tc.actor,
				http.MethodPut,
				productPath(sku)+"/stock",
				map[string]int{"count": 10},
				nil,
				tc.want,
			)
		})
	}

	for _, actor := range []string{"manager-only", "no-role", "service"} {
		t.Run("customer role/"+actor, func(t *testing.T) {
			securityRequest(t, cfg, actor, http.MethodGet, cartPath(aliceID), nil, nil, http.StatusForbidden)
		})
	}

	for _, actor := range []string{"alice", "carol", "no-role"} {
		t.Run("profile/"+actor, func(t *testing.T) {
			res := securityRequest(t, cfg, actor, http.MethodGet, "/v1/me", nil, nil, http.StatusOK)

			var profile struct {
				UserID string   `json:"user_id"`
				Roles  []string `json:"roles"`
			}

			require.NoError(t, json.Unmarshal(res.Body, &profile))
			requireID(t, profile.UserID)
			require.NotNil(t, profile.Roles)
		})
	}

	securityRequest(t, cfg, "service", http.MethodGet, "/v1/me", nil, nil, http.StatusForbidden)

	for _, actor := range []string{"alice", "carol", "manager-only", "no-role"} {
		t.Run("technical ingest/"+actor, func(t *testing.T) {
			securityRequest(
				t,
				cfg,
				actor,
				http.MethodPost,
				"/v1/notifications",
				map[string]any{},
				nil,
				http.StatusForbidden,
			)
		})
	}
}

func TestSecurityRejectsForgedCredentialsAndIdentityHeaders(t *testing.T) {
	cfg := setup(t)
	token, err := tokenFor(t.Context(), "alice")

	require.NoError(t, err)

	for name, headers := range map[string]http.Header{
		"missing": {},
		"identity headers": {
			"X-User-Id": {aliceID},
			"X-Roles": {
				"customer",
				"catalog_manager",
			},
		},
		"basic":         {"Authorization": {"Basic abc"}},
		"empty bearer":  {"Authorization": {"Bearer"}},
		"malformed JWT": {"Authorization": {"Bearer a.b.c"}},
		"duplicate": {"Authorization": {
			"Bearer " + token,
			"Bearer " + token,
		}},
		"comma joined":      {"Authorization": {"Bearer " + token + ", Bearer " + token}},
		"changed signature": {"Authorization": {"Bearer " + token + "invalid"}},
	} {
		t.Run(name, func(t *testing.T) {
			securityRequest(t, cfg, "", http.MethodGet, cartPath(aliceID), nil, headers, http.StatusUnauthorized)
		})
	}

	securityRequest(
		t,
		cfg,
		"alice",
		http.MethodGet,
		cartPath(bobID),
		nil,
		http.Header{
			"X-User-Id": {bobID},
			"X-Roles":   {"catalog_manager"},
		},
		http.StatusNotFound,
	)
	securityRequest(
		t,
		cfg,
		"alice",
		http.MethodPost,
		"/v1/products",
		map[string]any{
			"sku":   uniqueSKU(),
			"name":  "Forbidden",
			"price": 100,
		},
		http.Header{"X-Roles": {"catalog_manager"}},
		http.StatusForbidden,
	)
}

func TestSecurityOwnershipAcrossReplicasHasNoSideEffects(t *testing.T) {
	d := setupDatabase(t)
	owner := uniqueID()
	sku := newProduct(t, d.first, 100, 10)

	addItem(t, d.first, owner, sku, 2)
	id := newOrder(
		t,
		d.first,
		owner,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	beforeCart := getCart(t, d.first, owner)
	beforeOrder := getOrder(t, d.first, id)
	beforeStock := stockCount(t, d.first, sku)

	cases := []struct {
		name, method, path string
		body               any
	}{
		{
			"cart read",
			http.MethodGet,
			cartPath(owner),
			nil,
		},
		{
			"cart add",
			http.MethodPost,
			cartPath(owner) + "/items",
			orderItem{
				SKU:   sku,
				Count: 1,
			},
		},
		{
			"cart replace",
			http.MethodPut,
			cartPath(owner) + "/items/" + sku,
			map[string]int{"count": 3},
		},
		{
			"cart delete item",
			http.MethodDelete,
			cartPath(owner) + "/items/" + sku,
			nil,
		},
		{
			"cart clear",
			http.MethodDelete,
			cartPath(owner),
			nil,
		},
		{
			"checkout",
			http.MethodPost,
			"/v1/users/" + owner + "/checkouts",
			map[string]string{"request_id": uniqueID()},
		},
		{
			"order create",
			http.MethodPost,
			"/v1/orders",
			createOrder{
				UserID:    owner,
				RequestID: uniqueID(),
				Items: []orderItem{
					{
						SKU:   sku,
						Count: 1,
					},
				},
			},
		},
		{
			"order read",
			http.MethodGet,
			orderPath(id),
			nil,
		},
		{
			"order list",
			http.MethodGet,
			"/v1/orders?user_id=" + owner,
			nil,
		},
		{
			"order pay",
			http.MethodPost,
			orderPath(id) + "/payments",
			nil,
		},
		{
			"order cancel",
			http.MethodPost,
			orderPath(id) + "/cancellations",
			nil,
		},
		{
			"telegram binding",
			http.MethodPut,
			"/v1/users/" + owner + "/telegram",
			map[string]string{"chat_id": "123456"},
		},
	}

	for _, gateway := range []*config{d.first, d.second} {
		for _, actor := range []string{"alice", "carol"} {
			for _, tc := range cases {
				t.Run(gateway.GatewayURL+"/"+actor+"/"+tc.name, func(t *testing.T) {
					securityRequest(t, gateway, actor, tc.method, tc.path, tc.body, nil, http.StatusNotFound)
				})
			}
		}
	}

	require.Equal(t, beforeCart, getCart(t, d.second, owner))
	require.Equal(t, beforeOrder, getOrder(t, d.second, id))
	require.Equal(t, beforeStock, stockCount(t, d.second, sku))
}

func TestSecurityRejectsWrongAudienceIDAndExpiredTokens(t *testing.T) {
	cfg := setup(t)

	for _, client := range []string{"wrong-audience", "course-tests", "short-lived"} {
		t.Run(client, func(t *testing.T) {
			data, code, err := fixtureRequest(
				t.Context(),
				http.MethodPost,
				os.Getenv("KEYCLOAK_URL")+"/realms/ecommerce/protocol/openid-connect/token",
				"",
				url.Values{
					"client_id":  {client},
					"grant_type": {"password"},
					"username":   {"alice"},
					"password":   {"course-password"},
					"scope":      {"openid"},
				},
			)

			require.NoError(t, err)
			require.Equal(t, http.StatusOK, code, "%s", data)

			var tokens struct {
				AccessToken string `json:"access_token"`
				IDToken     string `json:"id_token"`
				ExpiresIn   int    `json:"expires_in"`
			}

			require.NoError(t, json.Unmarshal(data, &tokens))
			token := tokens.AccessToken

			if client == "course-tests" {
				token = tokens.IDToken
			}

			require.NotEmpty(t, token)

			if client == "short-lived" {
				require.LessOrEqual(t, tokens.ExpiresIn, 5, "short-lived fixture must expire promptly")
				timer := time.NewTimer(time.Duration(tokens.ExpiresIn+6) * time.Second)

				defer timer.Stop()

				select {
				case <-timer.C:

				case <-t.Context().Done():
					t.Fatal(t.Context().Err())
				}
			}

			headers := http.Header{"Authorization": {"Bearer " + token}}

			securityRequest(t, cfg, "", http.MethodGet, "/v1/me", nil, headers, http.StatusUnauthorized)

			securityRequest(t, cfg, "", http.MethodGet, "/v1/products?limit=1", nil, headers, http.StatusUnauthorized)
		})
	}
}

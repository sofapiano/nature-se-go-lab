package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	aliceID   = "01900000-0000-7000-8000-000000000101"
	bobID     = "01900000-0000-7000-8000-000000000102"
	managerID = "01900000-0000-7000-8000-000000000103"
)

type fixtureToken struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	expiresAt   time.Time
}

func (t fixtureToken) valid() bool {
	return t.AccessToken != "" && time.Now().Add(10*time.Second).Before(t.expiresAt)
}

var fixtureAuth = struct {
	sync.Mutex
	tokens         map[string]fixtureToken
	users          map[string]bool
	admin          string
	adminExpiresAt time.Time
}{
	tokens: make(map[string]fixtureToken),
	users:  make(map[string]bool),
}

var fixtureOrders sync.Map

func (c *config) AsUser(user string) *config {
	copy := *c
	user = strings.ToLower(user)
	id, err := uuid.Parse(user)

	if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		user = aliceID
	}

	copy.Actor = "user:" + user

	return &copy
}

func (c *config) AsManager() *config {
	copy := *c
	copy.Actor = "carol"

	return &copy
}

func (c *config) AsService() *config {
	copy := *c
	copy.Actor = "service"

	return &copy
}

func (c *config) Anonymous() *config {
	copy := *c
	copy.Actor = ""

	return &copy
}

func (c *config) ForOrder(id string) *config {
	if actor, ok := fixtureOrders.Load(strings.ToLower(id)); ok {
		copy := *c
		copy.Actor = actor.(string)

		return &copy
	}

	return c
}

func fixtureOrderUser(body any) string {
	data, _ := json.Marshal(body)

	var value struct {
		UserID string `json:"user_id"`
	}

	_ = json.Unmarshal(data, &value)

	return value.UserID
}

func (c *config) createOrderFixture(t *testing.T, method, path string, body any, want int) response {
	t.Helper()

	return c.AsUser(fixtureOrderUser(body)).request(t, method, path, body, want)
}

func (c *config) sendOrderFixture(ctx context.Context, method, path string, body any) (response, error) {
	return c.AsUser(fixtureOrderUser(body)).send(ctx, method, path, body)
}

func fixtureRequest(ctx context.Context, method, endpoint, token string, body any) ([]byte, int, error) {
	var data []byte

	var contentType string

	if form, ok := body.(url.Values); ok {
		data = []byte(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if body != nil {
		var err error

		data, err = json.Marshal(body)

		if err != nil {
			return nil, 0, err
		}

		contentType = "application/json"
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))

	if err != nil {
		return nil, 0, err
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)

	if err != nil {
		return nil, 0, err
	}

	defer res.Body.Close()

	data, err = io.ReadAll(io.LimitReader(res.Body, 2<<20))

	return data, res.StatusCode, err
}

func tokenFor(ctx context.Context, actor string) (string, error) {
	if actor == "" {
		return "", nil
	}

	fixtureAuth.Lock()

	defer fixtureAuth.Unlock()

	if token := fixtureAuth.tokens[actor]; token.valid() {
		return token.AccessToken, nil
	}

	base := os.Getenv("KEYCLOAK_URL")

	if base == "" {
		return "", fmt.Errorf("KEYCLOAK_URL required for authenticated fixture")
	}

	username := actor

	if strings.HasPrefix(actor, "user:") {
		user := strings.TrimPrefix(actor, "user:")
		username = "fixture-" + user

		if !fixtureAuth.users[user] {
			if err := provisionUser(ctx, base, user, username); err != nil {
				return "", err
			}

			fixtureAuth.users[user] = true
		}
	}

	form := url.Values{
		"client_id":  {"course-tests"},
		"grant_type": {"password"},
		"username":   {username},
		"password":   {"course-password"},
		"scope":      {"openid"},
	}

	if actor == "service" {
		form = url.Values{
			"client_id":     {"notification-tests"},
			"client_secret": {"fixture-notification-secret"},
			"grant_type":    {"client_credentials"},
		}
	}

	data, code, err := fixtureRequest(
		ctx,
		http.MethodPost,
		base+"/realms/ecommerce/protocol/openid-connect/token",
		"",
		form,
	)

	if err != nil {
		return "", err
	}

	if code != 200 {
		return "", fmt.Errorf("fixture token rejected (%d): %s", code, data)
	}

	var result fixtureToken

	if err = json.Unmarshal(data, &result); err != nil {
		return "", err
	}

	result.expiresAt = time.Now().Add(time.Duration(result.ExpiresIn) * time.Second)
	fixtureAuth.tokens[actor] = result

	return result.AccessToken, nil
}

func provisionUser(ctx context.Context, base, user, username string) error {
	if fixtureAuth.admin == "" || !time.Now().Add(10*time.Second).Before(fixtureAuth.adminExpiresAt) {
		data, code, err := fixtureRequest(
			ctx,
			http.MethodPost,
			base+"/realms/master/protocol/openid-connect/token",
			"",
			url.Values{
				"client_id":  {"admin-cli"},
				"grant_type": {"password"},
				"username":   {os.Getenv("KEYCLOAK_ADMIN_USER")},
				"password":   {os.Getenv("KEYCLOAK_ADMIN_PASSWORD")},
			},
		)

		if err != nil {
			return err
		}

		if code != 200 {
			return fmt.Errorf("fixture admin login: HTTP %d", code)
		}

		var token fixtureToken

		if err = json.Unmarshal(data, &token); err != nil {
			return err
		}

		fixtureAuth.admin = token.AccessToken
		fixtureAuth.adminExpiresAt = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	}

	endpoint := base + "/admin/realms/ecommerce"
	body := map[string]any{
		"username":      username,
		"enabled":       true,
		"emailVerified": true,
		"firstName":     "Fixture",
		"lastName":      "Customer",
		"email":         username + "@example.test",
		"attributes":    map[string][]string{"app_user_id": {user}},
		"credentials": []map[string]any{
			{
				"type":      "password",
				"value":     "course-password",
				"temporary": false,
			},
		},
	}
	_, code, err := fixtureRequest(ctx, http.MethodPost, endpoint+"/users", fixtureAuth.admin, body)

	if err != nil {
		return err
	}

	if code != 201 && code != 409 {
		return fmt.Errorf("fixture provisioning: HTTP %d", code)
	}

	data, code, err := fixtureRequest(
		ctx,
		http.MethodGet,
		endpoint+"/users?exact=true&username="+url.QueryEscape(username),
		fixtureAuth.admin,
		nil,
	)

	if err != nil {
		return err
	}

	if code != 200 {
		return fmt.Errorf("fixture user lookup: HTTP %d", code)
	}

	var users []struct {
		ID string `json:"id"`
	}

	if err = json.Unmarshal(data, &users); err != nil {
		return err
	}

	if len(users) != 1 {
		return fmt.Errorf("fixture user missing")
	}

	role, code, err := fixtureRequest(ctx, http.MethodGet, endpoint+"/roles/customer", fixtureAuth.admin, nil)

	if err != nil {
		return err
	}

	if code != 200 {
		return fmt.Errorf("fixture role lookup: HTTP %d", code)
	}

	_, code, err = fixtureRequest(
		ctx,
		http.MethodPost,
		endpoint+"/users/"+users[0].ID+"/role-mappings/realm",
		fixtureAuth.admin,
		[]json.RawMessage{role},
	)

	if err != nil {
		return err
	}

	if code != 204 {
		return fmt.Errorf("fixture role assignment: HTTP %d", code)
	}

	return nil
}

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type observedDelivery struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
	Phase  string `json:"phase"`
}

type telegramClient struct {
	config *config
}

func newTelegramClient(cfg *config) *telegramClient {
	return &telegramClient{config: cfg}
}

func (c *telegramClient) records(ctx context.Context, kind, chat string) ([]observedDelivery, error) {
	address := c.config.TelegramURL + "/" + kind

	if chat != "" {
		address += "?" + url.Values{"chat_id": {chat}}.Encode()
	}

	res, err := c.config.sendTo(ctx, http.MethodGet, address, nil)

	if err != nil {
		return nil, err
	}

	if res.Status != http.StatusOK {
		return nil, fmt.Errorf("Telegram %s: HTTP %d: %s", kind, res.Status, res.Body)
	}

	var body map[string][]observedDelivery

	if err := json.Unmarshal(res.Body, &body); err != nil {
		return nil, err
	}

	rows, ok := body[kind]

	if !ok {
		return nil, fmt.Errorf("Telegram response has no %s", kind)
	}

	return rows, nil
}

func (c *telegramClient) rule(ctx context.Context, chat, mode string) error {
	return c.post(
		ctx,
		"/rules",
		map[string]string{
			"chat_id": chat,
			"mode":    mode,
		},
	)
}

func (c *telegramClient) failure(ctx context.Context, enabled bool) error {
	return c.post(ctx, "/fail", map[string]bool{"fail": enabled})
}

func (c *telegramClient) post(ctx context.Context, path string, body any) error {
	res, err := c.config.sendTo(ctx, http.MethodPost, c.config.TelegramURL+path, body)

	if err != nil {
		return err
	}

	if res.Status != http.StatusOK {
		return fmt.Errorf("Telegram %s: HTTP %d: %s", path, res.Status, res.Body)
	}

	return nil
}

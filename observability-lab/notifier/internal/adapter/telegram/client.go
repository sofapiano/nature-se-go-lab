package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "notifier/telegram"

var tracer = otel.Tracer(tracerName)

type httpClient interface {
	Do(*http.Request) (*http.Response, error)
}

var _ httpClient = (*http.Client)(nil)

type Client struct {
	baseURL string
	token   string
	http    httpClient
}

func New(baseURL, token string, client httpClient) *Client {
	return &Client{baseURL: baseURL, token: token, http: client}
}

type sendRequest struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

// sendResponse — минимум полей, которые нужны для проверки «ok: false».
// Ответ 200 с ok=false — ошибка доставки (Telegram так сообщает о проблемах
// бота/чата), см. TASK.md.
type sendResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description,omitempty"`
}

// Send отправляет сообщение. Span показывает длительность HTTP-вызова и результат.
// В телеметрию НЕ попадают: полный URL (в нём токен бота), тело сообщения,
// заголовки запроса. Только имя операции, статус-код и chat_id тестового чата.
func (c *Client) Send(ctx context.Context, chatID, text string) (err error) {
	ctx, span := tracer.Start(ctx, "telegram.sendMessage",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("peer.service", "telegram"),
			attribute.String("chat_id", chatID),
		))
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "telegram send failed")
			span.SetAttributes(attribute.String("result", "error"))
		} else {
			span.SetAttributes(attribute.String("result", "ok"))
		}
		span.End()
	}()

	body, err := json.Marshal(sendRequest{ChatID: chatID, Text: text})
	if err != nil {
		return fmt.Errorf("%w: marshal body: %v", entity.ErrDependency, err)
	}

	url := fmt.Sprintf("%s/bot%s/sendMessage", c.baseURL, c.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: build request: %v", entity.ErrDependency, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", entity.ErrDependency, err)
	}
	defer func() { _ = resp.Body.Close() }()

	span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: telegram returned %d", entity.ErrUnavailable, resp.StatusCode)
	}

	var result sendResponse
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("%w: decode response: %v", entity.ErrDependency, err)
	}
	if !result.OK {
		return fmt.Errorf("%w: telegram declined: %s", entity.ErrDependency, result.Description)
	}
	return nil
}

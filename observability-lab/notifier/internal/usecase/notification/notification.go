package notification

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

type Service struct {
	sender   sender
	bindings bindings
	inbox    inboxRepository
}

func New(sender sender, bindings bindings, inbox inboxRepository) *Service {
	return &Service{sender: sender, bindings: bindings, inbox: inbox}
}

// BindTelegram валидирует chat_id и сохраняет привязку.
func (s *Service) BindTelegram(ctx context.Context, userID, chatID string) error {
	value, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil || value == 0 {
		return fmt.Errorf("%w: chat_id must be a non-zero int64", entity.ErrInvalid)
	}
	return s.bindings.Set(ctx, strings.ToLower(userID), chatID)
}

// AcceptOrderStatusChanged — входная точка inbox: надёжно регистрируем событие
// и только потом отвечаем «принято». event_id обязателен: для gRPC-входа его
// проверяем здесь, для Kafka-входа — уже валидирует consumer через ValidateNotification.
func (s *Service) AcceptOrderStatusChanged(ctx context.Context, eventID, orderID, userID, status string, sequence int64) error {
	if eventID == "" {
		return fmt.Errorf("%w: event_id is required", entity.ErrInvalid)
	}
	event := entity.InboxEvent{
		EventID:  strings.ToLower(eventID),
		OrderID:  orderID,
		UserID:   strings.ToLower(userID),
		Status:   status,
		Sequence: sequence,
	}
	if err := s.inbox.Save(ctx, event); err != nil {
		return fmt.Errorf("accept inbox event: %w", err)
	}
	return nil
}

// SendOrderStatusChanged — логика ДОСТАВКИ, которую вызывает inbox-воркер.
// Без привязки сообщение не отправляется, но и ошибки нет. Ошибку Telegram
// возвращаем наверх — воркер запланирует retry.
func (s *Service) SendOrderStatusChanged(ctx context.Context, orderID, userID, status string) error {
	chatID, ok := s.bindings.Get(ctx, strings.ToLower(userID))
	if !ok {
		return nil
	}
	text := fmt.Sprintf("order_id=%s user_id=%s status=%s", orderID, userID, status)
	return s.sender.Send(ctx, chatID, text)
}

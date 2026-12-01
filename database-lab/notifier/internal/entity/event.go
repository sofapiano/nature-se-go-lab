package entity

import (
	"errors"
	"fmt"
	"regexp"
)

var (
	ErrInvalid     = errors.New("invalid notification")
	ErrUnavailable = errors.New("telegram unavailable")
	ErrDependency  = errors.New("telegram request failed")
	ErrConflict    = errors.New("inbox event payload conflict")
)

// uuidV7RE — UUIDv7 (RFC 9562) с RFC-вариантом; совпадает с правилом
// protovalidate для идентификаторов на границе gRPC.
var uuidV7RE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-7[0-9a-fA-F]{3}-[89aAbB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

// allowedNotificationStatuses — допустимые статусы заказа (значения OrderStatus enum).
var allowedNotificationStatuses = map[string]struct{}{
	"awaiting_payment": {},
	"payment_pending":  {},
	"paid":             {},
	"failed":           {},
	"cancelled":        {},
}

// ValidateNotification проверяет внешний payload на границе gRPC.
// Пустой event_id недопустим для HTTP-клиентов: ключ дедупликации обязан
// приходить вместе с событием. Usecase оставляет поддержку пустого ID для
// внутренних legacy-вызовов.
func ValidateNotification(eventID, orderID, userID, status string) error {
	if !uuidV7RE.MatchString(eventID) {
		return fmt.Errorf("%w: event_id must be a UUIDv7", ErrInvalid)
	}
	if !uuidV7RE.MatchString(orderID) {
		return fmt.Errorf("%w: order_id must be a UUIDv7", ErrInvalid)
	}
	if !uuidV7RE.MatchString(userID) {
		return fmt.Errorf("%w: user_id must be a UUIDv7", ErrInvalid)
	}
	if _, ok := allowedNotificationStatuses[status]; !ok {
		return fmt.Errorf("%w: unknown status %q", ErrInvalid, status)
	}
	return nil
}

// Binding — связка «пользователь → чат». chat_id храним строкой: группы
// получают отрицательные id, а int64-диапазон в тестах — часть контракта.
type Binding struct {
	UserID string
	ChatID string
}

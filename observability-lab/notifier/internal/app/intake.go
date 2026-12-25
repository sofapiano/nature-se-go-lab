package app

import (
	"context"
	"strings"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	notificationusecase "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/usecase/notification"
)

type bindingLookup interface {
	Get(ctx context.Context, userID string) (string, bool)
}

type skippedInbox interface {
	SaveSkipped(ctx context.Context, event entity.InboxEvent) error
}

// notificationIntake — тонкий слой между gRPC и usecase. Если получатель ещё не
// привязан, событие запоминается как обработанное сразу: иначе воркер доставит
// его уже после того, как привязка появится, и создаст дубликат.
type notificationIntake struct {
	service  *notificationusecase.Service
	bindings bindingLookup
	inbox    skippedInbox
}

func newNotificationIntake(
	service *notificationusecase.Service,
	bindings bindingLookup,
	inbox skippedInbox,
) *notificationIntake {
	return &notificationIntake{service: service, bindings: bindings, inbox: inbox}
}

func (s *notificationIntake) BindTelegram(ctx context.Context, userID, chatID string) error {
	return s.service.BindTelegram(ctx, userID, chatID)
}

func (s *notificationIntake) AcceptOrderStatusChanged(
	ctx context.Context,
	eventID, orderID, userID, status string,
	sequence int64,
) error {
	canonicalUserID := strings.ToLower(userID)
	if _, ok := s.bindings.Get(ctx, canonicalUserID); ok {
		return s.service.AcceptOrderStatusChanged(ctx, eventID, orderID, userID, status, sequence)
	}

	if eventID == "" {
		eventID = entity.NewUUIDv7()
	}
	return s.inbox.SaveSkipped(ctx, entity.InboxEvent{
		EventID:  strings.ToLower(eventID),
		OrderID:  orderID,
		UserID:   canonicalUserID,
		Status:   status,
		Sequence: sequence,
	})
}

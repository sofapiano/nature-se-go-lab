package order

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

// trustedUser — операции, ключуемые user_id (CreateOrder, ListOrders).
// Чужой user_id == несуществующий объект → NotFound.
func trustedUser(ctx context.Context, requested string) (string, error) {
	p, ok := authn.Current(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "unauthenticated")
	}
	if !strings.EqualFold(requested, p.UserID) {
		return "", status.Error(codes.NotFound, "resource not found")
	}
	return p.UserID, nil
}

// ownedOrder — операции, ключуемые order_id (GetOrder, PayOrder, CancelOrder).
// Владелец заказа неизменяем, поэтому проверка ДО вызова usecase гарантирует,
// что при отказе не тронуты ни состояние, ни Billing, ни резерв, ни outbox.
func (c *Controller) ownedOrder(ctx context.Context, orderID string) (entity.Order, error) {
	p, ok := authn.Current(ctx)
	if !ok {
		return entity.Order{}, status.Error(codes.Unauthenticated, "unauthenticated")
	}
	o, err := c.service.GetOrder(ctx, orderID)
	if err != nil {
		return entity.Order{}, converter.Error(err)
	}
	if !strings.EqualFold(o.UserID, p.UserID) {
		return entity.Order{}, status.Error(codes.NotFound, "resource not found")
	}
	return o, nil
}

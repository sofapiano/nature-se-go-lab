package interceptor

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	notifierpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
)

// NotificationValidation проверяет внешний payload уведомления до вызова контроллера.
// protovalidate задаёт только базовый формат строк, а ключ дедупликации и
// допустимые статусы — доменные инварианты, поэтому они проверяются здесь.
func NotificationValidation() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if r, ok := req.(*notifierpb.OrderStatusChangedNotificationRequest); ok {
			if err := entity.ValidateNotification(r.GetEventId(), r.GetOrderId(), r.GetUserId(), r.GetStatus()); err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
		}
		return handler(ctx, req)
	}
}

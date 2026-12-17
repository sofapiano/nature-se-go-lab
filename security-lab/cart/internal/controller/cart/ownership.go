package cart

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

// trustedUser сверяет запрошенный user_id с доверенным principal из токена.
// Чужой ресурс для пользователя не существует: NotFound, а не PermissionDenied,
// чтобы не раскрывать факт существования чужой корзины.
// В usecase уходит только доверенный userID — запрос «как есть» не проходит.
func trustedUser(ctx context.Context, requested string) (string, error) {
	p, ok := authn.Current(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "unauthenticated")
	}
	if requested != p.UserID {
		return "", status.Error(codes.NotFound, "resource not found")
	}
	return p.UserID, nil
}

package notification

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

// trustedUser — привязка Telegram принадлежит владельцу аккаунта.
// Чужой user_id == несуществующий объект → NotFound.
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

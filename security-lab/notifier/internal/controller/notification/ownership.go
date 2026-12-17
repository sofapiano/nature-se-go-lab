package notification

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

// trustedUser — привязка Telegram принадлежит владельцу аккаунта.
// UUID в проекте сравниваются без учёта регистра (тесты шлют и UPPER-форму),
// поэтому EqualFold; downstream отдаём канонический p.UserID из токена.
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

package grpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

// propagateToken переносит исходный токен входящего запроса в исходящий вызов LOMS.
// Токен берётся из доверенного контекста: интерцептор cart уже проверил его и сохранил
// через authn.WithPrincipal(ctx, p, raw). LOMS сам проверяет подпись и сам решает,
// чей это заказ: cart передаёт запрос как есть плюс токен и не подменяет user_id.
func propagateToken(ctx context.Context, method string, req, reply any,
	cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if tok := authn.Token(ctx); tok != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+tok)
	}
	return invoker(ctx, method, req, reply, cc, opts...)
}

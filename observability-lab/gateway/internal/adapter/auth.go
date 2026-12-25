package adapter

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/igoroutine-courses/microservices.ecommerce.gateway/internal/authn"
)

// propagateToken переносит исходный access token, проверенный httpapi, в исходящую
// gRPC metadata. Сервисы получают сам подписанный токен и проверяют его сами:
// gateway не «раздаёт доверие» и не подменяет identity заголовками X-User-Id/X-Role.
//
// Токен берётся из доверенного контекста (authn.Token того же пакета, которым httpapi
// кладёт principal), а не из сырых заголовков. Пустой токен — гость на публичной
// ручке — заголовок не порождает, чтобы каталог и остаток оставались доступны без входа.
func propagateToken(ctx context.Context, method string, req, reply any,
	cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if tok := authn.Token(ctx); tok != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+tok)
	}
	return invoker(ctx, method, req, reply, cc, opts...)
}

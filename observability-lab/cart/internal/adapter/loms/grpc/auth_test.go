package grpc

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	// Правильный импорт: общий пакет, а не gateway/internal
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

func TestPropagateToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ctx  context.Context
		want []string
	}{
		{"токен уходит в outgoing metadata", authn.WithPrincipal(context.Background(), authn.Principal{}, "jwt-abc"), []string{"Bearer jwt-abc"}},
		{"гость без токена — заголовок не добавлен", context.Background(), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got metadata.MD
			invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
				got, _ = metadata.FromOutgoingContext(ctx)
				return nil
			}
			require.NoError(t, propagateToken(tc.ctx, "/test.v1.Service/Method", nil, nil, nil, invoker))
			require.Equal(t, tc.want, got.Get("authorization"))
		})
	}
}

func TestPropagateTokenPreservesExistingMetadata(t *testing.T) {
	t.Parallel()
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-request-id", "42")
	ctx = authn.WithPrincipal(ctx, authn.Principal{}, "jwt-abc")

	var got metadata.MD
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		got, _ = metadata.FromOutgoingContext(ctx)
		return nil
	}
	require.NoError(t, propagateToken(ctx, "/test.v1.Service/Method", nil, nil, nil, invoker))
	require.Equal(t, []string{"42"}, got.Get("x-request-id"))
	require.Equal(t, []string{"Bearer jwt-abc"}, got.Get("authorization"))
}

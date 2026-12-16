package interceptor_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/interceptor"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
)

// TestPolicy_CoversEveryMethod — новая ручка не должна остаться без правила:
// без него она уйдёт в deny-by-default и сломается в проде молча.
func TestPolicy_CoversEveryMethod(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()
	desc := cartpb.Cart_ServiceDesc

	for _, method := range desc.Methods {
		require.Contains(t, policy, "/"+desc.ServiceName+"/"+method.MethodName)
	}

	for _, stream := range desc.Streams {
		require.Contains(t, policy, "/"+desc.ServiceName+"/"+stream.StreamName)
	}
}

// TestPolicy_CartIsNeverPublic — корзина приватна целиком; случайный Public
// здесь означал бы доступ к чужой корзине без токена.
func TestPolicy_CartIsNeverPublic(t *testing.T) {
	t.Parallel()

	for method, rule := range interceptor.Policy() {
		require.False(t, rule.IsPublic(), method)
		require.Equal(t, authn.Customer, rule.RequiredRole(), method)
	}
}

var _ = grpc.ServiceDesc{} // импорт grpc нужен только для типов в ServiceDesc
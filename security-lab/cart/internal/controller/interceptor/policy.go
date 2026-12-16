// Package interceptor описывает транспортные правила доступа сервиса Cart.
package interceptor

import (
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
)

// Policy — матрица доступа Cart. Корзина целиком приватна: роль customer
// плюс проверка владения user_id, которая выполняется ниже транспорта.
func Policy() grpcauth.Policy {
	return grpcauth.Methods(cartpb.Cart_ServiceDesc.ServiceName, map[string]grpcauth.Rule{
		"AddItem":         grpcauth.Requires(authn.Customer),
		"SetItemQuantity": grpcauth.Requires(authn.Customer),
		"DeleteItem":      grpcauth.Requires(authn.Customer),
		"ClearCart":       grpcauth.Requires(authn.Customer),
		"ListCart":        grpcauth.Requires(authn.Customer),
		"CheckoutCart":    grpcauth.Requires(authn.Customer),
	})
}

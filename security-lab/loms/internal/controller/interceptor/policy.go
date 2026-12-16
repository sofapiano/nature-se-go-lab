package interceptor

import (
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stockspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
)

// Policy — матрица доступа LOMS. На одном gRPC-сервере живут три сервиса:
// каталог, склад и заказы, поэтому их правила объединяются.
//
// Чтение каталога и остатка публично. Запись каталога и склада — catalog_manager.
// Заказы — customer; принадлежность заказа проверяется в usecase до побочных эффектов.
func Policy() grpcauth.Policy {
	return grpcauth.Merge(
		grpcauth.Methods(productpb.ProductService_ServiceDesc.ServiceName, map[string]grpcauth.Rule{
			"ListProducts":  grpcauth.Public(),
			"GetProduct":    grpcauth.Public(),
			"CreateProduct": grpcauth.Requires(authn.Manager),
			"UpdateProduct": grpcauth.Requires(authn.Manager),
		}),
		grpcauth.Methods(stockspb.Stocks_ServiceDesc.ServiceName, map[string]grpcauth.Rule{
			"GetStock":     grpcauth.Public(),
			"SetStock":     grpcauth.Requires(authn.Manager),
			"ReceiveStock": grpcauth.Requires(authn.Manager),
		}),
		grpcauth.Methods(lomspb.Loms_ServiceDesc.ServiceName, map[string]grpcauth.Rule{
			"CreateOrder": grpcauth.Requires(authn.Customer),
			"ListOrders":  grpcauth.Requires(authn.Customer),
			"GetOrder":    grpcauth.Requires(authn.Customer),
			"PayOrder":    grpcauth.Requires(authn.Customer),
			"CancelOrder": grpcauth.Requires(authn.Customer),
		}),
	)
}

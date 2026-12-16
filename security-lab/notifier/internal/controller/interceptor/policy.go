package interceptor

import (
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	notifierpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
)

// Policy — матрица доступа Notifier.
//
// Привязка Telegram — человеческая операция владельца аккаунта.
// Приём уведомления — техническая учётная запись с ролью notification_ingest:
// Principal.Has не позволит человеку вызвать её, а техучётке — привязать Telegram.
//
// Kafka-консьюмер вызывает usecase напрямую, минуя gRPC, и в эту матрицу не входит.
func Policy() grpcauth.Policy {
	return grpcauth.Methods(notifierpb.Notifier_ServiceDesc.ServiceName, map[string]grpcauth.Rule{
		"BindTelegram":                       grpcauth.Requires(authn.Customer),
		"SendOrderStatusChangedNotification": grpcauth.Requires(authn.Ingest),
	})
}

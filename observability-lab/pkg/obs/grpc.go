package obs

import (
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc/stats"
)

// notHealth — предикат фильтра: true значит «инструментируем».
// Health/Check и Health/Watch исключаем: пробы готовности идут постоянно и
// засорили бы Jaeger сотнями пустых трейсов.
func notHealth(info *stats.RPCTagInfo) bool {
	return !strings.HasPrefix(info.FullMethodName, "/grpc.health.v1.Health/")
}

// ServerStatsHandler — otelgrpc для gRPC-сервера. Подключается через
// grpc.StatsHandler и НЕ трогает цепочку интерсепторов (auth/validation/policy).
// Использует глобальный TracerProvider и пропагатор, которые ставит InitTrace.
func ServerStatsHandler() stats.Handler {
	return otelgrpc.NewServerHandler(otelgrpc.WithFilter(notHealth))
}

// ClientStatsHandler — otelgrpc для gRPC-клиента: создаёт client-span и
// пробрасывает traceparent в outgoing metadata (рядом с authorization, не вместо).
func ClientStatsHandler() stats.Handler {
	return otelgrpc.NewClientHandler()
}

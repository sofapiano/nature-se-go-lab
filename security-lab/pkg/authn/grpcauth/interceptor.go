package grpcauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
)

const authorizationHeader = "authorization"

// Клиенту сообщается только категория отказа: ни текста ошибки подписи,
// ни ключей, ни токена, ни деталей внутреннего устройства.
var (
	errUnauthenticated  = status.Error(codes.Unauthenticated, "unauthenticated")
	errPermissionDenied = status.Error(codes.PermissionDenied, "permission denied")
	errUnavailable      = status.Error(codes.Unavailable, "temporarily unavailable")
)

// Verifier — порт проверки access token. Реализация: *authn.Verifier.
type Verifier interface {
	Verify(ctx context.Context, accessToken string) (authn.Principal, error)
}

// Interceptor отвечает на два вопроса до вызова обработчика:
// кто обращается (валидный access token) и может ли он выполнять операцию (роль).
// Принадлежность конкретного объекта проверяется ниже — в usecase и репозитории.
type Interceptor struct {
	verifier Verifier
	policy   Policy
	logger   *slog.Logger
}

// New создаёт интерцептор. Матрица копируется, поэтому вызывающая сторона
// не может изменить правила после старта сервера.
func New(verifier Verifier, policy Policy, logger *slog.Logger) (*Interceptor, error) {
	if verifier == nil {
		return nil, errors.New("grpcauth: verifier is required")
	}

	if logger == nil {
		return nil, errors.New("grpcauth: logger is required")
	}

	if len(policy) == 0 {
		return nil, errors.New("grpcauth: policy is empty")
	}

	owned := make(Policy, len(policy))

	for method, rule := range policy {
		if !rule.public && rule.role == "" {
			return nil, fmt.Errorf("grpcauth: rule for %q requires a role", method)
		}

		owned[method] = rule
	}

	return &Interceptor{verifier: verifier, policy: owned, logger: logger}, nil
}

// Unary возвращает интерцептор для обычных вызовов.
func (i *Interceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		ctx, err := i.authorize(ctx, info.FullMethod)
		if err != nil {
			return nil, err
		}

		return handler(ctx, req)
	}
}

// Stream возвращает интерцептор для потоковых вызовов. Без него защита
// распространялась бы только на unary-методы.
func (i *Interceptor) Stream() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		ctx, err := i.authorize(stream.Context(), info.FullMethod)
		if err != nil {
			return err
		}

		return handler(srv, serverStream{ServerStream: stream, ctx: ctx})
	}
}

// serverStream подменяет контекст потока, чтобы обработчик увидел principal.
type serverStream struct {
	grpc.ServerStream
	ctx context.Context //nolint:containedctx // обёртка ServerStream обязана хранить ctx: это единственный способ переопределить Context() потока, паттерн go-grpc-middleware
}

func (s serverStream) Context() context.Context {
	return s.ctx
}

func (i *Interceptor) authorize(ctx context.Context, fullMethod string) (context.Context, error) {
	if isInfrastructure(fullMethod) {
		return ctx, nil
	}

	rule, known := i.policy[fullMethod]
	if !known {
		return nil, i.deny(ctx, fullMethod, "unknown_method", errPermissionDenied)
	}

	ctx, principal, err := i.authenticate(ctx, rule.public)
	if err != nil {
		return nil, i.deny(ctx, fullMethod, status.Code(err).String(), err)
	}

	if rule.public || principal.Has(rule.role) {
		return ctx, nil
	}

	return nil, i.deny(ctx, fullMethod, "missing_role", errPermissionDenied)
}

// authenticate проверяет токен и кладёт доверенный principal в контекст.
// allowGuest=true означает: отсутствие токена допустимо, но предъявленный
// токен обязан быть валидным — иначе гость с мусором в заголовке проходил бы дальше.
func (i *Interceptor) authenticate(ctx context.Context, allowGuest bool) (context.Context, authn.Principal, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	values := md.Get(authorizationHeader)

	if len(values) == 0 {
		if allowGuest {
			return ctx, authn.Principal{}, nil
		}

		return nil, authn.Principal{}, errUnauthenticated
	}

	raw, err := authn.ParseBearer(values)
	if err != nil {
		return nil, authn.Principal{}, errUnauthenticated
	}

	principal, err := i.verifier.Verify(ctx, raw)
	if err != nil {
		if errors.Is(err, authn.ErrUnavailable) {
			return nil, authn.Principal{}, errUnavailable
		}

		return nil, authn.Principal{}, errUnauthenticated
	}

	return authn.WithPrincipal(ctx, principal, raw), principal, nil
}

// deny журналирует отказ без токена и персональных данных и возвращает
// уже готовую status-ошибку с нейтральным сообщением.
func (i *Interceptor) deny(ctx context.Context, method, reason string, err error) error {
	i.logger.WarnContext(ctx, "access denied",
		slog.String("method", method),
		slog.String("reason", reason),
	)

	return err
}

// isInfrastructure — служебные операции probes. Они публичны всегда:
// если закрыть health, контейнеры не пройдут readiness.
func isInfrastructure(fullMethod string) bool {
	switch fullMethod {
	case "/grpc.health.v1.Health/Check", "/grpc.health.v1.Health/Watch":
		return true
	default:
		return false
	}
}

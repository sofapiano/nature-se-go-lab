package interceptor_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/interceptor"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	notifierpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
)

func notifierMethod(name string) string {
	return "/" + notifierpb.Notifier_ServiceDesc.ServiceName + "/" + name
}

// fullMethods собирает точные строки методов из сгенерированного ServiceDesc.
func fullMethods(descs ...*grpc.ServiceDesc) []string {
	methods := make([]string, 0)

	for _, desc := range descs {
		for _, method := range desc.Methods {
			methods = append(methods, "/"+desc.ServiceName+"/"+method.MethodName)
		}

		for _, stream := range desc.Streams {
			methods = append(methods, "/"+desc.ServiceName+"/"+stream.StreamName)
		}
	}

	return methods
}

type policyVerifier struct {
	principal authn.Principal
}

func (v policyVerifier) Verify(context.Context, string) (authn.Principal, error) {
	return v.principal, nil
}

func newAuth(t *testing.T, principal authn.Principal) *grpcauth.Interceptor {
	t.Helper()

	ic, err := grpcauth.New(
		policyVerifier{principal: principal},
		interceptor.Policy(),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	require.NoError(t, err)

	return ic
}

func bearerContext() context.Context {
	return metadata.NewIncomingContext(context.Background(),
		metadata.MD{"authorization": []string{"Bearer token"}})
}

func invoke(ctx context.Context, ic *grpcauth.Interceptor, fullMethod string) (bool, error) {
	called := false

	_, err := ic.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: fullMethod},
		func(context.Context, any) (any, error) {
			called = true

			return nil, nil
		})

	return called, err
}

// TestPolicy_CoversEveryMethod — новая ручка Notifier обязана получить правило.
// Обратная проверка (Len) ловит правило для несуществующего метода.
func TestPolicy_CoversEveryMethod(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()
	expected := fullMethods(&notifierpb.Notifier_ServiceDesc)

	for _, fullMethod := range expected {
		require.Contains(t, policy, fullMethod)
	}

	require.Len(t, policy, len(expected))
}

// TestPolicy_NothingIsPublic — у Notifier нет публичных бизнес-операций:
// привязка Telegram приватна, приём уведомлений требует техническую учётку.
func TestPolicy_NothingIsPublic(t *testing.T) {
	t.Parallel()

	for fullMethod, rule := range interceptor.Policy() {
		require.False(t, rule.IsPublic(), fullMethod)
		require.NotEmpty(t, rule.RequiredRole(), fullMethod)
	}
}

// TestPolicy_RolesPerOperation — привязка Telegram человеческая,
// приём уведомления машинный.
func TestPolicy_RolesPerOperation(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()

	require.Equal(t, authn.Customer, policy[notifierMethod("BindTelegram")].RequiredRole())
	require.Equal(t, authn.Ingest, policy[notifierMethod("SendOrderStatusChangedNotification")].RequiredRole())
}

// TestPolicy_HumanAndServiceAreSeparated — предохранитель Principal.Has:
// человек не принимает уведомления, техучётка не привязывает Telegram,
// даже если соответствующая роль окажется в списке ролей токена.
func TestPolicy_HumanAndServiceAreSeparated(t *testing.T) {
	t.Parallel()

	bind := notifierMethod("BindTelegram")
	send := notifierMethod("SendOrderStatusChangedNotification")

	customer := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000101",
		Roles:  []string{authn.Customer, authn.Ingest},
	}
	manager := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000104",
		Roles:  []string{authn.Manager},
	}
	service := authn.Principal{Service: true, Roles: []string{authn.Ingest, authn.Customer}}

	tests := []struct {
		name      string
		principal authn.Principal
		method    string
		want      codes.Code
	}{
		{"покупатель привязывает свой Telegram", customer, bind, codes.OK},
		{"человек не принимает уведомления", customer, send, codes.PermissionDenied},
		{"техучётка принимает уведомление", service, send, codes.OK},
		{"техучётка не привязывает Telegram", service, bind, codes.PermissionDenied},
		{"менеджер не привязывает Telegram", manager, bind, codes.PermissionDenied},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ic := newAuth(t, tc.principal)

			called, err := invoke(bearerContext(), ic, tc.method)
			require.Equal(t, tc.want, status.Code(err))
			require.Equal(t, tc.want == codes.OK, called)
		})
	}
}

// TestPolicy_TokenIsRequired — без токена обе операции отклоняются,
// в том числе при прямом вызове gRPC в обход gateway.
func TestPolicy_TokenIsRequired(t *testing.T) {
	t.Parallel()

	ic := newAuth(t, authn.Principal{Roles: []string{authn.Customer}})

	for _, name := range []string{"BindTelegram", "SendOrderStatusChangedNotification"} {
		called, err := invoke(context.Background(), ic, notifierMethod(name))
		require.Equal(t, codes.Unauthenticated, status.Code(err), name)
		require.False(t, called, name)
	}
}

// TestPolicy_HealthStaysPublic — Notifier регистрирует health-сервер;
// если закрыть пробы, контейнер не пройдёт readiness.
func TestPolicy_HealthStaysPublic(t *testing.T) {
	t.Parallel()

	ic := newAuth(t, authn.Principal{})

	called, err := invoke(context.Background(), ic, "/grpc.health.v1.Health/Check")
	require.Equal(t, codes.OK, status.Code(err))
	require.True(t, called)
}

// TestPolicy_UnknownMethodDenied — deny-by-default.
func TestPolicy_UnknownMethodDenied(t *testing.T) {
	t.Parallel()

	ic := newAuth(t, authn.Principal{Roles: []string{authn.Customer, authn.Ingest}})

	called, err := invoke(bearerContext(), ic, notifierMethod("BrandNewHandler"))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.False(t, called)
}

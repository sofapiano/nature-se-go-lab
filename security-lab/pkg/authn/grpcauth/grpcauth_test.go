package grpcauth_test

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

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
)

const (
	testService   = "test.v1.Shop"
	buyMethod     = "/" + testService + "/Buy"
	browseMethod  = "/" + testService + "/Browse"
	healthCheck   = "/grpc.health.v1.Health/Check"
	healthWatch   = "/grpc.health.v1.Health/Watch"
	unknownMethod = "/" + testService + "/BrandNewHandler"
)

type verifierStub struct {
	principal authn.Principal
	err       error
	calls     int
}

func (v *verifierStub) Verify(context.Context, string) (authn.Principal, error) {
	v.calls++

	return v.principal, v.err
}

func setup(t *testing.T, verifier grpcauth.Verifier) *grpcauth.Interceptor {
	t.Helper()

	ic, err := grpcauth.New(verifier, grpcauth.Methods(testService, map[string]grpcauth.Rule{
		"Buy":    grpcauth.Requires(authn.Customer),
		"Browse": grpcauth.Public(),
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)

	return ic
}

func TestUnary(t *testing.T) {
	t.Parallel()

	customer := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000101",
		Roles:  []string{authn.Customer},
	}
	manager := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000104",
		Roles:  []string{authn.Manager},
	}
	service := authn.Principal{Service: true, Roles: []string{authn.Ingest}}

	tests := []struct {
		name        string
		method      string
		principal   authn.Principal
		verifyErr   error
		header      []string // nil — заголовка нет вовсе
		wantCode    codes.Code
		wantHandler bool
		wantCalls   int
	}{
		{"protected без токена", buyMethod, customer, nil, nil, codes.Unauthenticated, false, 0},
		{"protected с чужой схемой", buyMethod, customer, nil, []string{"Basic x"}, codes.Unauthenticated, false, 0},
		{"protected с пустым bearer", buyMethod, customer, nil, []string{"Bearer "}, codes.Unauthenticated, false, 0},
		{"protected с двумя заголовками", buyMethod, customer, nil, []string{"Bearer a", "Bearer b"}, codes.Unauthenticated, false, 0},
		{"protected с невалидным токеном", buyMethod, customer, authn.ErrUnauthorized, []string{"Bearer bad"}, codes.Unauthenticated, false, 1},
		{"protected при недоступном IdP", buyMethod, customer, authn.ErrUnavailable, []string{"Bearer x"}, codes.Unavailable, false, 1},
		{"protected с нужной ролью", buyMethod, customer, nil, []string{"Bearer good"}, codes.OK, true, 1},
		{"protected без нужной роли", buyMethod, manager, nil, []string{"Bearer good"}, codes.PermissionDenied, false, 1},
		{"protected техучёткой", buyMethod, service, nil, []string{"Bearer good"}, codes.PermissionDenied, false, 1},
		{"неизвестный метод запрещён", unknownMethod, customer, nil, []string{"Bearer good"}, codes.PermissionDenied, false, 0},
		{"public без токена", browseMethod, customer, nil, nil, codes.OK, true, 0},
		{"public с валидным токеном", browseMethod, customer, nil, []string{"Bearer good"}, codes.OK, true, 1},
		{"public с мусорным токеном", browseMethod, customer, authn.ErrUnauthorized, []string{"Bearer bad"}, codes.Unauthenticated, false, 1},
		{"health без токена", healthCheck, customer, nil, nil, codes.OK, true, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			verifier := &verifierStub{principal: tc.principal, err: tc.verifyErr}
			ic := setup(t, verifier)

			ctx := context.Background()
			if tc.header != nil {
				ctx = metadata.NewIncomingContext(ctx, metadata.MD{"authorization": tc.header})
			}

			called := false
			_, err := ic.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tc.method},
				func(context.Context, any) (any, error) {
					called = true

					return "ok", nil
				})

			require.Equal(t, tc.wantCode, status.Code(err))
			require.Equal(t, tc.wantHandler, called)
			require.Equal(t, tc.wantCalls, verifier.calls)
		})
	}
}

// TestUnary_PutsPrincipalAndTokenIntoContext — обработчик должен получить
// доверенный principal и исходный токен (для проброса в соседний сервис).
func TestUnary_PutsPrincipalAndTokenIntoContext(t *testing.T) {
	t.Parallel()

	want := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000101",
		Roles:  []string{authn.Customer},
	}
	ic := setup(t, &verifierStub{principal: want})

	ctx := metadata.NewIncomingContext(context.Background(),
		metadata.MD{"authorization": []string{"Bearer original"}})

	_, err := ic.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: buyMethod},
		func(ctx context.Context, _ any) (any, error) {
			got, ok := authn.Current(ctx)
			require.True(t, ok)
			require.Equal(t, want.UserID, got.UserID)
			require.Equal(t, "original", authn.Token(ctx))

			return nil, nil
		})
	require.NoError(t, err)
}

type streamStub struct {
	grpc.ServerStream
	ctx context.Context //nolint:containedctx // заглушка потока в тестах: тот же паттерн обёртки ServerStream
}

func (s streamStub) Context() context.Context { return s.ctx }

func TestStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		method      string
		header      []string
		wantCode    codes.Code
		wantHandler bool
	}{
		{"protected поток без токена", buyMethod, nil, codes.Unauthenticated, false},
		{"protected поток с токеном", buyMethod, []string{"Bearer good"}, codes.OK, true},
		{"health Watch публичен", healthWatch, nil, codes.OK, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			verifier := &verifierStub{principal: authn.Principal{Roles: []string{authn.Customer}}}
			ic := setup(t, verifier)

			ctx := context.Background()
			if tc.header != nil {
				ctx = metadata.NewIncomingContext(ctx, metadata.MD{"authorization": tc.header})
			}

			called := false
			err := ic.Stream()(nil, streamStub{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: tc.method},
				func(_ any, stream grpc.ServerStream) error {
					called = true
					_, ok := authn.Current(stream.Context())
					require.Equal(t, tc.header != nil, ok)

					return nil
				})

			require.Equal(t, tc.wantCode, status.Code(err))
			require.Equal(t, tc.wantHandler, called)
		})
	}
}

func TestNew_RejectsBrokenConfiguration(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	verifier := &verifierStub{}
	valid := grpcauth.Methods(testService, map[string]grpcauth.Rule{"Buy": grpcauth.Requires(authn.Customer)})

	_, err := grpcauth.New(nil, valid, logger)
	require.Error(t, err)

	_, err = grpcauth.New(verifier, nil, logger)
	require.Error(t, err)

	_, err = grpcauth.New(verifier, valid, nil)
	require.Error(t, err)

	_, err = grpcauth.New(verifier, grpcauth.Methods(testService, map[string]grpcauth.Rule{"Buy": {}}), logger)
	require.Error(t, err)
}

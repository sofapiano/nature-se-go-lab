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

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/interceptor"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stockspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
)

// lomsServices — все сервисы, живущие на одном gRPC-сервере LOMS.
// Если добавится четвёртый, его достаточно дописать здесь, и тесты полноты
// начнут требовать для него правила доступа.
func lomsServices() []*grpc.ServiceDesc {
	return []*grpc.ServiceDesc{
		&productpb.ProductService_ServiceDesc,
		&stockspb.Stocks_ServiceDesc,
		&lomspb.Loms_ServiceDesc,
	}
}

// fullMethods собирает точные строки /<package>.<Service>/<Method> из
// сгенерированного кода — того же источника, по которому gRPC маршрутизирует вызов.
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

func methodOf(desc *grpc.ServiceDesc, name string) string {
	return "/" + desc.ServiceName + "/" + name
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

// invoke прогоняет вызов через интерцептор и сообщает, дошёл ли он до обработчика.
func invoke(ctx context.Context, ic *grpcauth.Interceptor, fullMethod string) (bool, error) {
	called := false

	_, err := ic.Unary()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: fullMethod},
		func(context.Context, any) (any, error) {
			called = true

			return nil, nil
		})

	return called, err
}

// TestPolicy_CoversEveryMethod — новая ручка не должна остаться без правила:
// без него она уйдёт в deny-by-default и сломается молча. Обратная проверка
// (Len) ловит опечатки: правило для несуществующего метода — мёртвая запись.
func TestPolicy_CoversEveryMethod(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()
	expected := fullMethods(lomsServices()...)

	for _, fullMethod := range expected {
		require.Contains(t, policy, fullMethod)
	}

	require.Len(t, policy, len(expected))
}

// TestPolicy_EveryRuleIsMeaningful — правило обязано либо разрешать гостя,
// либо требовать конкретную роль. Пустое правило запрещает всё и почти всегда
// является опечаткой.
func TestPolicy_EveryRuleIsMeaningful(t *testing.T) {
	t.Parallel()

	for fullMethod, rule := range interceptor.Policy() {
		require.True(t, rule.IsPublic() || rule.RequiredRole() != "", fullMethod)
	}
}

// TestPolicy_PublicSetIsExact — публичных операций ровно три: чтение каталога,
// карточки товара и остатка. Случайный Public на записи склада открыл бы
// изменение остатков любому гостю.
func TestPolicy_PublicSetIsExact(t *testing.T) {
	t.Parallel()

	want := []string{
		methodOf(&productpb.ProductService_ServiceDesc, "ListProducts"),
		methodOf(&productpb.ProductService_ServiceDesc, "GetProduct"),
		methodOf(&stockspb.Stocks_ServiceDesc, "GetStock"),
	}

	got := make([]string, 0)

	for fullMethod, rule := range interceptor.Policy() {
		if rule.IsPublic() {
			got = append(got, fullMethod)
		}
	}

	require.ElementsMatch(t, want, got)
}

// TestPolicy_ManagerOperations — запись каталога и склада только для catalog_manager.
func TestPolicy_ManagerOperations(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()

	operations := []string{
		methodOf(&productpb.ProductService_ServiceDesc, "CreateProduct"),
		methodOf(&productpb.ProductService_ServiceDesc, "UpdateProduct"),
		methodOf(&stockspb.Stocks_ServiceDesc, "SetStock"),
		methodOf(&stockspb.Stocks_ServiceDesc, "ReceiveStock"),
	}

	for _, fullMethod := range operations {
		require.False(t, policy[fullMethod].IsPublic(), fullMethod)
		require.Equal(t, authn.Manager, policy[fullMethod].RequiredRole(), fullMethod)
	}
}

// TestPolicy_CustomerOperations — заказы только для customer.
func TestPolicy_CustomerOperations(t *testing.T) {
	t.Parallel()

	policy := interceptor.Policy()

	operations := []string{
		methodOf(&lomspb.Loms_ServiceDesc, "CreateOrder"),
		methodOf(&lomspb.Loms_ServiceDesc, "ListOrders"),
		methodOf(&lomspb.Loms_ServiceDesc, "GetOrder"),
		methodOf(&lomspb.Loms_ServiceDesc, "PayOrder"),
		methodOf(&lomspb.Loms_ServiceDesc, "CancelOrder"),
	}

	for _, fullMethod := range operations {
		require.False(t, policy[fullMethod].IsPublic(), fullMethod)
		require.Equal(t, authn.Customer, policy[fullMethod].RequiredRole(), fullMethod)
	}
}

// TestPolicy_GuestAccess — каталог и остаток читает гость, заказы — нет.
func TestPolicy_GuestAccess(t *testing.T) {
	t.Parallel()

	ic := newAuth(t, authn.Principal{})

	tests := []struct {
		name   string
		method string
		want   codes.Code
	}{
		{"гость читает каталог", methodOf(&productpb.ProductService_ServiceDesc, "ListProducts"), codes.OK},
		{"гость читает карточку", methodOf(&productpb.ProductService_ServiceDesc, "GetProduct"), codes.OK},
		{"гость читает остаток", methodOf(&stockspb.Stocks_ServiceDesc, "GetStock"), codes.OK},
		{"гость не создаёт товар", methodOf(&productpb.ProductService_ServiceDesc, "CreateProduct"), codes.Unauthenticated},
		{"гость не создаёт заказ", methodOf(&lomspb.Loms_ServiceDesc, "CreateOrder"), codes.Unauthenticated},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			called, err := invoke(context.Background(), ic, tc.method)
			require.Equal(t, tc.want, status.Code(err))
			require.Equal(t, tc.want == codes.OK, called)
		})
	}
}

// TestPolicy_RoleSeparation — менеджер не суперпользователь: право менять склад
// не даёт права оплачивать заказы. Покупатель, в свою очередь, не меняет склад.
func TestPolicy_RoleSeparation(t *testing.T) {
	t.Parallel()

	customer := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000101",
		Roles:  []string{authn.Customer},
	}
	manager := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000104",
		Roles:  []string{authn.Manager},
	}
	both := authn.Principal{
		UserID: "01900000-0000-7000-8000-000000000103",
		Roles:  []string{authn.Customer, authn.Manager},
	}
	service := authn.Principal{Service: true, Roles: []string{authn.Ingest}}

	setStock := methodOf(&stockspb.Stocks_ServiceDesc, "SetStock")
	payOrder := methodOf(&lomspb.Loms_ServiceDesc, "PayOrder")

	tests := []struct {
		name      string
		principal authn.Principal
		method    string
		want      codes.Code
	}{
		{"покупатель не меняет склад", customer, setStock, codes.PermissionDenied},
		{"покупатель оплачивает свой заказ", customer, payOrder, codes.OK},
		{"менеджер меняет склад", manager, setStock, codes.OK},
		{"менеджер не оплачивает заказы", manager, payOrder, codes.PermissionDenied},
		{"обе роли: склад", both, setStock, codes.OK},
		{"обе роли: оплата", both, payOrder, codes.OK},
		{"техучётка не читает заказ", service, payOrder, codes.PermissionDenied},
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

// TestPolicy_UnknownMethodDenied — deny-by-default: метод, которого нет в
// матрице, запрещён, и верификатор при этом даже не вызывается.
func TestPolicy_UnknownMethodDenied(t *testing.T) {
	t.Parallel()

	ic := newAuth(t, authn.Principal{Roles: []string{authn.Customer, authn.Manager}})

	called, err := invoke(bearerContext(), ic, methodOf(&lomspb.Loms_ServiceDesc, "BrandNewHandler"))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.False(t, called)
}

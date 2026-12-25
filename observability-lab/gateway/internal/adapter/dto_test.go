package adapter

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
)

// forbidden — поля, которые клиент не вправе назначать себе сам.
// price допустим только в manager-ручках товара (CreateProduct/UpdateProduct),
// которые сюда сознательно не входят.
var forbidden = []string{
	"price", "total", "total_price", "total_amount_minor",
	"status", "payment", "payments", "owner", "roles", "history", "antifraud",
}

func assertNoPrivilegedFields(t *testing.T, msg proto.Message) {
	t.Helper()
	fields := msg.ProtoReflect().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		for _, f := range forbidden {
			require.NotEqual(t, f, name,
				"%s не должен принимать поле %q", msg.ProtoReflect().Descriptor().FullName(), name)
		}
	}
}

// TestUserDTOs_HaveNoPrivilegedFields — структурный страж этапа 7.
// Если в пользовательский запрос когда-нибудь добавят price/status/owner,
// тест упадёт раньше, чем это станет дырой.
func TestUserDTOs_HaveNoPrivilegedFields(t *testing.T) {
	t.Parallel()
	for _, msg := range []proto.Message{
		&cartpb.AddItemRequest{}, &cartpb.SetItemQuantityRequest{}, &cartpb.DeleteItemRequest{},
		&cartpb.ClearCartRequest{}, &cartpb.ListCartRequest{}, &cartpb.CheckoutCartRequest{},
		&lomspb.CreateOrderRequest{}, &lomspb.ItemInput{}, &lomspb.ListOrdersRequest{},
		&lomspb.GetOrderRequest{}, &lomspb.PayOrderRequest{}, &lomspb.CancelOrderRequest{},
	} {
		assertNoPrivilegedFields(t, msg)
	}
}

// TestBoundary_DropsInjectedFields — поведенческий страж: тот самый unmarshaler,
// которым адаптер читает тело HTTP-запроса, отбрасывает инъекцию, а user_id
// передаёт как есть (отказ по владению примет сервис, не адаптер).
func TestBoundary_DropsInjectedFields(t *testing.T) {
	t.Parallel()

	var add cartpb.AddItemRequest
	require.NoError(t, unmarshaler.Unmarshal([]byte(
		`{"user_id":"01900000-0000-7000-8000-000000000001","sku":"SKU-1","count":2,`+
			`"price":1,"total":999,"status":"paid","owner":"attacker","roles":["admin"]}`), &add))
	require.Equal(t, "SKU-1", add.GetSku())
	require.Equal(t, uint32(2), add.GetCount())
	require.Equal(t, "01900000-0000-7000-8000-000000000001", add.GetUserId()) // не подменён
	require.Empty(t, add.ProtoReflect().GetUnknown())

	var co lomspb.CreateOrderRequest
	require.NoError(t, unmarshaler.Unmarshal([]byte(
		`{"user_id":"01900000-0000-7000-8000-000000000001","request_id":"01900000-0000-7000-8000-000000000002",`+
			`"items":[{"sku":"SKU-1","count":2,"price":1,"name":"hack"}],"total":999,"status":"paid"}`), &co))
	require.Len(t, co.GetItems(), 1)
	require.Equal(t, "SKU-1", co.GetItems()[0].GetSku())
	require.Equal(t, uint32(2), co.GetItems()[0].GetCount())
	require.Empty(t, co.ProtoReflect().GetUnknown())
	require.Empty(t, co.GetItems()[0].ProtoReflect().GetUnknown())
}

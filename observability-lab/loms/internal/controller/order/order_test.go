package order_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	. "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order"
	mocks "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order/mocks"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
)

const (
	userID    = "01900000-0000-7000-8000-000000000001"
	requestID = "01900000-0000-7000-8000-000000000002"
	orderID   = "01900000-0000-7000-8000-000000000003"
	foreign   = "01900000-0000-7000-8000-000000000099"
)

func authCtx() context.Context {
	return authn.WithPrincipal(context.Background(), authn.Principal{UserID: userID}, "test-token")
}

func setup(t *testing.T) (*Controller, *mocks.MockorderService) {
	t.Helper()
	ctrl := gomock.NewController(t)
	svc := mocks.NewMockorderService(ctrl)
	return New(svc, nil), svc
}

func ownedOrder() entity.Order {
	return entity.Order{OrderID: orderID, UserID: userID, Status: entity.StatusAwaitingPayment, Currency: "RUB"}
}

func TestCreateOrder_MapsItems(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().CreateOrder(gomock.Any(), userID, requestID, []entity.Item{
		{SKU: "SKU-1", Count: 2}, {SKU: "SKU-2", Count: 1},
	}).Return("order-1", nil)

	resp, err := c.CreateOrder(authCtx(), &lomspb.CreateOrderRequest{
		UserId: userID, RequestId: requestID,
		Items: []*lomspb.ItemInput{{Sku: "SKU-1", Count: 2}, {Sku: "SKU-2", Count: 1}},
	})
	require.NoError(t, err)
	require.Equal(t, "order-1", resp.GetOrderId())
}

func TestCreateOrder_StockMapsToFailedPrecondition(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().CreateOrder(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return("", entity.ErrStock)
	_, err := c.CreateOrder(authCtx(), &lomspb.CreateOrderRequest{UserId: userID, RequestId: requestID})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestGetOrder_Success(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	resp, err := c.GetOrder(authCtx(), &lomspb.GetOrderRequest{OrderId: orderID})
	require.NoError(t, err)
	require.Equal(t, orderID, resp.GetOrder().GetOrderId())
}

func TestGetOrder_NotFound(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), gomock.Any()).Return(entity.Order{}, entity.ErrNotFound)
	_, err := c.GetOrder(authCtx(), &lomspb.GetOrderRequest{OrderId: orderID})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestListOrders_MapsPage(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().ListOrders(gomock.Any(), userID, "", uint32(2)).Return(entity.OrderPage{
		Orders:           []entity.Order{{OrderID: "a", UserID: userID}, {OrderID: "b", UserID: userID}},
		NextAfterOrderID: "b",
	}, nil)
	resp, err := c.ListOrders(authCtx(), &lomspb.ListOrdersRequest{UserId: userID, Limit: 2})
	require.NoError(t, err)
	require.Len(t, resp.GetOrders(), 2)
	require.Equal(t, "b", resp.GetNextAfterOrderId())
}

func TestPayOrder_Success(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().PayOrder(gomock.Any(), orderID).Return(nil)
	_, err := c.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.NoError(t, err)
}

func TestPayOrder_DeclinedMapsToFailedPrecondition(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().PayOrder(gomock.Any(), orderID).Return(entity.ErrDeclined)
	_, err := c.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestCancelOrder_Success(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().CancelOrder(gomock.Any(), orderID).Return(nil)
	_, err := c.CancelOrder(authCtx(), &lomspb.CancelOrderRequest{OrderId: orderID})
	require.NoError(t, err)
}

func TestCancelOrder_StateMapsToFailedPrecondition(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().CancelOrder(gomock.Any(), orderID).Return(entity.ErrState)
	_, err := c.CancelOrder(authCtx(), &lomspb.CancelOrderRequest{OrderId: orderID})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

// ---------- владение ----------

func TestOwnership_CreateOrder_ForeignUser(t *testing.T) {
	c, _ := setup(t) // сервис не должен вызываться
	_, err := c.CreateOrder(authCtx(), &lomspb.CreateOrderRequest{UserId: foreign, RequestId: requestID})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOwnership_ListOrders_ForeignUser(t *testing.T) {
	c, _ := setup(t)
	_, err := c.ListOrders(authCtx(), &lomspb.ListOrdersRequest{UserId: foreign})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOwnership_GetOrder_Foreign(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(entity.Order{OrderID: orderID, UserID: foreign}, nil)
	_, err := c.GetOrder(authCtx(), &lomspb.GetOrderRequest{OrderId: orderID})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOwnership_PayOrder_Foreign_NoSideEffects(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(entity.Order{OrderID: orderID, UserID: foreign}, nil)
	// PayOrder НЕ ожидается: отказ до любых эффектов.
	_, err := c.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOwnership_CancelOrder_Foreign_NoSideEffects(t *testing.T) {
	c, svc := setup(t)
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(entity.Order{OrderID: orderID, UserID: foreign}, nil)
	_, err := c.CancelOrder(authCtx(), &lomspb.CancelOrderRequest{OrderId: orderID})
	require.Equal(t, codes.NotFound, status.Code(err))
}

func TestOwnership_NoPrincipal_Unauthenticated(t *testing.T) {
	c, _ := setup(t)
	_, err := c.GetOrder(context.Background(), &lomspb.GetOrderRequest{OrderId: orderID})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
}

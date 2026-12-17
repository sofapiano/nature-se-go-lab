package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/igoroutine-courses/microservices.ecommerce.gateway/internal/httpapi"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
)

const testUser = "01900000-0000-7000-8000-000000000001"

func TestPublicError(t *testing.T) {
	t.Parallel()

	// Внутренние коды не светят детали.
	for _, c := range []codes.Code{codes.Internal, codes.Unknown, codes.DataLoss} {
		var apiErr *httpapi.Error
		require.ErrorAs(t, publicError(status.Error(c, "secret details")), &apiErr)
		require.Equal(t, int(c), apiErr.Code)
		require.Equal(t, "internal error", apiErr.Message)
	}

	// Прочие коды сохраняют сообщение.
	var apiErr *httpapi.Error
	require.ErrorAs(t, publicError(status.Error(codes.NotFound, "resource not found")), &apiErr)
	require.Equal(t, int(codes.NotFound), apiErr.Code)
	require.Equal(t, "resource not found", apiErr.Message)

	// Не-status ошибка возвращается как есть.
	sentinel := errors.New("boom")
	require.Equal(t, sentinel, publicError(sentinel))
}

func TestUnary_InvalidJSON(t *testing.T) {
	t.Parallel()
	_, err := unary(context.Background(), json.RawMessage(`{bad`), &cartpb.AddItemRequest{},
		func(context.Context, *cartpb.AddItemRequest, ...grpc.CallOption) (*emptypb.Empty, error) {
			t.Fatal("backend не должен вызываться на битом JSON")
			return nil, nil
		})
	var apiErr *httpapi.Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, httpapi.InvalidArgument, apiErr.Code)
}

func TestUnary_Success(t *testing.T) {
	t.Parallel()
	out, err := unary(context.Background(),
		json.RawMessage(`{"user_id":"`+testUser+`","sku":"SKU-1","count":2}`),
		&cartpb.AddItemRequest{},
		func(_ context.Context, r *cartpb.AddItemRequest, _ ...grpc.CallOption) (*emptypb.Empty, error) {
			require.Equal(t, "SKU-1", r.GetSku())
			require.Equal(t, uint32(2), r.GetCount())
			return &emptypb.Empty{}, nil
		})
	require.NoError(t, err)
	require.JSONEq(t, `{}`, string(out))
}

func TestUnary_BackendErrorMapped(t *testing.T) {
	t.Parallel()
	_, err := unary(context.Background(),
		json.RawMessage(`{"user_id":"`+testUser+`","sku":"SKU-1","count":2}`),
		&cartpb.AddItemRequest{},
		func(context.Context, *cartpb.AddItemRequest, ...grpc.CallOption) (*emptypb.Empty, error) {
			return nil, status.Error(codes.NotFound, "resource not found")
		})
	var apiErr *httpapi.Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, int(codes.NotFound), apiErr.Code)
}

func TestCartList_Envelope(t *testing.T) {
	t.Parallel()
	out, err := cartList(context.Background(), json.RawMessage(`{"user_id":"`+testUser+`"}`),
		func(context.Context, *cartpb.ListCartRequest, ...grpc.CallOption) (*cartpb.ListCartResponse, error) {
			return &cartpb.ListCartResponse{
				Items:      []*cartpb.Item{{Sku: "SKU-1", Count: 2, Name: "A", Price: 100}},
				TotalPrice: 200,
			}, nil
		})
	require.NoError(t, err)
	require.JSONEq(t,
		`{"result":{"items":[{"sku":"SKU-1","count":2,"name":"A","price":100}],"total_price":200}}`,
		string(out))
}

func TestCartList_InvalidJSON(t *testing.T) {
	t.Parallel()
	_, err := cartList(context.Background(), json.RawMessage(`{bad`),
		func(context.Context, *cartpb.ListCartRequest, ...grpc.CallOption) (*cartpb.ListCartResponse, error) {
			t.Fatal("backend не должен вызываться на битом JSON")
			return nil, nil
		})
	var apiErr *httpapi.Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, httpapi.InvalidArgument, apiErr.Code)
}

func TestCall_UnknownPath(t *testing.T) {
	t.Parallel()
	_, err := (&backend{}).Call(context.Background(), "/v1/does-not-exist", nil)
	var apiErr *httpapi.Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, httpapi.Unimplemented, apiErr.Code)
}

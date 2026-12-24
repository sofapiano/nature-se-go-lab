package tests

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/types/known/emptypb"
)

const rpcPrefix = "/github.com.igoroutine_courses.microservices.ecommerce."

func securityConnection(t *testing.T, env string) *grpc.ClientConn {
	t.Helper()
	address := os.Getenv(env)

	require.NotEmpty(t, address, "%s is required for direct service security tests", env)
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))

	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, conn.Close())
	})

	return conn
}

func securityIDRequest(id string) *emptypb.Empty {
	message := &emptypb.Empty{}
	wire := protowire.AppendTag(nil, 1, protowire.BytesType)

	message.ProtoReflect().SetUnknown(protowire.AppendString(wire, id))

	return message
}

func TestSecurityDirectRPCRejectsMissingAndForgedBearer(t *testing.T) {
	setup(t)

	for _, service := range []struct {
		env, name string
		methods   []string
	}{
		{
			"CART_GRPC_ADDR",
			"cart.v1.Cart",
			[]string{"AddItem", "SetItemQuantity", "DeleteItem", "ClearCart", "CheckoutCart"},
		},
		{
			"LOMS_GRPC_ADDR",
			"loms.v1.Loms",
			[]string{"CreateOrder", "ListOrders", "GetOrder", "PayOrder", "CancelOrder"},
		},
		{
			"LOMS_GRPC_ADDR",
			"product.v1.ProductService",
			[]string{"CreateProduct", "UpdateProduct"},
		},
		{
			"LOMS_GRPC_ADDR",
			"stocks.v1.Stocks",
			[]string{"SetStock", "ReceiveStock"},
		},
		{
			"NOTIFIER_GRPC_ADDR",
			"notifier.v1.Notifier",
			[]string{"BindTelegram", "SendOrderStatusChangedNotification"},
		},
	} {
		conn := securityConnection(t, service.env)

		for _, method := range service.methods {
			for name, md := range map[string]metadata.MD{
				"missing":         {},
				"forged identity": metadata.Pairs("x-user-id", aliceID, "x-roles", "catalog_manager"),
				"invalid bearer":  metadata.Pairs("authorization", "Bearer a.b.c"),
			} {
				t.Run(service.name+"/"+method+"/"+name, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

					defer cancel()

					ctx = metadata.NewOutgoingContext(ctx, md)
					err := conn.Invoke(ctx, rpcPrefix+service.name+"/"+method, &emptypb.Empty{}, &emptypb.Empty{})

					require.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
				})
			}
		}
	}
}

func TestSecurityDirectOrderAndStreamingCartOwnership(t *testing.T) {
	cfg := setup(t)
	owner := uniqueID()
	sku := newProduct(t, cfg, 100, 10)

	addItem(t, cfg, owner, sku, 1)
	id := newOrder(
		t,
		cfg,
		owner,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	before := getOrder(t, cfg, id)
	beforeCart := getCart(t, cfg, owner)
	loms := securityConnection(t, "LOMS_GRPC_ADDR")
	cart := securityConnection(t, "CART_GRPC_ADDR")

	for _, actor := range []string{"alice", "carol", "manager-only"} {
		token, err := tokenFor(t.Context(), actor)

		require.NoError(t, err)
		want := codes.NotFound

		if actor == "manager-only" {
			want = codes.PermissionDenied
		}

		for _, method := range []string{"GetOrder", "PayOrder", "CancelOrder"} {
			t.Run(actor+"/"+method, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

				defer cancel()

				ctx = metadata.NewOutgoingContext(
					ctx,
					metadata.Pairs(
						"authorization",
						"Bearer "+token,
						"x-user-id",
						owner,
					),
				)
				err := loms.Invoke(ctx, rpcPrefix+"loms.v1.Loms/"+method, securityIDRequest(id), &emptypb.Empty{})

				require.Equal(t, want, status.Code(err), "%v", err)
			})
		}
	}

	for _, actor := range []string{"", "alice", "carol", "manager-only"} {
		t.Run("stream/"+actor, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

			defer cancel()

			want := codes.Unauthenticated

			if actor != "" {
				token, err := tokenFor(ctx, actor)

				require.NoError(t, err)
				ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", "Bearer "+token))
				want = codes.NotFound

				if actor == "manager-only" {
					want = codes.PermissionDenied
				}
			}

			stream, err := cart.NewStream(
				ctx,
				&grpc.StreamDesc{ServerStreams: true},
				rpcPrefix+"cart.v1.Cart/ListCart",
			)

			require.NoError(t, err)

			_ = stream.SendMsg(securityIDRequest(owner))
			_ = stream.CloseSend()
			err = stream.RecvMsg(&emptypb.Empty{})

			require.Equal(t, want, status.Code(err), "%v", err)
		})
	}

	require.Equal(t, before, getOrder(t, cfg, id))
	require.Equal(t, beforeCart, getCart(t, cfg, owner))
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
}

package obs

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/stats"
)

func TestNotHealth(t *testing.T) {
	require.False(t, notHealth(&stats.RPCTagInfo{FullMethodName: "/grpc.health.v1.Health/Check"}))
	require.False(t, notHealth(&stats.RPCTagInfo{FullMethodName: "/grpc.health.v1.Health/Watch"}))
	require.True(t, notHealth(&stats.RPCTagInfo{FullMethodName: "/cart.Cart/CheckoutCart"}))
	require.True(t, notHealth(&stats.RPCTagInfo{FullMethodName: "/loms.Loms/CreateOrder"}))
}

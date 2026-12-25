package cart_test

import (
	"bytes"
	"context"
	"log/slog"
	"strconv"
	"sync"
	"testing"

	"buf.build/go/protovalidate"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	. "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/cart"
	mocks "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/cart/mocks"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
)

// capturedSpan — минимально достаточное представление завершённого span'а.
type capturedSpan struct {
	name   string
	status string
	attrs  map[string]string
}

// spanCapture — SpanProcessor для проверки имен и атрибутов.
type spanCapture struct {
	mu    sync.Mutex
	spans []capturedSpan
}

func (c *spanCapture) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

func (c *spanCapture) OnEnd(s sdktrace.ReadOnlySpan) {
	m := map[string]string{}
	for _, a := range s.Attributes() {
		switch a.Value.Type() {
		case attribute.BOOL:
			m[string(a.Key)] = strconv.FormatBool(a.Value.AsBool())
		case attribute.INT:
			m[string(a.Key)] = strconv.Itoa(a.Value.AsInt())
		case attribute.INT64:
			m[string(a.Key)] = strconv.FormatInt(a.Value.AsInt64(), 10)
		case attribute.STRING:
			m[string(a.Key)] = a.Value.AsString()
		}
	}
	c.mu.Lock()
	c.spans = append(c.spans, capturedSpan{name: s.Name(), status: s.Status().Code.String(), attrs: m})
	c.mu.Unlock()
}

func (c *spanCapture) Shutdown(context.Context) error { return nil }

func captureTracing(t *testing.T) *spanCapture {
	t.Helper()
	prev := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	c := &spanCapture{}
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(c)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
		otel.SetTextMapPropagator(prevProp)
	})
	return c
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func newObservedController(t *testing.T, svc *mocks.MockcartService) (*Controller, *obs.Metrics) {
	t.Helper()
	validator, err := protovalidate.New()
	require.NoError(t, err)
	metrics := obs.NewMetrics("cart")
	return New(svc, validator, metrics), metrics
}

func TestCheckout_SpanCarriesOrderID(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockcartService(gomock.NewController(t))
	svc.EXPECT().CheckoutCart(gomock.Any(), validUser, validReq).Return("order-42", nil)
	controller, metrics := newObservedController(t, svc)

	resp, err := controller.CheckoutCart(authCtx(), &cartpb.CheckoutCartRequest{
		UserId: validUser, RequestId: validReq,
	})
	require.NoError(t, err)
	require.Equal(t, "order-42", resp.GetOrderId())

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "cart.checkout", span.name)
	require.Equal(t, "order-42", span.attrs["order_id"])
	require.Equal(t, "ok", span.attrs["result"])

	require.Contains(t, logs.String(), `"order_id":"order-42"`)
	require.Contains(t, logs.String(), `"result":"ok"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("cart", "cart.checkout", "ok", "")), 0.0)
}

func TestCheckout_ErrorRecordsMetricAndReason(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockcartService(gomock.NewController(t))
	svc.EXPECT().CheckoutCart(gomock.Any(), validUser, validReq).Return("", entity.ErrInsufficientStock)
	controller, metrics := newObservedController(t, svc)

	_, err := controller.CheckoutCart(authCtx(), &cartpb.CheckoutCartRequest{
		UserId: validUser, RequestId: validReq,
	})
	require.Error(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "cart.checkout", span.name)
	require.Equal(t, "error", span.attrs["result"])
	require.Equal(t, "insufficient_stock", span.attrs["reason"])
	require.Equal(t, "Error", span.status)

	require.Contains(t, logs.String(), `"reason":"insufficient_stock"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("cart", "cart.checkout", "error", "insufficient_stock")), 0.0)
}

func TestCheckout_GRPCErrorCarriesReason(t *testing.T) {
	capture := captureTracing(t)
	svc := mocks.NewMockcartService(gomock.NewController(t))
	svc.EXPECT().CheckoutCart(gomock.Any(), validUser, validReq).
		Return("", status.Error(codes.Unavailable, "loms down"))
	controller, metrics := newObservedController(t, svc)

	_, err := controller.CheckoutCart(authCtx(), &cartpb.CheckoutCartRequest{
		UserId: validUser, RequestId: validReq,
	})
	require.Error(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "cart.checkout", span.name)
	require.Equal(t, "error", span.attrs["result"])
	require.Equal(t, "grpc_unavailable", span.attrs["reason"])
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("cart", "cart.checkout", "error", "grpc_unavailable")), 0.0)
}


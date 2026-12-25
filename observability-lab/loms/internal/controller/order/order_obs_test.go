package order_test

import (
	"bytes"
	"context"
	"log/slog"
	"strconv"
	"sync"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/mock/gomock"

	. "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order"
	mocks "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order/mocks"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
)

type capturedSpan struct {
	name   string
	status string
	attrs  map[string]string
}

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

func newObservedController(t *testing.T, svc *mocks.MockorderService) (*Controller, *obs.Metrics) {
	t.Helper()
	metrics := obs.NewMetrics("loms")
	return New(svc, metrics), metrics
}

func TestCreateOrder_SpanAndMetric(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockorderService(gomock.NewController(t))
	svc.EXPECT().CreateOrder(gomock.Any(), userID, requestID, gomock.Any()).Return(orderID, nil)
	controller, metrics := newObservedController(t, svc)

	resp, err := controller.CreateOrder(authCtx(), &lomspb.CreateOrderRequest{
		UserId:    userID,
		RequestId: requestID,
		Items:     []*lomspb.ItemInput{{Sku: "SKU-1", Count: 2}},
	})
	require.NoError(t, err)
	require.Equal(t, orderID, resp.GetOrderId())

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "loms.order.create", span.name)
	require.Equal(t, orderID, span.attrs["order_id"])
	require.Equal(t, "ok", span.attrs["result"])

	require.Contains(t, logs.String(), `"order_id":"`+orderID+`"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("loms", "loms.order.create", "ok", "")), 0.0)
}

func TestPayOrder_SpanAndMetric(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockorderService(gomock.NewController(t))
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().PayOrder(gomock.Any(), orderID).Return(nil)
	controller, metrics := newObservedController(t, svc)

	_, err := controller.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.NoError(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "loms.order.pay", span.name)
	require.Equal(t, orderID, span.attrs["order_id"])
	require.Equal(t, "ok", span.attrs["result"])
	_, replaySet := span.attrs["replay"]
	require.False(t, replaySet, "replay атрибут не должен выставляться для новой оплаты")

	require.Contains(t, logs.String(), `"order_id":"`+orderID+`"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("loms", "loms.order.pay", "ok", "")), 0.0)
}

func TestPayOrder_AlreadyPaid_Replay(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockorderService(gomock.NewController(t))
	paid := ownedOrder()
	paid.Status = entity.StatusPaid
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(paid, nil)
	svc.EXPECT().PayOrder(gomock.Any(), orderID).Return(nil)
	controller, metrics := newObservedController(t, svc)

	_, err := controller.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.NoError(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "loms.order.pay", span.name)
	require.Equal(t, "true", span.attrs["replay"])
	require.Equal(t, "ok", span.attrs["result"])

	require.Contains(t, logs.String(), `"replay":true`)
	require.Contains(t, logs.String(), `"result":"ok"`)

	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("loms", "loms.order.pay", "ok", "")), 0.0)
}

func TestPayOrder_Declined_RecordsMetricAndReason(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockorderService(gomock.NewController(t))
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().PayOrder(gomock.Any(), orderID).Return(entity.ErrDeclined)
	controller, metrics := newObservedController(t, svc)

	_, err := controller.PayOrder(authCtx(), &lomspb.PayOrderRequest{OrderId: orderID})
	require.Error(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "loms.order.pay", span.name)
	require.Equal(t, "error", span.attrs["result"])
	require.Equal(t, "payment_declined", span.attrs["reason"])

	require.Contains(t, logs.String(), `"reason":"payment_declined"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("loms", "loms.order.pay", "error", "payment_declined")), 0.0)
}

func TestCancelOrder_SpanAndMetric(t *testing.T) {
	capture := captureTracing(t)
	logs := captureLogs(t)
	svc := mocks.NewMockorderService(gomock.NewController(t))
	svc.EXPECT().GetOrder(gomock.Any(), orderID).Return(ownedOrder(), nil)
	svc.EXPECT().CancelOrder(gomock.Any(), orderID).Return(nil)
	controller, metrics := newObservedController(t, svc)

	_, err := controller.CancelOrder(authCtx(), &lomspb.CancelOrderRequest{OrderId: orderID})
	require.NoError(t, err)

	require.Len(t, capture.spans, 1)
	span := capture.spans[0]
	require.Equal(t, "loms.order.cancel", span.name)
	require.Equal(t, orderID, span.attrs["order_id"])
	require.Equal(t, "ok", span.attrs["result"])

	require.Contains(t, logs.String(), `"order_id":"`+orderID+`"`)
	require.InDelta(t, 1.0, testutil.ToFloat64(metrics.OpTotal.WithLabelValues("loms", "loms.order.cancel", "ok", "")), 0.0)
}

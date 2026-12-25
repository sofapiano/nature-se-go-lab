package order

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const (
	tracerName = "loms/controller/order"

	opCreate = "loms.order.create"
	opPay    = "loms.order.pay"
	opCancel = "loms.order.cancel"
)

type Controller struct {
	service orderService
	metrics *obs.Metrics
}

var _ lomspb.LomsServer = (*Controller)(nil)

func New(service orderService, metrics *obs.Metrics) *Controller {
	return &Controller{service: service, metrics: metrics}
}

func (c *Controller) CreateOrder(ctx context.Context, req *lomspb.CreateOrderRequest) (*lomspb.CreateOrderResponse, error) {
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}

	start := time.Now()
	ctx, span := otel.Tracer(tracerName).Start(ctx, opCreate, trace.WithAttributes(
		attribute.String("request_id", req.GetRequestId()),
	))
	defer span.End()

	items := make([]entity.Item, 0, len(req.GetItems()))
	for _, it := range req.GetItems() {
		items = append(items, entity.Item{SKU: it.GetSku(), Count: it.GetCount()})
	}

	id, err := c.service.CreateOrder(ctx, userID, req.GetRequestId(), items)
	if err != nil {
		reason := reasonFor(err)
		span.SetStatus(otelcodes.Error, "create failed")
		span.SetAttributes(attribute.String("result", "error"), attribute.String("reason", reason))
		slog.InfoContext(ctx, "loms order create failed",
			"op", opCreate, "result", "error", "reason", reason)
		c.record(opCreate, "error", reason, time.Since(start).Seconds())
		return nil, converter.Error(err)
	}

	span.SetAttributes(attribute.String("result", "ok"), attribute.String("order_id", id))
	slog.InfoContext(ctx, "loms order created",
		"op", opCreate, "result", "ok", "order_id", id)
	c.record(opCreate, "ok", "", time.Since(start).Seconds())
	return &lomspb.CreateOrderResponse{OrderId: id}, nil
}

func (c *Controller) GetOrder(ctx context.Context, req *lomspb.GetOrderRequest) (*lomspb.GetOrderResponse, error) {
	o, err := c.ownedOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, err
	}
	return &lomspb.GetOrderResponse{Order: toProto(o)}, nil
}

func (c *Controller) ListOrders(ctx context.Context, req *lomspb.ListOrdersRequest) (*lomspb.ListOrdersResponse, error) {
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	page, err := c.service.ListOrders(ctx, userID, req.GetAfterOrderId(), req.GetLimit())
	if err != nil {
		return nil, converter.Error(err)
	}

	out := make([]*lomspb.Order, 0, len(page.Orders))
	for _, o := range page.Orders {
		out = append(out, toProto(o))
	}
	return &lomspb.ListOrdersResponse{Orders: out, NextAfterOrderId: page.NextAfterOrderID}, nil
}

func (c *Controller) PayOrder(ctx context.Context, req *lomspb.PayOrderRequest) (*emptypb.Empty, error) {
	o, err := c.ownedOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, err
	}

	start := time.Now()
	ctx, span := otel.Tracer(tracerName).Start(ctx, opPay, trace.WithAttributes(
		attribute.String("order_id", req.GetOrderId()),
	))
	defer span.End()

	// Повторная оплата по уже оплаченому заказу идемпотентна и не должна
	// вызывать Billing: получаем лог replay=true по-сквозной корреляции.
	replay := o.Status == entity.StatusPaid
	if replay {
		span.SetAttributes(attribute.Bool("replay", true))
	}

	if err := c.service.PayOrder(ctx, req.GetOrderId()); err != nil {
		reason := reasonFor(err)
		span.SetStatus(otelcodes.Error, "pay failed")
		span.SetAttributes(attribute.String("result", "error"), attribute.String("reason", reason))
		slog.InfoContext(ctx, "loms order pay failed",
			"op", opPay, "result", "error", "reason", reason, "order_id", req.GetOrderId())
		c.record(opPay, "error", reason, time.Since(start).Seconds())
		return nil, converter.Error(err)
	}

	span.SetAttributes(attribute.String("result", "ok"))
	if replay {
		slog.InfoContext(ctx, "loms order pay replayed",
			"op", opPay, "result", "ok", "replay", true, "order_id", req.GetOrderId())
	} else {
		slog.InfoContext(ctx, "loms order pay done",
			"op", opPay, "result", "ok", "order_id", req.GetOrderId())
	}
	c.record(opPay, "ok", "", time.Since(start).Seconds())
	return &emptypb.Empty{}, nil
}

func (c *Controller) CancelOrder(ctx context.Context, req *lomspb.CancelOrderRequest) (*emptypb.Empty, error) {
	if _, err := c.ownedOrder(ctx, req.GetOrderId()); err != nil {
		return nil, err
	}

	start := time.Now()
	ctx, span := otel.Tracer(tracerName).Start(ctx, opCancel, trace.WithAttributes(
		attribute.String("order_id", req.GetOrderId()),
	))
	defer span.End()

	if err := c.service.CancelOrder(ctx, req.GetOrderId()); err != nil {
		reason := reasonFor(err)
		span.SetStatus(otelcodes.Error, "cancel failed")
		span.SetAttributes(attribute.String("result", "error"), attribute.String("reason", reason))
		slog.InfoContext(ctx, "loms order cancel failed",
			"op", opCancel, "result", "error", "reason", reason, "order_id", req.GetOrderId())
		c.record(opCancel, "error", reason, time.Since(start).Seconds())
		return nil, converter.Error(err)
	}

	span.SetAttributes(attribute.String("result", "ok"))
	slog.InfoContext(ctx, "loms order cancelled",
		"op", opCancel, "result", "ok", "order_id", req.GetOrderId())
	c.record(opCancel, "ok", "", time.Since(start).Seconds())
	return &emptypb.Empty{}, nil
}

// record фиксация операции в метриках, если контроллеру переданы метрики.
func (c *Controller) record(op, result, reason string, seconds float64) {
	if c.metrics != nil {
		c.metrics.ObserveOp(op, result, reason, seconds)
	}
}

// reasonFor мапит сырую ошибку usecase на короткий reason для метрик/логов.
func reasonFor(err error) string {
	switch {
	case errors.Is(err, entity.ErrConflict):
		return "conflict"
	case errors.Is(err, entity.ErrStock):
		return "insufficient_stock"
	case errors.Is(err, entity.ErrDeclined):
		return "payment_declined"
	case errors.Is(err, entity.ErrState):
		return "state"
	case errors.Is(err, entity.ErrNotFound):
		return "not_found"
	case errors.Is(err, entity.ErrInvalidArgument):
		return "invalid_argument"
	}
	if st, ok := status.FromError(err); ok {
		if code := st.Code(); code != codes.Unknown {
			return "grpc_" + strings.ToLower(code.String())
		}
	}
	return "internal"
}

func toProto(o entity.Order) *lomspb.Order {
	items := make([]*lomspb.Item, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, &lomspb.Item{Sku: it.SKU, Count: it.Count, Name: it.Name, Price: it.Price})
	}

	history := make([]*lomspb.Transition, 0, len(o.History))
	for _, h := range o.History {
		history = append(history, &lomspb.Transition{
			Status:     statusToProto(h.Status),
			OccurredAt: timestamppb.New(h.OccurredAt),
		})
	}

	payments := make([]*lomspb.PaymentSummary, 0, len(o.Payments))
	for _, p := range o.Payments {
		payments = append(payments, paymentToProto(p))
	}
	var payment *lomspb.PaymentSummary
	if len(payments) > 0 {
		payment = payments[len(payments)-1]
	}

	return &lomspb.Order{
		OrderId:          o.OrderID,
		UserId:           o.UserID,
		Status:           statusToProto(o.Status),
		Items:            items,
		TotalAmountMinor: uint64(o.TotalAmountMinor),
		Currency:         o.Currency,
		Payment:          payment,
		Payments:         payments,
		History:          history,
		CreatedAt:        timestamppb.New(o.CreatedAt),
		UpdatedAt:        timestamppb.New(o.UpdatedAt),
	}
}

func paymentToProto(p entity.PaymentSummary) *lomspb.PaymentSummary {
	out := &lomspb.PaymentSummary{
		PaymentId:   p.PaymentID,
		ExternalId:  p.ExternalID,
		AmountMinor: p.AmountMinor,
		Currency:    p.Currency,
		Status:      string(p.Status),
	}
	if p.Antifraud != nil {
		out.Antifraud = &lomspb.Antifraud{
			RiskScore:     p.Antifraud.RiskScore,
			ModelVersion:  p.Antifraud.ModelVersion,
			DeclineReason: p.Antifraud.DeclineReason,
		}
	}
	return out
}

func statusToProto(s entity.OrderStatus) lomspb.OrderStatus {
	if v, ok := lomspb.OrderStatus_value[string(s)]; ok {
		return lomspb.OrderStatus(v)
	}
	return lomspb.OrderStatus_ORDER_STATUS_UNSPECIFIED
}

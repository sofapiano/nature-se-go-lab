package cart

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"buf.build/go/protovalidate"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
)

const (
	tracerName = "cart/controller"
	opCheckout = "cart.checkout"
)

var tracer = otel.Tracer(tracerName)

type Controller struct {
	service   cartService
	validator protovalidate.Validator
	metrics   *obs.Metrics
}

var _ cartpb.CartServer = (*Controller)(nil)

func New(service cartService, validator protovalidate.Validator, metrics *obs.Metrics) *Controller {
	return &Controller{service: service, validator: validator, metrics: metrics}
}

func (c *Controller) AddItem(ctx context.Context, req *cartpb.AddItemRequest) (*emptypb.Empty, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := c.service.AddItem(ctx, userID, req.GetSku(), req.GetCount()); err != nil {
		return nil, toGRPC(err)
	}
	return &emptypb.Empty{}, nil
}

func (c *Controller) SetItemQuantity(ctx context.Context, req *cartpb.SetItemQuantityRequest) (*emptypb.Empty, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := c.service.SetItemQuantity(ctx, userID, req.GetSku(), req.GetCount()); err != nil {
		return nil, toGRPC(err)
	}
	return &emptypb.Empty{}, nil
}

func (c *Controller) DeleteItem(ctx context.Context, req *cartpb.DeleteItemRequest) (*emptypb.Empty, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := c.service.DeleteItem(ctx, userID, req.GetSku()); err != nil {
		return nil, toGRPC(err)
	}
	return &emptypb.Empty{}, nil
}

func (c *Controller) ClearCart(ctx context.Context, req *cartpb.ClearCartRequest) (*emptypb.Empty, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := c.service.ClearCart(ctx, userID); err != nil {
		return nil, toGRPC(err)
	}
	return &emptypb.Empty{}, nil
}

func (c *Controller) ListCart(ctx context.Context, req *cartpb.ListCartRequest) (*cartpb.ListCartResponse, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	items, total, err := c.service.ListCart(ctx, userID)
	if err != nil {
		return nil, toGRPC(err)
	}
	out := make([]*cartpb.Item, 0, len(items))
	for _, item := range items {
		out = append(out, &cartpb.Item{
			Sku:   item.SKU,
			Count: item.Count,
			Name:  item.Name,
			Price: item.Price,
		})
	}
	return &cartpb.ListCartResponse{Items: out, TotalPrice: total}, nil
}

// CheckoutCart оформляет заказ как один операция с единой точкой наблюдаемости:
// span cart.checkout (начинает трейс всей цепочки Cart→LOMS→...→Telegram),
// structured-лог с order_id и счётчик/гистограмма по result/reason.
func (c *Controller) CheckoutCart(ctx context.Context, req *cartpb.CheckoutCartRequest) (*cartpb.CheckoutCartResponse, error) {
	if err := c.check(req); err != nil {
		return nil, err
	}
	userID, err := trustedUser(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}

	start := time.Now()
	ctx, span := tracer.Start(ctx, opCheckout, trace.WithAttributes(
		attribute.String("request_id", req.GetRequestId()),
	))
	defer span.End()

	orderID, err := c.service.CheckoutCart(ctx, userID, req.GetRequestId())
	if err != nil {
		reason := reasonFor(err)
		span.SetStatus(otelcodes.Error, "checkout failed")
		span.SetAttributes(attribute.String("result", "error"), attribute.String("reason", reason))
		slog.InfoContext(ctx, "cart checkout failed",
			"op", opCheckout, "result", "error", "reason", reason)
		if c.metrics != nil {
			c.metrics.ObserveOp(opCheckout, "error", reason, time.Since(start).Seconds())
		}
		return nil, toGRPC(err)
	}

	span.SetAttributes(attribute.String("result", "ok"), attribute.String("order_id", orderID))
	slog.InfoContext(ctx, "cart checkout done",
		"op", opCheckout, "result", "ok", "order_id", orderID)
	if c.metrics != nil {
		c.metrics.ObserveOp(opCheckout, "ok", "", time.Since(start).Seconds())
	}
	return &cartpb.CheckoutCartResponse{OrderId: orderID}, nil
}

func (c *Controller) check(req proto.Message) error {
	if err := c.validator.Validate(req); err != nil {
		return status.Error(codes.InvalidArgument, "invalid request")
	}
	return nil
}

// reasonFor мапит сырую ошибку usecase/LOMS на короткий reason для метрик/логов.
func reasonFor(err error) string {
	switch {
	case errors.Is(err, entity.ErrCartEmpty):
		return "cart_empty"
	case errors.Is(err, entity.ErrNotFound):
		return "not_found"
	case errors.Is(err, entity.ErrProductInactive):
		return "product_inactive"
	case errors.Is(err, entity.ErrInsufficientStock):
		return "insufficient_stock"
	case errors.Is(err, entity.ErrConflict):
		return "conflict"
	}
	if st, ok := status.FromError(err); ok && st.Code() != codes.Unknown {
		return "grpc_" + strings.ToLower(st.Code().String())
	}
	return "internal"
}

// toGRPC пропускает уже сформированные status-ошибки (например, от LOMS)
// без повторного маппинга: коды уже правильные, искажение только навредит.
func toGRPC(err error) error {
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return status.Error(codes.NotFound, "resource not found")
	case errors.Is(err, entity.ErrCartEmpty):
		return status.Error(codes.FailedPrecondition, "cart is empty")
	case errors.Is(err, entity.ErrProductInactive),
		errors.Is(err, entity.ErrInsufficientStock),
		errors.Is(err, entity.ErrConflict):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

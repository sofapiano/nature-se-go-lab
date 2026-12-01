package interceptor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/interceptor"
	notifierpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
)

func TestNotificationValidation_ValidRequestPassesToHandler(t *testing.T) {
	ic := interceptor.NotificationValidation()

	sentinel := &emptypb.Empty{}
	got, err := call(ic, &notifierpb.OrderStatusChangedNotificationRequest{
		EventId: "01900000-0000-7000-8000-000000000001",
		OrderId: "01900000-0000-7000-8000-000000000002",
		UserId:  "01900000-0000-7000-8000-000000000003",
		Status:  "paid",
	}, func(context.Context, any) (any, error) { return sentinel, nil })
	require.NoError(t, err)
	require.Equal(t, sentinel, got)
}

func TestNotificationValidation_InvalidRequestRejectedBeforeHandler(t *testing.T) {
	ic := interceptor.NotificationValidation()

	_, err := call(ic, &notifierpb.OrderStatusChangedNotificationRequest{
		EventId: "",
		OrderId: "01900000-0000-7000-8000-000000000002",
		UserId:  "01900000-0000-7000-8000-000000000003",
		Status:  "paid",
	}, func(context.Context, any) (any, error) {
		t.Fatal("handler must not be called on invalid notification")
		return nil, nil
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestNotificationValidation_OtherRequestPassesThrough(t *testing.T) {
	ic := interceptor.NotificationValidation()

	sentinel := &emptypb.Empty{}
	got, err := call(ic, &notifierpb.BindTelegramRequest{
		UserId: "not-a-uuid",
		ChatId: "1001",
	}, func(context.Context, any) (any, error) { return sentinel, nil })
	require.NoError(t, err)
	require.Equal(t, sentinel, got)
}

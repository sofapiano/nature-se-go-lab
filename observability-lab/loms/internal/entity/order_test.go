package entity

import (
	"testing"
)

func TestOrderRequest_Matches(t *testing.T) {
	tests := []struct {
		name   string
		req    OrderRequest
		userID string
		items  []Item
		want   bool
	}{
		{
			name: "same request matches",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2}},
			},
			userID: "u-1",
			items:  []Item{{SKU: "SKU-1", Count: 2}},
			want:   true,
		},
		{
			name: "different user does not match",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2}},
			},
			userID: "u-2",
			items:  []Item{{SKU: "SKU-1", Count: 2}},
			want:   false,
		},
		{
			name: "different items count does not match",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2}},
			},
			userID: "u-1",
			items:  []Item{{SKU: "SKU-1", Count: 3}},
			want:   false,
		},
		{
			name: "different sku does not match",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2}},
			},
			userID: "u-1",
			items:  []Item{{SKU: "SKU-2", Count: 2}},
			want:   false,
		},
		{
			name: "different items length does not match",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2}},
			},
			userID: "u-1",
			items:  []Item{{SKU: "SKU-1", Count: 2}, {SKU: "SKU-2", Count: 1}},
			want:   false,
		},
		{
			name: "name and price ignored",
			req: OrderRequest{
				UserID: "u-1",
				Items:  []Item{{SKU: "SKU-1", Count: 2, Name: "Old", Price: 100}},
			},
			userID: "u-1",
			items:  []Item{{SKU: "SKU-1", Count: 2, Name: "New", Price: 200}},
			want:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.req.Matches(tt.userID, tt.items); got != tt.want {
				t.Errorf("OrderRequest.Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOrderStatus_NotificationStatus(t *testing.T) {
	tests := []struct {
		status OrderStatus
		want   string
	}{
		{StatusAwaitingPayment, "awaiting_payment"},
		{StatusPaymentPending, "payment_pending"},
		{StatusPaid, "paid"},
		{StatusCancelled, "cancelled"},
		{StatusFailed, "failed"},
		{OrderStatus("ORDER_STATUS_UNKNOWN"), "order_status_unknown"},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.NotificationStatus(); got != tt.want {
				t.Errorf("OrderStatus.NotificationStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}

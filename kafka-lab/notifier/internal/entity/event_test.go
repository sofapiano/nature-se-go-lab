package entity

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateNotification(t *testing.T) {
	const (
		eventID = "01900000-0000-7000-8000-000000000001"
		orderID = "01900000-0000-7000-8000-000000000002"
		userID  = "01900000-0000-7000-8000-000000000003"
	)

	cases := []struct {
		name    string
		eventID string
		orderID string
		userID  string
		status  string
		wantErr string
	}{
		{name: "valid", eventID: eventID, orderID: orderID, userID: userID, status: "paid"},
		{name: "valid uppercase", eventID: strings.ToUpper(eventID), orderID: orderID, userID: userID, status: "awaiting_payment"},
		{name: "empty event id", orderID: orderID, userID: userID, status: "paid", wantErr: "event_id"},
		{name: "bad event id", eventID: "not-a-uuid", orderID: orderID, userID: userID, status: "paid", wantErr: "event_id"},
		{name: "bad order id", eventID: eventID, orderID: "v4", userID: userID, status: "paid", wantErr: "order_id"},
		{name: "bad user id", eventID: eventID, orderID: orderID, userID: "", status: "paid", wantErr: "user_id"},
		{name: "unknown status", eventID: eventID, orderID: orderID, userID: userID, status: "PAID", wantErr: "status"},
		{name: "cancelled status", eventID: eventID, orderID: orderID, userID: userID, status: "cancelled"},
		{name: "empty event_id again", eventID: "", orderID: orderID, userID: userID, status: "paid", wantErr: "event_id"},
		{name: "awaiting_payment status", eventID: eventID, orderID: orderID, userID: userID, status: "awaiting_payment"},
		{name: "failed status", eventID: eventID, orderID: orderID, userID: userID, status: "failed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateNotification(tc.eventID, tc.orderID, tc.userID, tc.status)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			require.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

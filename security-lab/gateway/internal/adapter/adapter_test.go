package adapter

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.gateway/internal/httpapi"
)

func TestValidateNotificationSequence(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "positive integer", raw: `{"sequence":1}`},
		{name: "zero", raw: `{"sequence":0}`, wantErr: true},
		{name: "negative", raw: `{"sequence":-1}`, wantErr: true},
		{name: "fraction", raw: `{"sequence":1.5}`, wantErr: true},
		{name: "quoted integer", raw: `{"sequence":"1"}`, wantErr: true},
		{name: "null", raw: `{"sequence":null}`, wantErr: true},
		{name: "missing", raw: `{}`, wantErr: true},
		{name: "not an object", raw: `[]`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateNotificationSequence(json.RawMessage(tt.raw))
			if !tt.wantErr {
				require.NoError(t, err)
				return
			}

			var apiErr *httpapi.Error
			require.ErrorAs(t, err, &apiErr)
			require.Equal(t, httpapi.InvalidArgument, apiErr.Code)
		})
	}
}

func TestCallRejectsQuotedSequenceBeforeBackend(t *testing.T) {
	b := &backend{}

	_, err := b.Call(
		context.Background(),
		notificationSendPath,
		json.RawMessage(`{"sequence":"1"}`),
	)

	var apiErr *httpapi.Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, httpapi.InvalidArgument, apiErr.Code)
}

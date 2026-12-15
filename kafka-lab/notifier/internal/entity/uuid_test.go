package entity

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewUUIDv7(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	id := NewUUIDv7()
	require.Len(t, id, 36)
	require.Regexp(t, re, id)
	require.NotEqual(t, id, NewUUIDv7())
}

func TestCanonicalSKU(t *testing.T) {
	tests := map[string]string{
		"sku-1":    "SKU-1",
		"SKU-1":    "SKU-1",
		"  sku-1 ": "SKU-1",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			require.Equal(t, want, CanonicalSKU(in))
		})
	}
}

package entity

import "testing"

func TestCanonicalSKU(t *testing.T) {
	tests := []struct {
		name string
		sku  string
		want string
	}{
		{"uppercase", "sku-1", "SKU-1"},
		{"already uppercase", "SKU-1", "SKU-1"},
		{"with spaces", "  sku-1  ", "SKU-1"},
		{"mixed case with spaces", " SkU-1 ", "SKU-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanonicalSKU(tt.sku); got != tt.want {
				t.Errorf("CanonicalSKU(%q) = %q, want %q", tt.sku, got, tt.want)
			}
		})
	}
}

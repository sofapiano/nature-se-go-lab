package authn

import "testing"

// TestPrincipalHas фиксирует предохранитель: человек никогда не получает ingest,
// а техническая учётная запись — человеческие роли, даже если они есть в списке.
func TestPrincipalHas(t *testing.T) {
	t.Parallel()

	human := Principal{
		UserID: "01900000-0000-7000-8000-000000000101",
		Roles:  []string{Customer, Manager},
	}
	service := Principal{Service: true, Roles: []string{Ingest}}

	tests := []struct {
		name      string
		principal Principal
		role      string
		want      bool
	}{
		{"покупатель имеет customer", human, Customer, true},
		{"менеджер имеет manager", human, Manager, true},
		{"менеджер с обеими ролями имеет customer", human, Customer, true},
		{"покупатель без manager не имеет manager", Principal{Roles: []string{Customer}}, Manager, false},

		// ГЛАВНОЕ: список ролей не отменяет предохранитель.
		{"человек не получает ingest даже с ролью в списке",
			Principal{Roles: []string{Customer, Ingest}}, Ingest, false},
		{"техучётка не получает customer даже с ролью в списке",
			Principal{Service: true, Roles: []string{Ingest, Customer}}, Customer, false},
		{"техучётка не получает manager даже с ролью в списке",
			Principal{Service: true, Roles: []string{Ingest, Manager}}, Manager, false},

		{"техучётка имеет ingest", service, Ingest, true},
		{"техучётка без ролей не имеет ingest", Principal{Service: true}, Ingest, false},
		{"человек без ролей не имеет customer", Principal{}, Customer, false},
		{"неизвестная роль не выдаётся", human, "root", false},
		{"пустая роль не выдаётся", human, "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.principal.Has(tc.role); got != tc.want {
				t.Fatalf("Has(%q) = %v, want %v", tc.role, got, tc.want)
			}
		})
	}
}

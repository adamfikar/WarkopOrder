package kitchen

import "testing"

func TestValidateItemTransition(t *testing.T) {
	valid := [][2]string{
		{"NEW", "COOKING"},
		{"COOKING", "READY"},
		{"READY", "SERVED"},
	}
	for _, pair := range valid {
		if !ValidateItemTransition(pair[0], pair[1]) {
			t.Errorf("expected transition %s -> %s to be valid", pair[0], pair[1])
		}
	}

	invalid := [][2]string{
		{"NEW", "READY"},
		{"NEW", "SERVED"},
		{"COOKING", "SERVED"},
		{"SERVED", "READY"},
		{"CANCELLED", "COOKING"},
	}
	for _, pair := range invalid {
		if ValidateItemTransition(pair[0], pair[1]) {
			t.Errorf("expected transition %s -> %s to be invalid", pair[0], pair[1])
		}
	}
}

func TestDeriveOrderStatus(t *testing.T) {
	cases := []struct {
		name     string
		statuses []string
		want     string
	}{
		{"all new", []string{"NEW", "NEW"}, "NEW"},
		{"one cooking", []string{"NEW", "COOKING"}, "COOKING"},
		{"cooking and ready", []string{"COOKING", "READY"}, "COOKING"},
		{"all ready", []string{"READY", "READY"}, "READY"},
		{"ready and served", []string{"READY", "SERVED"}, "READY"},
		{"all served", []string{"SERVED", "SERVED"}, "SERVED"},
		{"served with cancelled", []string{"SERVED", "CANCELLED"}, "SERVED"},
		{"all cancelled", []string{"CANCELLED"}, "CANCELLED"},
	}
	for _, tc := range cases {
		if got := DeriveOrderStatus(tc.statuses); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

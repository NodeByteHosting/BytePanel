package config

import "testing"

func TestSlugMatchesLaravel(t *testing.T) {
	for in, want := range map[string]string{"Nodebyte Billing": "nodebyte_billing", "Paymenter": "paymenter", "My--App@Home": "my_app_at_home", "laravel": "laravel", " Lead_ trail- ": "lead_trail"} {
		if got := slug(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

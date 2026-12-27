package servers

import "testing"

func TestValidDomainMatchesLaravelRule(t *testing.T) {
	cases := map[string]bool{
		"example.com":       true,
		"sub.example.co.uk": true,
		"example.com.":      true,
		"xn--bcher-kva.de":  true,
		"localhost":         false,
		"example.123":       false,
		"://example.com":    false,
		".com":              false,
		"exa mple.com":      true,
		"":                  false,
	}
	for in, want := range cases {
		if got := ValidDomain(in); got != want {
			t.Errorf("ValidDomain(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSizeLabel(t *testing.T) {
	if got := sizeLabel(1536, "RAM"); got != "1.5GB RAM" {
		t.Errorf("got %q", got)
	}
	if got := sizeLabel(2048, "disk"); got != "2GB disk" {
		t.Errorf("got %q", got)
	}
	if got := sizeLabel(512, "RAM"); got != "512MB RAM" {
		t.Errorf("got %q", got)
	}
}

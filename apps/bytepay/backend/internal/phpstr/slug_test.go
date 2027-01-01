package phpstr

import "testing"

func TestSlugMatchesLaravel(t *testing.T) {
	cases := map[string]string{
		"Copy of Game Server":  "copy-of-game-server",
		"Copy of Café Déjà-vu": "copy-of-cafe-deja-vu",
		"Copy of  a__b @ c!!":  "copy-of-a-b-at-c",
		"Copy of Straße Ærø":   "copy-of-strasse-aero",
		"Copy of 日本":           "copy-of",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

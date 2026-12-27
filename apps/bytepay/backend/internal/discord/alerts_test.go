package discord

import (
	"database/sql"
	"strings"
	"testing"
)

func TestPingContent(t *testing.T) {
	cases := []struct{ kind, id, want string }{
		{"none", "123", " "},
		{"user", "", " "},
		{"user", "123", "<@123>"},
		{"role", "123", "<@&123>"},
		{"", "123", "<@&123>"},
	}
	for _, c := range cases {
		if got := pingContent(c.kind, c.id); got != c.want {
			t.Errorf("pingContent(%q, %q) = %q, want %q", c.kind, c.id, got, c.want)
		}
	}
}

func TestAlertEvents(t *testing.T) {
	if got := alertEvents([]any{"Order Created", 5, "Invoice Paid"}); len(got) != 2 || got[1] != "Invoice Paid" {
		t.Errorf("list: %v", got)
	}
	if got := alertEvents(`["Ticket Created"]`); len(got) != 1 || got[0] != "Ticket Created" {
		t.Errorf("json string: %v", got)
	}
	if got := alertEvents(nil); len(got) != 0 {
		t.Errorf("nil: %v", got)
	}
}

func TestChangeField(t *testing.T) {
	if _, keep := changeField("updated_at", "a", sql.NullString{}); keep {
		t.Error("updated_at should be skipped")
	}
	if _, keep := changeField("remember_token", "a", sql.NullString{}); keep {
		t.Error("remember_token should be skipped")
	}
	for _, column := range []string{"password", "tfa_secret"} {
		f, keep := changeField(column, "old-secret", sql.NullString{String: "new-secret", Valid: true})
		if !keep || f["value"] != "********" {
			t.Errorf("%s not masked: %v", column, f)
		}
	}
	f, keep := changeField("first_status", "pending", sql.NullString{String: "paid", Valid: true})
	if !keep || f["name"] != "First status" || f["value"] != "pending -> paid" {
		t.Errorf("changed value: %v", f)
	}
	f, _ = changeField("due_at", nil, sql.NullString{})
	if f["value"] != " -> null" {
		t.Errorf("null value: %v", f)
	}
}

func TestClip(t *testing.T) {
	if clip("") != "-" {
		t.Error("empty values must not reach Discord")
	}
	long := clip(strings.Repeat("é", 2000))
	if got := len([]rune(long)); got != 1024 || !strings.HasSuffix(long, "...") {
		t.Errorf("clipped to %d runes", got)
	}
}

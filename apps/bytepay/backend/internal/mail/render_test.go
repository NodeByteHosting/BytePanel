package mail

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRenderMatchesLaravelMail(t *testing.T) {
	raw, err := os.ReadFile("testdata/mail.expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Subject    string         `json:"subject"`
		HTML       string         `json:"html"`
		Body       string         `json:"body"`
		SubjectTpl string         `json:"subject_tpl"`
		Data       map[string]any `json:"data"`
		Header     *string        `json:"header"`
		Footer     *string        `json:"footer"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		settings := map[string]any{}
		if c.Header != nil {
			settings["mail_header"] = *c.Header
		}
		if c.Footer != nil {
			settings["mail_footer"] = *c.Footer
		}
		site := Site{Root: "http://localhost:3000", Settings: func(key string) (any, bool) { v, ok := settings[key]; return v, ok }}
		subject, html, err := site.Render(Template{Subject: c.SubjectTpl, Body: c.Body}, c.Data)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if subject != c.Subject {
			t.Errorf("case %d subject: got %q want %q", i, subject, c.Subject)
		}
		if html != c.HTML {
			t.Errorf("case %d html:\n got  %q\n want %q", i, html, c.HTML)
		}
	}
}

type testObject map[string]any

func (o testObject) Prop(name string) (any, bool) {
	v, ok := o[name]
	return v, ok
}

func TestTicketMailMatchesLaravel(t *testing.T) {
	raw, err := os.ReadFile("testdata/ticket_mail.expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		SubjectTpl string `json:"subject_tpl"`
		Body       string `json:"body"`
		Subject    string `json:"subject"`
		HTML       string `json:"html"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	message := testObject{
		"ticket_id": int64(7),
		"message":   "Hello <b>team</b>,\n\n- it is **down**\n- since [today](javascript:alert(1))\n\n<script>x()</script>\nThanks",
		"user":      testObject{"name": "Ada Lovelace", "email": "ada@example.com"},
		"ticket":    testObject{"id": int64(7), "subject": "Broken <server>", "priority": "high", "department": "Support"},
	}
	site := Site{Root: "http://localhost:3000", Settings: func(string) (any, bool) { return nil, false }}
	for i, c := range cases {
		data := map[string]any{"ticketMessage": message, "is_new": false, "url": "https://billing.example/admin/tickets/7"}
		subject, html, err := site.Render(Template{Subject: c.SubjectTpl, Body: c.Body}, data)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if subject != c.Subject {
			t.Errorf("case %d subject: got %q want %q", i, subject, c.Subject)
		}
		if html != c.HTML {
			t.Errorf("case %d html:\n got  %q\n want %q", i, html, c.HTML)
		}
	}
}

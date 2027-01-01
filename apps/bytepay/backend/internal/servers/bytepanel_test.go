package servers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type bytepanelCall struct {
	method, path, auth string
	body               map[string]any
}

func bytepanelServer(t *testing.T, status int, response string) (*httptest.Server, *[]bytepanelCall) {
	t.Helper()
	calls := &[]bytepanelCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := bytepanelCall{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&call.body)
		*calls = append(*calls, call)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

func bytepanelService(host string) *Service {
	return &Service{
		ID:        42,
		Email:     "customer@example.com",
		FirstName: sql.NullString{String: "Sam", Valid: true},
		Product:   map[string]any{"plan": "plan-1", "egg": "egg-1", "location": "loc-1"},
		Server:    map[string]any{"host": host + "/", "apikey": "bpnl_test"},
	}
}

func TestBytePanelCreate(t *testing.T) {
	srv, calls := bytepanelServer(t, http.StatusCreated, `{"server":{"id":"srv-1","url":"https://panel.test/dashboard/srv-1"}}`)
	s := bytepanelService(srv.URL)
	version := "1.21"
	s.Properties = map[string]*string{"MC_VERSION": &version, "server_id": nil, "lowercase": &version}
	stored := map[string]any{}
	_, err := (&Checkout{}).bytepanelCreate(context.Background(), s, func(key, _ string, value any) error {
		stored[key] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	call := (*calls)[0]
	if call.method != http.MethodPost || call.path != "/api/application/servers" || call.auth != "Bearer bpnl_test" {
		t.Fatalf("call = %+v", call)
	}
	if call.body["externalId"] != "42" || call.body["planId"] != "plan-1" || call.body["eggId"] != "egg-1" || call.body["locationId"] != "loc-1" {
		t.Fatalf("body = %+v", call.body)
	}
	environment, _ := call.body["environment"].(map[string]any)
	if len(environment) != 1 || environment["MC_VERSION"] != "1.21" {
		t.Fatalf("environment = %+v", environment)
	}
	user, _ := call.body["user"].(map[string]any)
	if user["email"] != "customer@example.com" || user["name"] != "Sam" {
		t.Fatalf("user = %+v", user)
	}
	if stored["server_id"] != "srv-1" {
		t.Fatalf("stored = %+v", stored)
	}
}

func TestBytePanelLifecycle(t *testing.T) {
	cases := []struct{ action, method, path string }{
		{"suspend", http.MethodPost, "/api/application/servers/42/suspend"},
		{"unsuspend", http.MethodDelete, "/api/application/servers/42/suspend"},
		{"terminate", http.MethodDelete, "/api/application/servers/42"},
		{"upgrade", http.MethodPatch, "/api/application/servers/42"},
	}
	for _, tc := range cases {
		srv, calls := bytepanelServer(t, http.StatusOK, `{}`)
		if err := (&Checkout{}).bytepanelLifecycle(context.Background(), bytepanelService(srv.URL), tc.action); err != nil {
			t.Fatalf("%s: %v", tc.action, err)
		}
		call := (*calls)[0]
		if call.method != tc.method || call.path != tc.path {
			t.Fatalf("%s: call = %+v", tc.action, call)
		}
	}
}

func TestBytePanelSurfacesPanelErrors(t *testing.T) {
	srv, _ := bytepanelServer(t, http.StatusUnprocessableEntity, `{"error":"Unknown plan"}`)
	err := (&Checkout{}).bytepanelLifecycle(context.Background(), bytepanelService(srv.URL), "upgrade")
	if err == nil || !strings.Contains(err.Error(), "Unknown plan") {
		t.Fatalf("err = %v", err)
	}
}

func TestBytePanelCallFunctionReturnsLoginLink(t *testing.T) {
	srv, calls := bytepanelServer(t, http.StatusOK, `{"url":"https://panel.test/api/auth/login-link?token=abc"}`)
	link, handled, err := (&Checkout{}).CallFunction(context.Background(), bytePanel, map[string]any{"host": srv.URL, "apikey": "k"}, 42, 7, "ssoLink")
	if err != nil || !handled {
		t.Fatalf("handled = %v, err = %v", handled, err)
	}
	if link != "https://panel.test/api/auth/login-link?token=abc" {
		t.Fatalf("link = %q", link)
	}
	call := (*calls)[0]
	if call.method != http.MethodPost || call.path != "/api/application/servers/42/login" {
		t.Fatalf("call = %+v", call)
	}
}

func TestBytePanelAcceptsThePastedAPIURL(t *testing.T) {
	for _, host := range []string{"https://panel.test", "https://panel.test/", "https://panel.test/api/application", "https://panel.test/api/application/"} {
		client := (&Checkout{}).bytepanelClient(map[string]any{"host": host, "apikey": "k"})
		if client.host != "https://panel.test" {
			t.Fatalf("%s became %s", host, client.host)
		}
	}
}

func TestBytePanelCreateUsesTheCustomersChoice(t *testing.T) {
	srv, calls := bytepanelServer(t, http.StatusCreated, `{"server":{"id":"srv-1"}}`)
	s := bytepanelService(srv.URL)
	game, location := "egg-chosen", "loc-chosen"
	s.Properties = map[string]*string{"egg_id": &game, "location_id": &location}
	_, err := (&Checkout{}).bytepanelCreate(context.Background(), s, func(string, string, any) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	body := (*calls)[0].body
	if body["eggId"] != "egg-chosen" || body["locationId"] != "loc-chosen" {
		t.Fatalf("body = %+v", body)
	}
	if _, ok := body["environment"].(map[string]any)["egg_id"]; ok {
		t.Fatal("egg_id leaked into the environment")
	}
}

func TestBytePanelCreateRequiresAGame(t *testing.T) {
	s := bytepanelService("http://unused.test")
	delete(s.Product, "egg")
	_, err := (&Checkout{}).bytepanelCreate(context.Background(), s, func(string, string, any) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "No game") {
		t.Fatalf("err = %v", err)
	}
}

func TestBytePanelFields(t *testing.T) {
	const catalog = `{"plans":[{"id":"small","memory":2048,"disk":10240,"allocationLimit":1,"locationId":null}],
		"eggs":[{"id":"mc","name":"Minecraft","minMemory":1024,"minDisk":5120,"ports":1},{"id":"rust","name":"Rust","minMemory":8192,"minDisk":20480,"ports":1},{"id":"cs2","name":"CS2","minMemory":0,"minDisk":0,"ports":2}],
		"locations":[{"id":"l1","long":"London"}]}`
	srv, calls := bytepanelServer(t, http.StatusOK, catalog)
	server := map[string]any{"host": srv.URL, "apikey": "k"}

	fields, err := (&Checkout{}).bytepanelFields(context.Background(), server, map[string]any{"plan": "small"})
	if err != nil || fields != nil || len(*calls) != 0 {
		t.Fatalf("fixed product: fields = %+v, err = %v, calls = %d", fields, err, len(*calls))
	}

	fields, err = (&Checkout{}).bytepanelFields(context.Background(), server, map[string]any{"plan": "small", "customer_can_select_egg": "1", "customer_can_select_location": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields[0].Name != "egg_id" || fields[1].Name != "location_id" {
		t.Fatalf("fields = %+v", fields)
	}
	if len(fields[0].Options) != 3 || len(fields[1].Options) != 1 {
		t.Fatalf("options = %+v / %+v", fields[0].Options, fields[1].Options)
	}
	disabled := strings.Join(fields[0].Disabled, ",")
	if disabled != "rust,cs2" {
		t.Fatalf("disabled = %q", disabled)
	}
	if fields[0].Hints["mc"] == nil || fields[0].Hints["cs2"] != nil {
		t.Fatalf("hints = %+v", fields[0].Hints)
	}
}

func TestBytePanelProductConfig(t *testing.T) {
	srv, _ := bytepanelServer(t, http.StatusOK, `{"plans":[{"id":"p1","name":"Small"}],"eggs":[{"id":"e1","name":"Minecraft"}],"locations":[{"id":"l1","long":"London"}]}`)
	defs, err := (&Checkout{}).bytepanelClient(map[string]any{"host": srv.URL, "apikey": "k"}).productConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 5 || defs[0]["name"] != "plan" || defs[1]["name"] != "egg" || defs[1]["required"] != nil || defs[3]["required"] != nil {
		t.Fatalf("defs = %+v", defs)
	}
}

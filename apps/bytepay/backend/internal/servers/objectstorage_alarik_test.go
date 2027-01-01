package servers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type fakeCrypt struct{}

func (fakeCrypt) Encrypt(v string) (string, error) { return "enc/" + v, nil }
func (fakeCrypt) Decrypt(v string) (string, error) { return strings.TrimPrefix(v, "enc/"), nil }

type fakeAlarik struct {
	mu        sync.Mutex
	users     map[string]string
	keys      map[int]string
	nextKey   int
	buckets   map[string]bool
	deleted   []string
	expiries  []any
	adminSeen int
}

func newFakeAlarik(t *testing.T) (*fakeAlarik, *httptest.Server) {
	f := &fakeAlarik{users: map[string]string{}, keys: map[int]string{}, buckets: map[string]bool{"taken": true}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		path := strings.TrimPrefix(r.URL.Path, "/api/v1")
		write := func(status int, v any) {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(v)
		}
		if strings.HasPrefix(path, "/admin") {
			if r.Header.Get("X-Access-Key") != "admin" || r.Header.Get("X-Secret-Key") != "secret" {
				write(401, map[string]any{"reason": "bad admin"})
				return
			}
			f.adminSeen++
		} else if path != "/users/login" && !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer tok-") {
			write(401, map[string]any{"reason": "no token"})
			return
		}
		switch {
		case r.Method == "POST" && path == "/admin/users":
			f.users[body["username"].(string)] = body["password"].(string)
			write(200, map[string]any{"id": 7})
		case r.Method == "POST" && path == "/users/login":
			if f.users[body["username"].(string)] != body["password"] {
				write(401, map[string]any{"reason": "bad login"})
				return
			}
			write(200, map[string]any{"token": "tok-" + body["username"].(string)})
		case r.Method == "GET" && path == "/users/accessKeys":
			items := []any{}
			for id := 1; id <= f.nextKey; id++ {
				if k, ok := f.keys[id]; ok {
					items = append(items, map[string]any{"id": id, "accessKey": k})
				}
			}
			write(200, map[string]any{"items": items})
		case r.Method == "POST" && path == "/users/accessKeys":
			f.nextKey++
			f.keys[f.nextKey] = body["accessKey"].(string)
			f.expiries = append(f.expiries, body["expirationDate"])
			write(200, map[string]any{"id": f.nextKey})
		case r.Method == "DELETE" && strings.HasPrefix(path, "/users/accessKeys/"):
			id, _ := strconv.Atoi(strings.TrimPrefix(path, "/users/accessKeys/"))
			delete(f.keys, id)
			write(204, nil)
		case r.Method == "GET" && path == "/buckets":
			items := []any{}
			if f.buckets[r.URL.Query().Get("search")] && r.URL.Query().Get("search") != "taken" {
				items = append(items, map[string]any{"name": r.URL.Query().Get("search")})
			}
			write(200, map[string]any{"items": items})
		case r.Method == "POST" && path == "/buckets":
			if f.buckets[body["name"].(string)] {
				write(409, map[string]any{"reason": "exists"})
				return
			}
			f.buckets[body["name"].(string)] = true
			write(200, map[string]any{})
		case r.Method == "GET" && strings.HasSuffix(path, "/stats"):
			write(200, map[string]any{"sizeBytes": 2048})
		case r.Method == "DELETE":
			f.deleted = append(f.deleted, path)
			write(200, map[string]any{})
		default:
			write(404, map[string]any{"reason": "unknown " + r.Method + " " + path})
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func ptr(s string) *string { return &s }

func TestAlarikLifecycle(t *testing.T) {
	f, srv := newFakeAlarik(t)
	a := &alarik{s3Host: srv.URL, apiHost: srv.URL, accessKey: "admin", secretKey: "secret", region: "us-east-1", crypt: fakeCrypt{}}
	ctx := t.Context()

	if _, err := a.Provision(ctx, 5, "taken", map[string]*string{}); err == nil || err.Error() != `Bucket name "taken" is already in use.` {
		t.Fatalf("taken bucket: %v", err)
	}
	state, err := a.Provision(ctx, 5, "nb-photos", map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(state, `{"user_id":7,"username":"svc-5-`) || !strings.Contains(state, `"password":"enc\/`) || !strings.Contains(state, `"panel":{"access_key":"`) || !strings.HasSuffix(state, `,"id":`+strconv.Itoa(f.nextKey)+`}}`) {
		t.Fatalf("state %s", state)
	}
	props := map[string]*string{alarikState: &state, "bucket_name": ptr("nb-photos")}
	again, err := a.Provision(ctx, 5, "nb-photos", props)
	if err != nil || again != state {
		t.Fatalf("reprovision changed state: %v %s", err, again)
	}

	tn := parseTenant(props)
	userKey, _, remoteID, err := a.addKey(ctx, tn, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(userKey) != 20 || strings.ToUpper(userKey) != userKey {
		t.Fatalf("access key %q", userKey)
	}
	accounts := `{"` + userKey + `":{"secret":"enc\/s3cret","name":"key-5","access":"full","prefix":"","expires":null,"remote_id":` + strconv.FormatInt(remoteID.(int64), 10) + `}}`
	props["service_accounts"] = &accounts

	live := a.LiveKeys(ctx, props)
	if !live[userKey] || !live[tn.panel("access_key")] {
		t.Fatalf("live keys %v", live)
	}
	if err := a.Suspend(ctx, props); err != nil {
		t.Fatal(err)
	}
	live = a.LiveKeys(ctx, props)
	if live[userKey] || !live[tn.panel("access_key")] {
		t.Fatalf("suspend kept customer keys: %v", live)
	}
	updated, changed, err := a.Unsuspend(ctx, props)
	if err != nil || !changed {
		t.Fatalf("unsuspend %v %v", err, changed)
	}
	if !a.LiveKeys(ctx, props)[userKey] {
		t.Fatal("unsuspend did not restore the key")
	}
	meta, _ := lookup(updated, userKey).(phpstr.OrderedObject)
	if newID := lookup(meta, "remote_id"); newID == nil || newID == remoteID {
		t.Fatalf("remote id not refreshed: %v", updated)
	}
	if used := a.UsedBytes(ctx, "nb-photos"); used == nil || *used != 2048 {
		t.Fatalf("used %v", used)
	}
	if err := a.Terminate(ctx, props); err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.deleted, ",") != "/admin/buckets/nb-photos,/admin/users/7" {
		t.Fatalf("deleted %v", f.deleted)
	}
}

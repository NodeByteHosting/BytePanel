package servers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const alarikState = "alarik_tenant"

var alarikCapabilities = phpstr.OrderedObject{
	{Key: "keys", Value: true}, {Key: "key_scopes", Value: false}, {Key: "key_expiry", Value: true}, {Key: "key_toggle", Value: false},
	{Key: "quota", Value: false}, {Key: "usage", Value: true}, {Key: "versioning", Value: true}, {Key: "lifecycle", Value: true},
	{Key: "cors", Value: false}, {Key: "public", Value: true}, {Key: "share_revoke", Value: true}, {Key: "tiering", Value: false},
}

func capability(name string) bool {
	for _, kv := range alarikCapabilities {
		if kv.Key == name {
			return kv.Value.(bool)
		}
	}
	return false
}

type alarik struct {
	s3Host, apiHost, accessKey, secretKey, region string
	http                                          *http.Client
	crypt                                         Crypt
}

type Crypt interface {
	Encrypt(value string) (string, error)
	Decrypt(payload string) (string, error)
}

type tenant struct {
	raw phpstr.OrderedObject
}

func (t *tenant) get(key string) any {
	return lookup(t.raw, key)
}

func (t *tenant) panel(key string) string {
	p, _ := t.get("panel").(phpstr.OrderedObject)
	return text(lookup(p, key))
}

func parseTenant(properties map[string]*string) *tenant {
	raw := properties[alarikState]
	if raw == nil {
		return nil
	}
	v, ok := phpstr.DecodeJSON(*raw)
	if !ok {
		return nil
	}
	obj, ok := v.(phpstr.OrderedObject)
	if !ok {
		return nil
	}
	t := &tenant{raw: obj}
	if t.get("user_id") == nil || t.get("panel") == nil {
		return nil
	}
	return t
}

var errNotProvisioned = errors.New("Storage is not provisioned yet.")

func requireTenant(properties map[string]*string) (*tenant, error) {
	if t := parseTenant(properties); t != nil {
		return t, nil
	}
	return nil, errNotProvisioned
}

func (a *alarik) url(path string) string {
	return strings.TrimRight(a.apiHost, "/") + "/api/v1" + path
}

type alarikResponse struct {
	status int
	body   []byte
}

func (r *alarikResponse) ok() bool { return r.status >= 200 && r.status < 300 }

func (r *alarikResponse) field(key string) any {
	v, _ := phpstr.DecodeJSON(string(r.body))
	obj, _ := v.(phpstr.OrderedObject)
	return lookup(obj, key)
}

func (a *alarik) do(ctx context.Context, method, target string, headers map[string]string, payload any) alarikResult {
	res, err := a.send(ctx, method, target, headers, payload)
	return alarikResult{res, err}
}

func (a *alarik) send(ctx context.Context, method, target string, headers map[string]string, payload any) (*alarikResponse, error) {
	var body io.Reader
	if payload != nil && method != http.MethodGet {
		body = bytes.NewReader([]byte(phpstr.JSONEncode(payload)))
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := a.http
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &alarikResponse{status: resp.StatusCode, body: data}, nil
}

type alarikResult struct {
	res *alarikResponse
	err error
}

func (c alarikResult) check(action string, allowed ...int) (*alarikResponse, error) {
	res, err := c.res, c.err
	if err != nil {
		return nil, err
	}
	if res.ok() {
		return res, nil
	}
	for _, s := range allowed {
		if res.status == s {
			return res, nil
		}
	}
	reason := text(res.field("reason"))
	if res.field("reason") == nil {
		reason = string(res.body)
	}
	return nil, fmt.Errorf("Storage %s failed (HTTP %d): %s", action, res.status, phpstr.Limit(reason, 200))
}

func (a *alarik) admin() map[string]string {
	return map[string]string{"X-Access-Key": a.accessKey, "X-Secret-Key": a.secretKey}
}

func (a *alarik) as(ctx context.Context, t *tenant) (map[string]string, error) {
	password, err := a.crypt.Decrypt(text(t.get("password")))
	if err != nil {
		return nil, err
	}
	res, err := a.do(ctx, http.MethodPost, a.url("/users/login"), nil, phpstr.OrderedObject{{Key: "username", Value: text(t.get("username"))}, {Key: "password", Value: password}}).check("sign in")
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + text(res.field("token"))}, nil
}

func withQuery(target string, pairs query) string {
	return target + "?" + pairs.encode(false)
}

func (a *alarik) Test(ctx context.Context) error {
	_, err := a.do(ctx, http.MethodGet, a.url("/admin/storageStats"), a.admin(), nil).check("connection test")
	return err
}

func (a *alarik) addKey(ctx context.Context, t *tenant, expiresAt *int64, accessKey, secretKey string) (string, string, any, error) {
	if accessKey == "" {
		accessKey = strings.ToUpper(randomString(20))
	}
	if secretKey == "" {
		secretKey = randomString(40)
	}
	var expiration any
	if expiresAt != nil && *expiresAt != 0 {
		expiration = time.Unix(*expiresAt, 0).UTC().Format("2006-01-02T15:04:05Z")
	}
	headers, err := a.as(ctx, t)
	if err != nil {
		return "", "", nil, err
	}
	res, err := a.do(ctx, http.MethodPost, a.url("/users/accessKeys"), headers, phpstr.OrderedObject{
		{Key: "accessKey", Value: accessKey}, {Key: "secretKey", Value: secretKey}, {Key: "expirationDate", Value: expiration},
	}).check("create access key")
	if err != nil {
		return "", "", nil, err
	}
	return accessKey, secretKey, res.field("id"), nil
}

type remoteKey struct {
	id        any
	accessKey string
}

func (a *alarik) remoteKeys(ctx context.Context, t *tenant) ([]remoteKey, error) {
	headers, err := a.as(ctx, t)
	if err != nil {
		return nil, err
	}
	res, err := a.do(ctx, http.MethodGet, withQuery(a.url("/users/accessKeys"), query{{"per", "1000"}}), headers, nil).check("list access keys")
	if err != nil {
		return nil, err
	}
	items, _ := res.field("items").([]any)
	out := []remoteKey{}
	for _, item := range items {
		obj, _ := item.(phpstr.OrderedObject)
		var k remoteKey
		var hasID, hasKey bool
		for _, kv := range obj {
			switch kv.Key {
			case "id":
				k.id, hasID = normalize(kv.Value), kv.Value != nil
			case "accessKey":
				k.accessKey, hasKey = text(kv.Value), kv.Value != nil
			}
		}
		if hasID && hasKey {
			out = append(out, k)
		}
	}
	return out, nil
}

func (a *alarik) Provision(ctx context.Context, serviceID int64, bucket string, properties map[string]*string) (string, error) {
	t := parseTenant(properties)
	if t == nil {
		username := "svc-" + strconv.FormatInt(serviceID, 10) + "-" + strings.ToLower(randomString(6))
		password := randomString(40)
		res, err := a.do(ctx, http.MethodPost, a.url("/admin/users"), a.admin(), phpstr.OrderedObject{
			{Key: "name", Value: "Service #" + strconv.FormatInt(serviceID, 10)}, {Key: "username", Value: username}, {Key: "password", Value: password}, {Key: "isAdmin", Value: false},
		}).check("create user")
		if err != nil {
			return "", err
		}
		encrypted, err := a.crypt.Encrypt(password)
		if err != nil {
			return "", err
		}
		t = &tenant{raw: phpstr.OrderedObject{{Key: "user_id", Value: res.field("id")}, {Key: "username", Value: username}, {Key: "password", Value: encrypted}}}
		panelKey, panelSecret, remoteID, err := a.addKey(ctx, t, nil, "", "")
		if err != nil {
			return "", err
		}
		secret, err := a.crypt.Encrypt(panelSecret)
		if err != nil {
			return "", err
		}
		t.raw = append(t.raw, phpstr.KeyValue{Key: "panel", Value: phpstr.OrderedObject{{Key: "access_key", Value: panelKey}, {Key: "secret", Value: secret}, {Key: "id", Value: remoteID}}})
	}
	headers, err := a.as(ctx, t)
	if err != nil {
		return "", err
	}
	res, err := a.do(ctx, http.MethodGet, withQuery(a.url("/buckets"), query{{"search", bucket}, {"per", "100"}}), headers, nil).check("list buckets")
	if err != nil {
		return "", err
	}
	exists := false
	items, _ := res.field("items").([]any)
	for _, item := range items {
		obj, _ := item.(phpstr.OrderedObject)
		for _, kv := range obj {
			if kv.Key == "name" && text(kv.Value) == bucket && kv.Value != nil {
				exists = true
			}
		}
	}
	if !exists {
		headers, err := a.as(ctx, t)
		if err != nil {
			return "", err
		}
		created := a.do(ctx, http.MethodPost, a.url("/buckets"), headers, phpstr.OrderedObject{{Key: "name", Value: bucket}, {Key: "versioningEnabled", Value: false}})
		if created.err == nil && created.res.status == http.StatusConflict {
			return "", fmt.Errorf("Bucket name \"%s\" is already in use.", bucket)
		}
		if _, err := created.check("create bucket"); err != nil {
			return "", err
		}
	}
	return phpstr.JSONEncode(t.raw), nil
}

func (a *alarik) Suspend(ctx context.Context, properties map[string]*string) error {
	t, err := requireTenant(properties)
	if err != nil {
		return err
	}
	keys, err := a.remoteKeys(ctx, t)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if k.accessKey != t.panel("access_key") {
			headers, err := a.as(ctx, t)
			if err != nil {
				return err
			}
			if res := a.do(ctx, http.MethodDelete, a.url("/users/accessKeys/"+text(k.id)), headers, nil); res.err != nil {
				return res.err
			}
		}
	}
	return nil
}

func (a *alarik) Unsuspend(ctx context.Context, properties map[string]*string) (phpstr.OrderedObject, bool, error) {
	t, err := requireTenant(properties)
	if err != nil {
		return nil, false, err
	}
	remote, err := a.remoteKeys(ctx, t)
	if err != nil {
		return nil, false, err
	}
	present := map[string]bool{}
	for _, k := range remote {
		present[k.accessKey] = true
	}
	stored := decodeObject(properties["service_accounts"])
	if share := decodeObject(properties["share_key"]); len(share) > 0 {
		stored = setField(stored, text(lookup(share, "accessKey")), phpstr.OrderedObject{{Key: "secret", Value: lookup(share, "secret")}})
	}
	updated := map[string]any{}
	for _, kv := range stored {
		if present[kv.Key] {
			continue
		}
		meta, ok := kv.Value.(phpstr.OrderedObject)
		if !ok {
			meta = phpstr.OrderedObject{{Key: "secret", Value: kv.Value}}
		}
		var expires *int64
		if e := lookup(meta, "expires"); e != nil && truthy(e) {
			n := castInt(e)
			if n < time.Now().Unix() {
				continue
			}
			expires = &n
		}
		secret, err := a.crypt.Decrypt(text(lookup(meta, "secret")))
		if err != nil {
			return nil, false, err
		}
		_, _, remoteID, err := a.addKey(ctx, t, expires, kv.Key, secret)
		if err != nil {
			return nil, false, err
		}
		updated[kv.Key] = remoteID
	}
	if len(updated) == 0 {
		return nil, false, nil
	}
	accounts := decodeObject(properties["service_accounts"])
	for i, kv := range accounts {
		if id, ok := updated[kv.Key]; ok {
			if meta, isMeta := kv.Value.(phpstr.OrderedObject); isMeta {
				accounts[i].Value = setField(meta, "remote_id", id)
			}
		}
	}
	return accounts, true, nil
}

func (a *alarik) Terminate(ctx context.Context, properties map[string]*string) error {
	t := parseTenant(properties)
	if bucket := properties["bucket_name"]; bucket != nil && phpTruthyString(*bucket) {
		a.do(ctx, http.MethodDelete, a.url("/admin/buckets/"+rawurlencode(*bucket)), a.admin(), nil)
	}
	if t != nil {
		if _, err := a.do(ctx, http.MethodDelete, a.url("/admin/users/"+text(t.get("user_id"))), a.admin(), nil).check("delete user", http.StatusNotFound); err != nil {
			return err
		}
	}
	return nil
}

func (a *alarik) Client(properties map[string]*string) (*S3Client, error) {
	t, err := requireTenant(properties)
	if err != nil {
		return nil, err
	}
	secret, err := a.crypt.Decrypt(t.panel("secret"))
	if err != nil {
		return nil, err
	}
	return NewS3Client(a.s3Host, t.panel("access_key"), secret, a.region, nil), nil
}

func (a *alarik) UsedBytes(ctx context.Context, bucket string) *int64 {
	stats := a.do(ctx, http.MethodGet, a.url("/admin/buckets/"+rawurlencode(bucket)+"/stats"), a.admin(), nil)
	res := stats.res
	if stats.err != nil || !res.ok() {
		return nil
	}
	n := castInt(res.field("sizeBytes"))
	return &n
}

func (a *alarik) DeleteKey(ctx context.Context, properties map[string]*string, accessKey string, meta phpstr.OrderedObject) error {
	t, err := requireTenant(properties)
	if err != nil {
		return err
	}
	id := lookup(meta, "remote_id")
	if id == nil {
		keys, err := a.remoteKeys(ctx, t)
		if err != nil {
			return err
		}
		for _, k := range keys {
			if k.accessKey == accessKey {
				id = k.id
				break
			}
		}
	}
	if id == nil || !truthy(id) {
		return nil
	}
	headers, err := a.as(ctx, t)
	if err != nil {
		return err
	}
	_, err = a.do(ctx, http.MethodDelete, a.url("/users/accessKeys/"+text(id)), headers, nil).check("delete access key", http.StatusNotFound)
	return err
}

func (a *alarik) LiveKeys(ctx context.Context, properties map[string]*string) map[string]bool {
	t, err := requireTenant(properties)
	if err != nil {
		return nil
	}
	keys, err := a.remoteKeys(ctx, t)
	if err != nil {
		return nil
	}
	live := map[string]bool{}
	for _, k := range keys {
		live[k.accessKey] = true
	}
	return live
}

func decodeObject(raw *string) phpstr.OrderedObject {
	if raw == nil {
		return phpstr.OrderedObject{}
	}
	v, ok := phpstr.DecodeJSON(*raw)
	if !ok {
		return phpstr.OrderedObject{}
	}
	switch t := v.(type) {
	case phpstr.OrderedObject:
		return t
	case []any:
		out := phpstr.OrderedObject{}
		for i, item := range t {
			out = append(out, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
		}
		return out
	}
	return phpstr.OrderedObject{}
}

func lookup(obj phpstr.OrderedObject, key string) any {
	for _, kv := range obj {
		if kv.Key == key {
			return normalize(kv.Value)
		}
	}
	return nil
}

func has(obj phpstr.OrderedObject, key string) bool {
	for _, kv := range obj {
		if kv.Key == key {
			return true
		}
	}
	return false
}

func setField(obj phpstr.OrderedObject, key string, value any) phpstr.OrderedObject {
	out := append(phpstr.OrderedObject{}, obj...)
	for i, kv := range out {
		if kv.Key == key {
			out[i].Value = value
			return out
		}
	}
	return append(out, phpstr.KeyValue{Key: key, Value: value})
}

func without(obj phpstr.OrderedObject, key string) phpstr.OrderedObject {
	out := phpstr.OrderedObject{}
	for _, kv := range obj {
		if kv.Key != key {
			out = append(out, kv)
		}
	}
	return out
}

func phpTruthyString(s string) bool {
	return s != "" && s != "0"
}

func normalize(v any) any {
	n, ok := v.(json.Number)
	if !ok {
		return v
	}
	if i, err := n.Int64(); err == nil {
		return i
	}
	f, _ := n.Float64()
	return f
}

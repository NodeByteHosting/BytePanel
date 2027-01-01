package servers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const objectStorage = "ObjectStorage"

var KeyAccess = []string{"full", "readwrite", "read"}

type laravelCrypt struct{ e *laravel.Encrypter }

func (c laravelCrypt) Encrypt(value string) (string, error) {
	serialized, err := phpstr.Serialize(value)
	if err != nil {
		return "", err
	}
	return c.e.EncryptString(serialized)
}

func (c laravelCrypt) Decrypt(payload string) (string, error) {
	plain, err := c.e.DecryptString(payload)
	if err != nil {
		return "", err
	}
	v, err := phpstr.Unserialize(plain)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok {
		return "", errors.New("decrypted value is not a string")
	}
	return s, nil
}

func (l *Lifecycle) WithEncrypter(e *laravel.Encrypter) *Lifecycle {
	l.crypt = laravelCrypt{e}
	return l
}

func (l *Lifecycle) alarikFor(server map[string]any) (*alarik, bool) {
	provider := text(server["provider"])
	if provider == "" {
		provider = "rustfs"
	}
	if provider != "alarik" || l.crypt == nil {
		return nil, false
	}
	host := strings.TrimRight(text(server["host"]), "/")
	region := text(server["region"])
	if region == "" {
		region = "us-east-1"
	}
	api := text(server["api_url"])
	if api == "" {
		api = host
	}
	return &alarik{s3Host: host, apiHost: strings.TrimRight(api, "/"), accessKey: text(server["access_key"]), secretKey: text(server["secret_key"]), region: region, crypt: l.crypt}, true
}

func (l *Lifecycle) StorageInGo(server map[string]any) bool {
	_, ok := l.alarikFor(server)
	return ok
}

func (l *Lifecycle) rawProperties(ctx context.Context, id int64) (map[string]*string, error) {
	rows, err := l.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", `App\Models\Service`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*string{}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		if value.Valid {
			v := value.String
			out[key] = &v
		} else {
			out[key] = nil
		}
	}
	return out, rows.Err()
}

func prop(props map[string]*string, key string) string {
	if v := props[key]; v != nil {
		return *v
	}
	return ""
}

type StorageCall struct {
	l   *Lifecycle
	r   *http.Request
	rec Recorder
	s   *Service
	a   *alarik
}

func (l *Lifecycle) Storage(r *http.Request, rec Recorder, s *Service) (*StorageCall, error) {
	a, ok := l.alarikFor(s.Server)
	if !ok {
		return nil, ErrNotPorted
	}
	return &StorageCall{l: l, r: r, rec: rec, s: s, a: a}, nil
}

func (c *StorageCall) props(ctx context.Context) (map[string]*string, error) {
	return c.l.rawProperties(ctx, c.s.ID)
}

func (c *StorageCall) store(ctx context.Context, key, value string) error {
	return c.l.storeProperty(ctx, c.r, c.rec, c.s.ID, key, phpstr.Headline(key), value)
}

func (c *StorageCall) storeNamed(ctx context.Context, key, name, value string) error {
	return c.l.storeProperty(ctx, c.r, c.rec, c.s.ID, key, name, value)
}

func (c *StorageCall) ProviderName() string {
	p := text(c.s.Server["provider"])
	if p == "" {
		return "rustfs"
	}
	return p
}

func (c *StorageCall) Endpoint() string { return strings.TrimRight(text(c.s.Server["host"]), "/") }

func (c *StorageCall) Region() string {
	if r := text(c.s.Server["region"]); r != "" {
		return r
	}
	return "us-east-1"
}

func (c *StorageCall) Provisioned(ctx context.Context) (string, bool, error) {
	props, err := c.props(ctx)
	if err != nil {
		return "", false, err
	}
	bucket := prop(props, "bucket_name")
	return bucket, bucket != "" && parseTenant(props) != nil, nil
}

func (c *StorageCall) Create(ctx context.Context) (map[string]any, error) {
	props, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	var bucket string
	if parseTenant(props) != nil && prop(props, "bucket_name") != "" {
		bucket = prop(props, "bucket_name")
	} else {
		prefix := strings.TrimRight(text(c.s.Product["bucket_prefix"]), "-")
		chosen := prop(props, "bucket_name")
		if !phpTruthyString(chosen) {
			chosen = ""
		}
		if prefix != "" {
			if chosen == "" {
				chosen = strconv.FormatInt(c.s.ID, 10)
			}
			bucket = strings.TrimLeft(prefix+"-"+chosen, "-")
		} else if chosen != "" {
			bucket = chosen
		} else {
			bucket = "bucket-" + strconv.FormatInt(c.s.ID, 10)
		}
	}
	quota := int64(10)
	if v, ok := c.s.Product["quota_gb"]; ok && v != nil {
		quota = castInt(v)
	}
	state, err := c.a.Provision(ctx, c.s.ID, bucket, props)
	if err != nil {
		return nil, err
	}
	for _, kv := range [][2]string{{alarikState, state}, {"bucket_name", bucket}, {"quota_gb", strconv.FormatInt(quota, 10)}, {"storage_provider", c.ProviderName()}} {
		if err := c.store(ctx, kv[0], kv[1]); err != nil {
			return nil, err
		}
	}
	if props, err = c.props(ctx); err != nil {
		return nil, err
	}
	if len(decodeObject(props["service_accounts"])) == 0 {
		meta := phpstr.OrderedObject{{Key: "access", Value: "full"}, {Key: "prefix", Value: ""}, {Key: "expires", Value: nil}}
		if _, err := c.storeKey(ctx, "key-"+strconv.FormatInt(c.s.ID, 10), nil, meta); err != nil {
			return nil, err
		}
	}
	status := c.s.Status
	if err := c.l.db.QueryRowContext(ctx, `SELECT status FROM services WHERE id = ?`, c.s.ID).Scan(&status); err != nil {
		return nil, err
	}
	if err := c.apply(ctx, status != "suspended"); err != nil {
		return nil, err
	}
	return map[string]any{"bucket": bucket, "endpoint": c.Endpoint()}, nil
}

func (c *StorageCall) Suspend(ctx context.Context) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	if err := c.a.Suspend(ctx, props); err != nil {
		return err
	}
	return c.apply(ctx, false)
}

func (c *StorageCall) Unsuspend(ctx context.Context) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	accounts, changed, err := c.a.Unsuspend(ctx, props)
	if err != nil {
		return err
	}
	if changed {
		if _, err := c.l.db.ExecContext(ctx, "UPDATE properties SET value = ?, updated_at = ? WHERE model_type = ? AND model_id = ? AND `key` = 'service_accounts'",
			phpstr.JSONEncode(accounts), c.rec.Now(), `App\Models\Service`, c.s.ID); err != nil {
			return err
		}
	}
	return c.apply(ctx, true)
}

func (c *StorageCall) Terminate(ctx context.Context) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	if err := c.a.Terminate(ctx, props); err != nil {
		return err
	}
	_, err = c.l.db.ExecContext(ctx, "DELETE FROM properties WHERE model_type = ? AND model_id = ? AND `key` IN ('bucket_name', 'policy_name', 'iam_user', 'quota_gb', 'service_accounts', 'bucket_settings', 'share_key', 'storage_provider', 'alarik_tenant', 's3_compatible')",
		`App\Models\Service`, c.s.ID)
	return err
}

func (c *StorageCall) Client(ctx context.Context) (*S3Client, error) {
	props, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	return c.a.Client(props)
}

func (c *StorageCall) UsedBytes(ctx context.Context, bucket string) *int64 {
	return c.a.UsedBytes(ctx, bucket)
}

func (c *StorageCall) storeKey(ctx context.Context, name string, expiresAt *int64, meta phpstr.OrderedObject) (string, error) {
	props, err := c.props(ctx)
	if err != nil {
		return "", err
	}
	t, err := requireTenant(props)
	if err != nil {
		return "", err
	}
	accessKey, secret, remoteID, err := c.a.addKey(ctx, t, expiresAt, "", "")
	if err != nil {
		return "", err
	}
	encrypted, err := c.l.crypt.Encrypt(secret)
	if err != nil {
		return "", err
	}
	entry := phpstr.OrderedObject{{Key: "secret", Value: encrypted}, {Key: "name", Value: name}}
	for _, kv := range meta {
		entry = setField(entry, kv.Key, kv.Value)
	}
	entry = setField(entry, "remote_id", remoteID)
	if props, err = c.props(ctx); err != nil {
		return "", err
	}
	accounts := setField(decodeObject(props["service_accounts"]), accessKey, entry)
	return accessKey, c.storeNamed(ctx, "service_accounts", "Service Accounts", phpstr.JSONEncode(accounts))
}

func keyMeta(stored any) phpstr.OrderedObject {
	obj, ok := stored.(phpstr.OrderedObject)
	if !ok {
		obj = phpstr.OrderedObject{{Key: "secret", Value: stored}}
	}
	out := append(phpstr.OrderedObject{}, obj...)
	pick := func(key string, fallback any) any {
		if v := lookup(obj, key); v != nil {
			return v
		}
		return fallback
	}
	out = setField(out, "secret", pick("secret", ""))
	out = setField(out, "name", pick("name", ""))
	out = setField(out, "access", pick("access", "full"))
	out = setField(out, "prefix", pick("prefix", ""))
	var expires any
	if v := lookup(obj, "expires"); v != nil {
		expires = castInt(v)
	}
	return setField(out, "expires", expires)
}

func (c *StorageCall) decryptSecret(encrypted string) string {
	plain, err := c.l.crypt.Decrypt(encrypted)
	if err != nil {
		return ""
	}
	return plain
}

func (c *StorageCall) AccessKeys(ctx context.Context) ([]phpstr.OrderedObject, error) {
	props, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	live := c.a.LiveKeys(ctx, props)
	keys := []phpstr.OrderedObject{}
	now := time.Now().Unix()
	for _, kv := range decodeObject(props["service_accounts"]) {
		meta := keyMeta(kv.Value)
		remote := live != nil && live[kv.Key]
		expires := lookup(meta, "expires")
		expired := false
		if n, ok := expires.(int64); ok {
			expired = n < now
		}
		keys = append(keys, phpstr.OrderedObject{
			{Key: "accessKey", Value: kv.Key},
			{Key: "secretKey", Value: c.decryptSecret(text(lookup(meta, "secret")))},
			{Key: "name", Value: text(lookup(meta, "name"))},
			{Key: "enabled", Value: remote || live == nil},
			{Key: "missing", Value: live != nil && !remote},
			{Key: "access", Value: lookup(meta, "access")},
			{Key: "prefix", Value: lookup(meta, "prefix")},
			{Key: "expiresAt", Value: expires},
			{Key: "expired", Value: expired},
		})
	}
	return keys, nil
}

type StorageError struct{ Message string }

func (e *StorageError) Error() string { return e.Message }

func (c *StorageCall) CreateAccessKey(ctx context.Context, maxKeys int64, name, access, prefix string, expiresDays int64) (phpstr.OrderedObject, error) {
	props, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	if maxKeys > 0 && int64(len(decodeObject(props["service_accounts"]))) >= maxKeys {
		return nil, &StorageError{fmt.Sprintf("Your plan allows at most %d access keys.", maxKeys)}
	}
	if !slices.Contains(KeyAccess, access) {
		return nil, &StorageError{"Invalid access level."}
	}
	if !capability("key_scopes") && (access != "full" || prefix != "") {
		return nil, &StorageError{"This storage provider only supports full-access keys."}
	}
	if prop(props, "bucket_name") == "" && props["bucket_name"] == nil {
		return nil, &StorageError{"Storage is not provisioned yet."}
	}
	var expiresAt *int64
	var expires any
	if expiresDays > 0 {
		at := time.Now().Unix() + expiresDays*86400
		expiresAt, expires = &at, at
	}
	accessKey, err := c.storeKey(ctx, name, expiresAt, phpstr.OrderedObject{{Key: "access", Value: access}, {Key: "prefix", Value: prefix}, {Key: "expires", Value: expires}})
	if err != nil {
		return nil, err
	}
	keys, err := c.AccessKeys(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		if lookup(k, "accessKey") == accessKey {
			return k, nil
		}
	}
	return nil, nil
}

func (c *StorageCall) UpdateAccessKey(ctx context.Context, accessKey string, enabled *bool, name *string) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	accounts := decodeObject(props["service_accounts"])
	if !has(accounts, accessKey) {
		return &StorageError{"Access key not found for this service."}
	}
	if enabled != nil {
		return &StorageError{"This storage provider cannot pause access keys. Delete the key instead."}
	}
	if name == nil {
		return nil
	}
	accounts = setField(accounts, accessKey, setField(keyMeta(lookup(accounts, accessKey)), "name", *name))
	return c.storeNamed(ctx, "service_accounts", "Service Accounts", phpstr.JSONEncode(accounts))
}

func (c *StorageCall) DeleteAccessKey(ctx context.Context, accessKey string) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	accounts := decodeObject(props["service_accounts"])
	if !has(accounts, accessKey) {
		return &StorageError{"Access key not found for this service."}
	}
	if err := c.a.DeleteKey(ctx, props, accessKey, keyMeta(lookup(accounts, accessKey))); err != nil {
		return err
	}
	return c.storeNamed(ctx, "service_accounts", "Service Accounts", phpstr.JSONEncode(without(accounts, accessKey)))
}

func (c *StorageCall) ShareLink(ctx context.Context, bucket, key string, seconds int) (string, error) {
	props, err := c.props(ctx)
	if err != nil {
		return "", err
	}
	data := decodeObject(props["share_key"])
	secret := ""
	if len(data) > 0 {
		secret = c.decryptSecret(text(lookup(data, "secret")))
	}
	if secret == "" {
		t, err := requireTenant(props)
		if err != nil {
			return "", err
		}
		accessKey, plain, remoteID, err := c.a.addKey(ctx, t, nil, "", "")
		if err != nil {
			return "", err
		}
		encrypted, err := c.l.crypt.Encrypt(plain)
		if err != nil {
			return "", err
		}
		secret = plain
		data = phpstr.OrderedObject{{Key: "accessKey", Value: accessKey}, {Key: "secret", Value: encrypted}, {Key: "remote_id", Value: remoteID}}
		if err := c.storeNamed(ctx, "share_key", "Share Link Key", phpstr.JSONEncode(data)); err != nil {
			return "", err
		}
	}
	client := NewS3Client(c.Endpoint(), text(lookup(data, "accessKey")), secret, c.Region(), nil)
	return client.Presign(http.MethodGet, client.ObjectPath(bucket, key), seconds, nil), nil
}

func (c *StorageCall) RevokeShareLinks(ctx context.Context) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	if data := decodeObject(props["share_key"]); len(data) > 0 {
		if err := c.a.DeleteKey(ctx, props, text(lookup(data, "accessKey")), data); err != nil {
			return err
		}
	}
	_, err = c.l.db.ExecContext(ctx, "DELETE FROM properties WHERE model_type = ? AND model_id = ? AND `key` = 'share_key'", `App\Models\Service`, c.s.ID)
	return err
}

type BucketSettings struct {
	PublicPrefixes []any
	ExpireRules    []any
	NoncurrentDays any
	Origins        []any
	Methods        []any
}

func listValues(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case phpstr.OrderedObject:
		out := make([]any, len(t))
		for i, kv := range t {
			out[i] = kv.Value
		}
		return out
	}
	return []any{}
}

func (c *StorageCall) BucketSettings(ctx context.Context) (*BucketSettings, error) {
	props, err := c.props(ctx)
	if err != nil {
		return nil, err
	}
	raw := decodeObject(props["bucket_settings"])
	bs := &BucketSettings{PublicPrefixes: listValues(lookup(raw, "public_prefixes")), ExpireRules: listValues(lookup(raw, "expire_rules"))}
	if v := lookup(raw, "noncurrent_days"); v != nil {
		bs.NoncurrentDays = castInt(v)
	}
	cors, _ := lookup(raw, "cors").(phpstr.OrderedObject)
	bs.Origins = listValues(lookup(cors, "origins"))
	if m := lookup(cors, "methods"); m != nil {
		bs.Methods = listValues(m)
	} else {
		bs.Methods = []any{"GET", "HEAD"}
	}
	return bs, nil
}

func (b *BucketSettings) Object() phpstr.OrderedObject {
	return phpstr.OrderedObject{
		{Key: "public_prefixes", Value: b.PublicPrefixes},
		{Key: "expire_rules", Value: b.ExpireRules},
		{Key: "noncurrent_days", Value: b.NoncurrentDays},
		{Key: "cors", Value: phpstr.OrderedObject{{Key: "origins", Value: b.Origins}, {Key: "methods", Value: b.Methods}}},
	}
}

func filterBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case int64:
		return t == 1
	case float64:
		return t == 1
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "1", "true", "on", "yes":
			return true
		}
	}
	return false
}

func (c *StorageCall) PublicAllowed() bool {
	return capability("public") && filterBool(c.s.Product["allow_public_access"])
}

func (c *StorageCall) SettingsForCustomer(ctx context.Context) (phpstr.OrderedObject, error) {
	bs, err := c.BucketSettings(ctx)
	if err != nil {
		return nil, err
	}
	versioning := ""
	if client, err := c.Client(ctx); err == nil {
		props, _ := c.props(ctx)
		if v, err := client.GetBucketVersioning(ctx, prop(props, "bucket_name")); err == nil {
			versioning = v
		}
	}
	return append(bs.Object(), phpstr.KeyValue{Key: "versioning", Value: versioning}, phpstr.KeyValue{Key: "public_allowed", Value: c.PublicAllowed()}), nil
}

func (c *StorageCall) SaveBucketSettings(ctx context.Context, bs *BucketSettings) error {
	if err := c.storeNamed(ctx, "bucket_settings", "Bucket Settings", phpstr.JSONEncode(bs.Object())); err != nil {
		return err
	}
	return c.apply(ctx, c.s.Status == "active")
}

func (c *StorageCall) apply(ctx context.Context, active bool) error {
	props, err := c.props(ctx)
	if err != nil {
		return err
	}
	bucket := prop(props, "bucket_name")
	if !phpTruthyString(bucket) {
		return nil
	}
	bs, err := c.BucketSettings(ctx)
	if err != nil {
		return err
	}
	client, err := c.a.Client(props)
	if err != nil {
		return err
	}
	if err := client.SetBucketLifecycle(ctx, bucket, lifecycleXML(bs)); err != nil {
		return err
	}
	var prefixes []any
	if c.PublicAllowed() && active {
		prefixes = bs.PublicPrefixes
	}
	if len(prefixes) == 0 {
		return client.DeleteBucketPolicy(ctx, bucket)
	}
	resources := make([]any, len(prefixes))
	for i, p := range prefixes {
		resources[i] = "arn:aws:s3:::" + bucket + "/" + text(p) + "*"
	}
	policy := phpstr.OrderedObject{
		{Key: "Version", Value: "2012-10-17"},
		{Key: "Statement", Value: []any{phpstr.OrderedObject{
			{Key: "Sid", Value: "PublicRead"}, {Key: "Effect", Value: "Allow"},
			{Key: "Principal", Value: phpstr.OrderedObject{{Key: "AWS", Value: []any{"*"}}}},
			{Key: "Action", Value: []any{"s3:GetObject"}}, {Key: "Resource", Value: resources},
		}}},
	}
	return client.PutBucketPolicy(ctx, bucket, []byte(strings.ReplaceAll(phpstr.JSONEncode(policy), `\/`, "/")))
}

func lifecycleXML(bs *BucketSettings) string {
	var rules strings.Builder
	rules.WriteString("<Rule><ID>abort-incomplete-mpu</ID><Status>Enabled</Status><Filter><Prefix></Prefix></Filter>" +
		"<AbortIncompleteMultipartUpload><DaysAfterInitiation>7</DaysAfterInitiation></AbortIncompleteMultipartUpload></Rule>")
	for i, raw := range bs.ExpireRules {
		rule, _ := raw.(phpstr.OrderedObject)
		rules.WriteString("<Rule><ID>user-expire-" + strconv.Itoa(i+1) + "</ID><Status>Enabled</Status>" +
			"<Filter><Prefix>" + xmlEscape(text(lookup(rule, "prefix"))) + "</Prefix></Filter>" +
			"<Expiration><Days>" + strconv.FormatInt(castInt(lookup(rule, "days")), 10) + "</Days></Expiration></Rule>")
	}
	if bs.NoncurrentDays != nil && castInt(bs.NoncurrentDays) != 0 {
		rules.WriteString("<Rule><ID>user-noncurrent</ID><Status>Enabled</Status><Filter><Prefix></Prefix></Filter>" +
			"<NoncurrentVersionExpiration><NoncurrentDays>" + strconv.FormatInt(castInt(bs.NoncurrentDays), 10) + "</NoncurrentDays></NoncurrentVersionExpiration></Rule>")
	}
	return `<?xml version="1.0" encoding="UTF-8"?><LifecycleConfiguration>` + rules.String() + "</LifecycleConfiguration>"
}

func StorageCapabilities() phpstr.OrderedObject { return alarikCapabilities }

func StorageCapable(name string) bool { return capability(name) }

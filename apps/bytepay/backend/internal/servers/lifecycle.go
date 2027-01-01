package servers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var (
	ErrNoServer  = errors.New("No server assigned to this product")
	ErrNotPorted = errors.New("server extension is not ported to go")
)

type Service struct {
	ID          int64
	UserID      int64
	ProductID   int64
	ServerID    int64
	Extension   string
	ProductName string
	Status      string
	Quantity    int64
	Email       string
	FirstName   sql.NullString
	LastName    sql.NullString
	Product     map[string]any
	Server      map[string]any
	Properties  map[string]*string
}

type Lifecycle struct {
	db       *sql.DB
	checkout *Checkout
	crypt    Crypt
}

func NewLifecycle(db *sql.DB, checkout *Checkout) *Lifecycle {
	return &Lifecycle{db: db, checkout: checkout}
}

var lifecycleMethods = map[string]map[string]bool{
	bytePanel:       {"createServer": true, "suspendServer": true, "unsuspendServer": true, "terminateServer": true, "upgradeServer": true},
	"Pterodactyl":   {"createServer": true, "suspendServer": true, "unsuspendServer": true, "terminateServer": true, "upgradeServer": true},
	"Virtfusion":    {"createServer": true, "suspendServer": true, "unsuspendServer": true, "terminateServer": true},
	"ObjectStorage": {"createServer": true, "suspendServer": true, "unsuspendServer": true, "terminateServer": true, "upgradeServer": true},
}

func Ported(extension string) bool {
	_, ok := lifecycleMethods[extension]
	return ok
}

func (l *Lifecycle) InGo(s *Service) bool {
	if !Ported(s.Extension) {
		return false
	}
	if s.Extension == objectStorage {
		_, ok := l.alarikFor(s.Server)
		return ok
	}
	return true
}

func Supports(extension, method string) bool {
	return lifecycleMethods[extension][method]
}

func (l *Lifecycle) Load(ctx context.Context, id int64) (*Service, error) {
	s := &Service{ID: id}
	var server sql.NullInt64
	var extension sql.NullString
	err := l.db.QueryRowContext(ctx, `SELECT s.user_id, s.product_id, s.status, s.quantity, p.name, e.id, e.extension, u.email, u.first_name, u.last_name
		FROM services s JOIN products p ON p.id = s.product_id JOIN users u ON u.id = s.user_id
		LEFT JOIN extensions e ON e.id = p.server_id AND e.type = 'server' AND e.deleted_at IS NULL
		WHERE s.id = ?`, id).Scan(&s.UserID, &s.ProductID, &s.Status, &s.Quantity, &s.ProductName, &server, &extension, &s.Email, &s.FirstName, &s.LastName)
	if err != nil {
		return nil, err
	}
	if server.Valid {
		s.ServerID, s.Extension = server.Int64, extension.String
	}
	if s.Product, err = l.checkout.settings.For(ctx, productMorph, s.ProductID); err != nil {
		return nil, err
	}
	if s.ServerID != 0 {
		if s.Server, err = l.checkout.settings.For(ctx, serverMorph, s.ServerID); err != nil {
			return nil, err
		}
	}
	s.Properties, err = l.properties(ctx, id)
	return s, err
}

func (l *Lifecycle) properties(ctx context.Context, id int64) (map[string]*string, error) {
	merged := map[string]*string{}
	rows, err := l.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", `App\Models\Service`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return nil, err
		}
		if value.Valid {
			v := value.String
			merged[key] = &v
		} else {
			merged[key] = nil
		}
	}
	rows.Close()
	rows, err = l.db.QueryContext(ctx, `SELECT o.env_variable, v.env_variable, v.name FROM service_configs sc
		LEFT JOIN config_options o ON o.id = sc.config_option_id LEFT JOIN config_options v ON v.id = sc.config_value_id
		WHERE sc.configurable_type = ? AND sc.configurable_id = ? ORDER BY sc.id`, `App\Models\Service`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, env, name sql.NullString
		if err := rows.Scan(&key, &env, &name); err != nil {
			return nil, err
		}
		value := name
		if env.Valid {
			value = env
		}
		if value.Valid {
			v := value.String
			merged[key.String] = &v
		} else {
			merged[key.String] = nil
		}
	}
	return merged, rows.Err()
}

func (s *Service) Name() string {
	name := s.FirstName.String + " " + s.LastName.String
	if name == "" {
		return s.Email
	}
	return name
}

func (s *Service) settings() map[string]any {
	out := map[string]any{}
	for k, v := range s.Product {
		out[k] = v
	}
	for k, v := range s.Properties {
		if v == nil {
			out[k] = nil
		} else {
			out[k] = *v
		}
	}
	return out
}

func need(settings map[string]any, key string) (any, error) {
	v, ok := settings[key]
	if !ok {
		return nil, errors.New(`Undefined array key "` + key + `"`)
	}
	return v, nil
}

func castInt(v any) int64 {
	switch t := v.(type) {
	case nil:
		return 0
	case bool:
		if t {
			return 1
		}
		return 0
	case int64:
		return t
	case float64:
		return int64(t)
	case string:
		s := strings.TrimLeft(t, " \t\n\r\v\f")
		end := 0
		if end < len(s) && (s[end] == '+' || s[end] == '-') {
			end++
		}
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		if end < len(s) && (s[end] == '.' || s[end] == 'e' || s[end] == 'E') {
			f, err := strconv.ParseFloat(leadingFloat(s), 64)
			if err == nil {
				return int64(f)
			}
		}
		n, _ := strconv.ParseInt(s[:end], 10, 64)
		return n
	}
	return phpInt(v)
}

func leadingFloat(s string) string {
	end := 0
	if end < len(s) && (s[end] == '+' || s[end] == '-') {
		end++
	}
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.') {
		end++
	}
	if end < len(s) && (s[end] == 'e' || s[end] == 'E') {
		j := end + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		k := j
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		if k > j {
			end = k
		}
	}
	return s[:end]
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case int64:
		return t != 0
	case float64:
		return t != 0
	case string:
		return t != "" && t != "0"
	case []any:
		return len(t) > 0
	case phpstr.OrderedObject:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	return true
}

func orDefault(settings map[string]any, key string, fallback any) any {
	if v, ok := settings[key]; ok && v != nil {
		return v
	}
	return fallback
}

const randomAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randomString(n int) string {
	out := make([]byte, n)
	for i := range out {
		v, _ := rand.Int(rand.Reader, big.NewInt(int64(len(randomAlphabet))))
		out[i] = randomAlphabet[v.Int64()]
	}
	return string(out)
}

func transliterate(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

type Recorder interface {
	Audit(ctx context.Context, r *http.Request, tx *sql.Tx, entry audit.Entry) error
	Fire(ctx context.Context, r *http.Request, events ...bridge.Event)
	Now() time.Time
}

var actionNames = map[string]string{"createServer": "create_server", "suspendServer": "suspend_server", "unsuspendServer": "unsuspend_server", "terminateServer": "terminate_server", "upgradeServer": "upgrade_server"}

func (l *Lifecycle) Run(ctx context.Context, r *http.Request, rec Recorder, s *Service, method string) (map[string]any, error) {
	if s.ServerID == 0 {
		return nil, ErrNoServer
	}
	if !l.InGo(s) {
		return nil, ErrNotPorted
	}
	if !Supports(s.Extension, method) {
		return nil, errors.New("Server does not support the action: " + method)
	}
	var storage *StorageCall
	if s.Extension == objectStorage {
		var err error
		if storage, err = l.Storage(r, rec, s); err != nil {
			return nil, err
		}
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if err := rec.Audit(ctx, r, tx, audit.Entry{Event: "extension_action", AuditableType: `App\Models\Service`, AuditableID: s.ID,
		New: phpstr.OrderedObject{{Key: "action", Value: actionNames[method]}}}); err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if storage != nil {
		switch method {
		case "createServer", "upgradeServer":
			data, err := storage.Create(ctx)
			if method == "upgradeServer" {
				data = nil
			}
			return data, err
		case "suspendServer":
			return nil, storage.Suspend(ctx)
		case "unsuspendServer":
			return nil, storage.Unsuspend(ctx)
		default:
			return nil, storage.Terminate(ctx)
		}
	}
	switch s.Extension + ":" + method {
	case bytePanel + ":createServer":
		return l.checkout.bytepanelCreate(ctx, s, func(key, name string, value any) error {
			return l.storeProperty(ctx, r, rec, s.ID, key, name, value)
		})
	case "Pterodactyl:createServer":
		return l.checkout.pterodactylCreate(ctx, s)
	case "Pterodactyl:upgradeServer":
		return nil, l.checkout.pterodactylUpgrade(ctx, s)
	case "Virtfusion:createServer":
		return l.checkout.virtfusionCreate(ctx, s, func(key, name string, value any) error {
			return l.storeProperty(ctx, r, rec, s.ID, key, name, value)
		})
	}
	action := strings.TrimSuffix(method, "Server")
	if s.Extension == bytePanel {
		return nil, l.checkout.bytepanelLifecycle(ctx, s, action)
	}
	if s.Extension == "Pterodactyl" {
		return nil, l.checkout.pterodactylAction(ctx, s, action)
	}
	return nil, l.checkout.virtfusionLifecycle(ctx, s, action)
}

func (l *Lifecycle) storeProperty(ctx context.Context, r *http.Request, rec Recorder, serviceID int64, key, name string, raw any) error {
	value := text(raw)
	const propertyMorph = `App\Models\Property`
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := rec.Now()
	var id int64
	var oldName, oldValue, updated sql.NullString
	err = tx.QueryRowContext(ctx, "SELECT id, name, value, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM properties WHERE model_type = ? AND model_id = ? AND `key` = ? ORDER BY id LIMIT 1 FOR UPDATE",
		`App\Models\Service`, serviceID, key).Scan(&id, &oldName, &oldValue, &updated)
	var event bridge.Event
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, err := tx.ExecContext(ctx, "INSERT INTO properties (`key`, name, value, model_id, model_type, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)", key, name, value, serviceID, `App\Models\Service`, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := rec.Audit(ctx, r, tx, audit.Entry{Event: "created", AuditableType: propertyMorph, AuditableID: id, New: phpstr.OrderedObject{
			{Key: "key", Value: key}, {Key: "name", Value: name}, {Key: "value", Value: raw}, {Key: "model_id", Value: serviceID}, {Key: "model_type", Value: `App\Models\Service`}, {Key: "id", Value: id},
		}}); err != nil {
			return err
		}
		event = bridge.Event{Model: propertyMorph, ID: id, Event: "created"}
	case err != nil:
		return err
	default:
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		previous := map[string]any{}
		if !oldName.Valid || oldName.String != name {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "name", Value: nullValue(oldName)})
			newValues = append(newValues, phpstr.KeyValue{Key: "name", Value: name})
			previous["name"] = nullValue(oldName)
		}
		if !oldValue.Valid || oldValue.String != value {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "value", Value: nullValue(oldValue)})
			newValues = append(newValues, phpstr.KeyValue{Key: "value", Value: value})
			previous["value"] = nullValue(oldValue)
		}
		if len(oldValues) == 0 {
			return tx.Commit()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE properties SET name = ?, value = ?, updated_at = ? WHERE id = ?`, name, value, now, id); err != nil {
			return err
		}
		if err := rec.Audit(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: propertyMorph, AuditableID: id, Old: oldValues, New: newValues}); err != nil {
			return err
		}
		if updated.Valid {
			previous["updated_at"] = updated.String
		}
		event = bridge.Event{Model: propertyMorph, ID: id, Event: "updated", Old: previous}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	rec.Fire(ctx, r, event)
	return nil
}

func nullValue(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func (l *Lifecycle) ServerInGo(ctx context.Context, serverID int64) (bool, error) {
	var extension string
	if err := l.db.QueryRowContext(ctx, "SELECT extension FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL", serverID).Scan(&extension); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		return false, err
	}
	if !Ported(extension) {
		return false, nil
	}
	if extension == objectStorage {
		settings, err := l.checkout.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return false, err
		}
		_, ok := l.alarikFor(settings)
		return ok, nil
	}
	return true, nil
}

package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
)

type Store struct {
	db  *sql.DB
	enc *laravel.Encrypter
	log *slog.Logger
	ttl time.Duration

	mu       sync.RWMutex
	values   map[string]any
	loadedAt time.Time
}

func New(db *sql.DB, enc *laravel.Encrypter, log *slog.Logger) *Store {
	return &Store{db: db, enc: enc, log: log, ttl: time.Minute}
}

func (s *Store) WithTTL(ttl time.Duration) *Store {
	s.ttl = ttl
	return s
}

func (s *Store) Load(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT `+"`key`"+`, value, type, encrypted FROM settings WHERE settingable_type IS NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()

	values := map[string]any{}
	for rows.Next() {
		var key, kind string
		var value sql.NullString
		var encrypted bool
		if err := rows.Scan(&key, &value, &kind, &encrypted); err != nil {
			return err
		}
		values[key] = s.decode(key, value, kind, encrypted)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	s.values, s.loadedAt = values, time.Now()
	s.mu.Unlock()
	return nil
}

func (s *Store) Get(ctx context.Context, key string) (any, bool) {
	s.mu.RLock()
	stale := s.values == nil || time.Since(s.loadedAt) > s.ttl
	s.mu.RUnlock()
	if stale {
		if err := s.Load(ctx); err != nil {
			s.log.Error("settings reload failed", "error", err)
		}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.values[key]
	return value, ok
}

func (s *Store) String(ctx context.Context, key, fallback string) string {
	value, ok := s.Get(ctx, key)
	if !ok || value == nil {
		return fallback
	}
	switch v := value.(type) {
	case string:
		return v
	case bool:
		if v {
			return "1"
		}
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func (s *Store) Strings(ctx context.Context, key string) []string {
	value, ok := s.Get(ctx, key)
	if !ok || value == nil {
		return nil
	}
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	}
	return nil
}

func (s *Store) Bool(ctx context.Context, key string, fallback bool) bool {
	value, ok := s.Get(ctx, key)
	if !ok || value == nil {
		return fallback
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v != "" && v != "0"
	case int64:
		return v != 0
	case float64:
		return v != 0
	}
	return true
}

func (s *Store) decode(key string, value sql.NullString, kind string, encrypted bool) any {
	if !value.Valid {
		return nil
	}
	raw := value.String
	if encrypted && raw != "" {
		plain, err := s.enc.DecryptString(raw)
		if err != nil {
			s.log.Warn("setting could not be decrypted", "key", key, "error", err)
			return nil
		}
		raw = plain
	}

	switch kind {
	case "boolean":
		return raw != "" && raw != "0"
	case "integer":
		n, _ := strconv.ParseInt(raw, 10, 64)
		return n
	case "float":
		f, _ := strconv.ParseFloat(raw, 64)
		return f
	case "array":
		var decoded any
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			return nil
		}
		return decoded
	default:
		return raw
	}
}

const extensionMorph = `App\Models\Extension`

func (s *Store) ExtensionEnabled(ctx context.Context, extension string) (bool, error) {
	var enabled bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM extensions WHERE type NOT IN ('gateway', 'server') AND extension = ? AND enabled = 1 AND deleted_at IS NULL)`, extension,
	).Scan(&enabled)
	return enabled, err
}

func (s *Store) ExtensionSettings(ctx context.Context, extension string) (map[string]any, error) {
	values := map[string]any{}
	var id int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM extensions WHERE extension = ? AND type NOT IN ('gateway', 'server') AND deleted_at IS NULL ORDER BY id LIMIT 1`, extension,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}

	return s.For(ctx, extensionMorph, id)
}

func (s *Store) For(ctx context.Context, morph string, id int64) (map[string]any, error) {
	values := map[string]any{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+"`key`"+`, value, type, encrypted FROM settings WHERE settingable_type = ? AND settingable_id = ? ORDER BY id`, morph, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, kind string
		var value sql.NullString
		var encrypted bool
		if err := rows.Scan(&key, &value, &kind, &encrypted); err != nil {
			return nil, err
		}
		values[key] = s.decode(key, value, kind, encrypted)
	}
	return values, rows.Err()
}

func Truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case int64:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != "" && v != "0"
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}

func PHPString(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case bool:
		if v {
			return "1", true
		}
		return "", true
	case int64:
		return strconv.FormatInt(v, 10), true
	case float64:
		return strconv.FormatFloat(v, 'G', 14, 64), true
	}
	return "Array", true
}

func (s *Store) DiscordLinkAvailable(ctx context.Context) (bool, error) {
	enabled, err := s.ExtensionEnabled(ctx, "Discord")
	if err != nil || !enabled {
		return false, err
	}
	cfg, err := s.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return false, err
	}
	filled := func(key string) bool {
		value, ok := PHPString(cfg[key])
		return ok && value != "" && value != "0"
	}
	return filled("application_id") && filled("client_secret"), nil
}

func (s *Store) FirstValue(ctx context.Context, key string) (any, error) {
	var value sql.NullString
	var kind string
	var encrypted bool
	err := s.db.QueryRowContext(ctx, "SELECT value, type, encrypted FROM settings WHERE `key` = ? ORDER BY id LIMIT 1", key).Scan(&value, &kind, &encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.decode(key, value, kind, encrypted), nil
}

func (s *Store) Encrypt(plain string) (string, error) {
	return s.enc.EncryptString(plain)
}

func (s *Store) Decrypt(cipher string) (string, error) {
	return s.enc.DecryptString(cipher)
}

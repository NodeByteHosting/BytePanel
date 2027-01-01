package cache

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var numeric = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

type entry struct {
	value   string
	expires time.Time
}

type Cache struct {
	rdb    *redis.Client
	prefix string
	mu     sync.Mutex
	mem    map[string]entry
}

func New(cfg config.Cache) (*Cache, error) {
	c := &Cache{prefix: cfg.Prefix, mem: map[string]entry{}}
	if !cfg.Redis {
		return c, nil
	}
	var opts *redis.Options
	if cfg.URL != "" {
		parsed, err := redis.ParseURL(cfg.URL)
		if err != nil {
			return nil, err
		}
		opts = parsed
		opts.DB = cfg.Database
	} else {
		opts = &redis.Options{Addr: net.JoinHostPort(cfg.Host, cfg.Port), Username: cfg.Username, Password: cfg.Password, DB: cfg.Database}
	}
	c.rdb = redis.NewClient(opts)
	c.prefix = cfg.RedisPrefix + cfg.Prefix
	return c, nil
}

func (c *Cache) Shared() bool {
	return c != nil && c.rdb != nil
}

func (c *Cache) Ping(ctx context.Context) error {
	if c.rdb == nil {
		return nil
	}
	return c.rdb.Ping(ctx).Err()
}

func encode(value any) (string, error) {
	switch v := value.(type) {
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		if !math.IsInf(v, 0) && !math.IsNaN(v) {
			return phpstr.JSONEncode(v), nil
		}
	case json.Number:
		return v.String(), nil
	case string:
		if numeric.MatchString(v) {
			return v, nil
		}
	}
	return phpstr.Serialize(value)
}

func decode(raw string) (any, error) {
	if numeric.MatchString(raw) {
		return raw, nil
	}
	return phpstr.Unserialize(raw)
}

func seconds(ttl time.Duration) time.Duration {
	s := int64(ttl / time.Second)
	if s < 1 {
		s = 1
	}
	return time.Duration(s) * time.Second
}

func (c *Cache) Get(ctx context.Context, key string) (any, bool, error) {
	var raw string
	if c.rdb != nil {
		value, err := c.rdb.Get(ctx, c.prefix+key).Result()
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		raw = value
	} else {
		c.mu.Lock()
		e, ok := c.mem[key]
		if ok && !e.expires.IsZero() && time.Now().After(e.expires) {
			delete(c.mem, key)
			ok = false
		}
		c.mu.Unlock()
		if !ok {
			return nil, false, nil
		}
		raw = e.value
	}
	value, err := decode(raw)
	if err != nil {
		return nil, false, err
	}
	return value, value != nil, nil
}

func (c *Cache) Has(ctx context.Context, key string) (bool, error) {
	_, ok, err := c.Get(ctx, key)
	return ok, err
}

func (c *Cache) Put(ctx context.Context, key string, value any, ttl time.Duration) error {
	if ttl <= 0 {
		return c.Forget(ctx, key)
	}
	raw, err := encode(value)
	if err != nil {
		return err
	}
	if c.rdb != nil {
		return c.rdb.Set(ctx, c.prefix+key, raw, seconds(ttl)).Err()
	}
	c.mu.Lock()
	c.mem[key] = entry{value: raw, expires: time.Now().Add(seconds(ttl))}
	c.mu.Unlock()
	return nil
}

func (c *Cache) Add(ctx context.Context, key string, value any, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, nil
	}
	raw, err := encode(value)
	if err != nil {
		return false, err
	}
	if c.rdb != nil {
		return c.rdb.SetNX(ctx, c.prefix+key, raw, seconds(ttl)).Result()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.mem[key]; ok && (e.expires.IsZero() || time.Now().Before(e.expires)) {
		return false, nil
	}
	c.mem[key] = entry{value: raw, expires: time.Now().Add(seconds(ttl))}
	return true, nil
}

func (c *Cache) Forget(ctx context.Context, key string) error {
	if c.rdb != nil {
		return c.rdb.Del(ctx, c.prefix+key).Err()
	}
	c.mu.Lock()
	delete(c.mem, key)
	c.mu.Unlock()
	return nil
}

func (c *Cache) Pull(ctx context.Context, key string) (any, bool, error) {
	value, ok, err := c.Get(ctx, key)
	if err != nil || !ok {
		return value, ok, err
	}
	return value, ok, c.Forget(ctx, key)
}

func (c *Cache) Forever(ctx context.Context, key string, value any) error {
	raw, err := encode(value)
	if err != nil {
		return err
	}
	if c.rdb != nil {
		return c.rdb.Set(ctx, c.prefix+key, raw, 0).Err()
	}
	c.mu.Lock()
	c.mem[key] = entry{value: raw}
	c.mu.Unlock()
	return nil
}

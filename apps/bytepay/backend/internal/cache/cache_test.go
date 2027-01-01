package cache

import (
	"context"
	"testing"
	"time"

	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

func TestMemoryCacheMatchesLaravelEncoding(t *testing.T) {
	ctx := context.Background()
	c, err := New(config.Cache{Prefix: "laravel_cache_"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, "user", int64(5), time.Minute); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := c.Get(ctx, "user"); !ok || v != "5" {
		t.Errorf("numeric values come back as strings, got %#v", v)
	}
	pending := phpstr.OrderedObject{{Key: "user_id", Value: int64(7)}, {Key: "remember", Value: true}}
	if err := c.Put(ctx, "panel-2fa:x", pending, time.Minute); err != nil {
		t.Fatal(err)
	}
	if raw := c.mem["panel-2fa:x"].value; raw != `a:2:{s:7:"user_id";i:7;s:8:"remember";b:1;}` {
		t.Errorf("serialized form: %s", raw)
	}
	if added, _ := c.Add(ctx, "once", true, time.Minute); !added {
		t.Error("first add should succeed")
	}
	if added, _ := c.Add(ctx, "once", true, time.Minute); added {
		t.Error("second add should fail")
	}
	if v, ok, _ := c.Pull(ctx, "panel-2fa:x"); !ok || v == nil {
		t.Error("pull should return the value")
	}
	if ok, _ := c.Has(ctx, "panel-2fa:x"); ok {
		t.Error("pull should remove the value")
	}
}

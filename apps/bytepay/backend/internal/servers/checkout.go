package servers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/settings"
)

const (
	serverMorph  = `App\Models\Server`
	productMorph = `App\Models\Product`
)

type Option struct {
	Value string
	Raw   any
	Label any
}

type Field struct {
	Name        string
	Label       any
	Type        string
	Description any
	Required    bool
	Live        bool
	Options     []Option
	HasOptions  bool
	Hints       map[string]any
	Disabled    []string
	Default     any
	Domain      bool
	Pattern     *regexp.Regexp
}

type Checkout struct {
	settings *settings.Store
	http     *http.Client
	log      *slog.Logger
}

func NewCheckout(store *settings.Store, log *slog.Logger) *Checkout {
	return &Checkout{settings: store, http: &http.Client{Timeout: 15 * time.Second}, log: log}
}

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9\-]{1,61}[a-z0-9]$`)

func domainField() Field {
	return Field{Name: "domain", Label: "Domain", Type: "text", Required: true, Domain: true}
}

func (c *Checkout) Fields(ctx context.Context, extension string, serverID, productID int64, values map[string]any) ([]Field, bool, error) {
	switch extension {
	case "":
		return nil, true, nil
	case bytePanel:
		server, err := c.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return nil, false, err
		}
		product, err := c.settings.For(ctx, productMorph, productID)
		if err != nil {
			return nil, false, err
		}
		fields, err := c.bytepanelFields(ctx, server, product)
		if err != nil {
			return nil, false, err
		}
		return fields, true, nil
	case "HetznerRobot", "Virtfusion":
		return nil, true, nil
	case "ObjectStorage":
		product, err := c.settings.For(ctx, productMorph, productID)
		if err != nil {
			return nil, false, err
		}
		description := "Lowercase letters, numbers and hyphens (3–63 characters). Must be unique."
		if prefix := strings.TrimRight(text(product["bucket_prefix"]), "-"); prefix != "" && prefix != "0" {
			description = "Your bucket will be named " + prefix + "-<your-name>. Lowercase letters, numbers and hyphens (3–63 characters)."
		}
		return []Field{{Name: "bucket_name", Label: "Bucket name", Type: "text", Description: description, Required: true, Pattern: bucketName}}, true, nil
	case "CPanel", "DirectAdmin", "Enhance":
		return []Field{domainField()}, true, nil
	case "Pterodactyl":
		server, err := c.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return nil, false, err
		}
		product, err := c.settings.For(ctx, productMorph, productID)
		if err != nil {
			return nil, false, err
		}
		fields, err := c.pterodactyl(ctx, server, product, values)
		if err != nil {
			c.log.Warn("pterodactyl checkout config failed", "product", productID, "error", err)
			return nil, true, nil
		}
		return fields, true, nil
	}
	return nil, false, nil
}

func text(v any) string {
	s, _ := settings.PHPString(v)
	return s
}

func phpInt(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case json.Number:
		f, _ := t.Float64()
		return int64(f)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return int64(f)
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

func filledValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return t != "" && t != "0"
	case float64:
		return t != 0
	case bool:
		return t
	}
	return true
}

func (c *Checkout) request(ctx context.Context, server map[string]any, path string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(text(server["host"]), "/")+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+text(server["api_key"]))
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("Pterodactyl HTTP %d on %s", resp.StatusCode, strings.SplitN(path, "?", 2)[0])
	}
	var out map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(&out); err != nil {
		return map[string]any{}, nil
	}
	return out, nil
}

func dataList(payload map[string]any) []map[string]any {
	list, _ := payload["data"].([]any)
	var out []map[string]any
	for _, item := range list {
		obj, _ := item.(map[string]any)
		attrs, _ := obj["attributes"].(map[string]any)
		if attrs != nil {
			out = append(out, attrs)
		}
	}
	return out
}

func idString(v any) string {
	switch t := v.(type) {
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case string:
		return t
	}
	return fmt.Sprint(v)
}

func sizeLabel(mb float64, unit string) string {
	if mb >= 1024 {
		return strconv.FormatFloat(math.Round(mb/1024*10)/10, 'f', -1, 64) + "GB " + unit
	}
	return strconv.FormatFloat(mb, 'f', -1, 64) + "MB " + unit
}

func number(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

func (c *Checkout) pterodactyl(ctx context.Context, server, product map[string]any, values map[string]any) ([]Field, error) {
	canNest := settings.Truthy(product["customer_can_select_nest"])
	canEgg := settings.Truthy(product["customer_can_select_egg"])
	if !canNest && !canEgg {
		return nil, nil
	}
	var fields []Field
	if canNest {
		nests, err := c.request(ctx, server, "/api/application/nests")
		if err != nil {
			return nil, err
		}
		field := Field{Name: "nest_id", Label: labelOr(product["nest_label"], "Game Type"), Type: "select", Required: true, Live: true, HasOptions: true}
		for _, nest := range dataList(nests) {
			field.Options = append(field.Options, Option{Value: idString(nest["id"]), Raw: rawID(nest["id"]), Label: nest["name"]})
		}
		fields = append(fields, field)
	}
	if canEgg {
		var nestID any = values["nest_id"]
		if nestID == nil && !canNest {
			nestID = product["nest_id"]
		}
		if filledValue(nestID) {
			eggs, err := c.request(ctx, server, "/api/application/nests/"+text(nestID)+"/eggs")
			if err != nil {
				return nil, err
			}
			requirements := map[string]any{}
			raw := text(product["egg_requirements"])
			if raw == "" {
				raw = "{}"
			}
			_ = json.Unmarshal([]byte(raw), &requirements)
			memory, disk, cpu := phpInt(product["memory"]), phpInt(product["disk"]), phpInt(product["cpu"])
			field := Field{Name: "egg_id", Label: labelOr(product["egg_label"], "Game"), Type: "select", Required: true, HasOptions: true, Hints: map[string]any{}, Disabled: []string{}}
			for _, egg := range dataList(eggs) {
				id := idString(egg["id"])
				field.Options = append(field.Options, Option{Value: id, Raw: rawID(egg["id"]), Label: egg["name"]})
				req, _ := requirements[id].(map[string]any)
				if req == nil {
					continue
				}
				var hints []string
				unsupported := false
				if m := number(req["memory"]); filledValue(req["memory"]) {
					hints = append(hints, sizeLabel(m, "RAM")+" min.")
					if memory != 0 && memory < phpInt(req["memory"]) {
						unsupported = true
					}
				}
				if d := number(req["disk"]); filledValue(req["disk"]) {
					hints = append(hints, sizeLabel(d, "disk")+" min.")
					if disk != 0 && disk < phpInt(req["disk"]) {
						unsupported = true
					}
				}
				if filledValue(req["cpu"]) {
					hints = append(hints, strconv.FormatFloat(number(req["cpu"]), 'f', -1, 64)+"% CPU min.")
					if cpu != 0 && cpu < phpInt(req["cpu"]) {
						unsupported = true
					}
				}
				if len(hints) > 0 {
					field.Hints[id] = "Requires: " + strings.Join(hints, ", ")
				}
				if unsupported {
					field.Disabled = append(field.Disabled, id)
				}
			}
			fields = append(fields, field)
		}
	}
	return fields, nil
}

func rawID(v any) any {
	if f, ok := v.(float64); ok && f == math.Trunc(f) {
		return int64(f)
	}
	return v
}

func labelOr(v any, fallback string) string {
	if s := strings.TrimSpace(text(v)); s != "" {
		return s
	}
	return fallback
}

func ValidDomain(value string) bool {
	if strings.HasPrefix(value, "://") || len(value) == 0 || len(value) > 255 {
		return false
	}
	name := strings.TrimSuffix(value, ".")
	last := strings.LastIndex(name, ".")
	if last <= 0 {
		return false
	}
	tld := name[last+1:]
	if tld == "" || strings.Trim(tld, "0123456789") == "" {
		return false
	}
	for _, r := range strings.ToLower(tld) {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	prefix := name[:last+1]
	reach := make([]int, len(prefix)+1)
	for i := range reach {
		reach[i] = -1
	}
	reach[0] = 0
	for end := 1; end <= len(prefix); end++ {
		if prefix[end-1] != '.' {
			continue
		}
		for start := end - 1; start >= 0 && end-start <= 63; start-- {
			if reach[start] >= 0 && end-start >= 1 && (reach[end] < 0 || reach[start]+1 < reach[end]) {
				reach[end] = reach[start] + 1
			}
		}
	}
	return reach[len(prefix)] > 0 && reach[len(prefix)] <= 127
}

package servers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/settings"
)

const bytePanel = "BytePanel"

var bytepanelEnvName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

type bytepanel struct {
	host, key string
	http      *http.Client
}

func (c *Checkout) bytepanelClient(server map[string]any) *bytepanel {
	return &bytepanel{
		host: strings.TrimSuffix(strings.TrimRight(text(server["host"]), "/"), "/api/application"),
		key:  text(server["apikey"]),
		http: &http.Client{Timeout: 60 * time.Second},
	}
}

func (b *bytepanel) request(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.host+"/api/application"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.key)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if message, ok := out["error"].(string); ok && message != "" {
			return nil, fmt.Errorf("BytePanel: %s (HTTP %d)", message, resp.StatusCode)
		}
		return nil, fmt.Errorf("BytePanel request failed (HTTP %d)", resp.StatusCode)
	}
	return out, nil
}

func (b *bytepanel) serverPath(s *Service) string {
	return "/servers/" + url.PathEscape(strconv.FormatInt(s.ID, 10))
}

func bytepanelEnvironment(properties map[string]*string) map[string]string {
	environment := map[string]string{}
	for key, value := range properties {
		if value != nil && bytepanelEnvName.MatchString(key) {
			environment[key] = *value
		}
	}
	return environment
}

func (s *Service) displayName() string {
	name := strings.TrimSpace(s.FirstName.String + " " + s.LastName.String)
	if name == "" {
		return s.Email
	}
	return name
}

func bytepanelChoice(values map[string]any, chosen, fixed string) string {
	if value := text(values[chosen]); value != "" {
		return value
	}
	return text(values[fixed])
}

func (c *Checkout) bytepanelCreate(ctx context.Context, s *Service, store func(key, name string, value any) error) (map[string]any, error) {
	plan, err := need(s.Product, "plan")
	if err != nil {
		return nil, err
	}
	values := s.settings()
	egg := bytepanelChoice(values, "egg_id", "egg")
	if egg == "" {
		return nil, errors.New("No game was selected for this service")
	}
	payload := map[string]any{
		"eggId":       egg,
		"environment": bytepanelEnvironment(s.Properties),
		"externalId":  strconv.FormatInt(s.ID, 10),
		"planId":      text(plan),
		"user":        map[string]any{"email": s.Email, "name": s.displayName()},
	}
	if location := bytepanelChoice(values, "location_id", "location"); location != "" {
		payload["locationId"] = location
	}
	out, err := c.bytepanelClient(s.Server).request(ctx, http.MethodPost, "/servers", payload)
	if err != nil {
		return nil, err
	}
	server, _ := out["server"].(map[string]any)
	id, _ := server["id"].(string)
	if id == "" {
		return nil, errors.New("BytePanel did not return a server")
	}
	if err := store("server_id", "BytePanel Server ID", id); err != nil {
		return nil, err
	}
	return server, nil
}

func (c *Checkout) bytepanelLifecycle(ctx context.Context, s *Service, action string) error {
	client := c.bytepanelClient(s.Server)
	path := client.serverPath(s)
	var err error
	switch action {
	case "suspend":
		_, err = client.request(ctx, http.MethodPost, path+"/suspend", map[string]any{})
	case "unsuspend":
		_, err = client.request(ctx, http.MethodDelete, path+"/suspend", nil)
	case "terminate":
		_, err = client.request(ctx, http.MethodDelete, path, nil)
	case "upgrade":
		var plan any
		if plan, err = need(s.Product, "plan"); err == nil {
			_, err = client.request(ctx, http.MethodPatch, path, map[string]any{"planId": text(plan)})
		}
	default:
		err = errors.New("Server does not support the action: " + action)
	}
	return err
}

func (b *bytepanel) loginLink(ctx context.Context, serviceID int64) (string, error) {
	out, err := b.request(ctx, http.MethodPost, "/servers/"+strconv.FormatInt(serviceID, 10)+"/login", map[string]any{})
	if err != nil {
		return "", err
	}
	link, _ := out["url"].(string)
	if link == "" {
		return "", errors.New("BytePanel did not return a login link")
	}
	return link, nil
}

func catalogItems(catalog map[string]any, key string) []map[string]any {
	raw, _ := catalog[key].([]any)
	items := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		if item, ok := entry.(map[string]any); ok {
			items = append(items, item)
		}
	}
	return items
}

func (c *Checkout) bytepanelFields(ctx context.Context, server, product map[string]any) ([]Field, error) {
	canGame := settings.Truthy(product["customer_can_select_egg"])
	canLocation := settings.Truthy(product["customer_can_select_location"])
	if !canGame && !canLocation {
		return nil, nil
	}
	catalog, err := c.bytepanelClient(server).request(ctx, http.MethodGet, "/catalog", nil)
	if err != nil {
		return nil, err
	}
	var plan map[string]any
	for _, item := range catalogItems(catalog, "plans") {
		if text(item["id"]) == text(product["plan"]) {
			plan = item
		}
	}
	var fields []Field
	if canGame {
		field := Field{Name: "egg_id", Label: "Game", Type: "select", Required: true, HasOptions: true, Hints: map[string]any{}, Disabled: []string{}}
		for _, egg := range catalogItems(catalog, "eggs") {
			id := text(egg["id"])
			field.Options = append(field.Options, Option{Value: id, Raw: id, Label: egg["name"]})
			var hints []string
			if memory := number(egg["minMemory"]); memory > 0 {
				hints = append(hints, sizeLabel(memory, "RAM")+" min.")
			}
			if disk := number(egg["minDisk"]); disk > 0 {
				hints = append(hints, sizeLabel(disk, "disk")+" min.")
			}
			if len(hints) > 0 {
				field.Hints[id] = "Requires: " + strings.Join(hints, ", ")
			}
			if plan != nil && (number(plan["memory"]) < number(egg["minMemory"]) ||
				number(plan["disk"]) < number(egg["minDisk"]) ||
				number(plan["allocationLimit"]) < number(egg["ports"])) {
				field.Disabled = append(field.Disabled, id)
			}
		}
		fields = append(fields, field)
	}
	if canLocation && (plan == nil || text(plan["locationId"]) == "") {
		field := Field{Name: "location_id", Label: "Location", Type: "select", Required: true, HasOptions: true}
		for _, location := range catalogItems(catalog, "locations") {
			id := text(location["id"])
			field.Options = append(field.Options, Option{Value: id, Raw: id, Label: location["long"]})
		}
		fields = append(fields, field)
	}
	return fields, nil
}

func (b *bytepanel) productConfig(ctx context.Context) ([]map[string]any, error) {
	catalog, err := b.request(ctx, http.MethodGet, "/catalog", nil)
	if err != nil {
		return nil, err
	}
	list := func(key, label string) *optionList {
		out := &optionList{}
		items, _ := catalog[key].([]any)
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			id, _ := item["id"].(string)
			if id != "" {
				out.set(id, item[label])
			}
		}
		return out
	}
	return []map[string]any{
		{"name": "plan", "type": "select", "label": "Plan", "required": true, "options": list("plans", "name").definition()},
		{"name": "egg", "type": "select", "label": "Game", "description": "The game this product installs. Leave empty if customers choose at checkout.", "options": list("eggs", "name").definition()},
		{"name": "customer_can_select_egg", "type": "checkbox", "label": "Let customers choose the game", "description": "Shows a game picker at checkout. Games that need more than this plan offers are blocked."},
		{"name": "location", "type": "select", "label": "Location", "description": "Leave empty to use any location the plan allows.", "options": list("locations", "long").definition()},
		{"name": "customer_can_select_location", "type": "checkbox", "label": "Let customers choose the location", "description": "Shows a location picker at checkout, unless the plan is tied to one location."},
	}, nil
}

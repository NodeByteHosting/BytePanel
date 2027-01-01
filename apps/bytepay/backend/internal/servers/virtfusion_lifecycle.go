package servers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var virtfusionAllowed = map[string]bool{"ipv4": true, "packageId": true, "hypervisorId": true, "storage": true, "memory": true, "traffic": true,
	"networkSpeedInbound": true, "networkSpeedOutbound": true, "cpuCores": true, "networkProfile": true, "storageProfile": true}

func (v *virtfusion) user(ctx context.Context, s *Service) (string, error) {
	uid := strconv.FormatInt(s.UserID, 10)
	if out, err := v.request(ctx, http.MethodGet, "/users/"+uid+"/byExtRelation", nil); err == nil {
		return vstr(vget(out, "data", "id")), nil
	}
	created, createErr := v.request(ctx, http.MethodPost, "/users", map[string]any{"email": s.Email, "name": s.Name(), "extRelationId": s.UserID})
	if createErr == nil {
		return vstr(vget(created, "data", "id")), nil
	}
	message := createErr.Error()
	if strings.Contains(message, "HTTP 409") || strings.Contains(message, "already exists") {
		var id any
		if out, err := v.request(ctx, http.MethodGet, "/users/"+url.QueryEscape(s.Email)+"/byEmail", nil); err == nil {
			id = vget(out, "data", "id")
		}
		if !vtruthy(id) {
			if out, err := v.request(ctx, http.MethodGet, "/users", map[string]any{"email": s.Email}); err == nil {
				for _, kv := range ventries(vget(out, "data")) {
					email := vget(kv.Value, "email")
					if email == nil {
						email = vget(kv.Value, "emailAddress")
					}
					if vstr(email) == s.Email {
						id = vget(kv.Value, "id")
						break
					}
				}
			}
		}
		if vtruthy(id) {
			_, _ = v.request(ctx, http.MethodPatch, "/users/"+vstr(id), map[string]any{"extRelationId": s.UserID})
			return vstr(id), nil
		}
	}
	return "", errors.New("Failed to create VirtFusion user: " + message)
}

func (c *Checkout) virtfusionCreate(ctx context.Context, s *Service, store func(key, name string, value any) error) (map[string]any, error) {
	if v, ok := s.Properties["server_id"]; ok && v != nil {
		return nil, errors.New("Server already exists")
	}
	settings := s.settings()
	v := c.virtfusionClient(s.Server)
	pkg, err := need(s.Product, "package")
	if err != nil {
		return nil, err
	}
	user, err := v.user(ctx, s)
	if err != nil {
		return nil, err
	}
	hypervisor, err := need(s.Product, "hypervisor")
	if err != nil {
		return nil, err
	}
	ipv4, err := need(s.Product, "ipv4")
	if err != nil {
		return nil, err
	}
	data := map[string]any{"packageId": pkg, "userId": user, "hypervisorId": hypervisor, "ipv4": ipv4}
	for key, value := range settings {
		if virtfusionAllowed[key] {
			data[key] = value
		}
	}
	out, err := v.request(ctx, http.MethodPost, "/servers", data)
	if err != nil {
		return nil, err
	}
	server := vget(out, "data")
	id := vget(server, "id")
	if id == nil {
		return nil, errors.New(`Trying to access array offset on value of type null`)
	}
	if err := store("server_id", "VirtFusion Server ID", vint(id)); err != nil {
		return nil, err
	}
	result := map[string]any{}
	for _, kv := range ventries(server) {
		result[kv.Key] = plain(kv.Value)
	}
	return result, nil
}

func plain(v any) any {
	switch t := v.(type) {
	case phpstr.OrderedObject:
		out := map[string]any{}
		for _, kv := range t {
			out[kv.Key] = plain(kv.Value)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = plain(item)
		}
		return out
	}
	return v
}

func (c *Checkout) virtfusionLifecycle(ctx context.Context, s *Service, action string) error {
	id, ok := s.Properties["server_id"]
	if !ok || id == nil {
		return errors.New("Server does not exist")
	}
	v := c.virtfusionClient(s.Server)
	var err error
	switch action {
	case "suspend", "unsuspend":
		_, err = v.request(ctx, http.MethodPost, "/servers/"+*id+"/"+action, nil)
	case "terminate":
		_, err = v.request(ctx, http.MethodDelete, "/servers/"+*id, nil)
	}
	return err
}

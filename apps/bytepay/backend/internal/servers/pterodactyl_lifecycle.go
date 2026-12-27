package servers

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type DisplayError struct{ Message string }

func (e *DisplayError) Error() string { return e.Message }

var nonAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]`)

type queryPair struct{ key, value string }

func buildQuery(pairs ...queryPair) string {
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = url.QueryEscape(p.key) + "=" + url.QueryEscape(p.value)
	}
	return strings.Join(parts, "&")
}

func (p *ptero) server(ctx context.Context, id int64) (map[string]any, error) {
	return p.request(ctx, http.MethodGet, "/api/application/servers/external/"+strconv.FormatInt(id, 10), nil)
}

func (p *ptero) serverID(ctx context.Context, id int64) (any, error) {
	out, err := p.server(ctx, id)
	if err != nil {
		return nil, errors.New("Server not found")
	}
	value := obj(out["attributes"])["id"]
	if value == nil {
		return false, nil
	}
	return value, nil
}

func sizeNeed(v any) string {
	f := number(v)
	if f >= 1024 {
		return money.FloatString(math.Round(f/1024*10)/10) + "GB"
	}
	return text(v) + "MB"
}

func ordered(o phpstr.OrderedObject) json.RawMessage {
	return json.RawMessage(phpstr.JSONEncode(o))
}

func (c *Checkout) pterodactylCreate(ctx context.Context, s *Service) (map[string]any, error) {
	p := c.pterodactylClient(s.Server)
	if existing, err := p.server(ctx, s.ID); err == nil && obj(existing["attributes"])["id"] != nil {
		return nil, errors.New("Server already exists")
	}
	settings := s.settings()

	requirements := map[string]any{}
	raw := "{}"
	if v, ok := settings["egg_requirements"]; ok && v != nil {
		raw = text(v)
	}
	_ = json.Unmarshal([]byte(raw), &requirements)
	eggID := settings["egg_id"]
	if truthy(eggID) {
		if req, ok := requirements[text(eggID)].(map[string]any); ok && len(req) > 0 {
			noun := strings.ToLower(labelOr(settings["egg_label"], "Game"))
			memory, disk, cpu := castInt(settings["memory"]), castInt(settings["disk"]), castInt(settings["cpu"])
			if truthy(req["memory"]) && memory != 0 && memory < castInt(req["memory"]) {
				return nil, &DisplayError{"This " + noun + " requires at least " + sizeNeed(req["memory"]) + " of RAM. Please choose a larger plan."}
			}
			if truthy(req["disk"]) && disk != 0 && disk < castInt(req["disk"]) {
				return nil, &DisplayError{"This " + noun + " requires at least " + sizeNeed(req["disk"]) + " of disk space. Please choose a larger plan."}
			}
			if truthy(req["cpu"]) && cpu != 0 && cpu < castInt(req["cpu"]) {
				return nil, &DisplayError{"This " + noun + " requires at least " + text(req["cpu"]) + "% CPU. Please choose a larger plan."}
			}
		}
	}

	nest, err := need(settings, "nest_id")
	if err != nil {
		return nil, err
	}
	egg, err := need(settings, "egg_id")
	if err != nil {
		return nil, err
	}
	eggData, err := p.request(ctx, http.MethodGet, "/api/application/nests/"+text(nest)+"/eggs/"+text(egg)+"?"+buildQuery(queryPair{"include", "variables"}), nil)
	if err != nil {
		return nil, err
	}
	attributes := obj(eggData["attributes"])
	if attributes == nil {
		return nil, errors.New("Could not fetch egg data")
	}
	environment := phpstr.OrderedObject{}
	variables, _ := obj(obj(obj(attributes["relationships"])["variables"]))["data"].([]any)
	for _, variable := range variables {
		attrs := obj(obj(variable)["attributes"])
		key := text(attrs["env_variable"])
		value := attrs["default_value"]
		if v, ok := settings[key]; ok && v != nil {
			value = v
		}
		environment = setKey(environment, key, value)
	}

	users, err := p.request(ctx, http.MethodGet, "/api/application/users?"+buildQuery(queryPair{"filter[email]", s.Email}), nil)
	if err != nil {
		return nil, err
	}
	var user any
	if list, ok := users["data"].([]any); ok && len(list) > 0 {
		user = obj(obj(list[0])["attributes"])["id"]
	}
	if user == nil {
		username := nonAlphaNum.ReplaceAllString(strings.ToLower(transliterate(s.Name())), "") + "_" + randomString(4)
		created, err := p.request(ctx, http.MethodPost, "/api/application/users", map[string]any{
			"email": s.Email, "username": username, "first_name": s.FirstName.String, "last_name": s.LastName.String,
		})
		if err != nil {
			return nil, err
		}
		user = obj(created["attributes"])["id"]
	}

	if location, ok := settings["location"]; ok && location != nil {
		settings["location_ids"] = []any{location}
	}
	deployment, err := p.deployment(ctx, settings, environment)
	if err != nil {
		return nil, err
	}
	required := []string{"memory", "swap", "disk", "io", "cpu", "databases", "additional_allocations", "backups"}
	for _, key := range required {
		if _, err := need(settings, key); err != nil {
			return nil, err
		}
	}
	name := s.ProductName + " #" + strconv.FormatInt(s.ID, 10)
	if v, ok := settings["servername"]; ok && v != nil {
		name = text(v)
	}
	image := attributes["docker_image"]
	if v, ok := settings["docker_image"]; ok && v != nil {
		image = v
	}
	creation := map[string]any{
		"external_id":  strconv.FormatInt(s.ID, 10),
		"name":         name,
		"user":         castInt(user),
		"egg":          egg,
		"docker_image": image,
		"startup":      attributes["startup"],
		"environment":  ordered(deployment.environment),
		"skip_scripts": orDefault(settings, "skip_scripts", false),
		"oom_disabled": !truthy(orDefault(settings, "oom_killer", false)),
		"limits": map[string]any{
			"memory": castInt(settings["memory"]), "swap": castInt(settings["swap"]), "disk": castInt(settings["disk"]), "io": castInt(settings["io"]),
			"threads": orDefault(settings, "cpu_pinning", nil), "cpu": castInt(settings["cpu"]),
		},
		"feature_limits": map[string]any{
			"databases":   castInt(settings["databases"]),
			"allocations": deployment.needed + castInt(settings["additional_allocations"]),
			"backups":     castInt(settings["backups"]),
		},
		"start_on_completion": orDefault(settings, "start_on_completion", false),
	}
	if deployment.auto {
		locations, err := need(settings, "location_ids")
		if err != nil {
			return nil, err
		}
		list, ok := locations.([]any)
		if !ok {
			list = []any{locations}
			if locations == nil {
				list = []any{}
			}
		}
		creation["deploy"] = map[string]any{
			"locations":    list,
			"dedicated_ip": orDefault(settings, "dedicated_ip", false),
			"port_range":   orDefault(settings, "port_range", []any{}),
		}
	} else {
		creation["allocation"] = deployment.allocation
	}
	server, err := p.request(ctx, http.MethodPost, "/api/application/servers", creation)
	if err != nil {
		return nil, err
	}
	attrs := obj(server["attributes"])
	return map[string]any{"server": attrs["id"], "link": text(s.Server["host"]) + "/server/" + text(attrs["identifier"])}, nil
}

func setKey(o phpstr.OrderedObject, key string, value any) phpstr.OrderedObject {
	for i := range o {
		if o[i].Key == key {
			o[i].Value = value
			return o
		}
	}
	return append(o, phpstr.KeyValue{Key: key, Value: value})
}

type portAllocation struct {
	port any
	id   any
}

type deploymentPlan struct {
	auto        bool
	environment phpstr.OrderedObject
	needed      int64
	allocation  map[string]any
}

func freePorts(node map[string]any) []portAllocation {
	var out []portAllocation
	list, _ := obj(obj(obj(node["relationships"])["allocations"]))["data"].([]any)
	for _, item := range list {
		attrs := obj(obj(item)["attributes"])
		if truthy(attrs["assigned"]) {
			continue
		}
		out = append(out, portAllocation{port: attrs["port"], id: attrs["id"]})
	}
	return out
}

func (p *ptero) deployableNodes(ctx context.Context, settings map[string]any) ([]map[string]any, error) {
	pairs := []queryPair{{"memory", text(settings["memory"])}, {"disk", text(settings["disk"])}}
	if ids, ok := settings["location_ids"].([]any); ok {
		for i, id := range ids {
			pairs = append(pairs, queryPair{"location_ids[" + strconv.Itoa(i) + "]", text(id)})
		}
	}
	pairs = append(pairs, queryPair{"include[0]", "allocations"})
	out, err := p.request(ctx, http.MethodGet, "/api/application/nodes/deployable?"+buildQuery(pairs...), nil)
	if err != nil {
		return nil, err
	}
	data, _ := out["data"].([]any)
	nodes := make([]map[string]any, 0, len(data))
	for _, n := range data {
		nodes = append(nodes, obj(n))
	}
	return nodes, nil
}

func nodeByID(nodes []map[string]any, id any) map[string]any {
	var found map[string]any
	for _, n := range nodes {
		attrs := obj(n["attributes"])
		if idString(attrs["id"]) == strings.TrimSpace(text(id)) {
			found = attrs
		}
	}
	return found
}

func samePort(a, b any) bool {
	x, okA := vnum(json.Number(idString(a)))
	y, okB := vnum(json.Number(idString(b)))
	return okA && okB && x == y
}

func (p *ptero) deployment(ctx context.Context, settings map[string]any, environment phpstr.OrderedObject) (*deploymentPlan, error) {
	portArray, hasPorts := settings["port_array"]
	if !hasPorts || portArray == nil || portArray == "" {
		node, err := need(settings, "node")
		if err != nil {
			return nil, err
		}
		if !truthy(node) {
			return &deploymentPlan{auto: true, environment: environment, needed: 1}, nil
		}
		nodes, err := p.deployableNodes(ctx, settings)
		if err != nil {
			return nil, err
		}
		chosen := nodeByID(nodes, node)
		if chosen == nil {
			return nil, errors.New("Node is not suitable for deployment.")
		}
		ports := freePorts(chosen)
		if len(ports) == 0 {
			return nil, errors.New("No available allocations found on the selected node.")
		}
		environment = setKey(environment, "SERVER_PORT", ports[0].port)
		return &deploymentPlan{environment: environment, needed: 1, allocation: map[string]any{"default": ports[0].id, "additional": []any{}}}, nil
	}

	decoded, ok := phpstr.DecodeJSON(text(portArray))
	if !ok {
		return nil, errors.New("Invalid JSON in port array")
	}
	var entries []phpstr.KeyValue
	switch t := decoded.(type) {
	case phpstr.OrderedObject:
		entries = t
	case []any:
		for i, v := range t {
			entries = append(entries, phpstr.KeyValue{Key: strconv.Itoa(i), Value: v})
		}
	default:
		return nil, errors.New("Port array must be an array")
	}
	needed := int64(0)
	for _, kv := range entries {
		if list, ok := kv.Value.([]any); ok {
			needed += int64(len(list))
		} else if o, ok := kv.Value.(phpstr.OrderedObject); ok {
			needed += int64(len(o))
		} else {
			needed++
		}
	}
	nodes, err := p.deployableNodes(ctx, settings)
	if err != nil {
		return nil, err
	}
	node, err := need(settings, "node")
	if err != nil {
		return nil, err
	}
	var ports []portAllocation
	if truthy(node) {
		chosen := nodeByID(nodes, node)
		if chosen == nil {
			return nil, errors.New("Node is not suitable for deployment.")
		}
		ports = freePorts(chosen)
		if int64(len(ports)) < needed {
			return nil, errors.New("Not enough allocations found for deployment. Found: " + strconv.Itoa(len(ports)) + ", Required: " + strconv.FormatInt(needed, 10))
		}
	} else {
		if len(nodes) == 0 {
			return nil, errors.New(`Undefined variable $availablePorts`)
		}
		for i, n := range nodes {
			ports = freePorts(obj(n["attributes"]))
			if int64(len(ports)) < needed {
				if i == len(nodes)-1 {
					return nil, errors.New("No nodes with suitable allocations found for deployment")
				}
				continue
			}
			break
		}
	}

	take := func(want any) (portAllocation, error) {
		pick := -1
		for i, a := range ports {
			if samePort(a.port, want) {
				pick = i
				break
			}
		}
		if pick < 0 {
			w, _ := vnum(json.Number(idString(want)))
			for i, a := range ports {
				if v, ok := vnum(json.Number(idString(a.port))); ok && v > w {
					pick = i
					break
				}
			}
		}
		if pick < 0 {
			if len(ports) == 0 {
				return portAllocation{}, errors.New("You requested 1 items, but there are only 0 items available.")
			}
			n, _ := randomIndex(len(ports))
			pick = n
		}
		chosen := ports[pick]
		ports = append(ports[:pick:pick], ports[pick+1:]...)
		return chosen, nil
	}

	type assigned struct {
		key    string
		single *portAllocation
		list   []portAllocation
	}
	var plan []assigned
	for _, kv := range entries {
		var values []any
		switch t := kv.Value.(type) {
		case []any:
			values = t
		case phpstr.OrderedObject:
			for _, item := range t {
				values = append(values, item.Value)
			}
		default:
			a, err := take(kv.Value)
			if err != nil {
				return nil, err
			}
			plan = append(plan, assigned{key: kv.Key, single: &a})
			continue
		}
		entry := assigned{key: kv.Key}
		for _, v := range values {
			a, err := take(v)
			if err != nil {
				return nil, err
			}
			entry.list = append(entry.list, a)
		}
		plan = append(plan, entry)
	}

	ids := []any{}
	var defaultID any
	hasDefault := false
	for _, a := range plan {
		if a.key != "NONE" {
			for _, kv := range environment {
				if kv.Key == a.key && kv.Value != nil {
					if a.single == nil {
						return nil, errors.New(`Undefined array key "port"`)
					}
					environment = setKey(environment, a.key, a.single.port)
				}
			}
		}
		if a.key == "SERVER_PORT" && a.single != nil {
			defaultID, hasDefault = a.single.id, true
		}
		if a.key != "SERVER_PORT" {
			if a.single != nil {
				ids = append(ids, a.single.id)
			} else {
				for _, item := range a.list {
					ids = append(ids, item.id)
				}
			}
		}
	}
	if !hasDefault {
		return nil, errors.New(`Undefined array key "SERVER_PORT"`)
	}
	return &deploymentPlan{environment: environment, needed: needed, allocation: map[string]any{"default": defaultID, "additional": ids}}, nil
}

func randomIndex(n int) (int, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

func (c *Checkout) pterodactylAction(ctx context.Context, s *Service, action string) error {
	p := c.pterodactylClient(s.Server)
	id, err := p.serverID(ctx, s.ID)
	if err != nil {
		return err
	}
	switch action {
	case "suspend", "unsuspend":
		_, err = p.request(ctx, http.MethodPost, "/api/application/servers/"+idString(id)+"/"+action, nil)
	case "terminate":
		_, err = p.request(ctx, http.MethodDelete, "/api/application/servers/"+idString(id), nil)
	}
	return err
}

func (c *Checkout) pterodactylUpgrade(ctx context.Context, s *Service) error {
	p := c.pterodactylClient(s.Server)
	raw, err := p.server(ctx, s.ID)
	if err != nil {
		return errors.New("Server not found")
	}
	attrs := obj(raw["attributes"])
	settings := s.settings()
	for _, key := range []string{"memory", "swap", "disk", "io", "cpu", "databases", "additional_allocations", "backups", "nest_id", "egg_id"} {
		if _, err := need(settings, key); err != nil {
			return err
		}
	}
	id := idString(attrs["id"])
	if _, err := p.request(ctx, http.MethodPatch, "/api/application/servers/"+id+"/build", map[string]any{
		"allocation": attrs["allocation"],
		"memory":     castInt(settings["memory"]), "swap": castInt(settings["swap"]), "disk": castInt(settings["disk"]), "io": castInt(settings["io"]), "cpu": castInt(settings["cpu"]),
		"threads":        orDefault(settings, "cpu_pinning", nil),
		"feature_limits": map[string]any{"databases": settings["databases"], "allocations": settings["additional_allocations"], "backups": settings["backups"]},
	}); err != nil {
		return err
	}
	eggData, err := p.request(ctx, http.MethodGet, "/api/application/nests/"+text(settings["nest_id"])+"/eggs/"+text(settings["egg_id"])+"?"+buildQuery(queryPair{"include", "variables"}), nil)
	if err != nil {
		return err
	}
	egg := obj(eggData["attributes"])
	if egg == nil {
		return errors.New("Could not fetch egg data")
	}
	container := obj(attrs["container"])
	current := obj(container["environment"])
	environment := phpstr.OrderedObject{}
	variables, _ := obj(obj(obj(egg["relationships"])["variables"]))["data"].([]any)
	for _, variable := range variables {
		key := text(obj(obj(variable)["attributes"])["env_variable"])
		if v, ok := current[key]; ok && v != nil {
			environment = setKey(environment, key, v)
			continue
		}
		value := obj(obj(variable)["attributes"])["default_value"]
		if v, ok := settings[key]; ok && v != nil {
			value = v
		}
		environment = setKey(environment, key, value)
	}
	image := container["image"]
	if image == nil {
		image = egg["docker_image"]
	}
	startup := container["startup_command"]
	if startup == nil {
		startup = orDefault(settings, "startup", egg["startup"])
	}
	_, err = p.request(ctx, http.MethodPatch, "/api/application/servers/"+id+"/startup", map[string]any{
		"environment": ordered(environment), "skip_scripts": orDefault(settings, "skip_scripts", false), "oom_disabled": !truthy(orDefault(settings, "oom_killer", false)),
		"egg": settings["egg_id"], "image": image, "startup": startup,
	})
	return err
}

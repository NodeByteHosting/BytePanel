package servers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var ErrNoProductConfig = errors.New("servers: extension has no product config in go")

type optionList struct {
	keys   []string
	labels map[string]any
}

func (o *optionList) set(key string, label any) {
	if o.labels == nil {
		o.labels = map[string]any{}
	}
	if _, seen := o.labels[key]; !seen {
		o.keys = append(o.keys, key)
	}
	o.labels[key] = label
}

func (o *optionList) definition() map[string]any {
	pairs := make([][]any, 0, len(o.keys))
	sequential := len(o.keys) > 0
	for i, k := range o.keys {
		if k != strconv.Itoa(i) {
			sequential = false
		}
		pairs = append(pairs, []any{k, o.labels[k]})
	}
	return map[string]any{"sequential": sequential, "pairs": pairs}
}

func phpArrayKey(v any) string {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return strconv.FormatInt(n, 10)
		}
		if f, err := t.Float64(); err == nil {
			return strconv.FormatInt(int64(f), 10)
		}
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case nil:
		return ""
	}
	return text(v)
}

func configItems(payload any) ([]any, error) {
	data := vget(payload, "data")
	if data == nil && !hasKey(payload, "data") {
		return nil, errors.New(`Undefined array key "data"`)
	}
	var out []any
	for _, e := range ventries(data) {
		out = append(out, e.Value)
	}
	return out, nil
}

func (l *Lifecycle) ProductConfig(ctx context.Context, serverID int64, extension string, values map[string]any) ([]byte, error) {
	var defs []map[string]any
	switch extension {
	case "Pterodactyl":
		settings, err := l.checkout.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return nil, err
		}
		defs, err = l.pterodactylProductConfig(ctx, settings, values)
		if err != nil {
			return nil, err
		}
	case "Virtfusion":
		settings, err := l.checkout.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return nil, err
		}
		defs, err = l.virtfusionProductConfig(ctx, settings)
		if err != nil {
			return nil, err
		}
	case bytePanel:
		settings, err := l.checkout.settings.For(ctx, serverMorph, serverID)
		if err != nil {
			return nil, err
		}
		defs, err = l.checkout.bytepanelClient(settings).productConfig(ctx)
		if err != nil {
			return nil, err
		}
	case objectStorage:
		defs = objectStorageProductConfig()
	default:
		return nil, ErrNoProductConfig
	}
	return json.Marshal(defs)
}

func (l *Lifecycle) pterodactylList(ctx context.Context, client *ptero, path, label string) (*optionList, error) {
	raw, err := client.request(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	decoded, _ := phpstr.DecodeJSON(mustJSON(raw))
	items, err := configItems(decoded)
	if err != nil {
		return nil, err
	}
	list := &optionList{}
	for _, item := range items {
		list.set(phpArrayKey(vget(item, "attributes", "id")), vget(item, "attributes", label))
	}
	return list, nil
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func filledString(v any) bool {
	if v == nil {
		return false
	}
	if s, ok := v.(string); ok {
		return s != ""
	}
	return true
}

func (l *Lifecycle) pterodactylProductConfig(ctx context.Context, settings, values map[string]any) ([]map[string]any, error) {
	client := l.checkout.pterodactylClient(settings)
	nodes, err := l.pterodactylList(ctx, client, "/api/application/nodes", "name")
	if err != nil {
		return nil, err
	}
	locations, err := l.pterodactylList(ctx, client, "/api/application/locations", "short")
	if err != nil {
		return nil, err
	}
	nests, err := l.pterodactylList(ctx, client, "/api/application/nests", "name")
	if err != nil {
		return nil, err
	}
	eggs := &optionList{}
	if nest, ok := values["nest_id"]; ok && filledString(nest) {
		eggs, err = l.pterodactylList(ctx, client, "/api/application/nests/"+text(nest)+"/eggs", "name")
		if err != nil {
			return nil, err
		}
	}
	portArray, ok := values["port_array"]
	usingPortArray := ok && filledString(portArray)
	return []map[string]any{
		{"name": "location_ids", "label": "Location(s)", "type": "select", "description": "Location(s) where the server will be installed", "options": locations.definition(), "multiple": true, "database_type": "array", "required": false},
		{"name": "node", "label": "Node", "type": "select", "description": "Fill in to install the server on a specific node", "options": nodes.definition()},
		{"name": "nest_id", "label": "Nest ID", "type": "select", "options": nests.definition(), "description": "Nest ID to fetch the eggs from", "required": true, "live": true},
		{"name": "egg_id", "label": "Egg ID", "type": "select", "options": eggs.definition(), "required": true},
		{"name": "customer_can_select_nest", "label": "Allow customer to select nest", "description": "Show a nest dropdown at checkout so the customer can choose which game type to deploy.", "type": "checkbox"},
		{"name": "customer_can_select_egg", "label": "Allow customer to select egg", "description": "Show an egg dropdown at checkout. If nest selection is also enabled the egg list updates when the customer picks a nest; otherwise uses the fixed Nest ID above.", "type": "checkbox"},
		{"name": "nest_label", "label": "Nest Label", "type": "text", "description": `What customers see for the nest dropdown and in messages. Defaults to "Game Type" (e.g. use "Category" for bot hosting).`, "required": false},
		{"name": "egg_label", "label": "Egg Label", "type": "text", "description": `What customers see for the egg dropdown, on the service overview and in messages. Defaults to "Game" (e.g. use "Runtime" for bot hosting).`, "required": false},
		{"name": "hide_connection", "label": "Hide Connection Address", "type": "checkbox", "description": "Hide the IP:port from the customer's service page, for products that don't accept connections (e.g. Discord bots)."},
		{"name": "egg_requirements", "label": "Egg Minimum Requirements (JSON)", "type": "textarea", "description": `Map egg IDs to their minimum resource requirements. Customers will see hints in the egg dropdown and orders that do not meet requirements will be blocked. Example: {"5": {"memory": 8192, "disk": 20480}, "12": {"memory": 4096, "cpu": 200}}`, "required": false, "validation": "nullable|json"},
		{"name": "memory", "label": "Memory", "type": "number", "suffix": "MiB", "required": true, "validation": "numeric", "description": "Set to 0 for unlimited"},
		{"name": "swap", "label": "Swap", "type": "number", "suffix": "MiB", "required": true, "description": "Set to -1 for unlimited, or to 0 to disable swap"},
		{"name": "disk", "label": "Disk", "type": "number", "suffix": "MiB", "required": true, "description": "Set to 0 for unlimited"},
		{"name": "io", "label": "IO Weight", "type": "number", "required": true, "default": 500, "description": "The IO Weight is the priority given to this server for disk access."},
		{"name": "cpu", "label": "CPU Limit", "type": "number", "required": true, "suffix": "%", "description": "Set to 0 for unlimited"},
		{"name": "cpu_pinning", "label": "CPU Pinning", "type": "text", "description": "Leave empty for no pinning. Used to specify what threads should be used. Example: 0,2-4,5,6", "validation": "regex:/^[0-9]+(?:-[0-9]+)?(?:,[0-9]+(?:-[0-9]+)?)*$/"},
		{"name": "databases", "label": "Databases", "type": "number", "required": true},
		{"name": "backups", "label": "Backups", "type": "number", "required": true},
		{"name": "additional_allocations", "label": "Additional Allocations", "type": "number", "required": true},
		{"name": "port_array", "label": "Port Array", "type": "text", "description": "Used to assign ports to egg variables.", "live": true, "validation": "json"},
		{"name": "port_range", "label": "Port ranges", "type": "tags", "description": "", "database_type": "array", "required": false, "disabled": usingPortArray},
		{"name": "skip_scripts", "label": "Skip Egg Install Script", "description": "If the selected Egg has an install script attached to it, the script will run during the install. If you would like to skip this step, check this box.", "type": "checkbox"},
		{"name": "dedicated_ip", "label": "Dedicated IP", "description": "Assigns the server an allocation whose IP is not being used by any other server.", "type": "checkbox", "disabled": usingPortArray},
		{"name": "start_on_completion", "label": "Start on completion", "description": "Start server automatically after installation.", "type": "checkbox"},
		{"name": "oom_killer", "label": "Enable OOM Killer", "description": "Terminates the server if it breaches the memory limits. Enabling OOM killer may cause server processes to exit unexpectedly.", "type": "checkbox"},
	}, nil
}

func (l *Lifecycle) virtfusionProductConfig(ctx context.Context, settings map[string]any) ([]map[string]any, error) {
	client := l.checkout.virtfusionClient(settings)
	list := func(path string) (*optionList, error) {
		raw, err := client.request(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		items, err := configItems(raw)
		if err != nil {
			return nil, err
		}
		out := &optionList{}
		for _, item := range items {
			out.set(phpArrayKey(vget(item, "id")), vget(item, "name"))
		}
		return out, nil
	}
	packages, err := list("/packages")
	if err != nil {
		return nil, err
	}
	hypervisors, err := list("/compute/hypervisors/groups")
	if err != nil {
		return nil, err
	}
	return []map[string]any{
		{"name": "package", "type": "select", "label": "Package", "required": true, "options": packages.definition()},
		{"name": "hypervisor", "type": "select", "label": "Hypervisor Group ID", "required": true, "description": "The default Hypervisor group ID", "options": hypervisors.definition()},
		{"name": "ipv4", "type": "number", "label": "Default IPv4", "description": "The default amount of IPv4 addresses to assign to the server", "required": true, "validation": "integer|min:1"},
	}, nil
}

func objectStorageProductConfig() []map[string]any {
	return []map[string]any{
		{"name": "quota_gb", "type": "number", "label": "Storage quota (GB)", "description": "Hard limit on RustFS/MinIO. Other providers show usage against it and block uploads in the panel once it is reached.", "required": true, "validation": "integer|min:1"},
		{"name": "max_keys", "type": "number", "label": "Max access keys", "description": "How many access keys the customer may create (0 = unlimited). Ignored where the provider has no per-customer keys.", "required": false, "validation": "integer|min:0"},
		{"name": "bucket_prefix", "type": "text", "label": "Bucket name prefix", "description": `Prepended to the bucket name the customer chooses, e.g. "nb". Recommended on shared namespaces like Wasabi.`, "required": false},
		{"name": "tier_transition_days", "type": "number", "label": "Tier transition days", "description": "RustFS/MinIO only: move objects to the first configured tier after this many days.", "required": false, "validation": "nullable|integer|min:1"},
		{"name": "allow_public_access", "type": "checkbox", "label": "Allow public folders", "description": "Let customers make folders readable without a signed link.", "required": false},
	}
}

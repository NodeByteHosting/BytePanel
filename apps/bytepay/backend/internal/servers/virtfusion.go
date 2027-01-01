package servers

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const gib = 1024 * 1024 * 1024

var virtfusionSignals = map[string]string{"start": "boot", "stop": "shutdown", "restart": "restart", "kill": "poweroff"}

var (
	virtfusionAdmins   sync.Map
	virtfusionLoggedMu sync.Mutex
	virtfusionLogged   time.Time
	schemePrefix       = regexp.MustCompile(`(?i)^(wss?|https?)://`)
	httpPrefix         = regexp.MustCompile(`(?i)^http`)
)

type phpFloat = phpstr.Float

type vfError struct{ message string }

func (e *vfError) Error() string { return e.message }

type virtfusion struct {
	host, key string
	http      *http.Client
}

func (c *Checkout) virtfusionClient(server map[string]any) *virtfusion {
	return &virtfusion{host: text(server["host"]), key: text(server["apikey"]), http: c.http}
}

func (v *virtfusion) base() string {
	return strings.TrimRight(v.host, "/")
}

func (v *virtfusion) request(ctx context.Context, method, path string, data map[string]any) (any, error) {
	target := v.base() + "/api/v1" + path
	full := target
	var body io.Reader
	if method == http.MethodGet {
		if len(data) > 0 {
			q := url.Values{}
			for k, val := range data {
				q.Set(k, text(val))
			}
			full += "?" + q.Encode()
		}
	} else {
		raw := []byte("[]")
		if len(data) > 0 {
			raw, _ = json.Marshal(data)
		}
		body = bytes.NewReader(raw)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, full, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+v.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	decoded, ok := phpstr.DecodeJSON(string(raw))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		detail := string(raw)
		if ok {
			if m := vget(decoded, "message"); m != nil {
				detail = vstr(m)
			}
		}
		return nil, &vfError{"HTTP " + strconv.Itoa(resp.StatusCode) + " on " + target + ": " + detail}
	}
	if !ok || decoded == nil {
		return phpstr.OrderedObject{}, nil
	}
	return decoded, nil
}

func ventries(v any) []phpstr.KeyValue {
	switch t := v.(type) {
	case phpstr.OrderedObject:
		var out []phpstr.KeyValue
		index := map[string]int{}
		for _, kv := range t {
			if i, seen := index[kv.Key]; seen {
				out[i].Value = kv.Value
				continue
			}
			index[kv.Key] = len(out)
			out = append(out, kv)
		}
		return out
	case []any:
		out := make([]phpstr.KeyValue, len(t))
		for i, item := range t {
			out[i] = phpstr.KeyValue{Key: strconv.Itoa(i), Value: item}
		}
		return out
	}
	return nil
}

func isArray(v any) bool {
	switch v.(type) {
	case phpstr.OrderedObject, []any:
		return true
	}
	return false
}

func vget(v any, path ...string) any {
	for _, key := range path {
		var found any
		for _, kv := range ventries(v) {
			if kv.Key == key {
				found = kv.Value
			}
		}
		if found == nil {
			return nil
		}
		v = found
	}
	return v
}

func vtruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case json.Number:
		f, _ := t.Float64()
		return f != 0
	case string:
		return t != "" && t != "0"
	case phpstr.OrderedObject:
		return len(t) > 0
	case []any:
		return len(t) > 0
	}
	return true
}

func vstr(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return ""
	case json.Number:
		if _, err := strconv.ParseInt(t.String(), 10, 64); err == nil {
			return t.String()
		}
		f, _ := t.Float64()
		return money.FloatString(f)
	case float64:
		return money.FloatString(t)
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return "Array"
}

var phpNumericString = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?[ \t\n\r\v\f]*$`)

func vnum(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		if !phpNumericString.MatchString(t) {
			return 0, false
		}
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, true
	}
	return 0, false
}

func vint(v any) any {
	if n, ok := v.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i
		}
	}
	f, _ := vnum(v)
	return phpFloat(f)
}

func vtimes(v any, factor int64) any {
	if n, ok := v.(json.Number); ok {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i * factor
		}
	}
	f, _ := vnum(v)
	return phpFloat(f * float64(factor))
}

func roundedString(value float64) string {
	return money.FloatString(math.Round(value*10) / 10)
}

func publicInterface(server any) any {
	for _, kv := range ventries(vget(server, "network", "interfaces")) {
		if vstr(vget(kv.Value, "type")) == "public" {
			return kv.Value
		}
	}
	return nil
}

func ipv6Of(iface any) string {
	entry := vget(iface, "ipv6", "0")
	if !vtruthy(entry) {
		return ""
	}
	if a := vget(entry, "addresses", "0"); a != nil {
		return vstr(a)
	}
	if vtruthy(vget(entry, "subnet")) {
		return vstr(vget(entry, "subnet")) + "/" + vstr(vget(entry, "cidr"))
	}
	return ""
}

func serverID(s PanelService) (string, bool) {
	v, ok := s.Properties["server_id"]
	if !ok || v == nil {
		return "", false
	}
	return *v, true
}

func (c *Checkout) virtfusionPanel(ctx context.Context, s PanelService) (*PanelData, error) {
	id, has := serverID(s)
	if !has || id == "" || id == "0" {
		return &PanelData{State: "installing", Label: "Not provisioned yet", Usage: []Usage{}, Details: []Detail{}, Power: []string{}, Actions: []PanelAction{}}, nil
	}
	v := c.virtfusionClient(s.Server)
	payload, err := v.request(ctx, http.MethodGet, "/servers/"+id, map[string]any{"remoteState": "true"})
	if err != nil {
		payload, err = v.request(ctx, http.MethodGet, "/servers/"+id, nil)
		if err != nil {
			return nil, err
		}
	}
	server := vget(payload, "data")
	resources := vget(server, "settings", "resources")
	var remote any = phpstr.OrderedObject{}
	if r := vget(server, "remoteState"); isArray(r) {
		remote = r
	}
	iface := publicInterface(server)
	ipv4 := vget(iface, "ipv4", "0", "address")
	ipv6 := ipv6Of(iface)

	state := "unknown"
	raw := vget(server, "state")
	rawState, isString := raw.(string)
	switch {
	case vtruthy(vget(server, "suspended")):
		state = "suspended"
	case isString && rawState == "building":
		state = "installing"
	case isString && rawState == "complete":
		state = remotePowerState(remote)
		if state == "" {
			state = "running"
		}
	case isString && rawState == "stopped":
		state = "stopped"
	}

	data := &PanelData{State: state, Usage: []Usage{}, Details: []Detail{}, Power: []string{}, Actions: []PanelAction{}}
	if state == "running" {
		data.Usage = remoteUsage(remote, resources)
		if len(data.Usage) == 0 && len(ventries(remote)) > 0 && remoteUsageUnrecognised() {
			c.log.Info("VirtFusion remoteState had no recognised usage fields", "remoteState", phpstr.Limit(phpstr.JSONEncode(remote), 4000))
		}
	}
	traffic := vget(resources, "traffic")
	if month, err := v.request(ctx, http.MethodGet, "/servers/"+id+"/traffic", nil); err == nil {
		if m := vget(month, "data", "monthly", "0"); vtruthy(m) {
			total, _ := vnum(vget(m, "total"))
			var limit any
			if vtruthy(traffic) {
				limit = vtimes(traffic, gib)
			}
			data.Usage = append(data.Usage, Usage{Key: "traffic", Label: "Bandwidth this month", Used: int64(total), Limit: limit, Unit: "bytes"})
		}
	}

	if h := vget(server, "hostname"); vtruthy(h) {
		data.Details = append(data.Details, Detail{Label: "Hostname", Value: vstr(h), Copy: true})
	}
	if vtruthy(ipv4) {
		data.Details = append(data.Details, Detail{Label: "IPv4", Value: vstr(ipv4), Copy: true})
	}
	if ipv6 != "" {
		data.Details = append(data.Details, Detail{Label: "IPv6", Value: ipv6, Copy: true})
	}
	cores := vget(resources, "cpuCores")
	if cores == nil {
		cores = vget(server, "cpu", "cores")
	}
	if vtruthy(cores) {
		data.Details = append(data.Details, Detail{Label: "CPU", Value: vstr(cores) + " vCPU"})
	}
	if memory := vget(resources, "memory"); vtruthy(memory) {
		value := vstr(memory) + " MB"
		if m, _ := vnum(memory); m >= 1024 {
			value = roundedString(m/1024) + " GB"
		}
		data.Details = append(data.Details, Detail{Label: "Memory", Value: value})
	}
	if storage := vget(resources, "storage"); vtruthy(storage) {
		data.Details = append(data.Details, Detail{Label: "Storage", Value: vstr(storage) + " GB"})
	}
	bandwidth := "Unlimited"
	if vtruthy(traffic) {
		bandwidth = vstr(traffic) + " GB / month"
		if t, _ := vnum(traffic); t >= 1000 {
			bandwidth = roundedString(t/1000) + " TB / month"
		}
	}
	data.Details = append(data.Details, Detail{Label: "Bandwidth", Value: bandwidth})

	live := state != "suspended" && state != "installing"
	var vnc any
	if live {
		vnc = v.vncDetails(ctx, id)
	}
	enabled := vnc != nil && vtruthy(vget(vnc, "enabled"))
	if vnc != nil {
		label := "Disabled"
		if enabled {
			label = "Enabled"
		}
		data.Details = append(data.Details, Detail{Label: "VNC", Value: label})
	}
	if live {
		data.Power = []string{"start", "stop", "restart", "kill"}
		switch {
		case vnc == nil:
		case !enabled:
			data.Actions = append(data.Actions, PanelAction{ID: "vnc_enable", Label: "Enable VNC", Description: "Turn on VNC to use the browser console or your own VNC client."})
		default:
			data.Actions = append(data.Actions,
				PanelAction{ID: "vnc_credentials", Label: "VNC credentials", Description: "Address and password for your own VNC client."},
				PanelAction{ID: "vnc_disable", Label: "Disable VNC", Description: "Turns off VNC access until you enable it again.", Danger: true, Confirm: "Disable VNC access to this server?"})
		}
		options := []map[string]any{}
		for _, o := range v.templateOptions(ctx, id) {
			options = append(options, map[string]any{"value": o.value, "label": o.label, "group": o.group})
		}
		data.Actions = append(data.Actions,
			PanelAction{ID: "reset_password", Label: "Reset root password", Description: "Generates a new root password. Update any saved credentials afterwards.", Danger: true, Confirm: "Reset the root password now?"},
			PanelAction{ID: "rebuild", Label: "Reinstall operating system", Description: "Wipes the server and installs a fresh OS. All data on the server is lost.", Danger: true,
				Confirm: "This permanently erases everything on the server. Continue?",
				Fields:  []map[string]any{{"name": "template", "label": "Operating system", "type": "select", "required": true, "options": options}}},
			PanelAction{ID: "sso", Label: "Open in VirtFusion", Description: "Full control panel for this VPS."})
	}
	data.Console = live && enabled
	data.VNC = data.Console
	return data, nil
}

func remotePowerState(remote any) string {
	if running, ok := vget(remote, "running").(bool); ok {
		if running {
			return "running"
		}
		return "stopped"
	}
	switch strings.ToLower(vstr(vget(remote, "state"))) {
	case "running":
		return "running"
	case "shutoff", "shutdown", "stopped", "crashed", "paused", "suspended":
		return "stopped"
	}
	return ""
}

type flatEntry struct {
	key   string
	value any
}

func dot(v any, prefix string, out []flatEntry) []flatEntry {
	for _, kv := range ventries(v) {
		if isArray(kv.Value) && len(ventries(kv.Value)) > 0 {
			out = dot(kv.Value, prefix+kv.Key+".", out)
			continue
		}
		out = append(out, flatEntry{prefix + kv.Key, kv.Value})
	}
	return out
}

func patterns(list ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(list))
	for i, p := range list {
		out[i] = regexp.MustCompile("(?i)" + p)
	}
	return out
}

var (
	cpuKeys      = patterns(`^cpu\.(percent|usage|used)$`, `^cpu_?(percent|usage)$`, `^cpu$`)
	memTotalKeys = patterns(`^mem(ory)?\.(total|max(imum)?)$`, `^mem(ory)?_?total$`, `^mem(ory)?\.available$`, `^mem(ory)?\.actual$`)
	memUsedKeys  = patterns(`^mem(ory)?\.used$`, `^mem(ory)?_?used$`)
	memFreeKeys  = patterns(`^mem(ory)?\.usable$`, `^mem(ory)?\.(unused|free)$`, `^mem(ory)?_?free$`)
	diskUsedKeys = patterns(`^(disk|storage)\.used$`, `^(disk|storage)_?used$`)
	diskSizeKeys = patterns(`^(disk|storage)\.(total|size)$`)
	usedBytes    = regexp.MustCompile(`(?i)(^|\.)used[-_]?bytes$`)
	totalBytes   = regexp.MustCompile(`(?i)(^|\.)total[-_]?bytes$`)
	allocation   = regexp.MustCompile(`(?i)(^|\.)allocation$`)
	capacity     = regexp.MustCompile(`(?i)(^|\.)capacity$`)
)

func pick(flat []flatEntry, list []*regexp.Regexp) *float64 {
	for _, p := range list {
		for _, e := range flat {
			if f, ok := vnum(e.value); ok && p.MatchString(e.key) {
				return &f
			}
		}
	}
	return nil
}

func sum(flat []flatEntry, p *regexp.Regexp) *float64 {
	total, found := 0.0, false
	for _, e := range flat {
		if f, ok := vnum(e.value); ok && p.MatchString(e.key) {
			total += f
			found = true
		}
	}
	if !found {
		return nil
	}
	return &total
}

func firstOf(values ...*float64) *float64 {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func byteScale(reading float64, limit *float64) float64 {
	if reading <= 0 {
		return 1
	}
	if limit == nil || *limit == 0 {
		if reading > 1e8 {
			return 1
		}
		return 1024
	}
	best, bestDistance := 1.0, math.Inf(1)
	for _, scale := range []float64{1, 1024, 1024 * 1024, 1024 * 1024 * 1024} {
		if d := math.Abs(math.Log(reading * scale / *limit)); d < bestDistance {
			best, bestDistance = scale, d
		}
	}
	return best
}

func limitBytes(v any, factor int64) (any, *float64) {
	if !vtruthy(v) {
		return nil, nil
	}
	f, _ := vnum(v)
	f *= float64(factor)
	return vtimes(v, factor), &f
}

func remoteUsage(remote, resources any) []Usage {
	if len(ventries(remote)) == 0 {
		return []Usage{}
	}
	flat := dot(remote, "", nil)
	usage := []Usage{}
	if cpu := pick(flat, cpuKeys); cpu != nil {
		usage = append(usage, Usage{Key: "cpu", Label: "CPU", Used: phpFloat(math.Round(*cpu*10) / 10), Limit: int64(100), Unit: "percent"})
	}
	memLimit, memLimitF := limitBytes(vget(resources, "memory"), 1024*1024)
	memTotal := pick(flat, memTotalKeys)
	memUsed := pick(flat, memUsedKeys)
	memFree := pick(flat, memFreeKeys)
	if memUsed == nil && memTotal != nil && memFree != nil {
		used := math.Max(0, *memTotal-*memFree)
		memUsed = &used
	}
	if memUsed != nil {
		scale := byteScale(*firstOf(memTotal, memUsed), memLimitF)
		limit := memLimit
		if limit == nil && memTotal != nil && *memTotal != 0 {
			limit = int64(math.Round(*memTotal * scale))
		}
		usage = append(usage, Usage{Key: "memory", Label: "Memory", Used: int64(math.Round(*memUsed * scale)), Limit: limit, Unit: "bytes"})
	}
	diskLimit, diskLimitF := limitBytes(vget(resources, "storage"), gib)
	diskUsed := firstOf(sum(flat, usedBytes), pick(flat, diskUsedKeys), sum(flat, allocation))
	diskTotal := firstOf(sum(flat, totalBytes), pick(flat, diskSizeKeys), sum(flat, capacity))
	if diskUsed != nil {
		scale := byteScale(*firstOf(diskTotal, diskUsed), diskLimitF)
		limit := diskLimit
		if limit == nil && diskTotal != nil && *diskTotal != 0 {
			limit = int64(math.Round(*diskTotal * scale))
		}
		usage = append(usage, Usage{Key: "disk", Label: "Disk", Used: int64(math.Round(*diskUsed * scale)), Limit: limit, Unit: "bytes"})
	}
	return usage
}

func remoteUsageUnrecognised() bool {
	virtfusionLoggedMu.Lock()
	defer virtfusionLoggedMu.Unlock()
	if time.Since(virtfusionLogged) < 24*time.Hour {
		return false
	}
	virtfusionLogged = time.Now()
	return true
}

func (v *virtfusion) vncDetails(ctx context.Context, id string) any {
	out, err := v.request(ctx, http.MethodGet, "/servers/"+id+"/vnc", nil)
	if err != nil {
		return nil
	}
	vnc := vget(out, "data", "vnc")
	if !isArray(vnc) {
		return nil
	}
	return withDefault(vnc, "enabled", false)
}

func withDefault(v any, key string, value any) phpstr.OrderedObject {
	entries := ventries(v)
	out := phpstr.OrderedObject(entries)
	for _, kv := range entries {
		if kv.Key == key {
			return out
		}
	}
	return append(out, phpstr.KeyValue{Key: key, Value: value})
}

func (v *virtfusion) vncToggle(ctx context.Context, id string, enable bool) (phpstr.OrderedObject, error) {
	action := "disable"
	if enable {
		action = "enable"
	}
	out, err := v.request(ctx, http.MethodPost, "/servers/"+id+"/vnc", map[string]any{"action": action})
	if err != nil {
		return nil, err
	}
	return withDefault(vget(out, "data", "vnc"), "enabled", enable), nil
}

func hasKey(v any, key string) bool {
	for _, kv := range ventries(v) {
		if kv.Key == key {
			return true
		}
	}
	return false
}

func vncSecrets(vnc any) ([]map[string]any, error) {
	if !hasKey(vnc, "hostname") {
		return nil, errors.New(`Undefined array key "hostname"`)
	}
	host := vget(vnc, "hostname")
	if !vtruthy(host) {
		host = vget(vnc, "ip")
	}
	secrets := []map[string]any{}
	if vtruthy(host) {
		value := vstr(host)
		if port := vget(vnc, "port"); vtruthy(port) {
			value += ":" + vstr(port)
		}
		secrets = append(secrets, map[string]any{"label": "VNC address", "value": value})
	}
	if password := vget(vnc, "password"); vtruthy(password) {
		secrets = append(secrets, map[string]any{"label": "VNC password", "value": vstr(password)})
	}
	return secrets, nil
}

type templateOption struct {
	value, label string
	group        any
}

func (v *virtfusion) templateOptions(ctx context.Context, id string) []templateOption {
	out, err := v.request(ctx, http.MethodGet, "/servers/"+id+"/templates", nil)
	if err != nil {
		return nil
	}
	var options []templateOption
	for _, group := range ventries(vget(out, "data")) {
		var name any
		if n := vget(group.Value, "name"); n != nil {
			name = vstr(n)
		}
		for _, t := range ventries(vget(group.Value, "templates")) {
			label := vstr(vget(t.Value, "name")) + " " + vstr(vget(t.Value, "version"))
			if variant := vget(t.Value, "variant"); vtruthy(variant) {
				label += " (" + vstr(variant) + ")"
			}
			options = append(options, templateOption{value: vstr(vget(t.Value, "id")), label: strings.Trim(label, " \t\n\r\x00\x0B"), group: name})
		}
	}
	return options
}

func (v *virtfusion) isAdmin(ctx context.Context, user int64) bool {
	sum := md5.Sum([]byte(v.host))
	key := hex.EncodeToString(sum[:]) + ":" + strconv.FormatInt(user, 10)
	if cached, ok := virtfusionAdmins.Load(key); ok {
		entry := cached.(cachedAdmin)
		if time.Now().Before(entry.expires) {
			return entry.admin
		}
	}
	admin := false
	if out, err := v.request(ctx, http.MethodGet, "/users/"+strconv.FormatInt(user, 10)+"/byExtRelation", nil); err == nil {
		admin = vtruthy(vget(out, "data", "admin"))
	}
	virtfusionAdmins.Store(key, cachedAdmin{admin: admin, expires: time.Now().Add(10 * time.Minute)})
	return admin
}

type cachedAdmin struct {
	admin   bool
	expires time.Time
}

func (v *virtfusion) ssoLink(ctx context.Context, user int64) (string, error) {
	if v.isAdmin(ctx, user) {
		return v.base() + "/admin", nil
	}
	out, err := v.request(ctx, http.MethodPost, "/users/"+strconv.FormatInt(user, 10)+"/authenticationTokens", nil)
	if err != nil {
		return "", err
	}
	endpoint := vget(out, "data", "authentication", "endpoint_complete")
	if endpoint == nil {
		return "", errors.New(`Undefined array key "endpoint_complete"`)
	}
	return v.base() + vstr(endpoint), nil
}

func (v *virtfusion) serverSsoLink(ctx context.Context, user int64, id string) (string, error) {
	if v.isAdmin(ctx, user) {
		return v.base() + "/admin/servers/" + id, nil
	}
	if out, err := v.request(ctx, http.MethodPost, "/users/"+strconv.FormatInt(user, 10)+"/serverAuthenticationTokens/"+id, nil); err == nil {
		if endpoint := vget(out, "data", "authentication", "endpoint_complete"); vtruthy(endpoint) {
			return v.base() + vstr(endpoint), nil
		}
	}
	return v.ssoLink(ctx, user)
}

func (c *Checkout) virtfusionPower(ctx context.Context, s PanelService, signal string) error {
	id, has := serverID(s)
	if !has {
		return errors.New("Server does not exist")
	}
	_, err := c.virtfusionClient(s.Server).request(ctx, http.MethodPost, "/servers/"+id+"/power/"+virtfusionSignals[signal], nil)
	return err
}

func (c *Checkout) virtfusionConsole(ctx context.Context, s PanelService) (*Console, error) {
	id, has := serverID(s)
	if !has {
		return nil, errors.New("Server does not exist")
	}
	v := c.virtfusionClient(s.Server)
	vnc := v.vncDetails(ctx, id)
	if vnc == nil {
		return nil, errors.New("VNC details are not available right now.")
	}
	if !vtruthy(vget(vnc, "enabled")) {
		return nil, nil
	}
	toggled, err := v.vncToggle(ctx, id, true)
	if err != nil {
		return nil, err
	}
	path := vstr(vget(toggled, "wss", "url"))
	if !vtruthy(vget(toggled, "wss", "url")) {
		return nil, nil
	}
	socket := path
	if !schemePrefix.MatchString(path) {
		socket = v.base() + "/" + strings.TrimLeft(path, "/")
	}
	var password any
	if p := vget(toggled, "password"); p != nil {
		password = vstr(p)
	}
	return &Console{Type: "vnc", Socket: httpPrefix.ReplaceAllString(socket, "ws"), Password: password}, nil
}

func (c *Checkout) virtfusionAction(ctx context.Context, s PanelService, action string, input map[string]any) (*ActionResult, error) {
	id, has := serverID(s)
	if !has {
		return nil, errors.New("Server does not exist")
	}
	v := c.virtfusionClient(s.Server)
	switch action {
	case "vnc_enable":
		vnc, err := v.vncToggle(ctx, id, true)
		if err != nil {
			return nil, err
		}
		secrets, err := vncSecrets(vnc)
		if err != nil {
			return nil, err
		}
		return &ActionResult{Message: "VNC is enabled.", Secrets: secrets}, nil
	case "vnc_credentials":
		vnc := v.vncDetails(ctx, id)
		if vnc == nil {
			return nil, errors.New("VNC details are not available right now.")
		}
		secrets, err := vncSecrets(vnc)
		if err != nil {
			return nil, err
		}
		return &ActionResult{Secrets: secrets}, nil
	case "vnc_disable":
		if _, err := v.vncToggle(ctx, id, false); err != nil {
			return nil, err
		}
		return &ActionResult{Message: "VNC is disabled."}, nil
	case "reset_password":
		out, err := v.request(ctx, http.MethodPost, "/servers/"+id+"/resetPassword", map[string]any{"user": "root", "sendMail": false})
		if err != nil {
			return nil, err
		}
		password := vget(out, "data", "expectedPassword")
		if password == nil {
			return nil, errors.New("The password could not be reset.")
		}
		return &ActionResult{Secret: map[string]any{"label": "New root password", "value": password}}, nil
	case "rebuild":
		template := int64(0)
		if raw, ok := input["template"]; ok && raw != nil {
			f, _ := vnum(raw)
			if s, isString := raw.(string); isString {
				f, _ = strconv.ParseFloat(leadingNumber(s), 64)
			}
			template = int64(f)
		}
		available := false
		for _, o := range v.templateOptions(ctx, id) {
			if o.value == strconv.FormatInt(template, 10) {
				available = true
			}
		}
		if !available {
			return nil, errors.New("Please choose an available operating system.")
		}
		if _, err := v.request(ctx, http.MethodPost, "/servers/"+id+"/build", map[string]any{"operatingSystemId": template, "email": true}); err != nil {
			return nil, err
		}
		return &ActionResult{Message: "Reinstall started. This usually takes a few minutes; the new login details are emailed to you."}, nil
	case "sso":
		link, err := v.serverSsoLink(ctx, s.UserID, id)
		if err != nil {
			return nil, err
		}
		return &ActionResult{URL: link}, nil
	}
	return nil, errors.New("Unknown action.")
}

var leadingInt = regexp.MustCompile(`^[ \t\n\r\v\f]*[+-]?\d+`)

func leadingNumber(s string) string {
	m := leadingInt.FindString(s)
	if m == "" {
		return "0"
	}
	return strings.TrimSpace(m)
}

func (c *Checkout) CallFunction(ctx context.Context, extension string, server map[string]any, serviceID, user int64, function string) (string, bool, error) {
	if function != "ssoLink" {
		return "", false, nil
	}
	if extension == bytePanel {
		link, err := c.bytepanelClient(server).loginLink(ctx, serviceID)
		return link, true, err
	}
	if extension != "Virtfusion" {
		return "", false, nil
	}
	link, err := c.virtfusionClient(server).ssoLink(ctx, user)
	return link, true, err
}

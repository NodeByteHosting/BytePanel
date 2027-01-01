package servers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const mib = 1024 * 1024

var ErrUnsupported = errors.New("panel not supported in go")

type PanelService struct {
	ID         int64
	UserID     int64
	Settings   map[string]any
	Properties map[string]*string
	Server     map[string]any
}

type Usage struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Used  any    `json:"used"`
	Limit any    `json:"limit"`
	Unit  string `json:"unit"`
}

type Detail struct {
	Label  string
	Value  string
	Copy   bool
	Secret bool
}

type PanelAction struct {
	ID          string
	Label       string
	Description any
	Danger      bool
	Confirm     any
	Fields      []map[string]any
}

type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type PanelData struct {
	State   string
	Label   any
	Usage   []Usage
	Details []Detail
	Power   []string
	Actions []PanelAction
	Links   []Link
	Console bool
	VNC     bool
}

type Console struct {
	Type     string
	Socket   string
	Token    any
	Password any
}

type ActionResult struct {
	Message any
	Secret  map[string]any
	Secrets []map[string]any
	URL     any
}

func PanelSupported(extension string) bool {
	return extension == "Pterodactyl" || extension == "Virtfusion"
}

func PanelInGo(extension string) bool {
	return extension == "Pterodactyl" || extension == "Virtfusion"
}

type ptero struct {
	host, key, clientKey string
	http                 *http.Client
}

func (c *Checkout) pterodactylClient(server map[string]any) *ptero {
	return &ptero{host: strings.TrimRight(text(server["host"]), "/"), key: text(server["api_key"]), clientKey: text(server["client_api_key"]), http: c.http}
}

func (p *ptero) do(ctx context.Context, method, path, key string, data map[string]any, timeout time.Duration) (map[string]any, int, error) {
	target := p.host + path
	var body io.Reader
	if method == http.MethodGet && len(data) > 0 {
		q := url.Values{}
		for k, v := range data {
			q.Set(k, fmt.Sprint(v))
		}
		target += "?" + q.Encode()
	} else if method != http.MethodGet {
		raw, _ := json.Marshal(data)
		if data == nil {
			raw = []byte("[]")
		}
		body = bytes.NewReader(raw)
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, target, body)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out, resp.StatusCode, nil
}

func errorDetail(payload map[string]any, field string) string {
	list, _ := payload["errors"].([]any)
	if len(list) == 0 {
		return ""
	}
	first, _ := list[0].(map[string]any)
	if s, ok := first[field].(string); ok {
		return s
	}
	return ""
}

func (p *ptero) request(ctx context.Context, method, path string, data map[string]any) (map[string]any, error) {
	out, status, err := p.do(ctx, method, path, p.key, data, 30*time.Second)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		detail := errorDetail(out, "detail")
		if detail == "" {
			detail = errorDetail(out, "code")
		}
		message := "Pterodactyl HTTP " + strconv.Itoa(status) + " on " + strings.SplitN(path, "?", 2)[0]
		if detail != "" {
			message += ": " + detail
		}
		return nil, errors.New(message)
	}
	return out, nil
}

func (p *ptero) client(ctx context.Context, method, path string, data map[string]any) (map[string]any, error) {
	if p.clientKey == "" {
		return nil, errors.New("Power controls are not configured.")
	}
	out, status, err := p.do(ctx, method, path, p.clientKey, data, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		if detail := errorDetail(out, "detail"); detail != "" {
			return nil, errors.New(detail)
		}
		return nil, fmt.Errorf("Pterodactyl request failed (%d)", status)
	}
	return out, nil
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func formatMib(n int64) string {
	if n == 0 {
		return "Unlimited"
	}
	if n >= 1024 {
		return strconv.FormatFloat(math.Round(float64(n)/1024*10)/10, 'f', -1, 64) + " GB"
	}
	return strconv.FormatInt(n, 10) + " MB"
}

func boolFilter(v any) bool {
	switch strings.ToLower(strings.TrimSpace(text(v))) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func intOrNil(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func (c *Checkout) Panel(ctx context.Context, extension string, s PanelService) (*PanelData, error) {
	if extension == "Virtfusion" {
		return c.virtfusionPanel(ctx, s)
	}
	if extension != "Pterodactyl" {
		return nil, ErrUnsupported
	}
	p := c.pterodactylClient(s.Server)
	payload, err := p.request(ctx, http.MethodGet, "/api/application/servers/external/"+strconv.FormatInt(s.ID, 10), map[string]any{"include": "allocations,egg"})
	if err != nil {
		return nil, err
	}
	server := obj(payload["attributes"])
	limits := obj(server["limits"])
	memory, disk, cpu := phpInt(limits["memory"]), phpInt(limits["disk"]), phpInt(limits["cpu"])
	relations := obj(server["relationships"])
	var allocation map[string]any
	if allocs, ok := obj(relations["allocations"])["data"].([]any); ok {
		for _, a := range allocs {
			attrs := obj(obj(a)["attributes"])
			if attrs != nil && idString(attrs["id"]) == idString(server["allocation"]) && server["allocation"] != nil {
				allocation = attrs
				break
			}
		}
	}
	var node map[string]any
	if server["node"] != nil {
		if out, err := p.request(ctx, http.MethodGet, "/api/application/nodes/"+idString(server["node"]), nil); err == nil {
			node = obj(out["attributes"])
		}
	}
	var username string
	if server["user"] != nil {
		if out, err := p.request(ctx, http.MethodGet, "/api/application/users/"+idString(server["user"]), nil); err == nil {
			username = text(obj(out["attributes"])["username"])
		}
	}
	identifier := text(server["identifier"])
	var live map[string]any
	if p.clientKey != "" {
		if out, err := p.client(ctx, http.MethodGet, "/api/client/servers/"+identifier+"/resources", nil); err == nil {
			live = obj(out["attributes"])
		}
	}

	state := "unknown"
	status := text(server["status"])
	switch {
	case server["suspended"] == true:
		state = "suspended"
	case status == "installing" || status == "install_failed" || status == "reinstall_failed" || status == "restoring_backup":
		state = "installing"
	case live == nil:
		state = "unknown"
	default:
		switch text(live["current_state"]) {
		case "running":
			state = "running"
		case "starting":
			state = "starting"
		case "stopping":
			state = "stopping"
		case "offline":
			state = "stopped"
		}
	}

	data := &PanelData{State: state, Usage: []Usage{}, Details: []Detail{}, Power: []string{}, Actions: []PanelAction{}}
	if live != nil {
		r := obj(live["resources"])
		data.Usage = []Usage{
			{Key: "cpu", Label: "CPU", Used: phpFloat(math.Round(number(r["cpu_absolute"])*10) / 10), Limit: intOrNil(cpu), Unit: "percent"},
			{Key: "memory", Label: "Memory", Used: phpInt(r["memory_bytes"]), Limit: intOrNil(memory * mib), Unit: "bytes"},
			{Key: "disk", Label: "Disk", Used: phpInt(r["disk_bytes"]), Limit: intOrNil(disk * mib), Unit: "bytes"},
			{Key: "network_in", Label: "Network in", Used: phpInt(r["network_rx_bytes"]), Unit: "bytes"},
			{Key: "network_out", Label: "Network out", Used: phpInt(r["network_tx_bytes"]), Unit: "bytes"},
			{Key: "uptime", Label: "Uptime", Used: phpInt(r["uptime"]), Unit: "ms"},
		}
	}
	if allocation != nil && !boolFilter(s.Settings["hide_connection"]) {
		ip := text(allocation["ip_alias"])
		if ip == "" {
			ip = text(allocation["ip"])
		}
		data.Details = append(data.Details, Detail{Label: "Connection", Value: ip + ":" + idString(allocation["port"]), Copy: true})
	}
	if name := text(obj(obj(relations["egg"])["attributes"])["name"]); name != "" {
		data.Details = append(data.Details, Detail{Label: labelOr(s.Settings["egg_label"], "Game"), Value: name})
	}
	data.Details = append(data.Details, Detail{Label: "Memory", Value: formatMib(memory)}, Detail{Label: "Disk", Value: formatMib(disk)})
	cpuLabel := "Unlimited"
	if cpu != 0 {
		cpuLabel = strconv.FormatInt(cpu, 10) + "%"
	}
	data.Details = append(data.Details, Detail{Label: "CPU limit", Value: cpuLabel})
	features := obj(server["feature_limits"])
	if v, ok := features["databases"]; ok && v != nil {
		data.Details = append(data.Details, Detail{Label: "Databases", Value: idString(v)})
	}
	if v, ok := features["backups"]; ok && v != nil {
		data.Details = append(data.Details, Detail{Label: "Backups", Value: idString(v)})
	}
	if node != nil && username != "" {
		port := "2022"
		if v, ok := node["daemon_sftp"]; ok && v != nil {
			port = idString(v)
		}
		data.Details = append(data.Details,
			Detail{Label: "SFTP address", Value: "sftp://" + text(node["fqdn"]) + ":" + port, Copy: true},
			Detail{Label: "SFTP username", Value: username + "." + identifier, Copy: true})
	}
	manageable := state != "suspended" && state != "installing"
	if manageable && live != nil {
		data.Power = []string{"start", "stop", "restart", "kill"}
	}
	if manageable {
		data.Actions = []PanelAction{{ID: "reinstall", Label: "Reinstall server", Description: "Runs the game installer again. Your files may be overwritten.", Danger: true,
			Confirm: "Reinstalling can overwrite or delete files on the server. Continue?"}}
	}
	data.Links = []Link{{Label: "Open game panel", URL: p.host + "/server/" + identifier}}
	data.Console = manageable && p.clientKey != ""
	return data, nil
}

func (c *Checkout) Power(ctx context.Context, extension string, s PanelService, signal string) error {
	if extension == "Virtfusion" {
		return c.virtfusionPower(ctx, s, signal)
	}
	if extension != "Pterodactyl" {
		return ErrUnsupported
	}
	p := c.pterodactylClient(s.Server)
	out, err := p.request(ctx, http.MethodGet, "/api/application/servers/external/"+strconv.FormatInt(s.ID, 10), nil)
	if err != nil {
		return err
	}
	_, err = p.client(ctx, http.MethodPost, "/api/client/servers/"+text(obj(out["attributes"])["identifier"])+"/power", map[string]any{"signal": signal})
	return err
}

func (c *Checkout) Console(ctx context.Context, extension string, s PanelService) (*Console, error) {
	if extension == "Virtfusion" {
		return c.virtfusionConsole(ctx, s)
	}
	if extension != "Pterodactyl" {
		return nil, ErrUnsupported
	}
	p := c.pterodactylClient(s.Server)
	out, err := p.request(ctx, http.MethodGet, "/api/application/servers/external/"+strconv.FormatInt(s.ID, 10), nil)
	if err != nil {
		return nil, err
	}
	ws, err := p.client(ctx, http.MethodGet, "/api/client/servers/"+text(obj(out["attributes"])["identifier"])+"/websocket", nil)
	if err != nil {
		return nil, err
	}
	d := obj(ws["data"])
	if text(d["socket"]) == "" || text(d["token"]) == "" {
		return nil, nil
	}
	return &Console{Type: "terminal", Socket: text(d["socket"]), Token: d["token"]}, nil
}

func (c *Checkout) Action(ctx context.Context, extension string, s PanelService, action string, input map[string]any) (*ActionResult, error) {
	if extension == "Virtfusion" {
		return c.virtfusionAction(ctx, s, action, input)
	}
	if extension != "Pterodactyl" {
		return nil, ErrUnsupported
	}
	if action != "reinstall" {
		return nil, errors.New("Unknown action.")
	}
	p := c.pterodactylClient(s.Server)
	out, err := p.request(ctx, http.MethodGet, "/api/application/servers/external/"+strconv.FormatInt(s.ID, 10), nil)
	if err != nil {
		return nil, errors.New("Server not found")
	}
	id := obj(out["attributes"])["id"]
	if id == nil || id == false {
		return nil, errors.New("Pterodactyl HTTP 404 on /api/application/servers/false/reinstall")
	}
	if _, err := p.request(ctx, http.MethodPost, "/api/application/servers/"+idString(id)+"/reinstall", nil); err != nil {
		return nil, err
	}
	return &ActionResult{Message: "Reinstall started. The server will be back in a few minutes."}, nil
}

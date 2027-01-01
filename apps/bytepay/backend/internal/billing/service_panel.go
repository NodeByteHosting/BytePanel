package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var (
	panelCache  sync.Map
	httpURL     = regexp.MustCompile(`(?i)^https?://`)
	socketURL   = regexp.MustCompile(`(?i)^wss?://`)
	powerSignal = []string{"start", "stop", "restart", "kill"}
)

type cachedPanel struct {
	data    *servers.PanelData
	expires time.Time
}

func (h *Handlers) WithServers(c *servers.Checkout) *Handlers {
	h.servers = c
	return h
}

type panelTarget struct {
	id        int64
	status    string
	extension string
	service   servers.PanelService
}

func (h *Handlers) panelTarget(w http.ResponseWriter, r *http.Request) (*panelTarget, bool) {
	ctx := r.Context()
	raw := r.PathValue("service")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		notFound(w, `App\Models\Service`, raw)
		return nil, false
	}
	t := &panelTarget{id: id}
	var productID int64
	var serverID sql.NullInt64
	err = h.db.QueryRowContext(ctx, `SELECT s.status, s.product_id, p.server_id FROM services s LEFT JOIN products p ON p.id = s.product_id WHERE s.user_id = ? AND s.id = ?`, userID(r), id).
		Scan(&t.status, &productID, &serverID)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w, `App\Models\Service`, strconv.FormatInt(id, 10))
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	if serverID.Valid {
		var extension string
		err := h.db.QueryRowContext(ctx, `SELECT extension FROM extensions WHERE id = ? AND type = 'server' AND deleted_at IS NULL`, serverID.Int64).Scan(&extension)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			h.fail(w, err)
			return nil, false
		}
		if servers.PanelSupported(extension) {
			t.extension = extension
		}
	}
	if t.extension == "" {
		return t, true
	}
	if !servers.PanelInGo(t.extension) || h.servers == nil {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	server, err := h.settings.For(ctx, `App\Models\Server`, serverID.Int64)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	product, err := h.settings.For(ctx, productMorph, productID)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	_, merged, err := h.serviceProperties(ctx, id)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	t.service = servers.PanelService{ID: id, UserID: userID(r), Settings: product, Properties: merged, Server: server}
	return t, true
}

func (h *Handlers) isStaff(ctx context.Context, user int64) bool {
	var staff bool
	_ = h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = ?)`, user).Scan(&staff)
	return staff
}

func presentPanel(p *servers.PanelData, manageable bool) map[string]any {
	details := []any{}
	for _, d := range p.Details {
		details = append(details, map[string]any{"label": d.Label, "value": d.Value, "copy": d.Copy, "secret": d.Secret})
	}
	power := []string{}
	actions := []any{}
	if manageable {
		power = append(power, p.Power...)
		for _, a := range p.Actions {
			fields := []map[string]any{}
			fields = append(fields, a.Fields...)
			actions = append(actions, map[string]any{"id": a.ID, "label": a.Label, "description": a.Description, "danger": a.Danger, "confirm": a.Confirm, "fields": fields})
		}
	}
	links := []servers.Link{}
	for _, l := range p.Links {
		if httpURL.MatchString(l.URL) {
			links = append(links, l)
		}
	}
	consoleType := "terminal"
	if p.VNC {
		consoleType = "vnc"
	}
	return map[string]any{
		"supported": true, "available": true,
		"status": map[string]any{"state": p.State, "label": p.Label},
		"usage":  p.Usage, "details": details, "power": power, "actions": actions,
		"console": manageable && p.Console, "console_type": consoleType, "links": links,
		"refreshed_at": laravel.TimestampOf(time.Now()),
	}
}

func (h *Handlers) loadPanel(ctx context.Context, t *panelTarget) (*servers.PanelData, error) {
	if v, ok := panelCache.Load(t.id); ok {
		if c := v.(cachedPanel); time.Now().Before(c.expires) {
			return c.data, nil
		}
	}
	data, err := h.servers.Panel(ctx, t.extension, t.service)
	if err != nil {
		return nil, err
	}
	panelCache.Store(t.id, cachedPanel{data: data, expires: time.Now().Add(10 * time.Second)})
	return data, nil
}

func (h *Handlers) ServicePanel(w http.ResponseWriter, r *http.Request) {
	t, ok := h.panelTarget(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if t.extension == "" || (t.status != "active" && t.status != "suspended") {
		laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"supported": false}})
		return
	}
	data, err := h.loadPanel(ctx, t)
	if err != nil {
		h.log.Warn("service panel unavailable", "service", t.id, "error", err)
		var message any
		if h.isStaff(ctx, userID(r)) {
			message = err.Error()
		}
		laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"supported": true, "available": false, "error": message}})
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": presentPanel(data, t.status == "active")})
}

func (h *Handlers) activePanel(w http.ResponseWriter, r *http.Request, t *panelTarget) (*servers.PanelData, bool) {
	if t.status != "active" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service is not active.", "not_active")
		return nil, false
	}
	if t.extension == "" {
		laravel.WriteError(w, http.StatusNotFound, "This service has no management options.", "not_supported")
		return nil, false
	}
	data, err := h.servers.Panel(r.Context(), t.extension, t.service)
	if err != nil {
		laravel.WriteError(w, http.StatusServiceUnavailable, "The server panel is unavailable right now. Please try again shortly.", "panel_unavailable")
		return nil, false
	}
	return data, true
}

func (h *Handlers) ServicePower(w http.ResponseWriter, r *http.Request) {
	t, ok := h.panelTarget(w, r)
	if !ok {
		return
	}
	input := laravel.ReadInput(r)
	signalValue, _ := laravel.Field(input, "signal")
	signal, _ := signalValue.(string)
	errs := validate.New(r.Context())
	if signalValue == nil {
		errs.Add("signal", "required", nil)
	} else if !slices.Contains(powerSignal, signal) {
		errs.Add("signal", "in", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	data, ok := h.activePanel(w, r, t)
	if !ok {
		return
	}
	if !slices.Contains(data.Power, signal) {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "That power action is not available right now.", "power_unavailable")
		return
	}
	if err := h.servers.Power(r.Context(), t.extension, t.service, signal); err != nil {
		h.log.Error("panel power failed", "service", t.id, "error", err)
		laravel.WriteError(w, http.StatusBadGateway, "The server did not accept the request. Please try again.", "panel_error")
		return
	}
	panelCache.Delete(t.id)
	laravel.WriteJSON(w, http.StatusOK, map[string]string{"message": "Signal sent."})
}

func (h *Handlers) ServicePanelAction(w http.ResponseWriter, r *http.Request) {
	t, ok := h.panelTarget(w, r)
	if !ok {
		return
	}
	data, ok := h.activePanel(w, r, t)
	if !ok {
		return
	}
	action := r.PathValue("action")
	var definition *servers.PanelAction
	for i := range data.Actions {
		if data.Actions[i].ID == action {
			definition = &data.Actions[i]
		}
	}
	if definition == nil {
		laravel.WriteError(w, http.StatusForbidden, "That action is not available.", "action_unavailable")
		return
	}
	input, ok := actionInput(w, r, definition.Fields)
	if !ok {
		return
	}
	result, err := h.servers.Action(r.Context(), t.extension, t.service, action, input)
	if err != nil {
		h.log.Error("panel action failed", "service", t.id, "error", err)
		message := err.Error()
		if message == "" {
			message = "The action failed. Please try again."
		}
		laravel.WriteError(w, http.StatusBadGateway, message, "panel_error")
		return
	}
	panelCache.Delete(t.id)
	secrets := []any{}
	for _, s := range result.Secrets {
		secrets = append(secrets, map[string]any{"label": s["label"], "value": s["value"]})
	}
	if len(result.Secrets) == 0 && result.Secret != nil {
		secrets = append(secrets, map[string]any{"label": result.Secret["label"], "value": result.Secret["value"]})
	}
	var link any
	if s, ok := result.URL.(string); ok && httpURL.MatchString(s) {
		link = s
	}
	var secret any
	if result.Secret != nil {
		secret = result.Secret
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"message": result.Message, "secret": secret, "secrets": secrets, "url": link}})
}

func (h *Handlers) ServiceConsole(w http.ResponseWriter, r *http.Request) {
	t, ok := h.panelTarget(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if t.status != "active" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This service is not active.", "not_active")
		return
	}
	if t.extension == "" {
		laravel.WriteError(w, http.StatusNotFound, "This service has no console.", "not_supported")
		return
	}
	console, err := h.servers.Console(ctx, t.extension, t.service)
	if err != nil {
		message := "The console is unavailable right now. Please try again shortly."
		if h.isStaff(ctx, userID(r)) {
			message = "Console error: " + err.Error()
		}
		laravel.WriteError(w, http.StatusBadGateway, message, "panel_error")
		return
	}
	if console == nil || !socketURL.MatchString(console.Socket) {
		laravel.WriteError(w, http.StatusNotFound, "This service has no console.", "not_supported")
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"type": console.Type, "socket": console.Socket, "token": console.Token, "password": console.Password}})
}

func actionInput(w http.ResponseWriter, r *http.Request, fields []map[string]any) (map[string]any, bool) {
	body := laravel.ReadInput(r)
	nested, _ := laravel.Field(body, "input")
	submitted, _ := nested.(phpstr.OrderedObject)
	errs := validate.New(r.Context())
	input := map[string]any{}
	for _, field := range fields {
		name, _ := field["name"].(string)
		key := "input." + name
		value, present := laravel.Field(submitted, name)
		required, _ := field["required"].(bool)
		if required && !filledInput(value) {
			errs.Add(key, "required", nil)
			continue
		}
		if !present {
			continue
		}
		input[name] = value
		if !required && value == nil {
			continue
		}
		str, isString := value.(string)
		if !isString {
			errs.Add(key, "string", nil)
		}
		switch t := value.(type) {
		case phpstr.OrderedObject:
			if len(t) > 255 {
				errs.Add(key, "max.array", map[string]string{"max": "255"})
			}
		case []any:
			if len(t) > 255 {
				errs.Add(key, "max.array", map[string]string{"max": "255"})
			}
		default:
			if !isString {
				str = scalarText(value)
			}
			if utf8.RuneCountInString(str) > 255 {
				errs.Add(key, "max.string", map[string]string{"max": "255"})
			}
		}
		if kind, _ := field["type"].(string); kind == "select" {
			options, _ := field["options"].([]map[string]any)
			if !inOptions(value, options) {
				errs.Add(key, "in", nil)
			}
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	return input, true
}

func filledInput(value any) bool {
	switch t := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(t) != ""
	case phpstr.OrderedObject:
		return len(t) > 0
	case []any:
		return len(t) > 0
	}
	return true
}

func scalarText(value any) string {
	switch t := value.(type) {
	case bool:
		if t {
			return "1"
		}
		return ""
	case json.Number:
		return t.String()
	case string:
		return t
	}
	return ""
}

func inOptions(value any, options []map[string]any) bool {
	switch value.(type) {
	case phpstr.OrderedObject, []any:
		return false
	}
	text := scalarText(value)
	for _, o := range options {
		option := fmt.Sprint(o["value"])
		if option == text {
			return true
		}
		a, errA := strconv.ParseFloat(strings.TrimSpace(option), 64)
		b, errB := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if errA == nil && errB == nil && a == b && option != "" && text != "" {
			return true
		}
	}
	return false
}

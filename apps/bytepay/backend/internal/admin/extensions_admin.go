package admin

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/migrate"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

//go:embed extension_definitions.json
var extensionDefinitionsJSON []byte

type extensionMeta struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Version     *string `json:"version"`
	Author      *string `json:"author"`
	URL         *string `json:"url"`
	Icon        *string `json:"icon"`
}

type extensionDef struct {
	Type   string         `json:"type"`
	Kind   string         `json:"kind"`
	Name   string         `json:"name"`
	Meta   *extensionMeta `json:"meta"`
	Hooks  []string       `json:"hooks"`
	Fields []settingDef   `json:"fields"`
}

var extensionDefinitions = func() []extensionDef {
	var list []extensionDef
	if err := json.Unmarshal(extensionDefinitionsJSON, &list); err != nil {
		panic(err)
	}
	return list
}()

var extensionTypes = []string{"gateway", "server", "other"}

var extensionResources = map[string]string{"gateway": "gateways", "server": "servers", "other": "extensions"}

var extensionMorphs = map[string]string{"gateway": `App\Models\Gateway`, "server": `App\Models\Server`, "other": `App\Models\Extension`}

func findDefinition(kind, name string) *extensionDef {
	for i := range extensionDefinitions {
		if extensionDefinitions[i].Type == kind && extensionDefinitions[i].Name == name {
			return &extensionDefinitions[i]
		}
	}
	return nil
}

func (d *extensionDef) has(hook string) bool {
	return d != nil && slices.Contains(d.Hooks, hook)
}

func (d *extensionDef) definitions() []settingDef {
	if d == nil {
		return nil
	}
	return d.Fields
}

var httpURL = regexp.MustCompile(`(?i)^https?://`)
var iconURL = regexp.MustCompile(`(?i)^(data:image/|https://)`)

func strOrNil(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func describeExtension(kind, name string) phpstr.OrderedObject {
	def := findDefinition(kind, name)
	var meta *extensionMeta
	if def != nil {
		meta = def.Meta
	}
	display := any(name)
	var description, version, author, url, icon any
	if meta != nil {
		if v := strOrNil(meta.Name); v != nil {
			display = v
		}
		description, version, author = strOrNil(meta.Description), strOrNil(meta.Version), strOrNil(meta.Author)
		if v, ok := strOrNil(meta.URL).(string); ok && httpURL.MatchString(v) {
			url = v
		}
		if v, ok := strOrNil(meta.Icon).(string); ok && iconURL.MatchString(v) {
			icon = v
		}
	}
	return phpstr.OrderedObject{
		{Key: "extension", Value: name}, {Key: "display_name", Value: display}, {Key: "description", Value: description},
		{Key: "version", Value: version}, {Key: "author", Value: author}, {Key: "url", Value: url}, {Key: "icon", Value: icon},
	}
}

type extensionRow struct {
	id        int64
	name      string
	extension string
	kind      string
	enabled   bool
	updated   sql.NullString
}

func (h *Handlers) extensionQuery(kind string) string {
	base := "SELECT id, name, extension, type, enabled, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM extensions WHERE deleted_at IS NULL"
	if kind == "other" {
		return base + " AND type NOT IN ('gateway', 'server')"
	}
	return base + " AND type = '" + kind + "'"
}

func scanExtension(row interface{ Scan(...any) error }) (*extensionRow, error) {
	var e extensionRow
	err := row.Scan(&e.id, &e.name, &e.extension, &e.kind, &e.enabled, &e.updated)
	return &e, err
}

func (h *Handlers) extensionDefFor(kind string, e *extensionRow) *extensionDef {
	if kind == "other" {
		for i := range extensionDefinitions {
			if extensionDefinitions[i].Type == "other" && extensionDefinitions[i].Name == e.extension {
				return &extensionDefinitions[i]
			}
		}
		return nil
	}
	return findDefinition(kind, e.extension)
}

func (h *Handlers) extensionSummary(kind string, e *extensionRow) phpstr.OrderedObject {
	return append(phpstr.OrderedObject{{Key: "id", Value: e.id}, {Key: "name", Value: e.name}, {Key: "enabled", Value: e.enabled}}, describeExtension(kind, e.extension)...)
}

func (h *Handlers) authorizeExtensionType(w http.ResponseWriter, r *http.Request, kind, action string) bool {
	if !slices.Contains(extensionTypes, kind) {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return false
	}
	return authorize(w, r, "admin."+extensionResources[kind]+"."+action)
}

func (h *Handlers) storedExtensionSettings(ctx context.Context, kind string, id int64) (map[string]any, error) {
	morph := extensionMorphs[kind]
	if kind == "other" {
		morph = `App\Models\Extension`
	}
	values, err := h.settings.For(ctx, morph, id)
	if values == nil {
		values = map[string]any{}
	}
	return values, err
}

func (h *Handlers) productsCount(ctx context.Context, server int64) (int64, error) {
	var n int64
	err := h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE server_id = ?", server).Scan(&n)
	return n, err
}

func (h *Handlers) Extensions(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "viewAny") {
		return
	}
	ctx := r.Context()
	var installed []*extensionRow
	err := h.each(ctx, h.extensionQuery(kind)+" ORDER BY name", nil, func(rows *sql.Rows) error {
		e, err := scanExtension(rows)
		if err != nil {
			return err
		}
		installed = append(installed, e)
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	counts := map[int64]int64{}
	if kind == "server" {
		err := h.each(ctx, "SELECT server_id, COUNT(*) FROM products WHERE server_id IS NOT NULL GROUP BY server_id", nil, func(rows *sql.Rows) error {
			var id, n int64
			if err := rows.Scan(&id, &n); err != nil {
				return err
			}
			counts[id] = n
			return nil
		})
		if err != nil {
			h.fail(w, err)
			return
		}
	}
	list := []any{}
	configured := map[string]bool{}
	for _, e := range installed {
		configured[e.extension] = true
		summary := h.extensionSummary(kind, e)
		var count any
		if kind == "server" {
			count = counts[e.id]
		}
		list = append(list, append(summary, phpstr.KeyValue{Key: "products_count", Value: count}))
	}
	available := []any{}
	if kind == "other" {
		all := map[string]bool{}
		err := h.each(ctx, "SELECT extension FROM extensions WHERE deleted_at IS NULL", nil, func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			all[name] = true
			return nil
		})
		if err != nil {
			h.fail(w, err)
			return
		}
		for _, d := range extensionDefinitions {
			if d.Type == "other" && !all[d.Name] {
				available = append(available, describeExtension("other", d.Name))
			}
		}
	} else {
		for _, d := range extensionDefinitions {
			if d.Type != kind || (kind == "gateway" && configured[d.Name]) {
				continue
			}
			available = append(available, describeExtension(kind, d.Name))
		}
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "installed", Value: list}, {Key: "available", Value: available}}}})
}

func (h *Handlers) findExtension(w http.ResponseWriter, r *http.Request, kind string, raw string) (*extensionRow, bool) {
	e, err := scanExtension(h.db.QueryRowContext(r.Context(), h.extensionQuery(kind)+" AND id = ? LIMIT 1", raw))
	if errors.Is(err, sql.ErrNoRows) {
		model := map[string]string{"gateway": "Gateway", "server": "Server", "other": "Extension"}[kind]
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\`+model+`] `+raw, "")
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return e, true
}

func (h *Handlers) extensionShow(r *http.Request, kind string, e *extensionRow) (phpstr.OrderedObject, error) {
	ctx := r.Context()
	stored, err := h.storedExtensionSettings(ctx, kind, e.id)
	if err != nil {
		return nil, err
	}
	def := h.extensionDefFor(kind, e)
	var fields any
	if def == nil {
		fields = []any{phpstr.OrderedObject{{Key: "name", Value: "__error"}, {Key: "type", Value: "error"}, {Key: "label", Value: "This extension could not load its settings."}, {Key: "description", Value: "Class not found"}}}
	} else {
		presented, err := h.presentSettingFields(ctx, def.definitions(), stored)
		if err != nil {
			return nil, err
		}
		fields = presented
	}
	out := h.extensionSummary(kind, e)
	out = append(out, phpstr.KeyValue{Key: "fields", Value: fields}, phpstr.KeyValue{Key: "testable", Value: kind == "server" && def.has("testConfig")})
	var count any
	if kind == "server" {
		n, err := h.productsCount(ctx, e.id)
		if err != nil {
			return nil, err
		}
		count = n
	}
	return append(out, phpstr.KeyValue{Key: "products_count", Value: count}), nil
}

func (h *Handlers) writeExtension(w http.ResponseWriter, r *http.Request, kind string, id int64, status int) {
	e, ok := h.findExtension(w, r, kind, strconv.FormatInt(id, 10))
	if !ok {
		return
	}
	body, err := h.extensionShow(r, kind, e)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, status, phpstr.OrderedObject{{Key: "data", Value: body}})
}

func (h *Handlers) Extension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "viewAny") {
		return
	}
	e, ok := h.findExtension(w, r, kind, r.PathValue("extension"))
	if !ok {
		return
	}
	h.writeExtension(w, r, kind, e.id, http.StatusOK)
}

func mergeExtensionSecrets(defs []settingDef, stored map[string]any, submitted phpstr.OrderedObject) map[string]any {
	values := map[string]any{}
	for k, v := range stored {
		values[k] = v
	}
	for _, kv := range submitted {
		secret := false
		for _, d := range defs {
			if d.Name == kv.Key && d.secret() {
				secret = true
			}
		}
		if secret && (kv.Value == nil || kv.Value == "") && phpFilled(stored[kv.Key]) {
			continue
		}
		values[kv.Key] = kv.Value
	}
	return values
}

func settingsInput(errs *validate.Errors, input phpstr.OrderedObject) phpstr.OrderedObject {
	raw, present := laravel.Field(input, "settings")
	if !present {
		return nil
	}
	switch v := raw.(type) {
	case phpstr.OrderedObject:
		return v
	case []any:
		out := phpstr.OrderedObject{}
		for i, item := range v {
			out = append(out, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
		}
		return out
	case nil:
		errs.Add("settings", "array", nil)
	default:
		errs.Add("settings", "array", nil)
	}
	return nil
}

func (h *Handlers) uniqueExtensionName(ctx context.Context, errs *validate.Errors, kind, name string, ignore int64) error {
	query := "SELECT EXISTS (SELECT 1 FROM extensions WHERE name = ? AND deleted_at IS NULL AND id != ?"
	args := []any{name, ignore}
	if kind != "other" {
		query += " AND type = ?"
		args = append(args, kind)
	}
	var taken bool
	if err := h.db.QueryRowContext(ctx, query+")", args...).Scan(&taken); err != nil {
		return err
	}
	if taken {
		errs.Add("name", "unique", nil)
	}
	return nil
}

func extensionNameRule(errs *validate.Errors, input phpstr.OrderedObject) (string, bool) {
	f := lookup(input, "name")
	switch v := f.value.(type) {
	case nil:
		errs.Add("name", "required", nil)
	case string:
		if strings.TrimSpace(v) == "" {
			errs.Add("name", "required", nil)
			return "", false
		}
		if utf8.RuneCountInString(v) > 255 {
			errs.Add("name", "max.string", map[string]string{"max": "255"})
		}
		return v, true
	default:
		if isBlank(v) {
			errs.Add("name", "required", nil)
		} else {
			errs.Add("name", "string", nil)
		}
	}
	return "", false
}

func (h *Handlers) ExtensionSchema(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "viewAny") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	name := requiredString(errs, input, "extension", 255)
	idField := lookup(input, "id")
	if idField.present && !isBlank(idField.value) {
		if _, ok := lgInteger(idField.value); !ok {
			errs.Add("id", "integer", nil)
		}
	}
	values := lookup(input, "values")
	submitted := phpstr.OrderedObject{}
	if values.present {
		if items, ok := entries(values.value); ok {
			submitted = items
		} else {
			errs.Add("values", "array", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	def := findDefinition(kind, name.text())
	if def == nil {
		single := validate.New(ctx)
		single.AddMessage("extension", "extension", "Unknown extension.")
		single.Write(w)
		return
	}
	stored := map[string]any{}
	if idField.present && !isBlank(idField.value) {
		e, ok := h.findExtension(w, r, kind, phpLooseString(idField.value))
		if !ok {
			return
		}
		var err error
		if stored, err = h.storedExtensionSettings(ctx, kind, e.id); err != nil {
			h.fail(w, err)
			return
		}
	}
	merged := mergeExtensionSecrets(def.definitions(), stored, submitted)
	fields, err := h.presentSettingFields(ctx, def.definitions(), merged)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "fields", Value: fields}}}})
}

func (h *Handlers) persistExtensionSettings(c *catalogTx, kind string, id int64, defs []settingDef, values map[string]any) error {
	morph := extensionMorphs[kind]
	if kind == "other" {
		morph = `App\Models\Extension`
	}
	return h.persistSettings(c, morph, id, defs, values, "placeholder")
}

func (h *Handlers) persistSettings(c *catalogTx, morph string, id int64, defs []settingDef, values map[string]any, skip ...string) error {
	ctx := c.r.Context()
	for _, d := range defs {
		if slices.Contains(skip, d.Type) {
			continue
		}
		dbType := d.DatabaseType
		if dbType == "" {
			dbType = "string"
		}
		saved, err := h.settingValue(storableSetting(values[d.Name]), dbType, d.Encrypted)
		if err != nil {
			return err
		}
		redact := func(v any) any {
			if d.Encrypted {
				return redactRight(v)
			}
			return v
		}
		var existing storedSetting
		err = c.tx.QueryRowContext(ctx, "SELECT id, value, type, encrypted FROM settings WHERE `key` = ? AND settingable_id = ? AND settingable_type = ? ORDER BY id LIMIT 1", d.Name, id, morph).
			Scan(&existing.id, &existing.value, &existing.kind, &existing.encrypted)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := c.tx.ExecContext(ctx, "INSERT INTO settings (`key`, settingable_id, settingable_type, type, value, encrypted, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
				d.Name, id, morph, dbType, saved.value, d.Encrypted, nowIn(h.location), nowIn(h.location))
			if err != nil {
				return err
			}
			newID, _ := res.LastInsertId()
			if err := c.audit(audit.Entry{Event: "created", AuditableType: settingMorph, AuditableID: newID, New: phpstr.OrderedObject{
				{Key: "key", Value: d.Name}, {Key: "settingable_id", Value: id}, {Key: "settingable_type", Value: morph},
				{Key: "type", Value: dbType}, {Key: "value", Value: redact(saved.auditable)}, {Key: "encrypted", Value: d.Encrypted}, {Key: "id", Value: newID},
			}}); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		var original any
		if existing.value.Valid {
			original = existing.value.String
		}
		oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
		var sets []string
		var args []any
		dirtyValue := saved.auditable
		if d.Encrypted {
			dirtyValue = saved.value
		}
		if attributeDirty(dirtyValue, original) {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "value", Value: redact(h.auditOriginal(original, existing.encrypted))})
			newValues = append(newValues, phpstr.KeyValue{Key: "value", Value: redact(saved.auditable)})
			sets = append(sets, "value = ?")
			args = append(args, saved.value)
		}
		if existing.kind != dbType {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "type", Value: existing.kind})
			newValues = append(newValues, phpstr.KeyValue{Key: "type", Value: dbType})
			sets = append(sets, "type = ?")
			args = append(args, dbType)
		}
		if existing.encrypted != d.Encrypted {
			oldValues = append(oldValues, phpstr.KeyValue{Key: "encrypted", Value: boolInt(existing.encrypted)})
			newValues = append(newValues, phpstr.KeyValue{Key: "encrypted", Value: d.Encrypted})
			sets = append(sets, "encrypted = ?")
			args = append(args, d.Encrypted)
		}
		if len(sets) == 0 {
			continue
		}
		args = append(args, nowIn(h.location), existing.id)
		if _, err := c.tx.ExecContext(ctx, "UPDATE settings SET "+strings.Join(sets, ", ")+", updated_at = ? WHERE id = ?", args...); err != nil {
			return err
		}
		if err := c.audit(audit.Entry{Event: "updated", AuditableType: settingMorph, AuditableID: existing.id, Old: oldValues, New: newValues}); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handlers) WithDiscordUninstall(uninstall func(ctx context.Context) error) *Handlers {
	h.discordUninstall = uninstall
	return h
}

func (h *Handlers) WithDiscordCommands(register func(ctx context.Context) error) *Handlers {
	h.discordCommands = register
	return h
}

func (h *Handlers) runExtensionHook(r *http.Request, kind string, id int64, extension, hook string) {
	if extension == "Discord" && hook == "updated" && h.discordCommands != nil {
		if err := h.discordCommands(r.Context()); err != nil {
			h.log.Warn("discord command registration failed", "error", err)
		}
		return
	}
	if extension != "Stripe" || (hook != "enabled" && hook != "updated") || h.gateways == nil || h.gateways.stripe == nil {
		return
	}
	ctx := r.Context()
	cfg, err := h.settings.For(ctx, `App\Models\Gateway`, id)
	if err != nil {
		h.log.Warn("stripe webhook setup failed", "error", err)
		return
	}
	stored, _ := cfg["stripe_webhook_secret"].(string)
	secret, created, err := h.gateways.stripe.EnsureWebhook(ctx, cfg, strings.TrimRight(h.appURL, "/")+"/extensions/stripe/webhook", stored)
	if err != nil {
		h.log.Warn("stripe webhook setup failed", "error", err)
		return
	}
	if !created {
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.log.Warn("stripe webhook secret not saved", "error", err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	if err := h.persistExtensionSettings(c, "gateway", id, []settingDef{{Name: "stripe_webhook_secret", Type: "text"}}, map[string]any{"stripe_webhook_secret": secret}); err != nil {
		h.log.Warn("stripe webhook secret not saved", "error", err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.log.Warn("stripe webhook secret not saved", "error", err)
	}
}

func (h *Handlers) validateExtensionSettings(w http.ResponseWriter, r *http.Request, errs *validate.Errors, def *extensionDef, values, stored map[string]any) bool {
	if err := h.validateSettingFields(r.Context(), errs, def.definitions(), values, stored); errors.Is(err, errUnsupportedSettingRule) {
		reqctx.ToLaravel(w, r)
		return false
	} else if err != nil {
		h.fail(w, err)
		return false
	}
	if errs.Failed() {
		errs.Write(w)
		return false
	}
	return true
}

func (h *Handlers) StoreExtension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if kind == "other" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Install new extensions from Filament.", "")
		return
	}
	if !h.authorizeExtensionType(w, r, kind, "create") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	extension := requiredString(errs, input, "extension", 255)
	name, nameOK := extensionNameRule(errs, input)
	if nameOK {
		if err := h.uniqueExtensionName(ctx, errs, kind, name, 0); err != nil {
			h.fail(w, err)
			return
		}
	}
	submitted := settingsInput(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	def := findDefinition(kind, extension.text())
	if def == nil {
		single := validate.New(ctx)
		single.AddMessage("extension", "extension", "Unknown extension.")
		single.Write(w)
		return
	}
	if kind == "gateway" {
		var taken bool
		if err := h.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM extensions WHERE extension = ? AND type = 'gateway' AND deleted_at IS NULL)", def.Name).Scan(&taken); err != nil {
			h.fail(w, err)
			return
		}
		if taken {
			single := validate.New(ctx)
			single.Add("extension", "unique", nil)
			single.Write(w)
			return
		}
	}
	values := mergeExtensionSecrets(def.definitions(), map[string]any{}, submitted)
	if !h.validateExtensionSettings(w, r, validate.New(ctx), def, values, map[string]any{}) {
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	now := nowIn(h.location)
	res, err := tx.ExecContext(ctx, "INSERT INTO extensions (name, extension, type, enabled, updated_at, created_at) VALUES (?, ?, ?, 1, ?, ?)", name, def.Name, kind, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, _ := res.LastInsertId()
	if err := c.audit(audit.Entry{Event: "created", AuditableType: extensionMorphs[kind], AuditableID: id, New: phpstr.OrderedObject{
		{Key: "name", Value: name}, {Key: "extension", Value: def.Name}, {Key: "type", Value: kind}, {Key: "enabled", Value: true}, {Key: "id", Value: id},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.persistExtensionSettings(c, kind, id, def.definitions(), values); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.runExtensionHook(r, kind, id, def.Name, "enabled")
	h.writeExtension(w, r, kind, id, http.StatusCreated)
}

func (h *Handlers) UpdateExtension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "update") {
		return
	}
	ctx := r.Context()
	e, ok := h.findExtension(w, r, kind, r.PathValue("extension"))
	if !ok {
		return
	}
	def := h.extensionDefFor(kind, e)
	if def == nil || (e.extension == "Discord" && h.discordCommands == nil) {
		reqctx.ToLaravel(w, r)
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	name, nameOK := extensionNameRule(errs, input)
	if nameOK {
		if err := h.uniqueExtensionName(ctx, errs, kind, name, e.id); err != nil {
			h.fail(w, err)
			return
		}
	}
	enabledField := lookup(input, "enabled")
	var enabled *bool
	if enabledField.present {
		if b, ok := laravelBool(enabledField.value); ok {
			enabled = &b
		} else {
			errs.Add("enabled", "boolean", nil)
		}
	}
	submitted := settingsInput(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	stored, err := h.storedExtensionSettings(ctx, kind, e.id)
	if err != nil {
		h.fail(w, err)
		return
	}
	values := mergeExtensionSecrets(def.definitions(), stored, submitted)
	if !h.validateExtensionSettings(w, r, validate.New(ctx), def, values, stored) {
		return
	}
	if enabled != nil && *enabled != e.enabled {
		hook := "disabled"
		if *enabled {
			hook = "enabled"
		}
		h.runExtensionHook(r, kind, e.id, e.extension, hook)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	var sets []string
	var args []any
	if name != e.name {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "name", Value: e.name})
		newValues = append(newValues, phpstr.KeyValue{Key: "name", Value: name})
		sets = append(sets, "name = ?")
		args = append(args, name)
	}
	if enabled != nil && *enabled != e.enabled {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "enabled", Value: boolInt(e.enabled)})
		newValues = append(newValues, phpstr.KeyValue{Key: "enabled", Value: phpValue(enabledField.value)})
		sets = append(sets, "enabled = ?")
		args = append(args, *enabled)
	}
	if len(sets) > 0 {
		args = append(args, nowIn(h.location), e.id)
		if _, err := tx.ExecContext(ctx, "UPDATE extensions SET "+strings.Join(sets, ", ")+", updated_at = ? WHERE id = ?", args...); err != nil {
			h.fail(w, err)
			return
		}
		if err := c.audit(audit.Entry{Event: "updated", AuditableType: extensionMorphs[kind], AuditableID: e.id, Old: oldValues, New: newValues}); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := h.persistExtensionSettings(c, kind, e.id, def.definitions(), values); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	h.runExtensionHook(r, kind, e.id, e.extension, "updated")
	if h.cache != nil {
		h.cache.Forget(ctx, "booted_extensions")
	}
	h.writeExtension(w, r, kind, e.id, http.StatusOK)
}

func (h *Handlers) InstallExtension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if kind != "other" {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return
	}
	if !h.authorizeExtensionType(w, r, kind, "install") {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	extension := requiredString(errs, input, "extension", 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	var def *extensionDef
	for i := range extensionDefinitions {
		if extensionDefinitions[i].Type == "other" && extensionDefinitions[i].Name == extension.text() {
			def = &extensionDefinitions[i]
		}
	}
	installed := false
	if def != nil {
		if err := h.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM extensions WHERE extension = ? AND deleted_at IS NULL)", def.Name).Scan(&installed); err != nil {
			h.fail(w, err)
			return
		}
	}
	if def == nil || installed {
		single := validate.New(ctx)
		single.AddMessage("extension", "extension", "This extension is unknown or already installed.")
		single.Write(w)
		return
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	now := nowIn(h.location)
	res, err := tx.ExecContext(ctx, "INSERT INTO extensions (name, type, extension, updated_at, created_at) VALUES (?, ?, ?, ?, ?)", def.Name, def.Kind, def.Name, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, _ := res.LastInsertId()
	if err := c.audit(audit.Entry{Event: "created", AuditableType: `App\Models\Extension`, AuditableID: id, New: phpstr.OrderedObject{
		{Key: "name", Value: def.Name}, {Key: "type", Value: def.Kind}, {Key: "extension", Value: def.Name}, {Key: "id", Value: id},
	}}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if err := migrate.Install(ctx, h.db, def.Name, h.log); err != nil {
		h.fail(w, err)
		return
	}
	if def.Name == "Discord" && h.discordCommands != nil {
		if err := h.discordCommands(ctx); err != nil {
			h.log.Warn("registering discord commands failed", "error", err)
		}
	}
	if h.cache != nil {
		h.cache.Forget(ctx, "booted_extensions")
	}
	e, ok := h.findExtension(w, r, kind, strconv.FormatInt(id, 10))
	if !ok {
		return
	}
	writePHP(w, http.StatusCreated, phpstr.OrderedObject{{Key: "data", Value: h.extensionSummary(kind, e)}})
}

func (h *Handlers) DestroyExtension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "delete") {
		return
	}
	ctx := r.Context()
	e, ok := h.findExtension(w, r, kind, r.PathValue("extension"))
	if !ok {
		return
	}
	if kind == "other" && e.extension == "Discord" {
		if h.discordUninstall == nil {
			reqctx.ToLaravel(w, r)
			return
		}
		if err := h.discordUninstall(ctx); err != nil {
			h.log.Error("discord uninstall failed", "error", err)
		}
	} else if kind == "other" {
		if err := migrate.Uninstall(ctx, h.db, e.extension, h.log); err != nil {
			h.fail(w, err)
			return
		}
	}
	if kind == "server" {
		n, err := h.productsCount(ctx, e.id)
		if err != nil {
			h.fail(w, err)
			return
		}
		if n > 0 {
			laravel.WriteError(w, http.StatusUnprocessableEntity, "Products still use this server. Move them to another server first.", "")
			return
		}
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer tx.Rollback()
	c := &catalogTx{h: h, r: r, tx: tx}
	rows, err := c.rows("SELECT * FROM extensions WHERE id = ?", e.id)
	if err != nil || len(rows) == 0 {
		h.fail(w, err)
		return
	}
	now := nowIn(h.location)
	if _, err := tx.ExecContext(ctx, "UPDATE extensions SET deleted_at = ?, updated_at = ? WHERE id = ?", now, now, e.id); err != nil {
		h.fail(w, err)
		return
	}
	morph := extensionMorphs[kind]
	if err := c.audit(audit.Entry{Event: "deleted", AuditableType: morph, AuditableID: e.id, Old: without(rows[0], "created_at", "updated_at", "deleted_at")}); err != nil {
		h.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}
	if kind == "other" && h.cache != nil {
		h.cache.Forget(ctx, "booted_extensions")
	}
	noContent(w)
}

func (h *Handlers) TestExtension(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("type")
	if !h.authorizeExtensionType(w, r, kind, "update") {
		return
	}
	ctx := r.Context()
	e, ok := h.findExtension(w, r, kind, r.PathValue("extension"))
	if !ok {
		return
	}
	def := h.extensionDefFor(kind, e)
	if !def.has("testConfig") {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "This extension cannot test its connection.", "")
		return
	}
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	submitted := settingsInput(errs, input)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	stored, err := h.storedExtensionSettings(ctx, kind, e.id)
	if err != nil {
		h.fail(w, err)
		return
	}
	values := mergeExtensionSecrets(def.definitions(), stored, submitted)
	if h.lifecycle == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	message, okConn, supported := h.lifecycle.TestConfig(ctx, e.extension, values)
	if !supported {
		reqctx.ToLaravel(w, r)
		return
	}
	if okConn {
		message = "Connection successful."
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "ok", Value: okConn}, {Key: "message", Value: message}}}})
}

func attributeDirty(value any, original any) bool {
	orig, hasOrig := original.(string)
	switch v := value.(type) {
	case nil:
		return original != nil
	case string:
		return !hasOrig || v != orig
	case bool:
		return true
	case int64:
		return !hasOrig || !phpNumericString.MatchString(orig) || strconv.FormatInt(v, 10) != orig
	case phpstr.Float:
		return !hasOrig || !phpNumericString.MatchString(orig) || phpLooseString(float64(v)) != orig
	}
	return true
}

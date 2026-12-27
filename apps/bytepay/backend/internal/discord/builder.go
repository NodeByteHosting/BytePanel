package discord

import (
	"crypto/rand"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

type embedAuthor struct {
	Name    string  `json:"name"`
	URL     *string `json:"url"`
	IconURL *string `json:"icon_url"`
}

type embedFooter struct {
	Text    string  `json:"text"`
	IconURL *string `json:"icon_url"`
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type embedLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type embedData struct {
	Title       *string      `json:"title"`
	Description *string      `json:"description"`
	Author      *embedAuthor `json:"author"`
	Footer      *embedFooter `json:"footer"`
	Timestamp   *string      `json:"timestamp"`
	Thumbnail   *string      `json:"thumbnail"`
	Image       *string      `json:"image"`
	Color       any          `json:"color"`
	Fields      []embedField `json:"fields"`
	Links       []embedLink  `json:"links"`
}

const defaultColor = 0x5865F2

func randomToken(n int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	buf := make([]byte, 1)
	for i := 0; i < n; {
		rand.Read(buf)
		if int(buf[0]) >= 248 {
			continue
		}
		out[i] = alphabet[int(buf[0])%len(alphabet)]
		i++
	}
	return string(out)
}

func (x *interaction) builderKey() string {
	return "discord_embed_builder_" + str(get(x.data, "member", "user", "id"))
}

func (x *interaction) loadBuilder() embedData {
	data := embedData{Color: defaultColor, Fields: []embedField{}, Links: []embedLink{}}
	if x.b.cache == nil {
		return data
	}
	if v, ok, _ := x.b.cache.Get(x.ctx, x.builderKey()); ok {
		if s, isString := v.(string); isString {
			json.Unmarshal([]byte(s), &data)
		}
	}
	return data
}

func (x *interaction) saveBuilder(data embedData) {
	if x.b.cache == nil {
		return
	}
	raw, _ := json.Marshal(data)
	x.b.cache.Put(x.ctx, x.builderKey(), string(raw), 2*time.Hour)
}

func colorValue(c any) int64 {
	switch t := c.(type) {
	case string:
		n, _ := strconv.ParseInt(strings.TrimLeft(t, "#"), 16, 64)
		return n
	case float64:
		return int64(t)
	case int:
		return int64(t)
	case int64:
		return t
	case json.Number:
		n, _ := t.Int64()
		return n
	case nil:
		return defaultColor
	}
	return defaultColor
}

func deref(s *string, fallback any) any {
	if s == nil {
		return fallback
	}
	return *s
}

func filled(s *string) bool { return s != nil && *s != "" }

func (d embedData) embed(title, description any) map[string]any {
	out := map[string]any{"title": deref(d.Title, title), "description": deref(d.Description, description), "color": colorValue(d.Color)}
	if d.Author != nil {
		a := map[string]any{}
		if d.Author.Name != "" {
			a["name"] = d.Author.Name
		}
		if filled(d.Author.URL) {
			a["url"] = *d.Author.URL
		}
		if filled(d.Author.IconURL) {
			a["icon_url"] = *d.Author.IconURL
		}
		out["author"] = a
	}
	if d.Footer != nil {
		f := map[string]any{}
		if d.Footer.Text != "" {
			f["text"] = d.Footer.Text
		}
		if filled(d.Footer.IconURL) {
			f["icon_url"] = *d.Footer.IconURL
		}
		out["footer"] = f
	}
	if filled(d.Timestamp) {
		out["timestamp"] = *d.Timestamp
	}
	if filled(d.Thumbnail) {
		out["thumbnail"] = map[string]any{"url": *d.Thumbnail}
	}
	if filled(d.Image) {
		out["image"] = map[string]any{"url": *d.Image}
	}
	if len(d.Fields) > 0 {
		out["fields"] = d.Fields
	}
	return out
}

func button(label string, style int, id string) map[string]any {
	return map[string]any{"type": 2, "label": label, "style": style, "custom_id": id}
}

func row(items ...any) map[string]any { return map[string]any{"type": 1, "components": items} }

func (x *interaction) templateOptions() []any {
	rows, err := x.b.db.QueryContext(x.ctx, "SELECT id, name FROM discord_templates")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []any
	for rows.Next() {
		var id int64
		var name string
		rows.Scan(&id, &name)
		out = append(out, map[string]any{"label": name, "value": strconv.FormatInt(id, 10)})
	}
	return out
}

func (x *interaction) builderComponents() []any {
	var components []any
	if opts := x.templateOptions(); len(opts) > 0 {
		components = append(components, row(map[string]any{"type": 3, "custom_id": "load_template", "placeholder": "Load a template...", "options": opts}))
	}
	return append(components,
		row(button("Title", 1, "set_title"), button("Description", 1, "set_description"), button("Author", 1, "set_author"), button("Footer", 1, "set_footer")),
		row(button("Thumbnail", 1, "set_thumbnail"), button("Image", 1, "set_image"), button("Color", 1, "set_color"), button("Add Field", 1, "add_field"), button("Remove Field", 1, "remove_field")),
		row(button("Add Link", 1, "add_link"), button("Remove Link", 1, "remove_link")),
		row(button("Save Template", 3, "save_template"), button("Delete Template", 4, "delete_template"), button("Post Embed", 3, "post_embed"), button("Send Event", 1, "send_event")),
	)
}

func (x *interaction) eventCreate() any {
	if !x.isAdmin() {
		return reply("❌ You do not have permission to use this command.")
	}
	return replyEmbed(map[string]any{"title": "📝 Embed Builder", "description": "Use the buttons below to customize your embed.", "color": defaultColor}, x.builderComponents()...)
}

func (x *interaction) builderView(d embedData, update bool) any {
	embed := d.embed("📝 Embed Builder", "Use the buttons below to customize your embed.")
	if update {
		return updateEmbed(embed, x.builderComponents())
	}
	return replyEmbed(embed, x.builderComponents()...)
}

func textInput(id, label string, style int, value any, required bool, max int) map[string]any {
	input := map[string]any{"type": 4, "custom_id": id, "label": label, "style": style, "required": required, "max_length": max}
	if value != nil {
		input["value"] = value
	}
	return row(input)
}

func modal(id, title string, components []any) map[string]any {
	return map[string]any{"type": 9, "data": map[string]any{"custom_id": id, "title": title, "components": components}}
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (x *interaction) showModal(field string, d embedData) any {
	title := ucfirst(strings.ReplaceAll(field, "_", " "))
	var components []any
	switch field {
	case "set_title":
		components = []any{textInput("embed_title", "Title", 1, orEmpty(d.Title), true, 256)}
	case "set_description":
		components = []any{textInput("embed_description", "Description", 2, orEmpty(d.Description), false, 4000)}
	case "set_author":
		a := embedAuthor{}
		if d.Author != nil {
			a = *d.Author
		}
		components = []any{textInput("embed_author_name", "Author Name", 1, a.Name, true, 256), textInput("embed_author_url", "Author URL (optional)", 1, orEmpty(a.URL), false, 512), textInput("embed_author_icon", "Author Icon URL (optional)", 1, orEmpty(a.IconURL), false, 512)}
	case "set_footer":
		f := embedFooter{}
		if d.Footer != nil {
			f = *d.Footer
		}
		components = []any{textInput("embed_footer_text", "Footer Text", 1, f.Text, true, 2048), textInput("embed_footer_icon", "Footer Icon URL (optional)", 1, orEmpty(f.IconURL), false, 512)}
	case "set_thumbnail":
		components = []any{textInput("embed_thumbnail", "Thumbnail URL", 1, orEmpty(d.Thumbnail), true, 512)}
	case "set_image":
		components = []any{textInput("embed_image", "Image URL", 1, orEmpty(d.Image), true, 512)}
	case "set_color":
		value := strconv.FormatInt(colorValue(d.Color), 16)
		if s, ok := d.Color.(string); ok {
			value = strings.TrimLeft(s, "#")
		}
		components = []any{textInput("embed_color", "Color (Hex Code)", 1, value, true, 6)}
	case "add_field":
		components = []any{textInput("field_name", "Field Name", 1, nil, true, 256), textInput("field_value", "Field Value", 2, nil, true, 1024), textInput("field_inline", "Inline? (yes / no)", 1, nil, true, 3)}
	case "add_link":
		components = []any{textInput("link_label", "Link Label", 1, nil, true, 80), textInput("link_url", "Link URL", 1, nil, true, 512)}
	case "save_template":
		components = []any{textInput("template_name", "Template Name", 1, nil, true, 100)}
	default:
		return reply("❌ Unknown field.")
	}
	return modal("modal_"+field, title, components)
}

func (x *interaction) eventComponent() any {
	id := str(get(x.data, "data", "custom_id"))
	d := x.loadBuilder()
	switch {
	case strings.HasPrefix(id, "set_"), strings.HasPrefix(id, "add_"):
		return x.showModal(id, d)
	case strings.HasPrefix(id, "remove_"):
		return x.remove(strings.TrimPrefix(id, "remove_"), d)
	case id == "load_template":
		values := list(get(x.data, "data", "values"))
		if len(values) > 0 {
			var raw string
			if err := x.b.db.QueryRowContext(x.ctx, "SELECT embed_data FROM discord_templates WHERE id = ?", str(values[0])).Scan(&raw); err == nil {
				var loaded embedData
				json.Unmarshal([]byte(raw), &loaded)
				x.saveBuilder(loaded)
				return x.builderView(loaded, true)
			}
		}
	case id == "save_template":
		return x.showModal("save_template", d)
	case id == "delete_template":
		return modal("delete_template", "Delete Template", []any{map[string]any{"type": 3, "custom_id": "template_id_to_delete", "label": "Select Template to Delete", "placeholder": "Choose a template...", "options": x.templateOptions(), "required": true}})
	case id == "post_embed":
		return x.post(d)
	case id == "send_event":
		return x.broadcast(d)
	}
	return reply("❌ Unknown action.")
}

func (x *interaction) remove(kind string, d embedData) any {
	var options []any
	switch kind {
	case "field":
		for i, f := range d.Fields {
			options = append(options, map[string]any{"label": f.Name, "value": strconv.Itoa(i)})
		}
		if len(options) == 0 {
			return reply("❌ No fields to remove.")
		}
		return modal("modal_remove_field", "Remove Field", []any{row(map[string]any{"type": 3, "custom_id": "field_index", "label": "Select Field to Remove", "placeholder": "Choose a field...", "options": options, "required": true})})
	case "link":
		for i, l := range d.Links {
			options = append(options, map[string]any{"label": l.Label, "value": strconv.Itoa(i)})
		}
		if len(options) == 0 {
			return reply("❌ No links to remove.")
		}
		return modal("modal_remove_link", "Remove Link", []any{row(map[string]any{"type": 3, "custom_id": "link_index", "label": "Select Link to Remove", "placeholder": "Choose a link...", "options": options, "required": true})})
	}
	return reply("❌ Unknown field.")
}

func (x *interaction) modalValue(i int) string {
	rows := list(get(x.data, "data", "components"))
	if i >= len(rows) {
		return ""
	}
	items := list(get(rows[i], "components"))
	if len(items) == 0 {
		return ""
	}
	return str(get(items[0], "value"))
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (x *interaction) modalSubmit() any {
	id := str(get(x.data, "data", "custom_id"))
	d := x.loadBuilder()
	if field, ok := strings.CutPrefix(id, "modal_set_"); ok {
		switch field {
		case "author":
			d.Author = &embedAuthor{Name: x.modalValue(0), URL: optional(x.modalValue(1)), IconURL: optional(x.modalValue(2))}
		case "footer":
			d.Footer = &embedFooter{Text: x.modalValue(0), IconURL: optional(x.modalValue(1))}
		case "color":
			n, _ := strconv.ParseInt(strings.TrimLeft(strings.TrimSpace(x.modalValue(0)), "#"), 16, 64)
			if n == 0 {
				n = defaultColor
			}
			d.Color = n
		default:
			v := x.modalValue(0)
			switch field {
			case "title":
				d.Title = &v
			case "description":
				d.Description = &v
			case "thumbnail":
				d.Thumbnail = &v
			case "image":
				d.Image = &v
			case "timestamp":
				d.Timestamp = &v
			}
		}
	}
	if field, ok := strings.CutPrefix(id, "modal_add_"); ok {
		switch field {
		case "field":
			d.Fields = append(d.Fields, embedField{Name: x.modalValue(0), Value: x.modalValue(1), Inline: strings.ToLower(strings.TrimSpace(x.modalValue(2))) == "yes"})
		case "link":
			d.Links = append(d.Links, embedLink{Label: x.modalValue(0), URL: x.modalValue(1)})
		}
	}
	if id == "modal_save_template" {
		raw, _ := json.Marshal(d)
		now := time.Now().In(x.b.location).Truncate(time.Second)
		x.b.db.ExecContext(x.ctx, "INSERT INTO discord_templates (name, embed_data, created_at, updated_at) VALUES (?, ?, ?, ?)", x.modalValue(0), string(raw), now, now)
		return reply("✅ Template saved successfully!")
	}
	if id == "modal_delete_template" {
		x.b.db.ExecContext(x.ctx, "DELETE FROM discord_templates WHERE id = ?", x.modalValue(0))
		return reply("✅ Template deleted successfully!")
	}
	x.saveBuilder(d)
	return x.builderView(d, false)
}

func (x *interaction) modalRemove() any {
	id := str(get(x.data, "data", "custom_id"))
	d := x.loadBuilder()
	index, _ := strconv.Atoi(x.modalValue(0))
	switch id {
	case "modal_remove_field":
		if index >= 0 && index < len(d.Fields) {
			d.Fields = append(d.Fields[:index], d.Fields[index+1:]...)
			x.saveBuilder(d)
			return x.builderView(d, false)
		}
	case "modal_remove_link":
		if index >= 0 && index < len(d.Links) {
			d.Links = append(d.Links[:index], d.Links[index+1:]...)
			x.saveBuilder(d)
			return x.builderView(d, false)
		}
	}
	return reply("❌ Unknown action.")
}

func linkButtons(d embedData) []any {
	var components []any
	for _, l := range d.Links {
		components = append(components, row(map[string]any{"type": 2, "label": l.Label, "style": 5, "url": l.URL}))
	}
	return components
}

func (x *interaction) post(d embedData) any {
	api := NewAPI(x.config("bot_token"), x.config("application_id"), x.config("client_secret"))
	components := linkButtons(d)
	if components == nil {
		components = []any{}
	}
	api.SendMessage(x.ctx, str(x.data["channel_id"]), map[string]any{"embeds": []any{d.embed("Untitled Embed", nil)}, "components": components})
	return reply("✅ Embed posted successfully!")
}

func (x *interaction) broadcast(d embedData) any {
	if x.config("bot_token") == "" {
		return reply("❌ Bot API is not configured.")
	}
	api := NewAPI(x.config("bot_token"), x.config("application_id"), x.config("client_secret"))
	payload := map[string]any{"embeds": []any{d.embed("Untitled Event", nil)}}
	if components := linkButtons(d); len(components) > 0 {
		payload["components"] = components
	}
	rows, err := x.b.db.QueryContext(x.ctx, "SELECT discord_id FROM ext_discord_users")
	if err != nil {
		return reply("❌ Something went wrong.")
	}
	var ids []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	sent, failed := 0, 0
	for _, id := range ids {
		if api.SendDM(x.ctx, id, payload) {
			sent++
		} else {
			failed++
		}
	}
	total := sent + failed
	if total == 0 {
		return reply("⚠️ No linked users found. Nobody has linked their account via `/link` yet.")
	}
	message := "✅ Event sent to **" + strconv.Itoa(sent) + "/" + strconv.Itoa(total) + "** linked users."
	if failed > 0 {
		message += " " + strconv.Itoa(failed) + " failed (users may have DMs disabled)."
	}
	return reply(message)
}

package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const announcementMorph = `Paymenter\Extensions\Others\Announcements\Models\Announcement`

var alphaDash = regexp.MustCompile(`^[\pL\pM\pN_-]+$`)

type announcementInput struct {
	title, slug, description, content, publishedAt string
	active                                         any
}

func laravelBool(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case int64:
		if v == 0 || v == 1 {
			return v == 1, true
		}
	case json.Number:
		switch v.String() {
		case "1":
			return true, true
		case "0":
			return false, true
		}
	case string:
		switch v {
		case "1":
			return true, true
		case "0":
			return false, true
		}
	}
	return false, false
}

func (h *Handlers) readAnnouncement(w http.ResponseWriter, r *http.Request, ignore int64) (*announcementInput, bool) {
	ctx := r.Context()
	input := laravel.BufferInput(r)
	errs := validate.New(ctx)
	title := requiredString(errs, input, "title", 255)
	slug := requiredString(errs, input, "slug", 255)
	if s, ok := slug.value.(string); ok {
		if !alphaDash.MatchString(s) {
			errs.Add("slug", "alpha_dash", nil)
		}
		var taken bool
		if err := h.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ext_announcements WHERE slug = ? AND id != ?)`, s, ignore).Scan(&taken); err != nil {
			h.fail(w, err)
			return nil, false
		}
		if taken {
			errs.Add("slug", "unique", nil)
		}
	}
	description := requiredString(errs, input, "description", 255)
	content := requiredString(errs, input, "content", 65535)
	in := &announcementInput{active: false}
	if f := lookup(input, "is_active"); f.present {
		if _, ok := laravelBool(f.value); !ok {
			errs.Add("is_active", "boolean", nil)
		}
		in.active = phpValue(f.value)
	}
	published := lookup(input, "published_at")
	switch v := published.value.(type) {
	case nil:
		errs.Add("published_at", "required", nil)
	case string:
		t, _, ok := parseInputDate(v, h.location)
		if !ok {
			reqctx.ToLaravel(w, r)
			return nil, false
		}
		in.publishedAt = t.In(h.location).Format("2006-01-02 15:04:05")
	default:
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	in.title, in.slug, in.description, in.content = title.text(), strings.ToLower(slug.text()), description.text(), content.text()
	return in, true
}

func activeColumn(value any) int {
	if b, _ := laravelBool(value); b {
		return 1
	}
	return 0
}

func (h *Handlers) respondAnnouncement(w http.ResponseWriter, r *http.Request, id int64, status int) {
	var data map[string]any
	if err := h.each(r.Context(), announcementSelect+` WHERE id = ?`, []any{id}, func(rows *sql.Rows) error {
		item, _, err := scanAnnouncement(rows)
		data = item
		return err
	}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": data})
}

func (h *Handlers) announcementID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("announcement")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+announcementMorph+"] "+raw, "")
		return 0, false
	}
	var exists bool
	if err := h.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM ext_announcements WHERE id = ?)`, id).Scan(&exists); err != nil {
		h.fail(w, err)
		return 0, false
	}
	if !exists {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+announcementMorph+"] "+strconv.FormatInt(id, 10), "")
		return 0, false
	}
	return id, true
}

func (h *Handlers) StoreAnnouncement(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Announcements") || !authorize(w, r, "admin.announcements.create") {
		return
	}
	in, ok := h.readAnnouncement(w, r, 0)
	if !ok {
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	res, err := h.db.ExecContext(r.Context(),
		`INSERT INTO ext_announcements (title, slug, description, content, is_active, published_at, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		in.title, in.slug, in.description, in.content, activeColumn(in.active), in.publishedAt, now, now)
	if err != nil {
		h.fail(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.fail(w, err)
		return
	}
	h.respondAnnouncement(w, r, id, http.StatusCreated)
}

func (h *Handlers) UpdateAnnouncement(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Announcements") || !authorize(w, r, "admin.announcements.update") {
		return
	}
	id, ok := h.announcementID(w, r)
	if !ok {
		return
	}
	in, ok := h.readAnnouncement(w, r, id)
	if !ok {
		return
	}
	ctx := r.Context()
	var title, slug string
	var description, content, published sql.NullString
	var active sql.NullInt64
	err := h.db.QueryRowContext(ctx, `SELECT title, slug, description, content, is_active, DATE_FORMAT(published_at, '%Y-%m-%d %H:%i:%s') FROM ext_announcements WHERE id = ?`, id).
		Scan(&title, &slug, &description, &content, &active, &published)
	if errors.Is(err, sql.ErrNoRows) {
		h.respondAnnouncement(w, r, id, http.StatusOK)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	activeSame := false
	switch v := in.active.(type) {
	case int64:
		activeSame = active.Valid && v == active.Int64
	case string:
		activeSame = active.Valid && phpInteger.MatchString(v) && v == strconv.FormatInt(active.Int64, 10)
	}
	dirty := title != in.title || slug != in.slug || !description.Valid || description.String != in.description ||
		!content.Valid || content.String != in.content || !published.Valid || published.String != in.publishedAt || !activeSame
	if dirty {
		now := time.Now().In(h.location).Truncate(time.Second)
		if _, err := h.db.ExecContext(ctx,
			`UPDATE ext_announcements SET title = ?, slug = ?, description = ?, content = ?, is_active = ?, published_at = ?, updated_at = ? WHERE id = ?`,
			in.title, in.slug, in.description, in.content, activeColumn(in.active), in.publishedAt, now, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.respondAnnouncement(w, r, id, http.StatusOK)
}

func (h *Handlers) DestroyAnnouncement(w http.ResponseWriter, r *http.Request) {
	if !h.extensionGate(w, r, "Announcements") || !authorize(w, r, "admin.announcements.delete") {
		return
	}
	id, ok := h.announcementID(w, r)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM ext_announcements WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

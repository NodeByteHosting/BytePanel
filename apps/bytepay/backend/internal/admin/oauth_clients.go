package admin

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/oauth"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) WithOAuth(server *oauth.Server) *Handlers {
	h.oauth = server
	return h
}

func presentOAuthClient(c *oauth.Client) phpstr.OrderedObject {
	uris := make([]any, 0)
	for _, u := range c.RedirectURIs() {
		uris = append(uris, u)
	}
	var created any
	if c.CreatedAt.Valid {
		created = c.CreatedAt.Time.UTC().Format("2006-01-02T15:04:05.000000Z")
	}
	return phpstr.OrderedObject{
		{Key: "id", Value: c.ID},
		{Key: "name", Value: c.Name},
		{Key: "redirect_uris", Value: uris},
		{Key: "created_at", Value: created},
	}
}

const oauthClientColumns = "id, user_id, name, secret, provider, redirect, personal_access_client, password_client, revoked, created_at"

func scanOAuthClient(row interface{ Scan(...any) error }) (*oauth.Client, error) {
	var c oauth.Client
	err := row.Scan(&c.ID, &c.UserID, &c.Name, &c.Secret, &c.Provider, &c.Redirect, &c.PersonalAccessClient, &c.PasswordClient, &c.Revoked, &c.CreatedAt)
	return &c, err
}

func (h *Handlers) OAuthClients(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.oauth_clients.viewAny") {
		return
	}
	list := []any{}
	err := h.each(r.Context(), "SELECT "+oauthClientColumns+" FROM oauth_clients WHERE user_id IS NULL AND revoked = 0 ORDER BY name", nil, func(rows *sql.Rows) error {
		c, err := scanOAuthClient(rows)
		if err != nil {
			return err
		}
		list = append(list, presentOAuthClient(c))
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: list}})
}

func (h *Handlers) findOAuthClient(ctx context.Context, w http.ResponseWriter, id string) (*oauth.Client, bool) {
	c, err := scanOAuthClient(h.db.QueryRowContext(ctx, "SELECT "+oauthClientColumns+" FROM oauth_clients WHERE user_id IS NULL AND revoked = 0 AND id = ? LIMIT 1", id))
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\OauthClient] `+id, "")
		return nil, false
	}
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return c, true
}

type oauthClientInput struct {
	name string
	uris []string
}

func oauthClientRules(errs *validate.Errors, input phpstr.OrderedObject) oauthClientInput {
	var out oauthClientInput
	name := requiredString(errs, input, "name", 255)
	out.name = name.text()
	uris := lookup(input, "redirect_uris")
	list, isList := uris.value.([]any)
	if obj, ok := uris.value.(phpstr.OrderedObject); ok {
		isList = true
		for _, kv := range obj {
			list = append(list, kv.Value)
		}
	}
	empty := uris.value == nil || (isList && len(list) == 0)
	if s, ok := uris.value.(string); ok && strings.TrimSpace(s) == "" {
		empty = true
	}
	switch {
	case empty:
		errs.Add("redirect_uris", "required", nil)
	case !isList:
		errs.Add("redirect_uris", "array", nil)
		length := utf8.RuneCountInString(phpLooseString(uris.value))
		if length < 1 {
			errs.Add("redirect_uris", "min.array", map[string]string{"min": "1"})
		}
		if length > 20 {
			errs.Add("redirect_uris", "max.array", map[string]string{"max": "20"})
		}
	default:
		if len(list) > 20 {
			errs.Add("redirect_uris", "max.array", map[string]string{"max": "20"})
		}
	}
	if isList {
		keys := make([]string, len(list))
		if obj, ok := uris.value.(phpstr.OrderedObject); ok {
			for i, kv := range obj {
				keys[i] = kv.Key
			}
		} else {
			for i := range list {
				keys[i] = strconv.Itoa(i)
			}
		}
		for i, item := range list {
			field := "redirect_uris." + keys[i]
			s, isString := item.(string)
			if item == nil || (isString && strings.TrimSpace(s) == "") {
				errs.AddWildcard(field, "required", nil)
				continue
			}
			if !laravel.IsURL(item, "http", "https") {
				errs.AddWildcard(field, "url", nil)
			}
			if isString && utf8.RuneCountInString(s) > 2000 {
				errs.AddWildcard(field, "max.string", map[string]string{"max": "2000"})
			}
			if isString {
				out.uris = append(out.uris, s)
			}
		}
	}
	return out
}

func (h *Handlers) StoreOAuthClient(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.oauth_clients.create") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	data := oauthClientRules(errs, laravel.ReadInput(r))
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if h.oauth == nil {
		h.fail(w, errors.New("oauth server not configured"))
		return
	}
	if err := h.oauth.Keys().Ensure(); err != nil {
		h.fail(w, err)
		return
	}
	secret := oauth.RandomString(40)
	hash, err := laravel.HashPassword(secret)
	if err != nil {
		h.fail(w, err)
		return
	}
	id := oauth.NewUUIDv7()
	now := time.Now().In(h.location).Truncate(time.Second)
	if _, err := h.db.ExecContext(ctx, "INSERT INTO oauth_clients (id, name, secret, provider, revoked, redirect, personal_access_client, password_client, updated_at, created_at) VALUES (?, ?, ?, NULL, 0, ?, 0, 0, ?, ?)",
		id, data.name, hash, strings.Join(data.uris, ","), now, now); err != nil {
		h.fail(w, err)
		return
	}
	c := &oauth.Client{ID: id, Name: data.name, Redirect: strings.Join(data.uris, ","), CreatedAt: sql.NullTime{Time: now, Valid: true}}
	writePHP(w, http.StatusCreated, phpstr.OrderedObject{{Key: "data", Value: append(presentOAuthClient(c), phpstr.KeyValue{Key: "secret", Value: secret})}})
}

func (h *Handlers) UpdateOAuthClient(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.oauth_clients.update") {
		return
	}
	ctx := r.Context()
	c, ok := h.findOAuthClient(ctx, w, r.PathValue("client"))
	if !ok {
		return
	}
	errs := validate.New(ctx)
	data := oauthClientRules(errs, laravel.ReadInput(r))
	if errs.Failed() {
		errs.Write(w)
		return
	}
	redirect := strings.Join(data.uris, ",")
	if data.name != c.Name || redirect != c.Redirect {
		now := time.Now().In(h.location).Truncate(time.Second)
		if _, err := h.db.ExecContext(ctx, "UPDATE oauth_clients SET name = ?, redirect = ?, updated_at = ? WHERE id = ?", data.name, redirect, now, c.ID); err != nil {
			h.fail(w, err)
			return
		}
	}
	fresh, ok := h.findOAuthClient(ctx, w, c.ID)
	if !ok {
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: presentOAuthClient(fresh)}})
}

func (h *Handlers) RegenerateOAuthClientSecret(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.oauth_clients.update") {
		return
	}
	ctx := r.Context()
	c, ok := h.findOAuthClient(ctx, w, r.PathValue("client"))
	if !ok {
		return
	}
	secret := oauth.RandomString(40)
	hash, err := laravel.HashPassword(secret)
	if err != nil {
		h.fail(w, err)
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	if _, err := h.db.ExecContext(ctx, "UPDATE oauth_clients SET secret = ?, updated_at = ? WHERE id = ?", hash, now, c.ID); err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: append(presentOAuthClient(c), phpstr.KeyValue{Key: "secret", Value: secret})}})
}

func (h *Handlers) DestroyOAuthClient(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.oauth_clients.delete") {
		return
	}
	ctx := r.Context()
	c, ok := h.findOAuthClient(ctx, w, r.PathValue("client"))
	if !ok {
		return
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	if _, err := h.db.ExecContext(ctx, "UPDATE oauth_access_tokens SET revoked = 1, updated_at = ? WHERE client_id = ?", now, c.ID); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.db.ExecContext(ctx, "DELETE FROM oauth_clients WHERE id = ?", c.ID); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

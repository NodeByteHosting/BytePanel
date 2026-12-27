package signin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/lang"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type oauthProvider struct {
	authorize, token, user, emails string
	scopes                         string
	extra                          [][2]string
}

var oauthProviders = map[string]*oauthProvider{
	"discord": {authorize: "https://discord.com/api/oauth2/authorize", token: "https://discord.com/api/oauth2/token", user: "https://discord.com/api/users/@me",
		scopes: "identify email", extra: [][2]string{{"prompt", "none"}}},
	"github": {authorize: "https://github.com/login/oauth/authorize", token: "https://github.com/login/oauth/access_token", user: "https://api.github.com/user",
		emails: "https://api.github.com/user/emails", scopes: "user:email"},
	"google": {authorize: "https://accounts.google.com/o/oauth2/auth", token: "https://www.googleapis.com/oauth2/v4/token", user: "https://www.googleapis.com/oauth2/v3/userinfo?prettyPrint=false",
		scopes: "openid profile email"},
}

const oauthStateTTL = 10 * time.Minute

func (h *Handlers) oauthEnabled(w http.ResponseWriter, r *http.Request) (string, *oauthProvider, bool) {
	name := r.PathValue("provider")
	p, known := oauthProviders[name]
	if !known {
		laravel.WriteError(w, http.StatusNotFound, "The route "+strings.TrimPrefix(r.URL.Path, "/")+" could not be found.", "")
		return "", nil, false
	}
	enabled, _ := h.settings.Get(r.Context(), "oauth_"+name)
	if !settings.Truthy(enabled) {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return "", nil, false
	}
	return name, p, true
}

func (h *Handlers) oauthSetting(ctx context.Context, key string) string {
	v, _ := h.settings.Get(ctx, key)
	s, _ := settings.PHPString(v)
	return s
}

func rfc1738(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "~", "%7E")
}

func (h *Handlers) OAuthRedirect(w http.ResponseWriter, r *http.Request) {
	name, p, ok := h.oauthEnabled(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	redirect := h.links.To(r, "/auth/oauth/"+name+"/callback", nil)
	if redirect == "" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "Social login is not available right now.", nil), "panel_url_missing")
		return
	}
	state := randomString(40)
	if err := h.cache.Put(ctx, "panel-oauth:"+state, phpstr.OrderedObject{{Key: "provider", Value: name}, {Key: "redirect_uri", Value: redirect}}, oauthStateTTL); err != nil {
		h.fail(w, err)
		return
	}
	fields := [][2]string{{"client_id", h.oauthSetting(ctx, "oauth_"+name+"_client_id")}, {"redirect_uri", redirect}, {"scope", p.scopes}, {"response_type", "code"}}
	fields = append(fields, p.extra...)
	fields = append(fields, [2]string{"state", state})
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = rfc1738(f[0]) + "=" + rfc1738(f[1])
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"url": p.authorize + "?" + strings.Join(parts, "&"), "state": state}})
}

func (h *Handlers) oauthFetch(ctx context.Context, method, target string, body io.Reader, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := h.http
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: HTTP %d", method, target, resp.StatusCode)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	return dec.Decode(out)
}

func truthyJSON(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t != "" && t != "0"
	case json.Number:
		return t.String() != "0"
	}
	return false
}

func (h *Handlers) oauthUser(ctx context.Context, name string, p *oauthProvider, code, redirect string) (string, bool, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {h.oauthSetting(ctx, "oauth_"+name+"_client_id")},
		"client_secret": {h.oauthSetting(ctx, "oauth_"+name+"_client_secret")}, "code": {code}, "redirect_uri": {redirect}}
	var token map[string]any
	if err := h.oauthFetch(ctx, http.MethodPost, p.token, strings.NewReader(form.Encode()), map[string]string{"Accept": "application/json", "Content-Type": "application/x-www-form-urlencoded"}, &token); err != nil {
		return "", false, err
	}
	access, _ := token["access_token"].(string)
	headers := map[string]string{"Authorization": "Bearer " + access, "Accept": "application/json"}
	if name == "github" {
		headers = map[string]string{"Authorization": "token " + access, "Accept": "application/vnd.github.v3+json"}
	}
	var user map[string]any
	if err := h.oauthFetch(ctx, http.MethodGet, p.user, nil, headers, &user); err != nil {
		return "", false, err
	}
	email, _ := user["email"].(string)
	switch name {
	case "discord":
		return email, truthyJSON(user["verified"]), nil
	case "google":
		return email, truthyJSON(user["email_verified"]), nil
	}
	var emails []map[string]any
	email = ""
	if err := h.oauthFetch(ctx, http.MethodGet, p.emails, nil, headers, &emails); err == nil {
		for _, e := range emails {
			if truthyJSON(e["primary"]) && truthyJSON(e["verified"]) {
				email, _ = e["email"].(string)
				break
			}
		}
	}
	return email, true, nil
}

func (h *Handlers) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	name, p, ok := h.oauthEnabled(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	text := func(field string, max int) string {
		value, _ := laravel.Field(input, field)
		s, isString := value.(string)
		switch {
		case value == nil:
			errs.Add(field, "required", nil)
		case !isString:
			errs.Add(field, "string", nil)
		case utf8.RuneCountInString(s) > max:
			errs.Add(field, "max.string", map[string]string{"max": fmt.Sprint(max)})
		}
		return s
	}
	code := text("code", 2048)
	state := text("state", 255)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	raw, found, err := h.cache.Pull(ctx, "panel-oauth:"+state)
	if err != nil {
		h.fail(w, err)
		return
	}
	started, _ := raw.(phpstr.OrderedObject)
	provider, _ := laravel.Field(started, "provider")
	if !found || provider != name {
		laravel.WriteError(w, http.StatusGone, lang.T(ctx, "The login attempt has expired. Please log in again.", nil), "oauth_expired")
		return
	}
	redirect, _ := laravel.Field(started, "redirect_uri")
	redirectURI, _ := redirect.(string)
	email, verified, err := h.oauthUser(ctx, name, p, code, redirectURI)
	if err != nil {
		h.log.Warn("oauth login failed", "provider", name, "error", err)
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "We could not log you in with :provider. Please try again.", map[string]string{"provider": strings.ToUpper(name[:1]) + name[1:]}), "oauth_failed")
		return
	}
	if !verified || email == "" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, lang.T(ctx, "auth.oauth.unverified_"+name+"_account", nil), "oauth_unverified")
		return
	}
	var userID int64
	var secret *string
	err = h.db.QueryRowContext(ctx, `SELECT id, tfa_secret FROM users WHERE email = ? ORDER BY id LIMIT 1`, email).Scan(&userID, &secret)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, lang.T(ctx, "auth.oauth.account_not_registered", nil), "account_not_registered")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.completeLogin(w, r, userID, secret != nil && settings.Truthy(*secret), true)
}

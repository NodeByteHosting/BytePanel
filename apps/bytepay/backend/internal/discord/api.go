package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const apiBase = "https://discord.com/api/v10"

type API struct {
	token, clientID, secret string
	http                    *http.Client
	base                    string
}

func NewAPI(token, clientID, secret string) *API {
	return &API{token: token, clientID: clientID, secret: secret, http: &http.Client{Timeout: 15 * time.Second}, base: apiBase}
}

func (a *API) do(ctx context.Context, method, path, auth string, body any, form url.Values) (int, map[string]any, error) {
	var reader io.Reader
	contentType := ""
	if form != nil {
		reader = strings.NewReader(form.Encode())
		contentType = "application/x-www-form-urlencoded"
	} else if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
		contentType = "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, nil
}

func ok(status int) bool { return status >= 200 && status < 300 }

func (a *API) bot() string { return "Bot " + a.token }

func (a *API) GetUser(ctx context.Context, accessToken string) map[string]any {
	status, out, err := a.do(ctx, http.MethodGet, "/users/@me", "Bearer "+accessToken, nil, nil)
	if err != nil || !ok(status) {
		return nil
	}
	return out
}

func (a *API) ExchangeCode(ctx context.Context, code, redirect string) map[string]any {
	status, out, err := a.do(ctx, http.MethodPost, "/oauth2/token", "", nil, url.Values{
		"client_id": {a.clientID}, "client_secret": {a.secret}, "grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect},
	})
	if err != nil || !ok(status) {
		return nil
	}
	return out
}

func (a *API) AssignRole(ctx context.Context, guild, user, role string) bool {
	status, _, err := a.do(ctx, http.MethodPut, "/guilds/"+guild+"/members/"+user+"/roles/"+role, a.bot(), nil, nil)
	return err == nil && ok(status)
}

func (a *API) RemoveRole(ctx context.Context, guild, user, role string) bool {
	status, _, err := a.do(ctx, http.MethodDelete, "/guilds/"+guild+"/members/"+user+"/roles/"+role, a.bot(), nil, nil)
	return err == nil && ok(status)
}

func (a *API) SendDM(ctx context.Context, user string, payload any) bool {
	status, channel, err := a.do(ctx, http.MethodPost, "/users/@me/channels", a.bot(), map[string]any{"recipient_id": user}, nil)
	if err != nil || !ok(status) {
		return false
	}
	id, _ := channel["id"].(string)
	status, _, err = a.do(ctx, http.MethodPost, "/channels/"+id+"/messages", a.bot(), payload, nil)
	return err == nil && ok(status)
}

func (a *API) GetMember(ctx context.Context, guild, user string) map[string]any {
	status, out, err := a.do(ctx, http.MethodGet, "/guilds/"+guild+"/members/"+user, a.bot(), nil, nil)
	if err != nil || !ok(status) {
		return nil
	}
	return out
}

func (a *API) SendMessage(ctx context.Context, channel string, payload any) bool {
	status, _, err := a.do(ctx, http.MethodPost, "/channels/"+channel+"/messages", a.bot(), payload, nil)
	return err == nil && ok(status)
}

func (a *API) PutCommands(ctx context.Context, path string, commands any) error {
	status, out, err := a.do(ctx, http.MethodPut, path, a.bot(), commands, nil)
	if err != nil {
		return err
	}
	if !ok(status) {
		return fmt.Errorf("discord rejected commands: status %d: %v", status, out)
	}
	return nil
}

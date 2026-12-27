package account

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const discordAuthorize = "https://discord.com/oauth2/authorize"

var discordAPI = "https://discord.com/api/v10"

func (h *Handlers) WithDiscord(panelURL string) *Handlers {
	h.discordPanel = strings.TrimRight(panelURL, "/")
	if h.discordHTTP == nil {
		h.discordHTTP = &http.Client{Timeout: 15 * time.Second}
	}
	return h
}

func (h *Handlers) discordConfig(ctx context.Context) (map[string]string, error) {
	cfg, err := h.settings.ExtensionSettings(ctx, "Discord")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for k, v := range cfg {
		if s, ok := settings.PHPString(v); ok && s != "" {
			out[k] = s
		}
	}
	return out, nil
}

func phpURLEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "~", "%7E")
}

func strRandom(n int) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	for i := range out {
		v, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

func discordValidation(w http.ResponseWriter, field, message string) {
	laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{field: {message}}})
}

func (h *Handlers) discordReady(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	ctx := r.Context()
	if h.discordHTTP == nil {
		reqctx.ToLaravel(w, r)
		return nil, false
	}
	available, err := h.settings.DiscordLinkAvailable(ctx)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	if !available {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil, false
	}
	cfg, err := h.discordConfig(ctx)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return cfg, true
}

func stringRule(errs *validate.Errors, input phpstr.OrderedObject, field string, required bool, max int) (string, bool) {
	value, _ := laravel.Field(input, field)
	text, isString := value.(string)
	switch {
	case value == nil:
		if required {
			errs.Add(field, "required", nil)
		}
		return "", true
	case !isString:
		errs.Add(field, "string", nil)
		return "", false
	case utf8.RuneCountInString(text) > max:
		errs.Add(field, "max.string", map[string]string{"max": strconv.Itoa(max)})
	}
	return text, true
}

func (h *Handlers) StartDiscordLink(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.discordReady(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	redirectValue, _ := laravel.Field(input, "redirect_uri")
	redirect, isString := redirectValue.(string)
	switch {
	case redirectValue == nil:
		errs.Add("redirect_uri", "required", nil)
	case !isString:
		reqctx.ToLaravel(w, r)
		return
	default:
		if !laravel.IsURL(redirect) {
			errs.Add("redirect_uri", "url", nil)
		}
		if utf8.RuneCountInString(redirect) > 500 {
			errs.Add("redirect_uri", "max.string", map[string]string{"max": "500"})
		}
	}
	botState, _ := stringRule(errs, input, "bot_state", false, 64)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	parsed, _ := url.Parse(redirect)
	valid := parsed != nil && parsed.Path == "/account/discord/callback"
	if valid && h.discordPanel != "" {
		valid = strings.HasPrefix(redirect, h.discordPanel+"/")
	} else if valid {
		valid = parsed.Scheme == "https" || parsed.Scheme == "http"
	}
	if !valid {
		discordValidation(w, "redirect_uri", "Invalid redirect address.")
		return
	}
	if botState != "" {
		has, err := h.cache.Has(ctx, "discord_link:"+botState)
		if err != nil {
			h.fail(w, err)
			return
		}
		if !has {
			discordValidation(w, "bot_state", "This link from Discord has expired. Run /link again.")
			return
		}
	}
	state := strRandom(40)
	var pendingBot any
	if botState != "" {
		pendingBot = botState
	}
	pending := phpstr.OrderedObject{{Key: "user_id", Value: user}, {Key: "redirect_uri", Value: redirect}, {Key: "bot_state", Value: pendingBot}}
	if err := h.cache.Put(ctx, "discord_panel_link:"+state, pending, 10*time.Minute); err != nil {
		h.fail(w, err)
		return
	}
	query := strings.Join([]string{
		"client_id=" + phpURLEncode(cfg["application_id"]),
		"redirect_uri=" + phpURLEncode(redirect),
		"response_type=code",
		"scope=identify",
		"state=" + state,
		"prompt=consent",
	}, "&")
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"url": discordAuthorize + "?" + query}})
}

func (h *Handlers) discordJSON(ctx context.Context, req *http.Request) (map[string]any, bool) {
	resp, err := h.discordHTTP.Do(req.WithContext(ctx))
	if err != nil {
		h.log.Warn("discord request failed", "error", err)
		return nil, false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		h.log.Warn("discord request failed", "status", resp.StatusCode, "body", string(body))
		return nil, false
	}
	var out map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, false
	}
	return out, true
}

func jsonText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case nil:
		return ""
	}
	return ""
}

func (h *Handlers) discordRole(ctx context.Context, cfg map[string]string, method, discordID string) {
	guild, role, token := cfg["guild_id"], cfg["linked_role_id"], cfg["bot_token"]
	if guild == "" || role == "" || token == "" {
		return
	}
	req, err := http.NewRequest(method, discordAPI+"/guilds/"+guild+"/members/"+discordID+"/roles/"+role, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bot "+token)
	resp, err := h.discordHTTP.Do(req.WithContext(ctx))
	if err != nil {
		h.log.Warn("Discord: linked role update failed", "error", err)
		return
	}
	resp.Body.Close()
}

func (h *Handlers) CompleteDiscordLink(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.discordReady(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	code, _ := stringRule(errs, input, "code", true, 255)
	state, _ := stringRule(errs, input, "state", true, 64)
	if errs.Failed() {
		errs.Write(w)
		return
	}
	raw, found, err := h.cache.Pull(ctx, "discord_panel_link:"+state)
	if err != nil {
		h.fail(w, err)
		return
	}
	pending, _ := raw.(phpstr.OrderedObject)
	owner, _ := laravel.Field(pending, "user_id")
	if !found || pending == nil || owner != user {
		discordValidation(w, "state", "This Discord link has expired. Please try again.")
		return
	}
	redirect, _ := laravel.Field(pending, "redirect_uri")
	form := url.Values{"client_id": {cfg["application_id"]}, "client_secret": {cfg["client_secret"]}, "grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {jsonText(redirect)}}
	tokenReq, _ := http.NewRequest(http.MethodPost, discordAPI+"/oauth2/token", strings.NewReader(form.Encode()))
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")
	var discordUser map[string]any
	if tokens, ok := h.discordJSON(ctx, tokenReq); ok && jsonText(tokens["access_token"]) != "" {
		userReq, _ := http.NewRequest(http.MethodGet, discordAPI+"/users/@me", nil)
		userReq.Header.Set("Authorization", "Bearer "+jsonText(tokens["access_token"]))
		userReq.Header.Set("Accept", "application/json")
		discordUser, _ = h.discordJSON(ctx, userReq)
	}
	discordID := jsonText(discordUser["id"])
	if discordID == "" || discordID == "0" {
		discordValidation(w, "code", "Discord did not confirm your account. Please try again.")
		return
	}
	if bot, _ := laravel.Field(pending, "bot_state"); jsonText(bot) != "" {
		expected, _, err := h.cache.Pull(ctx, "discord_link:"+jsonText(bot))
		if err != nil {
			h.fail(w, err)
			return
		}
		if text, _ := settings.PHPString(expected); text != discordID {
			discordValidation(w, "state", "Sign in to Discord with the account you ran /link from.")
			return
		}
	}
	var existingUser int64
	err = h.db.QueryRowContext(ctx, `SELECT user_id FROM ext_discord_users WHERE discord_id = ? ORDER BY id LIMIT 1`, discordID).Scan(&existingUser)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err == nil && existingUser != user {
		discordValidation(w, "code", "That Discord account is already linked to another account.")
		return
	}
	username := jsonText(discordUser["global_name"])
	if discordUser["global_name"] == nil {
		username = jsonText(discordUser["username"])
	}
	discriminator := "0"
	if v, ok := discordUser["discriminator"]; ok && v != nil {
		discriminator = jsonText(v)
	}
	var avatar any
	if v := discordUser["avatar"]; v != nil {
		avatar = jsonText(v)
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	var linkID int64
	err = h.db.QueryRowContext(ctx, `SELECT id FROM ext_discord_users WHERE user_id = ? ORDER BY id LIMIT 1`, user).Scan(&linkID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = h.db.ExecContext(ctx, `INSERT INTO ext_discord_users (user_id, discord_id, discord_username, discord_discriminator, discord_avatar, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			user, discordID, username, discriminator, avatar, now, now)
	case err == nil:
		_, err = h.db.ExecContext(ctx, `UPDATE ext_discord_users SET discord_id = ?, discord_username = ?, discord_discriminator = ?, discord_avatar = ?, updated_at = ? WHERE id = ?`,
			discordID, username, discriminator, avatar, now, linkID)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.discordRole(ctx, cfg, http.MethodPut, discordID)
	h.Discord(w, r)
}

func (h *Handlers) UnlinkDiscord(w http.ResponseWriter, r *http.Request) {
	cfg, ok := h.discordReady(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	var id int64
	var discordID string
	err := h.db.QueryRowContext(ctx, `SELECT id, discord_id FROM ext_discord_users WHERE user_id = ? ORDER BY id LIMIT 1`, user).Scan(&id, &discordID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		h.fail(w, err)
		return
	}
	if err == nil {
		h.discordRole(ctx, cfg, http.MethodDelete, discordID)
		if _, err := h.db.ExecContext(ctx, `DELETE FROM ext_discord_users WHERE id = ?`, id); err != nil {
			h.fail(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

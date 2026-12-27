package signin

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/totp"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	challengeTTL = 5 * time.Minute
	userMorph    = `App\Models\User`
)

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	accounts *account.Handlers
	events   *bridge.Client
	enc      *laravel.Encrypter
	location *time.Location
	lifetime int
	log      *slog.Logger
	http     *http.Client
	signer   *laravel.Signer
	links    *links.Links

	attempts counter
	cache    *cache.Cache
}

func New(db *sql.DB, store *settings.Store, accounts *account.Handlers, events *bridge.Client, enc *laravel.Encrypter, location *time.Location, lifetime int, log *slog.Logger) *Handlers {
	memory, _ := cache.New(config.Cache{})
	return &Handlers{db: db, settings: store, accounts: accounts, events: events, enc: enc, location: location, lifetime: lifetime, log: log, http: &http.Client{Timeout: 10 * time.Second}, cache: memory}
}

func (h *Handlers) WithCache(shared *cache.Cache) *Handlers {
	h.cache = shared
	return h
}

func pendingLogin(value any) (int64, bool, bool) {
	fields, ok := value.(phpstr.OrderedObject)
	if !ok {
		return 0, false, false
	}
	var user int64
	remember := false
	for _, kv := range fields {
		switch kv.Key {
		case "user_id":
			switch v := kv.Value.(type) {
			case int64:
				user = v
			case string:
				user, _ = strconv.ParseInt(v, 10, 64)
			}
		case "remember":
			remember = settings.Truthy(kv.Value)
		}
	}
	return user, remember, user != 0
}

type counter struct {
	mu      sync.Mutex
	windows map[string]*window
}

type window struct {
	hits    int
	resetAt time.Time
}

func (c *counter) tooMany(key string, max int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	w, ok := c.windows[key]
	return ok && time.Now().Before(w.resetAt) && w.hits >= max
}

func (c *counter) hit(key string) {
	c.hitFor(key, time.Minute)
}

func (c *counter) hitFor(key string, decay time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.windows == nil {
		c.windows = map[string]*window{}
	}
	w, ok := c.windows[key]
	if !ok || !time.Now().Before(w.resetAt) {
		w = &window{resetAt: time.Now().Add(decay)}
		c.windows[key] = w
	}
	w.hits++
}

func (c *counter) clear(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.windows, key)
}

func fieldError(w http.ResponseWriter, field, message string) {
	laravel.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": message, "errors": map[string][]string{field: {message}}})
}

func boolValue(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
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

func (h *Handlers) captchaEnabled(ctx context.Context) (string, bool) {
	value, _ := h.settings.Get(ctx, "captcha")
	provider, _ := settings.PHPString(value)
	return provider, settings.Truthy(value) && provider != "disabled"
}

func (h *Handlers) verifyCaptcha(ctx context.Context, provider, response, ip string) bool {
	secretValue, _ := h.settings.Get(ctx, "captcha_secret")
	secret, _ := settings.PHPString(secretValue)
	endpoint := ""
	attempts := 1
	switch provider {
	case "turnstile":
		endpoint, attempts = "https://challenges.cloudflare.com/turnstile/v0/siteverify", 2
	case "hcaptcha":
		endpoint = "https://api.hcaptcha.com/siteverify"
	case "recaptcha-v2", "recaptcha-v3":
		endpoint = "https://www.google.com/recaptcha/api/siteverify"
	default:
		return true
	}
	form := url.Values{"secret": {secret}, "response": {response}, "remoteip": {ip}}
	if provider == "turnstile" {
		form.Set("idempotency_key", fmt.Sprintf("%x", time.Now().UnixNano()))
	}
	for i := 0; i < attempts; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return false
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		resp, err := h.http.Do(req)
		if err != nil {
			continue
		}
		var result struct {
			Success bool `json:"success"`
		}
		json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		if result.Success {
			return true
		}
	}
	return false
}

func (h *Handlers) captchaPasses(w http.ResponseWriter, r *http.Request, captcha string) bool {
	ctx := r.Context()
	provider, enabled := h.captchaEnabled(ctx)
	if !enabled {
		return true
	}
	if captcha == "" {
		fieldError(w, "captcha", "The CAPTCHA is required.")
		return false
	}
	if !h.verifyCaptcha(ctx, provider, captcha, reqctx.ClientIP(ctx)) {
		fieldError(w, "captcha", "The CAPTCHA was invalid.")
		return false
	}
	return true
}

func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)

	emailValue, _ := laravel.Field(input, "email")
	email, emailIsString := emailValue.(string)
	switch {
	case emailValue == nil:
		errs.Add("email", "required", nil)
	case !emailIsString || !laravel.ValidEmail(email):
		errs.Add("email", "email", nil)
	}
	passwordValue, _ := laravel.Field(input, "password")
	password, passwordIsString := passwordValue.(string)
	switch {
	case passwordValue == nil:
		errs.Add("password", "required", nil)
	case !passwordIsString:
		errs.Add("password", "string", nil)
	}
	remember := false
	if value, present := laravel.Field(input, "remember"); present {
		b, ok := boolValue(value)
		if !ok {
			errs.Add("remember", "boolean", nil)
		}
		remember = b
	}
	captchaValue, _ := laravel.Field(input, "captcha")
	captcha, captchaIsString := captchaValue.(string)
	if captchaValue != nil && !captchaIsString {
		errs.Add("captcha", "string", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	ip := reqctx.ClientIP(ctx)
	if !h.captchaPasses(w, r, captcha) {
		return
	}

	key := "login:" + strings.ToLower(email) + ":" + ip
	if h.attempts.tooMany(key, 5) {
		fieldError(w, "email", "Too many login attempts. Please try again in 60 seconds.")
		return
	}
	h.attempts.hit(key)

	var userID int64
	var hash string
	var secret sql.NullString
	err := h.db.QueryRowContext(ctx, `SELECT id, password, tfa_secret FROM users WHERE email = ? ORDER BY id LIMIT 1`, email).Scan(&userID, &hash, &secret)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !laravel.CheckPassword(hash, password)) {
		fieldError(w, "email", "These credentials do not match our records.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	if !settings.Truthy(secret.String) {
		h.attempts.clear(key)
	}
	h.completeLogin(w, r, userID, settings.Truthy(secret.String), remember)
}

func (h *Handlers) completeLogin(w http.ResponseWriter, r *http.Request, userID int64, twoFactor, remember bool) {
	if twoFactor {
		token := randomString(64)
		pending := phpstr.OrderedObject{{Key: "user_id", Value: userID}, {Key: "remember", Value: remember}}
		if err := h.cache.Put(r.Context(), "panel-2fa:"+token, pending, challengeTTL); err != nil {
			h.fail(w, err)
			return
		}
		laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"two_factor_required": true, "challenge": token, "expires_in": int(challengeTTL.Seconds()),
		}})
		return
	}
	h.issueSession(w, r, userID, remember, http.StatusOK)
}

func (h *Handlers) issueSession(w http.ResponseWriter, r *http.Request, userID int64, remember bool, status int) {
	ctx := r.Context()
	token := randomString(64)
	now := time.Now().In(h.location).Truncate(time.Second)
	var expires any
	var expiresAt laravel.Timestamp
	if remember {
		t := now.AddDate(0, 0, 30)
		expires, expiresAt = t, laravel.TimestampOf(t)
	}
	ulid := laravel.NewULID()
	if _, err := h.db.ExecContext(ctx,
		`INSERT INTO user_sessions (ulid, user_id, token_hash, ip_address, user_agent, last_activity, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ulid, userID, laravel.SessionTokenHash(token), nullable(reqctx.ClientIP(ctx)), audit.UserAgent(r), now, expires); err != nil {
		h.fail(w, err)
		return
	}

	url, ip, agent, method := audit.Origin(r, h.settings.Strings(ctx, "trusted_proxies"))
	h.events.Send(ctx, bridge.Context{URL: url, IP: ip, UserAgent: agent, Method: method}, nil, []bridge.Dispatch{{
		Event: `App\Events\Auth\Login`, Args: []bridge.Ref{{Model: userMorph, ID: userID}},
	}})

	user, err := h.accounts.LoadUser(ctx, userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, status, map[string]any{"data": map[string]any{
		"token": token, "session_id": ulid, "expires_at": expiresAt, "idle_timeout": h.lifetime, "user": user,
	}})
}

func (h *Handlers) TwoFactor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	challengeValue, _ := laravel.Field(input, "challenge")
	token, isString := challengeValue.(string)
	switch {
	case challengeValue == nil:
		errs.Add("challenge", "required", nil)
	case !isString:
		errs.Add("challenge", "string", nil)
	}
	codeValue, _ := laravel.Field(input, "code")
	code := ""
	switch v := codeValue.(type) {
	case nil:
		errs.Add("code", "required", nil)
	case json.Number:
		code = v.String()
	case string:
		code = v
		if !numeric(v) {
			errs.Add("code", "numeric", nil)
		}
	default:
		errs.Add("code", "numeric", nil)
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}

	expired := func() {
		laravel.WriteError(w, http.StatusGone, "The login attempt has expired. Please log in again.", "challenge_expired")
	}
	challengeKey := "panel-2fa:" + token
	stored, found, err := h.cache.Get(ctx, challengeKey)
	if err != nil {
		h.fail(w, err)
		return
	}
	userID, remember, valid := pendingLogin(stored)
	if !found || !valid {
		expired()
		return
	}

	key := "2fa:" + fmt.Sprint(userID)
	if h.attempts.tooMany(key, 5) {
		fieldError(w, "code", "Too many attempts.")
		return
	}
	h.attempts.hit(key)

	var secret sql.NullString
	err = h.db.QueryRowContext(ctx, `SELECT tfa_secret FROM users WHERE id = ?`, userID).Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !settings.Truthy(secret.String)) {
		if err := h.cache.Forget(ctx, challengeKey); err != nil {
			h.fail(w, err)
			return
		}
		expired()
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	plain, err := h.enc.DecryptString(secret.String)
	if err != nil {
		h.fail(w, err)
		return
	}
	usedKey := fmt.Sprintf("tfa_used_code_%d_%s", userID, code)
	if !verifyTOTP(plain, code, time.Now()) {
		fieldError(w, "code", "Invalid code.")
		return
	}
	used, err := h.cache.Has(ctx, usedKey)
	if err != nil {
		h.fail(w, err)
		return
	}
	if used {
		fieldError(w, "code", "Invalid code.")
		return
	}
	if err := h.cache.Put(ctx, usedKey, true, time.Minute); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.cache.Forget(ctx, challengeKey); err != nil {
		h.fail(w, err)
		return
	}
	h.attempts.clear(key)
	h.issueSession(w, r, userID, remember, http.StatusOK)
}

func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if session, ok := reqctx.SessionID(ctx); ok {
		if _, err := h.db.ExecContext(ctx, `DELETE FROM user_sessions WHERE id = ?`, session); err != nil {
			h.fail(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func verifyTOTP(secret, code string, now time.Time) bool {
	return totp.Verify(secret, code, now)
}

func numeric(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	_, ok := new(big.Float).SetString(s)
	return ok
}

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randomString(n int) string {
	out := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		v, _ := rand.Int(rand.Reader, max)
		out[i] = alphabet[v.Int64()]
	}
	return string(out)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	h.log.Error("sign-in request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

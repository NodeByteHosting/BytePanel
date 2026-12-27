package oauth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

var Scopes = []struct{ ID, Description string }{
	{"profile", "View your profile"},
}

func scopeDescription(id string) (string, bool) {
	for _, s := range Scopes {
		if s.ID == id {
			return s.Description, true
		}
	}
	return "", false
}

func hasScope(id string) bool {
	if id == "*" {
		return true
	}
	_, ok := scopeDescription(id)
	return ok
}

const (
	grantAuthCode   = "authorization_code"
	grantRefresh    = "refresh_token"
	grantClientCred = "client_credentials"
	grantDevice     = "urn:ietf:params:oauth:grant-type:device_code"
)

type Server struct {
	db       *sql.DB
	keys     *Keys
	password []byte
	location *time.Location
	log      *slog.Logger
	now      func() time.Time
}

func New(db *sql.DB, keys *Keys, appKey []byte, location *time.Location, log *slog.Logger) *Server {
	return &Server{db: db, keys: keys, password: appKey, location: location, log: log, now: time.Now}
}

func (s *Server) Keys() *Keys { return s.keys }

type Error struct {
	Status      int
	Type        string
	Description string
	Hint        *string
	RedirectURI *string
	invalidAuth bool
}

func (e *Error) Error() string { return e.Type }

func hint(s string) *string { return &s }

const invalidRequestMessage = "The request is missing a required parameter, includes an invalid parameter value, includes a parameter more than once, or is otherwise malformed."

func invalidRequest(param string, h ...string) *Error {
	text := "Check the `" + param + "` parameter"
	if len(h) > 0 {
		text = h[0]
	}
	return &Error{Status: 400, Type: "invalid_request", Description: invalidRequestMessage, Hint: hint(text)}
}

func unsupportedGrantType() *Error {
	return &Error{Status: 400, Type: "unsupported_grant_type", Description: "The authorization grant type is not supported by the authorization server.", Hint: hint("Check that all required parameters have been provided")}
}

func invalidClient() *Error {
	return &Error{Status: 401, Type: "invalid_client", Description: "Client authentication failed", invalidAuth: true}
}

func invalidScope(scope string, redirect *string) *Error {
	text := "Specify a scope in the request or set a default scope"
	if scope != "" {
		text = "Check the `" + htmlSpecialChars(scope) + "` scope"
	}
	return &Error{Status: 400, Type: "invalid_scope", Description: "The requested scope is invalid, unknown, or malformed", Hint: hint(text), RedirectURI: redirect}
}

func unauthorizedClient() *Error {
	return &Error{Status: 400, Type: "unauthorized_client", Description: "The authenticated client is not authorized to use this authorization grant type."}
}

func invalidGrant(h string) *Error {
	return &Error{Status: 400, Type: "invalid_grant", Description: "The provided authorization grant (e.g., authorization code, resource owner credentials) or refresh token is invalid, expired, revoked, does not match the redirection URI used in the authorization request, or was issued to another client.", Hint: hint(h)}
}

func invalidRefreshToken(h string) *Error {
	return &Error{Status: 400, Type: "invalid_grant", Description: "The refresh token is invalid.", Hint: hint(h)}
}

func accessDenied(h string, redirect *string) *Error {
	return &Error{Status: 401, Type: "access_denied", Description: "The resource owner or authorization server denied the request.", Hint: hint(h), RedirectURI: redirect}
}

func serverError(h string) *Error {
	return &Error{Status: 500, Type: "server_error", Description: "The authorization server encountered an unexpected condition which prevented it from fulfilling the request: " + h}
}

func htmlSpecialChars(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '&':
			rest := s[i+1:]
			if m := existingEntity.FindString(rest); m != "" {
				b.WriteByte('&')
				continue
			}
			b.WriteString("&amp;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#039;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

var existingEntity = regexp.MustCompile(`^(#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);`)

func (e *Error) payload() phpstr.OrderedObject {
	out := phpstr.OrderedObject{{Key: "error", Value: e.Type}, {Key: "error_description", Value: e.Description}}
	if e.Hint != nil {
		out = append(out, phpstr.KeyValue{Key: "hint", Value: *e.Hint})
	}
	return out
}

func (e *Error) Location() string {
	if e.RedirectURI == nil {
		return ""
	}
	uri := *e.RedirectURI
	if strings.Contains(uri, "?") {
		uri += "&"
	} else {
		uri += "?"
	}
	return uri + phpstr.BuildQuery(e.payload())
}

func (e *Error) Write(w http.ResponseWriter, r *http.Request) {
	if location := e.Location(); location != "" {
		w.Header().Set("Location", location)
		w.WriteHeader(http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if e.invalidAuth && r != nil && r.Header.Get("Authorization") != "" {
		scheme := "Basic"
		if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer") {
			scheme = "Bearer"
		}
		w.Header().Set("WWW-Authenticate", scheme+` realm="OAuth"`)
	}
	w.WriteHeader(e.Status)
	w.Write([]byte(phpstr.JSONEncode(e.payload())))
}

type params struct {
	values phpstr.OrderedObject
}

func (p params) raw(name string) (any, bool) {
	return laravel.Field(p.values, name)
}

func scalarString(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", true
	case string:
		return t, true
	case bool:
		if t {
			return "1", true
		}
		return "", true
	case json.Number:
		return t.String(), true
	case int64:
		return strconv.FormatInt(t, 10), true
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), true
	}
	return "", false
}

func parseParam(name string, value any, present bool, fallback *string) (*string, *Error) {
	if !present {
		value = ""
	}
	s, ok := scalarString(value)
	if !ok {
		return nil, invalidRequest(name)
	}
	s = strings.TrimSpace(s)
	if s == "" {
		if fallback == nil {
			return nil, nil
		}
		d := strings.TrimSpace(*fallback)
		if d == "" {
			return nil, nil
		}
		return &d, nil
	}
	return &s, nil
}

func (p params) get(name string, fallback *string) (*string, *Error) {
	value, present := p.raw(name)
	return parseParam(name, value, present, fallback)
}

func readParams(r *http.Request) params {
	if r.Body == nil {
		return params{values: phpstr.OrderedObject{}}
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.Contains(kind, "/json") || strings.Contains(kind, "+json") {
		return params{values: laravel.ReadInputFrom(raw)}
	}
	if kind == "application/x-www-form-urlencoded" {
		return params{values: phpstr.CleanQuery(phpstr.ParseQuery(string(raw)), "", map[string]bool{"current_password": true, "password": true, "password_confirmation": true})}
	}
	if kind == "multipart/form-data" {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if err := r.ParseMultipartForm(1 << 20); err == nil && r.MultipartForm != nil {
			var pairs []string
			for k, vs := range r.MultipartForm.Value {
				for _, v := range vs {
					pairs = append(pairs, url.QueryEscape(k)+"="+url.QueryEscape(v))
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
			return params{values: phpstr.CleanQuery(phpstr.ParseQuery(strings.Join(pairs, "&")), "", nil)}
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	return params{values: phpstr.OrderedObject{}}
}

func basicAuth(r *http.Request) (string, string, bool) {
	header := r.Header.Get("Authorization")
	if len(header) < 6 || !strings.EqualFold(header[:6], "Basic ") {
		return "", "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(header[6:])
	if err != nil {
		return "", "", false
	}
	user, pass, ok := strings.Cut(string(decoded), ":")
	if !ok || user == "" {
		return "", "", false
	}
	return user, pass, true
}

type Client struct {
	ID                   string
	UserID               sql.NullInt64
	Name                 string
	Secret               sql.NullString
	Provider             sql.NullString
	Redirect             string
	PersonalAccessClient bool
	PasswordClient       bool
	Revoked              bool
	CreatedAt            sql.NullTime
}

func (c *Client) RedirectURIs() []string {
	if c.Redirect == "" || c.Redirect == "0" {
		return []string{}
	}
	return strings.Split(c.Redirect, ",")
}

func (c *Client) Confidential() bool {
	return c.Secret.Valid && c.Secret.String != "" && c.Secret.String != "0"
}

func (c *Client) firstParty() bool {
	return !c.UserID.Valid || c.UserID.Int64 == 0
}

func (c *Client) GrantTypes() []string {
	var out []string
	if len(c.RedirectURIs()) > 0 {
		out = append(out, grantAuthCode)
	}
	if c.Confidential() && c.firstParty() {
		out = append(out, grantClientCred)
	}
	if len(c.RedirectURIs()) > 0 {
		out = append(out, "implicit")
	}
	if c.PasswordClient {
		out = append(out, "password")
	}
	if c.PersonalAccessClient && c.Confidential() {
		out = append(out, "personal_access")
	}
	return append(out, grantRefresh, grantDevice)
}

func (c *Client) Supports(grant string) bool {
	return slices.Contains(c.GrantTypes(), grant)
}

const clientColumns = "id, user_id, name, secret, provider, redirect, personal_access_client, password_client, revoked, created_at"

func scanClient(row interface{ Scan(...any) error }) (*Client, error) {
	var c Client
	if err := row.Scan(&c.ID, &c.UserID, &c.Name, &c.Secret, &c.Provider, &c.Redirect, &c.PersonalAccessClient, &c.PasswordClient, &c.Revoked, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Server) FindClient(ctx context.Context, id string) (*Client, error) {
	c, err := scanClient(s.db.QueryRowContext(ctx, "SELECT "+clientColumns+" FROM oauth_clients WHERE id = ? LIMIT 1", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (s *Server) activeClient(ctx context.Context, id string) (*Client, error) {
	c, err := s.FindClient(ctx, id)
	if err != nil || c == nil || c.Revoked {
		return nil, err
	}
	return c, nil
}

func (s *Server) clientOrFail(ctx context.Context, id, grant string) (*Client, error) {
	c, err := s.activeClient(ctx, id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, invalidClient()
	}
	if !c.Supports(grant) {
		return nil, unauthorizedClient()
	}
	return c, nil
}

func (s *Server) validateClient(ctx context.Context, r *http.Request, p params, grant string) (*Client, error) {
	user, pass, ok := basicAuth(r)
	var userDefault, passDefault *string
	if ok {
		userDefault, passDefault = &user, &pass
	}
	clientID, perr := p.get("client_id", userDefault)
	if perr != nil {
		return nil, perr
	}
	if clientID == nil {
		return nil, invalidRequest("client_id")
	}
	secret, perr := p.get("client_secret", passDefault)
	if perr != nil {
		return nil, perr
	}
	c, err := s.clientOrFail(ctx, *clientID, grant)
	if err != nil {
		return nil, err
	}
	if c.Confidential() {
		if secret == nil || *secret == "" {
			return nil, invalidRequest("client_secret")
		}
		if !laravel.CheckPassword(c.Secret.String, *secret) {
			return nil, invalidClient()
		}
	}
	return c, nil
}

func scopeList(raw *string) []string {
	if raw == nil {
		return nil
	}
	var out []string
	for _, part := range strings.Split(strings.TrimSpace(*raw), " ") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func validateScopes(scopes []string, redirect *string) ([]string, error) {
	out := []string{}
	for _, scope := range scopes {
		if !hasScope(scope) {
			return nil, invalidScope(scope, redirect)
		}
		out = append(out, scope)
	}
	return out, nil
}

func finalizeScopes(scopes []string, grant string) []string {
	out := []string{}
	for _, scope := range scopes {
		if scope == "*" && grant != "password" && grant != "personal_access" && grant != grantClientCred {
			continue
		}
		if hasScope(scope) {
			out = append(out, scope)
		}
	}
	return out
}

func encodeScopes(scopes []string) string {
	if len(scopes) == 0 {
		return "[]"
	}
	return phpstr.JSONEncode(toAny(scopes))
}

func toAny(list []string) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

func (s *Server) stamp(t time.Time) string {
	return t.In(s.location).Format("2006-01-02 15:04:05")
}

type issued struct {
	accessID  string
	userID    *string
	client    *Client
	scopes    []string
	expires   time.Time
	refreshID string
	refreshAt time.Time
}

func (s *Server) issueAccessToken(ctx context.Context, tx *sql.Tx, client *Client, userID *string, scopes []string, now time.Time) (*issued, error) {
	expires := now.In(s.location).AddDate(1, 0, 0)
	id := Identifier()
	var user any
	if userID != nil {
		user = *userID
	}
	stamp := s.stamp(now)
	if _, err := tx.ExecContext(ctx, "INSERT INTO oauth_access_tokens (id, user_id, client_id, scopes, revoked, expires_at, updated_at, created_at) VALUES (?, ?, ?, ?, 0, ?, ?, ?)",
		id, user, client.ID, encodeScopes(scopes), s.stamp(expires), stamp, stamp); err != nil {
		return nil, err
	}
	return &issued{accessID: id, userID: userID, client: client, scopes: scopes, expires: expires}, nil
}

func (s *Server) issueRefreshToken(ctx context.Context, tx *sql.Tx, token *issued, now time.Time) error {
	if !token.client.Supports(grantRefresh) {
		return nil
	}
	token.refreshID = Identifier()
	token.refreshAt = now.In(s.location).AddDate(1, 0, 0)
	_, err := tx.ExecContext(ctx, "INSERT INTO oauth_refresh_tokens (id, access_token_id, revoked, expires_at) VALUES (?, ?, 0, ?)", token.refreshID, token.accessID, s.stamp(token.refreshAt))
	return err
}

func (s *Server) tokenResponse(w http.ResponseWriter, token *issued, now time.Time) error {
	key, err := s.keys.Private()
	if err != nil {
		return err
	}
	subject := token.client.ID
	if token.userID != nil {
		subject = *token.userID
	}
	jwt, err := Sign(key, Claims{Audience: []string{token.client.ID}, ID: token.accessID, Subject: subject, IssuedAt: now, NotAfter: now, Expires: token.expires, Scopes: token.scopes})
	if err != nil {
		return err
	}
	body := phpstr.OrderedObject{
		{Key: "token_type", Value: "Bearer"},
		{Key: "expires_in", Value: token.expires.Unix() - time.Now().Unix()},
		{Key: "access_token", Value: jwt},
	}
	if token.refreshID != "" {
		var user any
		if token.userID != nil {
			user = *token.userID
		}
		payload := phpstr.JSONEncode(phpstr.OrderedObject{
			{Key: "client_id", Value: token.client.ID},
			{Key: "refresh_token_id", Value: token.refreshID},
			{Key: "access_token_id", Value: token.accessID},
			{Key: "scopes", Value: toAny(token.scopes)},
			{Key: "user_id", Value: user},
			{Key: "expire_time", Value: token.refreshAt.Unix()},
		})
		encrypted, err := DefuseEncryptWithPassword([]byte(payload), s.password)
		if err != nil {
			return err
		}
		body = append(body, phpstr.KeyValue{Key: "refresh_token", Value: encrypted})
	}
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(phpstr.JSONEncode(body)))
	return nil
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var oauthErr *Error
	if errors.As(err, &oauthErr) {
		oauthErr.Write(w, r)
		return
	}
	s.log.Error("oauth request failed", "path", r.URL.Path, "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

var errNoDeviceTable = errors.New("oauth: device codes are not stored on this installation")

func (s *Server) Token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := readParams(r)
	grant, _ := p.raw("grant_type")
	grantType, _ := grant.(string)
	var err error
	switch grantType {
	case grantAuthCode:
		err = s.authCodeGrant(ctx, w, r, p)
	case grantRefresh:
		err = s.refreshGrant(ctx, w, r, p)
	case grantClientCred:
		err = s.clientCredentialsGrant(ctx, w, r, p)
	case grantDevice:
		err = s.deviceGrant(ctx, r, p)
	default:
		err = unsupportedGrantType()
	}
	if err != nil {
		s.fail(w, r, err)
	}
}

type authCodePayload struct {
	ClientID            *string  `json:"client_id"`
	RedirectURI         *string  `json:"redirect_uri"`
	AuthCodeID          *string  `json:"auth_code_id"`
	Scopes              []string `json:"scopes"`
	UserID              any      `json:"user_id"`
	ExpireTime          int64    `json:"expire_time"`
	CodeChallenge       *string  `json:"code_challenge"`
	CodeChallengeMethod *string  `json:"code_challenge_method"`
	hasChallengeMethod  bool
}

var pkcePattern = regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)

func userString(v any) *string {
	switch t := v.(type) {
	case string:
		return &t
	case float64:
		s := strconv.FormatInt(int64(t), 10)
		return &s
	case json.Number:
		s := t.String()
		return &s
	}
	return nil
}

func (s *Server) authCodeGrant(ctx context.Context, w http.ResponseWriter, r *http.Request, p params) error {
	client, err := s.validateClient(ctx, r, p, grantAuthCode)
	if err != nil {
		return err
	}
	code, perr := p.get("code", nil)
	if perr != nil {
		return perr
	}
	if code == nil {
		return invalidRequest("code")
	}
	plain, decErr := DefuseDecryptWithPassword(*code, s.password)
	if decErr != nil {
		return invalidGrant("Cannot validate the provided authorization code")
	}
	var payload authCodePayload
	var fields map[string]json.RawMessage
	if json.Unmarshal(plain, &fields) != nil || json.Unmarshal(plain, &payload) != nil {
		return invalidRequest("code", "Authorization code malformed")
	}
	_, payload.hasChallengeMethod = fields["code_challenge_method"]
	if _, ok := fields["auth_code_id"]; !ok || payload.AuthCodeID == nil {
		return invalidRequest("code", "Authorization code malformed")
	}
	if time.Now().Unix() > payload.ExpireTime {
		return invalidGrant("Authorization code has expired")
	}
	var revoked bool
	if err := s.db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT 1 FROM oauth_auth_codes WHERE id = ? AND revoked = 0)", *payload.AuthCodeID).Scan(&revoked); err != nil {
		return err
	}
	if revoked {
		return invalidGrant("Authorization code has been revoked")
	}
	if payload.ClientID == nil || *payload.ClientID != client.ID {
		return invalidRequest("code", "Authorization code was not issued to this client")
	}
	redirect, perr := p.get("redirect_uri", nil)
	if perr != nil {
		return perr
	}
	if payload.RedirectURI != nil && redirect == nil {
		return invalidRequest("redirect_uri")
	}
	if redirect != nil && (payload.RedirectURI == nil || *payload.RedirectURI != *redirect) {
		return invalidRequest("redirect_uri", "Invalid redirect URI")
	}
	scopes, err := validateScopes(payload.Scopes, nil)
	if err != nil {
		return err
	}
	scopes = finalizeScopes(scopes, grantAuthCode)
	verifier, perr := p.get("code_verifier", nil)
	if perr != nil {
		return perr
	}
	if payload.CodeChallenge == nil && verifier != nil {
		return invalidRequest("code_challenge", "code_verifier received when no code_challenge is present")
	}
	if payload.CodeChallenge != nil {
		if verifier == nil {
			return invalidRequest("code_verifier")
		}
		if !pkcePattern.MatchString(*verifier) {
			return invalidRequest("code_verifier", "Code Verifier must follow the specifications of RFC-7636.")
		}
		if payload.hasChallengeMethod {
			method := ""
			if payload.CodeChallengeMethod != nil {
				method = *payload.CodeChallengeMethod
			}
			switch method {
			case "S256":
				sum := sha256.Sum256([]byte(*verifier))
				if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(*payload.CodeChallenge)) != 1 {
					return invalidGrant("Failed to verify `code_verifier`.")
				}
			case "plain":
				if subtle.ConstantTimeCompare([]byte(*verifier), []byte(*payload.CodeChallenge)) != 1 {
					return invalidGrant("Failed to verify `code_verifier`.")
				}
			default:
				return serverError("Unsupported code challenge method `" + method + "`")
			}
		}
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	token, err := s.issueAccessToken(ctx, tx, client, userString(payload.UserID), scopes, now)
	if err != nil {
		return err
	}
	if err := s.issueRefreshToken(ctx, tx, token, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE oauth_auth_codes SET revoked = 1 WHERE id = ?", *payload.AuthCodeID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.tokenResponse(w, token, now)
}

type refreshPayload struct {
	ClientID       any      `json:"client_id"`
	RefreshTokenID string   `json:"refresh_token_id"`
	AccessTokenID  string   `json:"access_token_id"`
	Scopes         []string `json:"scopes"`
	UserID         any      `json:"user_id"`
	ExpireTime     int64    `json:"expire_time"`
}

func (s *Server) refreshGrant(ctx context.Context, w http.ResponseWriter, r *http.Request, p params) error {
	client, err := s.validateClient(ctx, r, p, grantRefresh)
	if err != nil {
		return err
	}
	encrypted, perr := p.get("refresh_token", nil)
	if perr != nil {
		return perr
	}
	if encrypted == nil {
		return invalidRequest("refresh_token")
	}
	plain, decErr := DefuseDecryptWithPassword(*encrypted, s.password)
	if decErr != nil {
		return invalidRefreshToken("Cannot decrypt the refresh token")
	}
	var old refreshPayload
	if err := json.Unmarshal(plain, &old); err != nil {
		return err
	}
	if id, ok := old.ClientID.(string); !ok || id != client.ID {
		return invalidRefreshToken("Token is not linked to client")
	}
	if old.ExpireTime < time.Now().Unix() {
		return invalidRefreshToken("Token has expired")
	}
	var revoked bool
	if err := s.db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT 1 FROM oauth_refresh_tokens WHERE id = ? AND revoked = 0)", old.RefreshTokenID).Scan(&revoked); err != nil {
		return err
	}
	if revoked {
		return invalidRefreshToken("Token has been revoked")
	}
	fallback := strings.Join(old.Scopes, " ")
	requested, perr := p.get("scope", &fallback)
	if perr != nil {
		return perr
	}
	scopes, err := validateScopes(scopeList(requested), nil)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if !slices.Contains(old.Scopes, scope) {
			return invalidScope(scope, nil)
		}
	}
	scopes = finalizeScopes(scopes, grantRefresh)
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE oauth_access_tokens SET revoked = 1, updated_at = ? WHERE id = ?", s.stamp(now), old.AccessTokenID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE oauth_refresh_tokens SET revoked = 1 WHERE id = ?", old.RefreshTokenID); err != nil {
		return err
	}
	token, err := s.issueAccessToken(ctx, tx, client, userString(old.UserID), scopes, now)
	if err != nil {
		return err
	}
	if err := s.issueRefreshToken(ctx, tx, token, now); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.tokenResponse(w, token, now)
}

func (s *Server) clientCredentialsGrant(ctx context.Context, w http.ResponseWriter, r *http.Request, p params) error {
	client, err := s.validateClient(ctx, r, p, grantClientCred)
	if err != nil {
		return err
	}
	if !client.Confidential() {
		return invalidClient()
	}
	requested, perr := p.get("scope", nil)
	if perr != nil {
		return perr
	}
	scopes, err := validateScopes(scopeList(requested), nil)
	if err != nil {
		return err
	}
	scopes = finalizeScopes(scopes, grantClientCred)
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	token, err := s.issueAccessToken(ctx, tx, client, nil, scopes, now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.tokenResponse(w, token, now)
}

func (s *Server) deviceGrant(ctx context.Context, r *http.Request, p params) error {
	if _, err := s.validateClient(ctx, r, p, grantDevice); err != nil {
		return err
	}
	code, perr := p.get("device_code", nil)
	if perr != nil {
		return perr
	}
	if code == nil {
		return invalidRequest("device_code")
	}
	return errNoDeviceTable
}

func (s *Server) DeviceCode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := readParams(r)
	user, _, hasBasic := basicAuth(r)
	var fallback *string
	if hasBasic {
		fallback = &user
	}
	err := func() error {
		clientID, perr := p.get("client_id", fallback)
		if perr != nil {
			return perr
		}
		if clientID == nil {
			return invalidRequest("client_id")
		}
		if _, err := s.clientOrFail(ctx, *clientID, grantDevice); err != nil {
			return err
		}
		requested, perr := p.get("scope", nil)
		if perr != nil {
			return perr
		}
		if _, err := validateScopes(scopeList(requested), nil); err != nil {
			return err
		}
		return errNoDeviceTable
	}()
	s.fail(w, r, err)
}

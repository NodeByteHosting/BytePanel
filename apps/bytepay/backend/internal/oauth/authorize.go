package oauth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var authorizeParams = []string{"response_type", "client_id", "redirect_uri", "scope", "state", "code_challenge", "code_challenge_method", "prompt"}

type authRequest struct {
	client        *Client
	redirectURI   *string
	state         *string
	scopes        []string
	codeChallenge *string
	method        *string
}

func makeRedirectURI(uri string, query phpstr.OrderedObject) string {
	if strings.Contains(uri, "?") {
		uri += "&"
	} else {
		uri += "?"
	}
	return uri + phpstr.BuildQuery(query)
}

func isLoopback(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	return u.Scheme == "http" && (u.Host == "127.0.0.1" || strings.HasPrefix(u.Host, "127.0.0.1:") || u.Host == "[::1]" || strings.HasPrefix(u.Host, "[::1]:"))
}

func withoutPort(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	u.Host = u.Hostname()
	if strings.Contains(u.Host, ":") {
		u.Host = "[" + u.Host + "]"
	}
	return u.String()
}

func redirectAllowed(uri string, allowed []string) bool {
	if isLoopback(uri) {
		target := withoutPort(uri)
		for _, a := range allowed {
			if withoutPort(a) == target {
				return true
			}
		}
		return false
	}
	for _, a := range allowed {
		if a == uri {
			return true
		}
	}
	return false
}

func (s *Server) validateAuthorization(ctx context.Context, query phpstr.OrderedObject) (*authRequest, error) {
	get := func(name string, fallback *string) (*string, error) {
		value, present := laravel.Field(query, name)
		v, err := parseParam(name, value, present, fallback)
		if err != nil {
			return nil, err
		}
		return v, nil
	}
	responseType, _ := laravel.Field(query, "response_type")
	clientRaw, _ := laravel.Field(query, "client_id")
	if responseType != "code" || clientRaw == nil {
		return nil, unsupportedGrantType()
	}
	clientID, err := get("client_id", nil)
	if err != nil {
		return nil, err
	}
	if clientID == nil {
		return nil, invalidRequest("client_id")
	}
	client, err := s.clientOrFail(ctx, *clientID, grantAuthCode)
	if err != nil {
		return nil, err
	}
	redirect, err := get("redirect_uri", nil)
	if err != nil {
		return nil, err
	}
	uris := client.RedirectURIs()
	if redirect != nil {
		if !redirectAllowed(*redirect, uris) {
			return nil, invalidClient()
		}
	} else if len(uris) != 1 {
		return nil, invalidClient()
	}
	state, err := get("state", nil)
	if err != nil {
		return nil, err
	}
	scopeRaw, err := get("scope", hint(""))
	if err != nil {
		return nil, err
	}
	base := ""
	if redirect != nil {
		base = *redirect
	} else if len(uris) > 0 {
		base = uris[0]
	}
	stateQuery := phpstr.OrderedObject{}
	if state != nil {
		stateQuery = append(stateQuery, phpstr.KeyValue{Key: "state", Value: *state})
	}
	scopeRedirect := makeRedirectURI(base, stateQuery)
	scopes, err := validateScopes(scopeList(scopeRaw), &scopeRedirect)
	if err != nil {
		return nil, err
	}
	req := &authRequest{client: client, redirectURI: redirect, state: state, scopes: scopes}
	challenge, err := get("code_challenge", nil)
	if err != nil {
		return nil, err
	}
	if challenge != nil {
		method, err := get("code_challenge_method", hint("plain"))
		if err != nil {
			return nil, err
		}
		if method == nil {
			return nil, invalidRequest("code_challenge_method", "Code challenge method must be provided when `code_challenge` is set.")
		}
		if *method != "S256" && *method != "plain" {
			return nil, invalidRequest("code_challenge_method", "Code challenge method must be one of `S256`, `plain`")
		}
		if !pkcePattern.MatchString(*challenge) {
			return nil, invalidRequest("code_challenge", "Code challenge must follow the specifications of RFC-7636.")
		}
		req.codeChallenge, req.method = challenge, method
	} else if !client.Confidential() {
		return nil, invalidRequest("code_challenge", "Code challenge must be provided for public clients")
	}
	return req, nil
}

func (s *Server) parseAuthorize(w http.ResponseWriter, r *http.Request) (*authRequest, bool) {
	ctx := r.Context()
	input := laravel.ReadInput(r)
	errs := validate.New(ctx)
	raw, present := laravel.Field(input, "query")
	var query phpstr.OrderedObject
	switch v := raw.(type) {
	case phpstr.OrderedObject:
		query = v
	case []any:
		for i, item := range v {
			query = append(query, phpstr.KeyValue{Key: strconv.Itoa(i), Value: item})
		}
	}
	switch {
	case !present || raw == nil || ((query != nil || isList(raw)) && len(query) == 0):
		errs.Add("query", "required", nil)
	case query == nil:
		if s, ok := raw.(string); ok && strings.TrimSpace(s) == "" {
			errs.Add("query", "required", nil)
		} else {
			errs.Add("query", "array", nil)
		}
	default:
		for _, kv := range query {
			field := "query." + kv.Key
			switch v := kv.Value.(type) {
			case nil:
			case string:
				if utf8.RuneCountInString(v) > 2000 {
					errs.AddWildcard(field, "max.string", map[string]string{"max": "2000"})
				}
			default:
				errs.AddWildcard(field, "string", nil)
			}
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return nil, false
	}
	params := phpstr.OrderedObject{}
	for _, kv := range query {
		for _, allowed := range authorizeParams {
			if kv.Key == allowed {
				params = append(params, kv)
			}
		}
	}
	if v, _ := laravel.Field(params, "response_type"); v != "code" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "Only the authorization code flow is supported.", "")
		return nil, false
	}
	req, err := s.validateAuthorization(ctx, params)
	var oauthErr *Error
	if errors.As(err, &oauthErr) {
		message := oauthErr.Description
		if oauthErr.Hint != nil && *oauthErr.Hint != "" {
			message = *oauthErr.Hint
		}
		laravel.WriteError(w, http.StatusUnprocessableEntity, message, "")
		return nil, false
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return req, true
}

func isList(v any) bool {
	_, ok := v.([]any)
	return ok
}

func (s *Server) Inspect(w http.ResponseWriter, r *http.Request) {
	req, ok := s.parseAuthorize(w, r)
	if !ok {
		return
	}
	var host any
	if req.redirectURI != nil {
		if u, err := url.Parse(*req.redirectURI); err == nil && u.Hostname() != "" {
			host = u.Hostname()
		}
	}
	scopes := []any{}
	seen := map[string]bool{}
	for _, id := range req.scopes {
		if seen[id] {
			continue
		}
		seen[id] = true
		if description, ok := scopeDescription(id); ok {
			scopes = append(scopes, phpstr.OrderedObject{{Key: "id", Value: id}, {Key: "description", Value: description}})
		}
	}
	writeJSON(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{
		{Key: "client", Value: phpstr.OrderedObject{{Key: "id", Value: req.client.ID}, {Key: "name", Value: req.client.Name}}},
		{Key: "redirect_host", Value: host},
		{Key: "scopes", Value: scopes},
	}}})
}

func (s *Server) Approve(w http.ResponseWriter, r *http.Request) {
	s.complete(w, r, true)
}

func (s *Server) Deny(w http.ResponseWriter, r *http.Request) {
	s.complete(w, r, false)
}

func (s *Server) complete(w http.ResponseWriter, r *http.Request, approved bool) {
	req, ok := s.parseAuthorize(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	userID := strconv.FormatInt(user, 10)
	final := ""
	if req.redirectURI != nil {
		final = *req.redirectURI
	} else if uris := req.client.RedirectURIs(); len(uris) > 0 {
		final = uris[0]
	}
	var state any
	if req.state != nil {
		state = *req.state
	}
	var location string
	if approved {
		now := s.now()
		expires := now.Add(10 * 60 * 1e9)
		id := Identifier()
		if _, err := s.db.ExecContext(ctx, "INSERT INTO oauth_auth_codes (id, user_id, client_id, scopes, revoked, expires_at) VALUES (?, ?, ?, ?, 0, ?)",
			id, userID, req.client.ID, encodeScopes(req.scopes), s.stamp(expires)); err != nil {
			s.fail(w, r, err)
			return
		}
		var redirect, challenge, method any
		if req.redirectURI != nil {
			redirect = *req.redirectURI
		}
		if req.codeChallenge != nil {
			challenge, method = *req.codeChallenge, *req.method
		}
		payload := phpstr.JSONEncode(phpstr.OrderedObject{
			{Key: "client_id", Value: req.client.ID},
			{Key: "redirect_uri", Value: redirect},
			{Key: "auth_code_id", Value: id},
			{Key: "scopes", Value: toAny(req.scopes)},
			{Key: "user_id", Value: userID},
			{Key: "expire_time", Value: expires.Unix()},
			{Key: "code_challenge", Value: challenge},
			{Key: "code_challenge_method", Value: method},
		})
		code, err := DefuseEncryptWithPassword([]byte(payload), s.password)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		location = makeRedirectURI(final, phpstr.OrderedObject{{Key: "code", Value: code}, {Key: "state", Value: state}})
	} else {
		redirect := makeRedirectURI(final, phpstr.OrderedObject{{Key: "state", Value: state}})
		location = accessDenied("The user denied the request", &redirect).Location()
	}
	if location == "" {
		laravel.WriteError(w, http.StatusUnprocessableEntity, "The application did not provide a redirect address.", "")
		return
	}
	writeJSON(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "redirect", Value: location}}}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write([]byte(phpstr.JSONEncode(body)))
}

func unauthenticated(w http.ResponseWriter) {
	laravel.WriteError(w, http.StatusUnauthorized, "Unauthenticated.", "")
}

func (s *Server) Me(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	header := r.Header.Get("Authorization")
	token := ""
	if i := strings.Index(strings.ToLower(header), "bearer "); i >= 0 {
		token = strings.TrimSpace(header[i+7:])
	}
	if token == "" {
		unauthenticated(w)
		return
	}
	key, err := s.keys.Public()
	if err != nil {
		unauthenticated(w)
		return
	}
	claims, err := Verify(key, token, s.now())
	if err != nil || len(claims.Audience) == 0 {
		unauthenticated(w)
		return
	}
	var revoked bool
	if err := s.db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT 1 FROM oauth_access_tokens WHERE id = ? AND revoked = 0)", claims.ID).Scan(&revoked); err != nil {
		s.fail(w, r, err)
		return
	}
	if revoked {
		unauthenticated(w)
		return
	}
	client, err := s.activeClient(ctx, claims.Audience[0])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if client == nil || (client.Provider.Valid && client.Provider.String != "" && client.Provider.String != "users") {
		unauthenticated(w)
		return
	}
	if claims.Subject == "" || (claims.Subject == claims.Audience[0] && client.Supports(grantClientCred)) {
		unauthenticated(w)
		return
	}
	scoped := false
	for _, scope := range claims.Scopes {
		if scope == "*" || scope == "profile" {
			scoped = true
		}
	}
	user, err := s.userJSON(ctx, claims.Subject)
	if errors.Is(err, sql.ErrNoRows) {
		unauthenticated(w)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !scoped {
		laravel.WriteError(w, http.StatusForbidden, "Invalid scope(s) provided.", "")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) userJSON(ctx context.Context, id string) (phpstr.OrderedObject, error) {
	var (
		userID             int64
		first, last, email sql.NullString
		role               sql.NullInt64
		verified, created  sql.NullTime
		updated            sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, "SELECT id, first_name, last_name, email, role_id, email_verified_at, created_at, updated_at FROM users WHERE id = ? LIMIT 1", id).
		Scan(&userID, &first, &last, &email, &role, &verified, &created, &updated)
	if err != nil {
		return nil, err
	}
	str := func(v sql.NullString) any {
		if v.Valid {
			return v.String
		}
		return nil
	}
	date := func(v sql.NullTime) any {
		if !v.Valid {
			return nil
		}
		return v.Time.UTC().Format("2006-01-02T15:04:05.000000Z")
	}
	var roleID any
	if role.Valid {
		roleID = role.Int64
	}
	return phpstr.OrderedObject{
		{Key: "id", Value: userID},
		{Key: "first_name", Value: str(first)},
		{Key: "last_name", Value: str(last)},
		{Key: "email", Value: str(email)},
		{Key: "role_id", Value: roleID},
		{Key: "email_verified_at", Value: date(verified)},
		{Key: "created_at", Value: date(created)},
		{Key: "updated_at", Value: date(updated)},
	}, nil
}

package auth

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

const touchEvery = 60 * time.Second

type Panel struct {
	key string
}

func NewPanel(key string) *Panel {
	return &Panel{key: key}
}

var (
	panelOrigin  = regexp.MustCompile(`(?i)^https?://[^/?#\s]+$`)
	referralCode = regexp.MustCompile(`^[A-Za-z0-9]{5,25}$`)
)

func (p *Panel) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.key == "" {
			laravel.WriteError(w, http.StatusServiceUnavailable, "The client API is not enabled.", "panel_disabled")
			return
		}
		given := r.Header.Get("X-Panel-Key")
		if subtle.ConstantTimeCompare([]byte(p.key), []byte(given)) != 1 {
			laravel.WriteError(w, http.StatusUnauthorized, "Invalid panel key.", "invalid_panel_key")
			return
		}

		ip := remoteIP(r)
		if forwarded := strings.TrimSpace(r.Header.Get("X-Panel-Client-IP")); net.ParseIP(forwarded) != nil {
			ip = forwarded
		}
		ctx := reqctx.WithClientIP(r.Context(), ip)
		if origin := r.Header.Get("X-Panel-Origin"); panelOrigin.MatchString(origin) {
			ctx = reqctx.WithPanelOrigin(ctx, origin)
		}
		if code := r.Header.Get("X-Panel-Referral"); referralCode.MatchString(code) {
			ctx = reqctx.WithReferral(ctx, code)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type Sessions struct {
	db       *sql.DB
	lifetime time.Duration
	loc      *time.Location
	log      *slog.Logger
}

func NewSessions(db *sql.DB, lifetimeMinutes int, loc *time.Location, log *slog.Logger) *Sessions {
	return &Sessions{db: db, lifetime: time.Duration(lifetimeMinutes) * time.Minute, loc: loc, log: log}
}

func (s *Sessions) Required(next http.Handler) http.Handler {
	return s.middleware(next, false)
}

func (s *Sessions) Optional(next http.Handler) http.Handler {
	return s.middleware(next, true)
}

func (s *Sessions) middleware(next http.Handler, optional bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := s.find(r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			s.log.Error("session lookup failed", "error", err)
			laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
			return
		}
		if session == nil {
			if optional {
				next.ServeHTTP(w, r)
				return
			}
			laravel.WriteError(w, http.StatusUnauthorized, "Unauthenticated.", "unauthenticated")
			return
		}

		if !reqctx.IsShadow(r.Context()) {
			s.touch(r, session)
		}

		ctx := reqctx.WithUserID(r.Context(), session.userID)
		ctx = reqctx.WithSessionID(ctx, session.id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type session struct {
	id           int64
	userID       int64
	lastActivity time.Time
	ip           sql.NullString
	userAgent    sql.NullString
}

func (s *Sessions) find(r *http.Request) (*session, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	if !ok || token == "" {
		return nil, nil
	}

	now := time.Now().In(s.loc)
	var found session
	err := s.db.QueryRowContext(r.Context(), `
		SELECT id, user_id, last_activity, ip_address, user_agent
		FROM user_sessions
		WHERE token_hash = ?
		  AND ((expires_at IS NOT NULL AND expires_at > ?) OR (expires_at IS NULL AND last_activity > ?))
		LIMIT 1`,
		laravel.SessionTokenHash(token), now, now.Add(-s.lifetime),
	).Scan(&found.id, &found.userID, &found.lastActivity, &found.ip, &found.userAgent)
	if err != nil {
		return nil, err
	}
	return &found, nil
}

func (s *Sessions) touch(r *http.Request, current *session) {
	ip := reqctx.ClientIP(r.Context())
	agent := r.Header.Get("X-Panel-User-Agent")
	if agent == "" {
		agent = r.UserAgent()
	}
	if len(agent) > 512 {
		agent = agent[:512]
	}

	now := time.Now().In(s.loc)
	lastActivity := current.lastActivity
	if now.Sub(current.lastActivity) >= touchEvery {
		lastActivity = now
	}
	if lastActivity.Equal(current.lastActivity) && current.ip.String == ip && current.userAgent.String == agent {
		return
	}

	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE user_sessions SET last_activity = ?, ip_address = ?, user_agent = ? WHERE id = ?`,
		lastActivity, nullable(ip), nullable(agent), current.id,
	); err != nil {
		s.log.Warn("session touch failed", "error", err)
	}
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

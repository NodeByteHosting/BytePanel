package account

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/fraud"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
	"nodebytehosting/bytepay-backend/internal/webpush"
)

const userType = `App\Models\User`

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	appURL   string
	log      *slog.Logger
	lifetime time.Duration
	location *time.Location
	events   *bridge.Client
	links    *links.Links
	gateways *savedMethods
	cache    *cache.Cache

	encrypter *laravel.Encrypter
	issuer    string
	fraud     *fraud.Screener
	push      *webpush.Sender

	discordPanel string
	discordHTTP  *http.Client
}

func New(db *sql.DB, store *settings.Store, appURL string, log *slog.Logger) *Handlers {
	memory, _ := cache.New(config.Cache{})
	return &Handlers{db: db, settings: store, appURL: appURL, log: log, lifetime: 120 * time.Minute, location: time.UTC, cache: memory}
}

func (h *Handlers) WithCache(shared *cache.Cache) *Handlers {
	h.cache = shared
	return h
}

func (h *Handlers) WithSessions(lifetimeMinutes int, location *time.Location) *Handlers {
	h.lifetime = time.Duration(lifetimeMinutes) * time.Minute
	h.location = location
	return h
}

func (h *Handlers) loc() *time.Location { return h.location }

func (h *Handlers) sessionLifetime() time.Duration { return h.lifetime }

type User struct {
	ID               int64              `json:"id"`
	FirstName        string             `json:"first_name"`
	LastName         string             `json:"last_name"`
	Name             string             `json:"name"`
	Email            string             `json:"email"`
	EmailVerified    bool               `json:"email_verified"`
	AvatarURL        string             `json:"avatar_url"`
	TwoFactorEnabled bool               `json:"two_factor_enabled"`
	IsAdmin          bool               `json:"is_admin"`
	Permissions      []string           `json:"permissions"`
	Properties       laravel.OrderedMap `json:"properties"`
	CreatedAt        laravel.Timestamp  `json:"created_at"`
}

func (h *Handlers) Me(w http.ResponseWriter, r *http.Request) {
	id, _ := reqctx.UserID(r.Context())
	user, err := h.LoadUser(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": user})
}

func (h *Handlers) LoadUser(ctx context.Context, id int64) (*User, error) {
	var u User
	var verifiedAt sql.NullTime
	var tfaSecret sql.NullString
	var roleID sql.NullInt64
	err := h.db.QueryRowContext(ctx,
		`SELECT id, first_name, last_name, email, email_verified_at, tfa_secret, role_id, created_at FROM users WHERE id = ?`, id,
	).Scan(&u.ID, &u.FirstName, &u.LastName, &u.Email, &verifiedAt, &tfaSecret, &roleID, &u.CreatedAt)
	if err != nil {
		return nil, err
	}

	u.Name = u.FirstName + " " + u.LastName
	u.EmailVerified = verifiedAt.Valid
	u.TwoFactorEnabled = tfaSecret.Valid && tfaSecret.String != ""
	u.Permissions = []string{}

	if roleID.Valid {
		var raw sql.NullString
		err := h.db.QueryRowContext(ctx, `SELECT permissions FROM roles WHERE id = ?`, roleID.Int64).Scan(&raw)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, err
		default:
			u.IsAdmin = true
			if raw.Valid {
				json.Unmarshal([]byte(raw.String), &u.Permissions)
				if u.Permissions == nil {
					u.Permissions = []string{}
				}
			}
		}
	}

	rows, err := h.db.QueryContext(ctx, "SELECT `key`, value FROM properties WHERE model_type = ? AND model_id = ? ORDER BY id", userType, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		u.Properties = append(u.Properties, laravel.Pair{Key: key, Value: value})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	avatar, err := h.Avatar(ctx, u.ID, u.Email)
	if err != nil {
		return nil, err
	}
	u.AvatarURL = avatar
	return &u, nil
}

func (h *Handlers) Avatar(ctx context.Context, userID int64, email string) (string, error) {
	enabled, err := h.settings.ExtensionEnabled(ctx, "Discord")
	if err != nil {
		return "", err
	}
	if enabled {
		var discordID, discordAvatar sql.NullString
		err := h.db.QueryRowContext(ctx, `SELECT discord_id, discord_avatar FROM ext_discord_users WHERE user_id = ? LIMIT 1`, userID).
			Scan(&discordID, &discordAvatar)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if discordAvatar.Valid && discordAvatar.String != "" {
			return "https://cdn.discordapp.com/avatars/" + discordID.String + "/" + discordAvatar.String + ".png?size=128", nil
		}
	}

	sum := md5.Sum([]byte(asciiLower(email)))
	return "https://www.gravatar.com/avatar/" + hex.EncodeToString(sum[:]) + "?d=" + url.QueryEscape(h.settings.String(ctx, "gravatar_default", "")), nil
}

type Notification struct {
	ID        int64             `json:"id"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	URL       *string           `json:"url"`
	Read      bool              `json:"read"`
	CreatedAt laravel.Timestamp `json:"created_at"`
}

func (h *Handlers) NotificationSummary(w http.ResponseWriter, r *http.Request) {
	id, _ := reqctx.UserID(r.Context())
	unread, err := h.unread(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	latest, err := h.notifications(r.Context(), id, false, 6, 0)
	if err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"unread": unread, "latest": latest}})
}

func (h *Handlers) Notifications(w http.ResponseWriter, r *http.Request) {
	id, _ := reqctx.UserID(r.Context())
	query := r.URL.Query()

	onlyUnread := false
	if raw, present := query["unread"]; present {
		switch raw[0] {
		case "1":
			onlyUnread = true
		case "0":
		default:
			errs := validate.New(r.Context())
			errs.Add("unread", "boolean", nil)
			errs.Write(w)
			return
		}
	}

	perPage := 20
	if raw, present := query["per_page"]; present {
		perPage = phpInt(raw[0])
	}
	perPage = clamp(perPage, 1, 50)
	page := intParam(query.Get("page"), 1)
	if page < 1 {
		page = 1
	}

	total, err := h.count(r.Context(), id, onlyUnread)
	if err != nil {
		h.fail(w, err)
		return
	}
	items, err := h.notifications(r.Context(), id, onlyUnread, perPage, (page-1)*perPage)
	if err != nil {
		h.fail(w, err)
		return
	}
	unread, err := h.unread(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}

	var from, to *int
	if len(items) > 0 {
		f := (page-1)*perPage + 1
		t := f + len(items) - 1
		from, to = &f, &t
	}
	lastPage := int(math.Max(1, math.Ceil(float64(total)/float64(perPage))))

	laravel.WriteJSON(w, http.StatusOK, map[string]any{
		"data": items,
		"meta": map[string]any{
			"current_page": page,
			"last_page":    lastPage,
			"per_page":     perPage,
			"total":        total,
			"from":         from,
			"to":           to,
			"unread":       unread,
		},
	})
}

func (h *Handlers) notifications(ctx context.Context, userID int64, onlyUnread bool, limit, offset int) ([]Notification, error) {
	query := `SELECT id, title, body, url, read_at, created_at FROM notifications WHERE user_id = ? AND show_in_app = 1`
	if onlyUnread {
		query += ` AND read_at IS NULL`
	}
	query += ` ORDER BY id DESC LIMIT ? OFFSET ?`

	rows, err := h.db.QueryContext(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Notification{}
	for rows.Next() {
		var n Notification
		var link sql.NullString
		var readAt sql.NullTime
		if err := rows.Scan(&n.ID, &n.Title, &n.Body, &link, &readAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		n.Read = readAt.Valid
		n.URL = h.panelURL(link)
		items = append(items, n)
	}
	return items, rows.Err()
}

func (h *Handlers) count(ctx context.Context, userID int64, onlyUnread bool) (int, error) {
	query := `SELECT COUNT(*) FROM notifications WHERE user_id = ? AND show_in_app = 1`
	if onlyUnread {
		query += ` AND read_at IS NULL`
	}
	var total int
	err := h.db.QueryRowContext(ctx, query, userID).Scan(&total)
	return total, err
}

func (h *Handlers) unread(ctx context.Context, userID int64) (int, error) {
	return h.count(ctx, userID, true)
}

func (h *Handlers) panelURL(link sql.NullString) *string {
	if !link.Valid || link.String == "" {
		return nil
	}
	raw := link.String
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil
	}

	if parsed.Host == "" {
		if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
			return &raw
		}
		return nil
	}

	if app, err := url.Parse(h.appURL); err == nil && app.Hostname() != "" && strings.EqualFold(parsed.Hostname(), app.Hostname()) {
		path := parsed.EscapedPath()
		if path == "" {
			path = "/"
		}
		if parsed.RawQuery != "" {
			path += "?" + parsed.RawQuery
		}
		if strings.HasPrefix(path, "/admin") {
			return &raw
		}
		return &path
	}

	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		return &raw
	}
	return nil
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusUnauthorized, "Unauthenticated.", "unauthenticated")
		return
	}
	h.log.Error("account request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func intParam(raw string, fallback int) int {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func phpInt(raw string) int {
	raw = strings.TrimSpace(raw)
	end := 0
	if end < len(raw) && (raw[end] == '-' || raw[end] == '+') {
		end++
	}
	for end < len(raw) && raw[end] >= '0' && raw[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(raw[:end])
	return n
}

func clamp(n, low, high int) int {
	return max(low, min(n, high))
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

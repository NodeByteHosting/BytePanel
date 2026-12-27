package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/account"
	"nodebytehosting/bytepay-backend/internal/billing"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/cache"
	"nodebytehosting/bytepay-backend/internal/jobs"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/mail"
	"nodebytehosting/bytepay-backend/internal/oauth"
	"nodebytehosting/bytepay-backend/internal/paginate"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/servers"
	"nodebytehosting/bytepay-backend/internal/settings"
)

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	accounts *account.Handlers
	billing  *billing.Handlers
	queue    *jobs.Queue

	attachments      string
	location         *time.Location
	appURL           string
	log              *slog.Logger
	events           *bridge.Client
	payments         *payments.Recorder
	gateways         *refundGateways
	lifecycle        *servers.Lifecycle
	cache            *cache.Cache
	mailer           *mail.Notifier
	appName          string
	system           SystemInfo
	oauth            *oauth.Server
	review           *ReviewProvisioning
	discordCommands  func(ctx context.Context) error
	discordUninstall func(ctx context.Context) error
	pricing          interface {
		ServicePrice(ctx context.Context, id int64) (string, error)
	}
}

func (h *Handlers) WithCache(c *cache.Cache) *Handlers {
	h.cache = c
	return h
}

func (h *Handlers) WithEvents(events *bridge.Client) *Handlers {
	h.events = events
	return h
}

func New(db *sql.DB, store *settings.Store, accounts *account.Handlers, location *time.Location, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, accounts: accounts, location: location, log: log}
}

type permissionsKey struct{}

type permissions []string

func (p permissions) has(permission string) bool {
	for _, granted := range p {
		if granted == "*" || granted == permission {
			return true
		}
	}
	return false
}

func (h *Handlers) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		user, _ := reqctx.UserID(ctx)
		var raw sql.NullString
		err := h.db.QueryRowContext(ctx,
			`SELECT r.permissions FROM users u JOIN roles r ON r.id = u.role_id WHERE u.id = ?`, user).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			laravel.WriteError(w, http.StatusForbidden, "You do not have access to the admin area.", "forbidden")
			return
		}
		if err != nil {
			h.fail(w, err)
			return
		}
		var granted permissions
		if raw.Valid {
			var decoded []any
			if json.Unmarshal([]byte(raw.String), &decoded) == nil {
				for _, item := range decoded {
					if s, ok := item.(string); ok {
						granted = append(granted, s)
					}
				}
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, permissionsKey{}, granted)))
	})
}

func can(ctx context.Context, permission string) bool {
	granted, _ := ctx.Value(permissionsKey{}).(permissions)
	return granted.has(permission)
}

func authorize(w http.ResponseWriter, r *http.Request, permission string) bool {
	if can(r.Context(), permission) {
		return true
	}
	laravel.WriteError(w, http.StatusForbidden, "You do not have permission to do this.", "")
	return false
}

func perPage(r *http.Request) int {
	values, ok := r.URL.Query()["per_page"]
	n := int64(25)
	if ok && len(values) > 0 && values[0] != "" {
		n = phpInt(values[0])
	}
	return int(min(max(n, 1), 100))
}

type pageMeta struct {
	CurrentPage int  `json:"current_page"`
	LastPage    int  `json:"last_page"`
	PerPage     int  `json:"per_page"`
	Total       int  `json:"total"`
	From        *int `json:"from"`
	To          *int `json:"to"`
}

type pager struct {
	page, perPage int
}

func newPager(r *http.Request) pager {
	return pager{page: paginate.CurrentPage(r.URL.Query().Get("page")), perPage: perPage(r)}
}

func (p pager) offset() int { return (p.page - 1) * p.perPage }

func (p pager) meta(total, count int) pageMeta {
	m := pageMeta{CurrentPage: p.page, LastPage: max((total+p.perPage-1)/p.perPage, 1), PerPage: p.perPage, Total: total}
	if count > 0 {
		from := p.offset() + 1
		to := from + count - 1
		m.From, m.To = &from, &to
	}
	return m
}

type userSummary struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func like(term string) string {
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(term)
	return "%" + escaped + "%"
}

func (h *Handlers) iso8601(t sql.NullTime) *string {
	if !t.Valid {
		return nil
	}
	s := t.Time.In(h.location).Format("2006-01-02T15:04:05-07:00")
	return &s
}

func phpInt(raw string) int64 {
	i := 0
	for i < len(raw) && strings.IndexByte(" \t\n\r\v\f", raw[i]) >= 0 {
		i++
	}
	start := i
	if i < len(raw) && (raw[i] == '+' || raw[i] == '-') {
		i++
	}
	for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
		i++
	}
	n, _ := strconv.ParseInt(raw[start:i], 10, 64)
	return n
}

func nullString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func (h *Handlers) setting(ctx context.Context, key string) any {
	value, _ := h.settings.Get(ctx, key)
	return value
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	h.log.Error("admin request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func cut(s, sep string) (string, string, bool) {
	return strings.Cut(s, sep)
}

func (h *Handlers) each(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := h.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func structMap(value any) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	encoded, err := json.Marshal(value)
	if err == nil {
		json.Unmarshal(encoded, &out)
	}
	return out
}

func nullInt(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

func dateInLocation(t time.Time, loc *time.Location) time.Time {
	local := t.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

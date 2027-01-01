package billing

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"nodebytehosting/bytepay-backend/internal/servers"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/money"
	"nodebytehosting/bytepay-backend/internal/paginate"
	"nodebytehosting/bytepay-backend/internal/payments"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	appURL   string
	servers  *servers.Checkout
	log      *slog.Logger
	events   *bridge.Client
	location *time.Location
	gateways *paymentGateways
	recorder *payments.Recorder
	storage  string
	panelURL string

	lifecycle       *servers.Lifecycle
	storageRecorder servers.Recorder
}

func New(db *sql.DB, store *settings.Store, appURL string, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, appURL: appURL, log: log}
}

type listQuery struct {
	status string
	page   paginate.Page
}

func (h *Handlers) parseList(w http.ResponseWriter, r *http.Request, statuses ...string) (listQuery, bool) {
	values := r.URL.Query()
	errs := validate.New(r.Context())
	status, _ := errs.In("status", values, statuses...)
	perPage, hasPerPage := errs.Int("per_page", values, validate.Ptr(1), validate.Ptr(100))
	if errs.Failed() {
		errs.Write(w)
		return listQuery{}, false
	}

	size := int(perPage)
	if !hasPerPage {
		size = int(h.settingInt(r.Context(), "pagination", 25))
	}
	return listQuery{
		status: status,
		page: paginate.Page{
			Current: paginate.CurrentPage(values.Get("page")),
			PerPage: size,
			Path:    laravel.RequestURL(r, h.settings.Strings(r.Context(), "trusted_proxies")),
		},
	}, true
}

func (h *Handlers) settingInt(ctx context.Context, key string, fallback int64) int64 {
	raw := strings.TrimSpace(h.settings.String(ctx, key, ""))
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

func (h *Handlers) currencies(ctx context.Context, codes []string) (map[string]*money.Currency, error) {
	return money.LoadCurrencies(ctx, h.db, codes)
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	h.log.Error("billing request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func userID(r *http.Request) int64 {
	id, _ := reqctx.UserID(r.Context())
	return id
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anys[T any](values []T) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func parseFloat(value sql.NullString) float64 {
	if !value.Valid {
		return 0
	}
	f, _ := strconv.ParseFloat(value.String, 64)
	return f
}

func dateString(value sql.NullTime) *string {
	if !value.Valid {
		return nil
	}
	s := value.Time.Format("2006-01-02")
	return &s
}

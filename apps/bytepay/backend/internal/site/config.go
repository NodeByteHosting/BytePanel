package site

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/settings"
)

const userMorph = `App\Models\User`

type Handlers struct {
	db       *sql.DB
	settings *settings.Store
	appName  string
	log      *slog.Logger
}

func New(db *sql.DB, store *settings.Store, appName string, log *slog.Logger) *Handlers {
	return &Handlers{db: db, settings: store, appName: appName, log: log}
}

type captcha struct {
	Provider any `json:"provider"`
	SiteKey  any `json:"site_key"`
}

type features struct {
	Knowledgebase    bool `json:"knowledgebase"`
	Announcements    bool `json:"announcements"`
	DiscordLink      bool `json:"discord_link"`
	FreeTrials       bool `json:"free_trials"`
	Affiliates       bool `json:"affiliates"`
	LookingGlass     bool `json:"looking_glass"`
	FraudDeviceCheck bool `json:"fraud_device_check"`
}

type property struct {
	Key           string          `json:"key"`
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Description   *string         `json:"description"`
	Required      bool            `json:"required"`
	AllowedValues json.RawMessage `json:"allowed_values"`
}

type config struct {
	CompanyName               any        `json:"company_name"`
	LogoURL                   any        `json:"logo_url"`
	LogoDarkURL               any        `json:"logo_dark_url"`
	TosURL                    any        `json:"tos_url"`
	RegistrationEnabled       bool       `json:"registration_enabled"`
	EmailVerificationRequired bool       `json:"email_verification_required"`
	Captcha                   *captcha   `json:"captcha"`
	Features                  features   `json:"features"`
	OAuthProviders            []string   `json:"oauth_providers"`
	RegistrationProperties    []property `json:"registration_properties"`
}

func (h *Handlers) Config(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	get := func(key string) any {
		value, _ := h.settings.Get(ctx, key)
		return value
	}

	out := config{
		CompanyName:               get("company_name"),
		LogoURL:                   logo(get("logo_cdn_url"), get("logo")),
		LogoDarkURL:               logo(get("logo_dark_cdn_url"), get("logo_dark")),
		TosURL:                    orNil(get("tos")),
		RegistrationEnabled:       !settings.Truthy(get("registration_disabled")),
		EmailVerificationRequired: settings.Truthy(get("mail_must_verify")),
		OAuthProviders:            []string{},
		RegistrationProperties:    []property{},
	}
	if out.CompanyName == nil {
		out.CompanyName = h.appName
	}
	if provider := get("captcha"); settings.Truthy(provider) && provider != "disabled" {
		out.Captcha = &captcha{Provider: provider, SiteKey: get("captcha_site_key")}
	}
	for _, provider := range []string{"google", "github", "discord"} {
		if settings.Truthy(get("oauth_" + provider)) {
			out.OAuthProviders = append(out.OAuthProviders, provider)
		}
	}

	var err error
	if out.Features, err = h.features(ctx); err != nil {
		h.fail(w, err)
		return
	}
	if out.RegistrationProperties, err = h.registrationProperties(ctx); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handlers) features(ctx context.Context) (features, error) {
	var f features
	enabled := map[string]bool{}
	for _, name := range []string{"Knowledgebase", "Announcements", "FreeTrial", "Affiliates", "FraudLabsPro"} {
		on, err := h.settings.ExtensionEnabled(ctx, name)
		if err != nil {
			return f, err
		}
		enabled[name] = on
	}
	f.Knowledgebase = enabled["Knowledgebase"]
	f.Announcements = enabled["Announcements"]
	f.FreeTrials = enabled["FreeTrial"]
	f.Affiliates = enabled["Affiliates"]

	discord, err := h.settings.DiscordLinkAvailable(ctx)
	if err != nil {
		return f, err
	}
	f.DiscordLink = discord

	if enabled["FraudLabsPro"] {
		cfg, err := h.settings.ExtensionSettings(ctx, "FraudLabsPro")
		if err != nil {
			return f, err
		}
		key, ok := settings.PHPString(cfg["api_key"])
		if ok && key != "" && strings.Trim(key, " \t\n\r\x00\x0B") != "" {
			f.FraudDeviceCheck = filterBool(cfg["device_validation"])
		}
	}

	err = h.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM looking_glass_locations WHERE enabled = 1 AND ping_url IS NOT NULL)`,
	).Scan(&f.LookingGlass)
	return f, err
}

func (h *Handlers) registrationProperties(ctx context.Context) ([]property, error) {
	rows, err := h.db.QueryContext(ctx,
		`SELECT `+"`key`"+`, name, type, description, required, allowed_values FROM custom_properties WHERE model = ? ORDER BY id`, userMorph)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []property{}
	for rows.Next() {
		var p property
		var description, allowed sql.NullString
		if err := rows.Scan(&p.Key, &p.Name, &p.Type, &description, &p.Required, &allowed); err != nil {
			return nil, err
		}
		if description.Valid {
			p.Description = &description.String
		}
		p.AllowedValues = json.RawMessage("null")
		if allowed.Valid && json.Valid([]byte(allowed.String)) {
			p.AllowedValues = json.RawMessage(allowed.String)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	h.log.Error("site request failed", "error", err)
	laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
}

func logo(cdn, file any) any {
	if settings.Truthy(cdn) {
		return cdn
	}
	if settings.Truthy(file) {
		path, _ := settings.PHPString(file)
		return laravel.StorageURL(path)
	}
	return nil
}

func orNil(value any) any {
	if settings.Truthy(value) {
		return value
	}
	return nil
}

func filterBool(value any) bool {
	s, ok := settings.PHPString(value)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

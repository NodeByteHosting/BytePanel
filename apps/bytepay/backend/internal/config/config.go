package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"
)

type Config struct {
	Addr            string
	AppURL          string
	AppName         string
	AppKey          string
	PanelKey        string
	BridgeKey       string
	PanelURL        string
	LaravelUpstream string
	RouteModes      map[string]string
	SessionLifetime int
	SettingsTTL     int
	StripeAPIBase   string
	PayPalAPIBase   string
	Cache           Cache
	JobsSync        bool
	CronEnabled     bool
	StoragePath     string
	MailMailer      string
	PushFromGo      bool
	DB              DB
}

type Cache struct {
	Redis       bool
	URL         string
	Host        string
	Port        string
	Username    string
	Password    string
	Database    int
	RedisPrefix string
	Prefix      string
}

type DB struct {
	Host     string
	Port     string
	Database string
	Username string
	Password string
	Timezone string
}

func (d DB) DSN() string {
	loc := d.Timezone
	if loc == "" {
		loc = "UTC"
	}
	loc = url.QueryEscape(loc)
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=%s&charset=utf8mb4&collation=utf8mb4_unicode_ci",
		d.Username, d.Password, d.Host, d.Port, d.Database, loc)
}

func Load(envFile string) (Config, error) {
	if envFile != "" {
		if err := loadEnvFile(envFile); err != nil && !os.IsNotExist(err) {
			return Config{}, err
		}
	}

	cfg := Config{
		Addr:            get("ADDR", ":8080"),
		AppURL:          strings.TrimRight(os.Getenv("APP_URL"), "/"),
		AppName:         envOr("APP_NAME", "BytePay"),
		AppKey:          os.Getenv("APP_KEY"),
		PanelKey:        os.Getenv("PANEL_API_KEY"),
		BridgeKey:       os.Getenv("BRIDGE_KEY"),
		PanelURL:        strings.TrimRight(os.Getenv("PANEL_URL"), "/"),
		LaravelUpstream: strings.TrimRight(os.Getenv("LARAVEL_UPSTREAM"), "/"),
		RouteModes:      parseModes(os.Getenv("ROUTE_MODES")),
		SessionLifetime: getInt("SESSION_LIFETIME", 120),
		SettingsTTL:     getInt("SETTINGS_TTL", 60),
		StripeAPIBase:   strings.TrimRight(get("STRIPE_API_BASE", "https://api.stripe.com"), "/"),
		PayPalAPIBase:   strings.TrimRight(os.Getenv("PAYPAL_API_BASE"), "/"),
		Cache:           loadCache(),
		JobsSync:        strings.EqualFold(os.Getenv("JOBS_SYNC"), "true"),
		CronEnabled:     strings.EqualFold(os.Getenv("CRON_ENABLED"), "true"),
		StoragePath:     os.Getenv("STORAGE_PATH"),
		MailMailer:      strings.ToLower(os.Getenv("MAIL_MAILER")),
		PushFromGo:      strings.EqualFold(os.Getenv("PUSH_FROM_GO"), "true"),
		DB: DB{
			Host:     get("DB_HOST", "127.0.0.1"),
			Port:     get("DB_PORT", "3306"),
			Database: os.Getenv("DB_DATABASE"),
			Username: os.Getenv("DB_USERNAME"),
			Password: os.Getenv("DB_PASSWORD"),
			Timezone: os.Getenv("DB_TIMEZONE"),
		},
	}

	if cfg.AppKey == "" {
		return cfg, fmt.Errorf("config: APP_KEY is required")
	}
	return cfg, nil
}

func parseModes(raw string) map[string]string {
	modes := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		name, mode, ok := strings.Cut(strings.TrimSpace(part), ":")
		if ok && name != "" {
			modes[strings.TrimSpace(name)] = strings.TrimSpace(mode)
		}
	}
	return modes
}

func get(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return value
}

func loadEnvFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

func envOr(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func slug(title string) string {
	var b strings.Builder
	pending := false
	for _, r := range strings.ToLower(strings.ReplaceAll(title, "@", "_at_")) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r > 127 && (unicode.IsLetter(r) || unicode.IsNumber(r)):
			if pending && b.Len() > 0 {
				b.WriteByte('_')
			}
			pending = false
			b.WriteRune(r)
		case r == '_' || r == '-' || unicode.IsSpace(r):
			pending = true
		}
	}
	return b.String()
}

func loadCache() Cache {
	name := slug(envOr("APP_NAME", "laravel"))
	return Cache{
		Redis:       strings.EqualFold(os.Getenv("CACHE_STORE"), "redis"),
		URL:         os.Getenv("REDIS_URL"),
		Host:        get("REDIS_HOST", "127.0.0.1"),
		Port:        get("REDIS_PORT", "6379"),
		Username:    os.Getenv("REDIS_USERNAME"),
		Password:    os.Getenv("REDIS_PASSWORD"),
		Database:    getInt("REDIS_CACHE_DB", 1),
		RedisPrefix: envOr("REDIS_PREFIX", name+"_database_"),
		Prefix:      envOr("CACHE_PREFIX", name+"_cache_"),
	}
}

// Package setup prepares a database for BytePay. It is run by `billing -setup`,
// is safe to run before every start, and never changes the tables of a database
// that is already in use.
package setup

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/laravel"
)

//go:embed schema.sql
var schemaSQL string

const minPasswordLength = 8

type Admin struct {
	Email     string
	Password  string
	FirstName string
	LastName  string
}

// OAuthClient is another product, such as GamePanel, that signs its users in
// with BytePay.
type OAuthClient struct {
	ID       string
	Secret   string
	Name     string
	Redirect string
}

type Options struct {
	Admin  Admin
	Client OAuthClient
	// EnsureKeys creates the OAuth signing keys when they don't exist yet.
	EnsureKeys func() error
}

func OptionsFromEnv(ensureKeys func() error) Options {
	return Options{
		Admin: Admin{
			Email:     strings.TrimSpace(os.Getenv("SETUP_ADMIN_EMAIL")),
			Password:  os.Getenv("SETUP_ADMIN_PASSWORD"),
			FirstName: os.Getenv("SETUP_ADMIN_FIRST_NAME"),
			LastName:  os.Getenv("SETUP_ADMIN_LAST_NAME"),
		},
		Client: OAuthClient{
			ID:       os.Getenv("SETUP_OAUTH_CLIENT_ID"),
			Secret:   os.Getenv("SETUP_OAUTH_CLIENT_SECRET"),
			Name:     os.Getenv("SETUP_OAUTH_CLIENT_NAME"),
			Redirect: os.Getenv("SETUP_OAUTH_CLIENT_REDIRECT"),
		},
		EnsureKeys: ensureKeys,
	}
}

func Run(ctx context.Context, cfg config.Config, opts Options, log *slog.Logger) error {
	db, err := open(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := loadSchema(ctx, db, cfg, log); err != nil {
		return err
	}
	if opts.EnsureKeys != nil && cfg.StoragePath != "" {
		if err := opts.EnsureKeys(); err != nil {
			return fmt.Errorf("setup: create oauth keys: %w", err)
		}
	}
	if opts.Admin.Email != "" {
		if err := ensureAdmin(ctx, db, opts.Admin, log); err != nil {
			return err
		}
	}
	if opts.Client.ID != "" {
		if err := ensureClient(ctx, db, opts.Client, log); err != nil {
			return err
		}
	}
	return nil
}

func open(ctx context.Context, cfg config.DB) (*sql.DB, error) {
	parsed, err := mysql.ParseDSN(cfg.DSN())
	if err != nil {
		return nil, err
	}
	parsed.MultiStatements = true
	connector, err := mysql.NewConnector(parsed)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("setup: connect to the database: %w", err)
	}
	return db, nil
}

func loadSchema(ctx context.Context, db *sql.DB, cfg config.Config, log *slog.Logger) error {
	var tables, users int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(table_name = 'users'), 0) FROM information_schema.tables WHERE table_schema = DATABASE()`).Scan(&tables, &users); err != nil {
		return err
	}
	if users > 0 {
		log.Info("database already set up")
		return nil
	}
	if tables > 0 {
		// The schema creates `users` last, so its absence means either another
		// application's database or an earlier run that stopped part way.
		return fmt.Errorf("setup: database %q has %d tables but isn't a complete BytePay database; use an empty one", cfg.DB.Database, tables)
	}

	// One connection, because the dump saves and restores session variables.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("setup: load the base schema: %w", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	for key, value := range map[string]string{
		"app_url":                      cfg.AppURL,
		"company_name":                 cfg.AppName,
		"theme_default_home_page_text": "Welcome to " + cfg.AppName + "!",
	} {
		if value == "" {
			continue
		}
		res, err := conn.ExecContext(ctx, "UPDATE settings SET value = ?, updated_at = ? WHERE `key` = ? AND settingable_type IS NULL", value, now, key)
		if err != nil {
			return err
		}
		if changed, err := res.RowsAffected(); err != nil {
			return err
		} else if changed > 0 {
			continue
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO settings (`key`, value, type, encrypted, created_at, updated_at) VALUES (?, ?, 'string', 0, ?, ?)", key, value, now, now); err != nil {
			return err
		}
	}
	log.Info("base schema loaded")
	return nil
}

func ensureAdmin(ctx context.Context, db *sql.DB, admin Admin, log *slog.Logger) error {
	var role int64
	if err := db.QueryRowContext(ctx, `SELECT id FROM roles WHERE name = 'admin' ORDER BY id LIMIT 1`).Scan(&role); err != nil {
		return fmt.Errorf("setup: find the admin role: %w", err)
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role_id = ?)`, role).Scan(&exists); err != nil {
		return err
	}
	if exists {
		log.Info("an admin already exists, not creating another")
		return nil
	}
	if !laravel.ValidEmail(admin.Email) {
		return errors.New("setup: the admin email address isn't valid")
	}
	if len(admin.Password) < minPasswordLength {
		return fmt.Errorf("setup: the admin password needs at least %d characters", minPasswordLength)
	}
	hash, err := laravel.HashPassword(admin.Password)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := db.ExecContext(ctx, `INSERT INTO users (first_name, last_name, email, role_id, email_verified_at, password, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		admin.FirstName, admin.LastName, admin.Email, role, now, hash, now, now); err != nil {
		return fmt.Errorf("setup: create the admin: %w", err)
	}
	log.Info("admin created")
	return nil
}

func ensureClient(ctx context.Context, db *sql.DB, client OAuthClient, log *slog.Logger) error {
	if client.Secret == "" || client.Redirect == "" {
		return errors.New("setup: SETUP_OAUTH_CLIENT_ID needs SETUP_OAUTH_CLIENT_SECRET and SETUP_OAUTH_CLIENT_REDIRECT too")
	}
	now := time.Now().UTC().Truncate(time.Second)
	var secret sql.NullString
	err := db.QueryRowContext(ctx, `SELECT secret FROM oauth_clients WHERE id = ?`, client.ID).Scan(&secret)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		hash, err := laravel.HashPassword(client.Secret)
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO oauth_clients (id, name, secret, provider, revoked, redirect, personal_access_client, password_client, updated_at, created_at) VALUES (?, ?, ?, NULL, 0, ?, 0, 0, ?, ?)`,
			client.ID, client.Name, hash, client.Redirect, now, now); err != nil {
			return fmt.Errorf("setup: create the oauth client: %w", err)
		}
		log.Info("oauth client created", "name", client.Name)
		return nil
	case err != nil:
		return err
	}
	// Keep a client an admin has revoked revoked; only follow address and secret changes.
	hash := secret.String
	if !laravel.CheckPassword(hash, client.Secret) {
		if hash, err = laravel.HashPassword(client.Secret); err != nil {
			return err
		}
	}
	_, err = db.ExecContext(ctx, `UPDATE oauth_clients SET redirect = ?, secret = ?, updated_at = ? WHERE id = ? AND (redirect <> ? OR secret <> ?)`,
		client.Redirect, hash, now, client.ID, client.Redirect, hash)
	return err
}

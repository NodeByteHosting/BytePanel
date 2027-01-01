package setup

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"nodebytehosting/bytepay-backend/internal/config"
	"nodebytehosting/bytepay-backend/internal/laravel"
)

func TestSchemaHasNoInstallSpecificValues(t *testing.T) {
	for _, bad := range []string{"localhost", "Paymenter", "'app_url'", "DEFINER"} {
		if strings.Contains(schemaSQL, bad) {
			t.Errorf("schema.sql contains %q", bad)
		}
	}
	if !strings.Contains(schemaSQL, "CREATE TABLE `users`") {
		t.Error("schema.sql has no users table")
	}
}

// Needs an empty MariaDB database: SETUP_TEST_DB=host:port:database:user:password.
func TestRunOnAnEmptyDatabase(t *testing.T) {
	parts := strings.SplitN(os.Getenv("SETUP_TEST_DB"), ":", 5)
	if len(parts) != 5 {
		t.Skip("SETUP_TEST_DB is not set")
	}
	cfg := config.Config{
		AppName: "Example Billing", AppURL: "https://api.example.com",
		DB: config.DB{Host: parts[0], Port: parts[1], Database: parts[2], Username: parts[3], Password: parts[4]},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	opts := Options{
		Admin:  Admin{Email: "admin@example.com", Password: "a-long-password", FirstName: "Ada", LastName: "Admin"},
		Client: OAuthClient{ID: "0198c0de-0000-7000-8000-000000000001", Secret: "first", Name: "GamePanel", Redirect: "https://a.example.com/cb"},
	}
	if err := Run(ctx, cfg, opts, log); err != nil {
		t.Fatal(err)
	}
	opts.Admin.Email = "second@example.com"
	opts.Client.Secret, opts.Client.Redirect = "second", "https://b.example.com/cb"
	if err := Run(ctx, cfg, opts, log); err != nil {
		t.Fatalf("second run: %v", err)
	}

	db, err := open(ctx, cfg.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	one := func(query string) string {
		var v sql.NullString
		if err := db.QueryRowContext(ctx, query).Scan(&v); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return v.String
	}
	for query, want := range map[string]string{
		"SELECT GROUP_CONCAT(email) FROM users":                   "admin@example.com",
		"SELECT value FROM settings WHERE `key` = 'app_url'":      "https://api.example.com",
		"SELECT value FROM settings WHERE `key` = 'company_name'": "Example Billing",
		"SELECT COUNT(*) FROM oauth_clients":                      "1",
		"SELECT redirect FROM oauth_clients":                      "https://b.example.com/cb",
	} {
		if got := one(query); got != want {
			t.Errorf("%s: got %q, want %q", query, got, want)
		}
	}
	if !laravel.CheckPassword(one("SELECT secret FROM oauth_clients"), "second") {
		t.Error("the client secret was not updated")
	}

	if _, err := db.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=0; DROP TABLE users; SET FOREIGN_KEY_CHECKS=1"); err != nil {
		t.Fatal(err)
	}
	if err := Run(ctx, cfg, opts, log); err == nil {
		t.Error("a database that is neither empty nor complete was accepted")
	}
}

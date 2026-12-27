package migrate

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"log/slog"
)

type Migration struct {
	Name string   `json:"name"`
	Up   []string `json:"up"`
	Down []string `json:"down"`
}

//go:embed extensions.json
var extensionsJSON []byte

var extensions = func() map[string][]Migration {
	var out map[string][]Migration
	if err := json.Unmarshal(extensionsJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

func HasMigrations(extension string) bool {
	_, ok := extensions[extension]
	return ok
}

func ran(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT migration FROM migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func Install(ctx context.Context, db *sql.DB, extension string, log *slog.Logger) error {
	list, ok := extensions[extension]
	if !ok {
		return nil
	}
	done, err := ran(ctx, db)
	if err != nil {
		return err
	}
	var batch int64
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations").Scan(&batch); err != nil {
		return err
	}
	for _, m := range list {
		if done[m.Name] {
			continue
		}
		for _, statement := range m.Up {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				log.Error("extension migration failed", "extension", extension, "migration", m.Name, "error", err)
				return nil
			}
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO migrations (migration, batch) VALUES (?, ?)", m.Name, batch); err != nil {
			return err
		}
	}
	return nil
}

func Uninstall(ctx context.Context, db *sql.DB, extension string, log *slog.Logger) error {
	list, ok := extensions[extension]
	if !ok {
		return nil
	}
	for i := len(list) - 1; i >= 0; i-- {
		m := list[i]
		if m.Down == nil {
			continue
		}
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM migrations WHERE migration = ?)", m.Name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		failed := false
		for _, statement := range m.Down {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				log.Error("extension rollback failed", "extension", extension, "migration", m.Name, "error", err)
				failed = true
				break
			}
		}
		if failed {
			continue
		}
		if _, err := db.ExecContext(ctx, "DELETE FROM migrations WHERE migration = ?", m.Name); err != nil {
			return err
		}
	}
	return nil
}

package admin

import (
	"database/sql"
	"net/http"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
)

type SystemInfo struct {
	Version     string
	Queue       string
	Cache       string
	Mail        string
	Debug       bool
	Environment string
}

func (h *Handlers) WithSystem(info SystemInfo) *Handlers {
	h.system = info
	return h
}

func buildCommit() any {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && s.Value != "" {
			return s.Value
		}
	}
	return nil
}

func versionGreater(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y string
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x == y {
			continue
		}
		nx, okX := atoiOK(x)
		ny, okY := atoiOK(y)
		if okX && okY {
			return nx > ny
		}
		return x > y
	}
	return false
}

func atoiOK(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func (h *Handlers) presentSystem(r *http.Request) (phpstr.OrderedObject, error) {
	ctx := r.Context()
	values := map[string]any{}
	err := h.each(ctx, "SELECT `key`, value FROM settings WHERE settingable_type IS NULL AND `key` IN ('latest_version', 'latest_commit') ORDER BY id", nil, func(rows *sql.Rows) error {
		var key string
		var value sql.NullString
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		if value.Valid {
			values[key] = value.String
		} else {
			values[key] = nil
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	version := h.system.Version
	if version == "" {
		version = "development"
	}
	latest, _ := values["latest_version"].(string)
	ahead := latest != "" && !slices.Contains([]string{"beta", "development"}, version) && versionGreater(strings.TrimLeft(latest, "v"), strings.TrimLeft(version, "v"))
	var dbVersion string
	if err := h.db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&dbVersion); err != nil {
		dbVersion = ""
	}
	return phpstr.OrderedObject{
		{Key: "version", Value: version},
		{Key: "commit", Value: buildCommit()},
		{Key: "latest_version", Value: values["latest_version"]},
		{Key: "latest_commit", Value: values["latest_commit"]},
		{Key: "upstream_ahead", Value: ahead},
		{Key: "environment", Value: phpstr.OrderedObject{
			{Key: "go", Value: runtime.Version()},
			{Key: "database", Value: strings.TrimSpace("mysql " + dbVersion)},
			{Key: "queue", Value: h.system.Queue},
			{Key: "cache", Value: h.system.Cache},
			{Key: "mail", Value: h.system.Mail},
			{Key: "timezone", Value: h.location.String()},
			{Key: "debug", Value: h.system.Debug},
			{Key: "environment", Value: h.system.Environment},
		}},
	}, nil
}

func (h *Handlers) System(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.updates.update") {
		return
	}
	body, err := h.presentSystem(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: body}})
}

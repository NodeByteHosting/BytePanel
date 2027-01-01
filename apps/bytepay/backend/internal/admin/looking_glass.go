package admin

import (
	"database/sql"
	"net/http"

	"nodebytehosting/bytepay-backend/internal/laravel"
)

func (h *Handlers) LookingGlass(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.looking_glass.viewAny") {
		return
	}
	out := []map[string]any{}
	if err := h.each(r.Context(),
		`SELECT id, source, name, country_code, city, services, nodes_count, test_host, ipv4, ipv6, ping_url, test_files, enabled, sort, synced_at
		FROM looking_glass_locations ORDER BY sort, name`, nil, func(rows *sql.Rows) error {
			var id, nodes, sort int64
			var name string
			var source, country, city, services, host, v4, v6, ping, files sql.NullString
			var enabled bool
			var synced laravel.Timestamp
			if err := rows.Scan(&id, &source, &name, &country, &city, &services, &nodes, &host, &v4, &v6, &ping, &files, &enabled, &sort, &synced); err != nil {
				return err
			}
			out = append(out, map[string]any{
				"id": id, "source": nullString(source), "name": name, "country_code": nullString(country), "city": nullString(city),
				"services": arrayValues(services), "nodes_count": nodes, "test_host": nullString(host), "ipv4": nullString(v4),
				"ipv6": nullString(v6), "ping_url": nullString(ping), "test_files": arrayValues(files), "enabled": enabled,
				"sort": sort, "synced_at": synced,
			})
			return nil
		}); err != nil {
		h.fail(w, err)
		return
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": out})
}

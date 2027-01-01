package cron

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/provision"
)

func (r *Runner) WithEveryFiveMinutes(task func(ctx context.Context) error) *Runner {
	r.fiveMinutes = task
	return r
}

func (r *Runner) WithMidnight(task func(ctx context.Context) error) *Runner {
	r.midnight = append(r.midnight, task)
	return r
}

func (r *Runner) minutely(ctx context.Context, now time.Time) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		r.log.Error("scheduler lock connection", "error", err)
		return
	}
	defer conn.Close()
	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK('bytepay_minutely', 0)`).Scan(&locked); err != nil || locked.Int64 != 1 {
		return
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `SELECT RELEASE_LOCK('bytepay_minutely')`)
	if err := r.heartbeat(ctx, now); err != nil {
		r.log.Error("scheduler heartbeat", "error", err)
	}
	if err := r.expireTrials(ctx, now); err != nil {
		r.log.Error("free trial expiry", "error", err)
	}
	if now.Hour() == 0 && now.Minute() == 0 {
		for _, task := range r.midnight {
			if err := task(ctx); err != nil {
				r.log.Error("midnight task", "error", err)
			}
		}
	}
	if r.fiveMinutes != nil && now.Minute()%5 == 0 {
		if err := r.fiveMinutes(ctx); err != nil {
			r.log.Error("five minute task", "error", err)
		}
	}
}

func (r *Runner) heartbeat(ctx context.Context, now time.Time) error {
	stamp := now.Format("2006-01-02 15:04:05")
	res, err := r.db.ExecContext(ctx, "UPDATE settings SET value = ?, updated_at = ? WHERE `key` = 'last_scheduler_run' AND settingable_type = ? ORDER BY id LIMIT 1", stamp, stamp, cronStatMorph)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM settings WHERE `key` = 'last_scheduler_run' AND settingable_type = ?)", cronStatMorph).Scan(&exists); err != nil || exists {
		return err
	}
	_, err = r.db.ExecContext(ctx, "INSERT INTO settings (`key`, settingable_type, value, updated_at, created_at) VALUES ('last_scheduler_run', ?, ?, ?, ?)", cronStatMorph, stamp, stamp, stamp)
	return err
}

type trialService struct {
	id, product, quantity int64
	server                sql.NullInt64
	updated               sql.NullString
}

func (r *Runner) trialServices(ctx context.Context, query string, args ...any) ([]trialService, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []trialService
	for rows.Next() {
		var s trialService
		if err := rows.Scan(&s.id, &s.product, &s.quantity, &s.server, &s.updated); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

const trialServiceSelect = `SELECT s.id, s.product_id, s.quantity, p.server_id, DATE_FORMAT(s.updated_at, '%Y-%m-%d %H:%i:%s')
	FROM ext_free_trial_usages u JOIN services s ON s.id = u.service_id JOIN products p ON p.id = s.product_id `

func (r *Runner) expireTrials(ctx context.Context, now time.Time) error {
	enabled, err := r.settings.ExtensionEnabled(ctx, "FreeTrial")
	if err != nil || !enabled {
		return err
	}
	req := provision.ConsoleRequest(ctx)
	ctx = req.Context()
	expired, err := r.trialServices(ctx, trialServiceSelect+"WHERE s.status = 'active' AND u.expires_at < ? ORDER BY u.id", now)
	if err != nil {
		return err
	}
	for _, s := range expired {
		if s.server.Valid {
			if err := r.provisioner.Dispatch(ctx, "suspendServer", s.id, true); err != nil {
				return err
			}
		}
		if err := r.setTrialStatus(ctx, req, s, "active", "suspended", now); err != nil {
			return err
		}
	}
	hours := int64(24)
	cfg, err := r.settings.ExtensionSettings(ctx, "FreeTrial")
	if err != nil {
		return err
	}
	if raw, ok := cfg["termination_hours"]; ok && raw != nil && raw != "" {
		n, _ := strconv.ParseInt(stringOf(raw), 10, 64)
		if n < 0 {
			n = 0
		}
		hours = n
	}
	var terminated []trialService
	if hours == 0 {
		terminated, err = r.trialServices(ctx, trialServiceSelect+"WHERE s.status = 'suspended' AND u.expires_at < ? ORDER BY u.id", now)
	} else {
		threshold := now.Add(-time.Duration(hours) * time.Hour)
		terminated, err = r.trialServices(ctx, trialServiceSelect+"WHERE s.status = 'suspended' AND s.updated_at < ? AND u.expires_at < ? ORDER BY u.id", threshold, threshold)
	}
	if err != nil {
		return err
	}
	for _, s := range terminated {
		if s.server.Valid {
			if err := r.provisioner.Dispatch(ctx, "terminateServer", s.id, true); err != nil {
				return err
			}
		}
		if err := r.setTrialStatus(ctx, req, s, "suspended", "cancelled", now); err != nil {
			return err
		}
		if _, err := r.db.ExecContext(ctx, "UPDATE products SET stock = stock + ?, updated_at = ? WHERE id = ? AND stock IS NOT NULL", s.quantity, now, s.product); err != nil {
			return err
		}
	}
	return nil
}

func stringOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case bool:
		if t {
			return "1"
		}
	}
	return ""
}

func (r *Runner) setTrialStatus(ctx context.Context, _ any, s trialService, from, to string, now time.Time) error {
	res, err := r.db.ExecContext(ctx, "UPDATE services SET status = ?, updated_at = ? WHERE id = ? AND status = ?", to, now, s.id, from)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	old := map[string]any{"status": from}
	if s.updated.Valid {
		old["updated_at"] = s.updated.String
	}
	r.events.Fire(ctx, bridge.Context{URL: "http://localhost", Method: "GET"}, bridge.Event{Model: `App\Models\Service`, ID: s.id, Event: "updated", Old: old})
	return nil
}

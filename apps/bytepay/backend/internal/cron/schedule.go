package cron

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/settings"
)

func (r *Runner) due(ctx context.Context, now time.Time) (bool, error) {
	at := "00:00"
	if v, ok := r.settings.Get(ctx, "cronjob_time"); ok && v != nil {
		if s, _ := settings.PHPString(v); strings.TrimSpace(s) != "" {
			at = strings.TrimSpace(s)
		}
	}
	scheduled, err := time.ParseInLocation("2006-01-02 15:04", now.Format("2006-01-02")+" "+at, r.location)
	if err != nil || now.Before(scheduled) {
		return false, nil
	}
	var last sql.NullString
	err = r.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE `key` = 'last_cron_run' AND settingable_type = ? ORDER BY id LIMIT 1", cronStatMorph).Scan(&last)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if !last.Valid || len(last.String) < 10 {
		return true, nil
	}
	ran, err := time.ParseInLocation("2006-01-02 15:04:05", last.String, r.location)
	if err != nil {
		return true, nil
	}
	return ran.Before(scheduled), nil
}

func (r *Runner) tick(ctx context.Context) {
	now := time.Now().In(r.location)
	r.minutely(ctx, now)
	ready, err := r.due(ctx, now)
	if err != nil {
		r.log.Error("checking cron schedule", "error", err)
		return
	}
	if !ready {
		return
	}
	conn, err := r.db.Conn(ctx)
	if err != nil {
		r.log.Error("cron lock connection", "error", err)
		return
	}
	defer conn.Close()
	var locked sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK('bytepay_cron', 0)`).Scan(&locked); err != nil || locked.Int64 != 1 {
		return
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `SELECT RELEASE_LOCK('bytepay_cron')`)
	if ready, err := r.due(ctx, now); err != nil || !ready {
		return
	}
	if err := r.Run(ctx); err != nil {
		r.log.Error("cron run failed", "error", err)
	}
}

func (r *Runner) Schedule(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		r.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

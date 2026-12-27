package admin

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/settings"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var cronKeys = []string{"invoices_created", "invoice_charged", "services_suspended", "services_terminated", "tickets_closed"}

func (h *Handlers) parseCarbon(value any) (time.Time, bool) {
	s, ok := settings.PHPString(value)
	if !ok || !settings.Truthy(value) {
		return time.Time{}, false
	}
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05.000000Z07:00", time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, h.location); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (h *Handlers) Cron(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.cron_stats.view") {
		return
	}
	ctx := r.Context()
	errs := validate.New(ctx)
	query := r.URL.Query()
	days, hasDays := errs.Int("days", query, nil, nil)
	if raw := query.Get("days"); raw != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err != nil || (f != 7 && f != 30 && f != 90) {
			errs.Add("days", "in", nil)
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	if !hasDays {
		days = 30
	}

	now := time.Now().In(h.location)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, h.location)
	start := end.AddDate(0, 0, -int(days-1))

	totals := map[string]map[string]int64{}
	keyArgs := make([]any, len(cronKeys))
	for i, k := range cronKeys {
		keyArgs[i] = k
	}
	args := append(keyArgs, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err := h.each(ctx, "SELECT `date`, `key`, SUM(value) FROM cron_stats WHERE `key` IN ("+placeholders(len(cronKeys))+") AND `date` BETWEEN ? AND ? GROUP BY `date`, `key`", args, func(rows *sql.Rows) error {
		var date, key string
		var total int64
		if err := rows.Scan(&date, &key, &total); err != nil {
			return err
		}
		if len(date) >= 10 {
			date = date[:10]
		}
		if totals[date] == nil {
			totals[date] = map[string]int64{}
		}
		totals[date][key] = total
		return nil
	}); err != nil {
		h.fail(w, err)
		return
	}

	sums := laravel.Object{}
	sumByKey := map[string]int64{}
	series := []laravel.Object{}
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		entry := laravel.Object{{Key: "date", Value: key}}
		for _, k := range cronKeys {
			v := totals[key][k]
			sumByKey[k] += v
			entry = append(entry, laravel.Pair{Key: k, Value: v})
		}
		series = append(series, entry)
	}
	for _, k := range cronKeys {
		sums = append(sums, laravel.Pair{Key: k, Value: sumByKey[k]})
	}

	scheduler, err := h.settings.FirstValue(ctx, "last_scheduler_run")
	if err != nil {
		h.fail(w, err)
		return
	}
	cron, err := h.settings.FirstValue(ctx, "last_cron_run")
	if err != nil {
		h.fail(w, err)
		return
	}
	var lastScheduler, lastCron any
	schedulerHealthy, cronHealthy := false, false
	if t, ok := h.parseCarbon(scheduler); ok {
		lastScheduler = laravel.TimestampOf(t)
		schedulerHealthy = t.After(now.Add(-5 * time.Minute))
	}
	if t, ok := h.parseCarbon(cron); ok {
		lastCron = laravel.TimestampOf(t)
		cronHealthy = t.After(now.Add(-25 * time.Hour))
	}

	cronTime := "00:00"
	if value := h.setting(ctx, "cronjob_time"); value != nil {
		cronTime, _ = settings.PHPString(value)
	}
	parts := strings.Split(cronTime, ":")
	hour, minute, second := 0, 0, 0
	if len(parts) > 0 {
		hour, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	}
	if len(parts) > 1 {
		minute, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	}
	if len(parts) > 2 {
		second, _ = strconv.Atoi(strings.TrimSpace(parts[2]))
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, second, 0, h.location)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}

	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"last_scheduler_run": lastScheduler, "scheduler_healthy": schedulerHealthy,
		"last_cron_run": lastCron, "cron_healthy": cronHealthy,
		"next_cron_run": laravel.TimestampOf(next), "days": days, "totals": sums, "series": series,
	}})
}

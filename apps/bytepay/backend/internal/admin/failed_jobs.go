package admin

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"nodebytehosting/bytepay-backend/internal/jobs"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

func (h *Handlers) WithQueue(q *jobs.Queue) *Handlers {
	h.queue = q
	return h
}

func (h *Handlers) failedJob(w http.ResponseWriter, r *http.Request) (int64, string, string, bool) {
	if !authorize(w, r, "admin.failed_jobs.viewAny") {
		return 0, "", "", false
	}
	raw := r.PathValue("job")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\FailedJob] `+raw, "")
		return 0, "", "", false
	}
	var connection, payload string
	err = h.db.QueryRowContext(r.Context(), `SELECT connection, payload FROM failed_jobs WHERE id = ?`, id).Scan(&connection, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\FailedJob] `+raw, "")
		return 0, "", "", false
	}
	if err != nil {
		h.fail(w, err)
		return 0, "", "", false
	}
	return id, connection, payload, true
}

func (h *Handlers) DeleteFailedJob(w http.ResponseWriter, r *http.Request) {
	id, _, _, ok := h.failedJob(w, r)
	if !ok {
		return
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM failed_jobs WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) RetryFailedJob(w http.ResponseWriter, r *http.Request) {
	id, connection, payload, ok := h.failedJob(w, r)
	if !ok {
		return
	}
	if connection != "bytepay" || h.queue == nil {
		reqctx.ToLaravel(w, r)
		return
	}
	var record struct {
		Job  string          `json:"job"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(payload), &record); err != nil || !strings.HasPrefix(record.Job, "bytepay:") {
		h.fail(w, errors.New("failed job payload is not a bytepay job"))
		return
	}
	ctx := r.Context()
	if err := h.queue.Dispatch(ctx, strings.TrimPrefix(record.Job, "bytepay:"), record.Data); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.db.ExecContext(ctx, `DELETE FROM failed_jobs WHERE id = ?`, id); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

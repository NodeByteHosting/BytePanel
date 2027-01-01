package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"nodebytehosting/bytepay-backend/internal/attachments"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/reqctx"
)

func (h *Handlers) WithAttachments(root string) *Handlers {
	h.attachments = root
	return h
}

func (h *Handlers) TicketAttachment(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.tickets.viewAny") {
		return
	}
	if h.attachments == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	raw := r.PathValue("ticket")
	id, _ := strconv.ParseInt(raw, 10, 64)
	var exists int64
	err := h.db.QueryRowContext(r.Context(), `SELECT id FROM tickets WHERE id = ?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+raw, "")
		return
	}
	if err == nil {
		err = attachments.Serve(w, r, h.db, h.attachments, id, r.PathValue("attachment"))
	}
	if err != nil {
		h.fail(w, err)
	}
}

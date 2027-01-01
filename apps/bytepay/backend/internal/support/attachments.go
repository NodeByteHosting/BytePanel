package support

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

func (h *Handlers) Attachment(w http.ResponseWriter, r *http.Request) {
	if h.attachments == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	ctx := r.Context()
	user, _ := reqctx.UserID(ctx)
	raw := r.PathValue("ticket")
	id, _ := strconv.ParseInt(raw, 10, 64)
	var exists int64
	err := h.db.QueryRowContext(ctx, `SELECT id FROM tickets WHERE user_id = ? AND id = ?`, user, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, `No query results for model [App\Models\Ticket] `+raw, "")
		return
	}
	if err == nil {
		err = attachments.Serve(w, r, h.db, h.attachments, id, r.PathValue("attachment"))
	}
	if err != nil {
		h.log.Error("ticket attachment failed", "ticket", id, "error", err)
		laravel.WriteError(w, http.StatusInternalServerError, "Server Error", "")
	}
}

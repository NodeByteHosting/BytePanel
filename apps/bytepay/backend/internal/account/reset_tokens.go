package account

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/links"
)

func (h *Handlers) CanLink(r *http.Request) bool {
	return h.links != nil && h.links.Base(r) != ""
}

func (h *Handlers) PasswordResetNotice(r *http.Request, user int64, email string) (bridge.Notify, error) {
	ctx := r.Context()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return bridge.Notify{}, err
	}
	token := hex.EncodeToString(raw)
	hash, err := laravel.HashPassword(token)
	if err != nil {
		return bridge.Notify{}, err
	}
	now := time.Now().In(h.location).Truncate(time.Second)
	if _, err := h.db.ExecContext(ctx, `DELETE FROM password_reset_tokens WHERE email = ?`, email); err != nil {
		return bridge.Notify{}, err
	}
	if _, err := h.db.ExecContext(ctx, `INSERT INTO password_reset_tokens (email, token, created_at) VALUES (?, ?, ?)`, email, hash, now); err != nil {
		return bridge.Notify{}, err
	}
	link := h.links.To(r, "/reset-password", []links.Pair{{Key: "token", Value: token}, {Key: "email", Value: email}})
	return bridge.Notify{Method: "passwordResetNotification", UserID: user, Data: map[string]string{"url": link}}, nil
}

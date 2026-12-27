package attachments

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/validate"
)

const (
	MaxFiles  = 5
	MaxFileKB = 10240
)

var ErrNoStorage = errors.New("attachments: storage path is not configured")

func ValidateUploads(errs *validate.Errors, form *laravel.Form) []func() {
	files := form.FilesFor("attachments")
	textValue := false
	for key := range form.Values {
		if key == "attachments" || strings.HasPrefix(key, "attachments[") {
			textValue = true
		}
	}
	if textValue && len(files) == 0 {
		errs.Add("attachments", "array", nil)
		return nil
	}
	if len(files) > MaxFiles {
		errs.Add("attachments", "max.array", map[string]string{"max": strconv.Itoa(MaxFiles)})
	}
	var later []func()
	for _, f := range files {
		if float64(len(f.Data))/1024 > MaxFileKB {
			field := "attachments." + f.Key
			later = append(later, func() { errs.AddWildcard(field, "max.file", map[string]string{"max": strconv.Itoa(MaxFileKB)}) })
		}
	}
	return later
}

func uuid4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func mimeType(data []byte) string {
	kind := http.DetectContentType(data)
	base, _, err := mime.ParseMediaType(kind)
	if err != nil {
		return kind
	}
	if base == "text/plain" && len(data) == 0 {
		return "application/x-empty"
	}
	return base
}

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func StoreUploads(ctx context.Context, db Execer, appRoot string, messageID int64, files []laravel.FormFile, now time.Time) error {
	if len(files) == 0 {
		return nil
	}
	if appRoot == "" {
		return ErrNoStorage
	}
	dir := filepath.Join(appRoot, "tickets", "uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		ext := strings.TrimPrefix(filepath.Ext(f.Filename), ".")
		name := laravel.NewULID() + "." + ext
		if err := os.WriteFile(filepath.Join(dir, name), f.Data, 0o644); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO ticket_message_attachments (uuid, path, filename, mime_type, filesize, ticket_message_id, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			uuid4(), "tickets/uploads/"+name, f.Filename, mimeType(f.Data), len(f.Data), messageID, now, now); err != nil {
			return err
		}
	}
	return nil
}

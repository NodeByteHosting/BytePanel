package attachments

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"nodebytehosting/bytepay-backend/internal/laravel"
)

var token = regexp.MustCompile(`(?i)^[a-z0-9!#$%&'*.^_` + "`" + `|~-]+$`)

func AppRoot(publicStorage string) string {
	if publicStorage == "" {
		return ""
	}
	clean := filepath.Clean(publicStorage)
	if strings.EqualFold(filepath.Base(clean), "public") {
		return filepath.Dir(clean)
	}
	return ""
}

func quote(s string) string {
	if token.MatchString(s) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func ascii(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if unicode.Is(unicode.Mn, r) || r > 126 {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func rawURLEncode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func Disposition(name string) string {
	fallback := strings.ReplaceAll(ascii(name), "%", "")
	out := "attachment; filename=" + quote(fallback)
	if fallback != name {
		out += "; filename*=" + quote("utf-8''"+strings.ReplaceAll(rawURLEncode(name), "~", "%7E"))
	}
	return out
}

func Serve(w http.ResponseWriter, r *http.Request, db *sql.DB, root string, ticketID int64, uuid string) error {
	var path, filename string
	var mime sql.NullString
	err := db.QueryRowContext(r.Context(), `SELECT a.path, a.filename, a.mime_type FROM ticket_messages m
		JOIN ticket_message_attachments a ON a.ticket_message_id = m.id WHERE m.ticket_id = ? AND a.uuid = ? ORDER BY a.id LIMIT 1`, ticketID, uuid).Scan(&path, &filename, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil
	}
	if err != nil {
		return err
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	if rel, err := filepath.Rel(root, full); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil
	}
	file, err := os.Open(full)
	if err != nil {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		laravel.WriteError(w, http.StatusNotFound, "", "")
		return nil
	}
	contentType := mime.String
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", Disposition(filename))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, file)
	}
	return nil
}

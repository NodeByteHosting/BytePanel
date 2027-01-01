package laravel

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type Upload struct {
	File     bool
	Filename string
	Data     []byte
	Text     *string
}

func ReadUpload(r *http.Request, field string) (Upload, error) {
	var out Upload
	if r.Body == nil {
		return out, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxForm))
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return out, err
	}
	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !strings.HasPrefix(mediaType, "multipart/") {
		input := ReadInputFrom(raw)
		if v, ok := Field(input, field); ok {
			if s, isString := v.(string); isString {
				out.Text = &s
			} else if v != nil {
				t := "Array"
				out.Text = &t
			}
		}
		return out, nil
	}
	reader := multipart.NewReader(bytes.NewReader(raw), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, err
		}
		if part.FormName() != field {
			part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, maxForm))
		part.Close()
		if err != nil {
			return out, err
		}
		if part.FileName() != "" {
			out = Upload{File: true, Filename: part.FileName(), Data: data}
			continue
		}
		if !out.File {
			s := trimString(string(data))
			if s == "" {
				out.Text = nil
			} else {
				out.Text = &s
			}
		}
	}
	return out, nil
}

var phpExtensions = []string{"php", "php3", "php4", "php5", "php7", "php8", "phtml", "phar"}

func GuessExtension(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return "gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp"
	case bytes.HasPrefix(data, []byte("BM")) && len(data) > 14:
		return "bmp"
	}
	head := strings.ToLower(string(data[:min(len(data), 1024)]))
	if strings.Contains(head, "<svg") {
		return "svg"
	}
	if len(data) == 0 {
		return ""
	}
	return "txt"
}

func (u Upload) blockedPHP(allowed []string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(u.Filename), "."))
	for _, p := range phpExtensions {
		if ext == p {
			for _, a := range allowed {
				if a == p {
					return false
				}
			}
			return true
		}
	}
	return false
}

func (u Upload) MatchesMimes(allowed []string) bool {
	if !u.File || u.blockedPHP(allowed) {
		return false
	}
	ext := GuessExtension(u.Data)
	for _, a := range allowed {
		if a == ext {
			return true
		}
	}
	return false
}

func (u Upload) IsImage() bool {
	return u.MatchesMimes([]string{"jpg", "jpeg", "png", "gif", "bmp", "webp"})
}

func StorePublic(publicRoot, folder string, u Upload) (string, error) {
	name := NewULID() + "." + GuessExtension(u.Data)
	rel := folder + "/" + name
	dir := filepath.Join(publicRoot, folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name), u.Data, 0o644); err != nil {
		return "", err
	}
	return rel, nil
}

func DeletePublic(publicRoot, path string) {
	if path == "" || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return
	}
	os.Remove(filepath.Join(publicRoot, clean))
}

package attachments

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicFiles(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "public")
	if err := os.MkdirAll(filepath.Join(root, "products"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"public/products/a.png": "image",
		"public/.env":           "hidden",
		"secret.key":            "outside",
	} {
		if err := os.WriteFile(filepath.Join(base, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		path string
		code int
	}{
		{"/storage/products/a.png", http.StatusOK},
		{"/storage/products/", http.StatusNotFound},
		{"/storage/products", http.StatusNotFound},
		{"/storage/", http.StatusNotFound},
		{"/storage/.env", http.StatusNotFound},
		{"/storage/products/missing.png", http.StatusNotFound},
		{"/storage/../secret.key", http.StatusNotFound},
		{"/storage/products/../../secret.key", http.StatusNotFound},
	}
	handler := PublicFiles(root)
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "http://x/", nil)
		req.URL.Path = c.path
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != c.code {
			t.Errorf("%s: got %d, want %d", c.path, rec.Code, c.code)
		}
		if c.code == http.StatusOK && rec.Body.String() != "image" {
			t.Errorf("%s: body %q", c.path, rec.Body.String())
		}
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestServeWeb(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>app</html>"), 0o644)
	os.Mkdir(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(dir), "secret.txt"), []byte("outside"), 0o644)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	serveWeb(r, dir)

	get := func(method, p string) (int, string) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, p, nil))
		return rec.Code, rec.Body.String()
	}
	cases := []struct {
		method, path string
		code         int
		body         string
	}{
		{"GET", "/", 200, "app"},
		{"GET", "/assets/app.js", 200, "console.log"},
		{"GET", "/some/page", 200, "app"},         // unknown page → index.html
		{"GET", "/api/health", 200, "ok"},         // API still wins
		{"GET", "/api/missing", 404, "not found"}, // unknown API path is not the page
		{"POST", "/anything", 404, "not found"},
	}
	for _, c := range cases {
		code, body := get(c.method, c.path)
		if code != c.code || !strings.Contains(body, c.body) {
			t.Errorf("%s %s = %d %q, want %d containing %q", c.method, c.path, code, body, c.code, c.body)
		}
	}
	for _, p := range []string{"/../secret.txt", "/assets/../../secret.txt", "/%2e%2e/secret.txt"} {
		if _, body := get("GET", p); strings.Contains(body, "outside") {
			t.Errorf("GET %s read a file outside the web dir", p)
		}
	}
}

func TestServeWebMissingDir(t *testing.T) {
	r := gin.New()
	serveWeb(r, filepath.Join(t.TempDir(), "nope")) // must not panic or register anything
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("got %d, want 404 when there is no web app", rec.Code)
	}
}

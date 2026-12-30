package main

import (
	"archive/zip"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The frontend is served from a zip, whose files can't seek.
func TestZippedFrontend(t *testing.T) {
	frontend, err := zip.NewReader(strings.NewReader(assets), int64(len(assets)))
	if err != nil {
		t.Fatal(err)
	}
	h := withFallback(application.AssetFileServerFS(frontend), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	for pattern, contentType := range map[string]string{
		"assets/index-*.js": "text/javascript",
		"assets/*.css":      "text/css",
		"assets/*.woff2":    "font/woff2",
	} {
		names, _ := fs.Glob(frontend, pattern)
		if len(names) == 0 {
			t.Errorf("no %s in the bundle", pattern)
			continue
		}
		want, err := fs.ReadFile(frontend, names[0])
		if err != nil {
			t.Fatal(err)
		}
		rec := get("/" + names[0])
		if got := rec.Header().Get("Content-Type"); rec.Code != 200 || !strings.HasPrefix(got, contentType) {
			t.Errorf("%s: status %d, type %q; want %q", names[0], rec.Code, got, contentType)
		}
		if rec.Body.String() != string(want) {
			t.Errorf("%s: got %d bytes, want %d", names[0], rec.Body.Len(), len(want))
		}
	}
	if rec := get("/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `id="content"`) {
		t.Errorf("/: status %d, body %.80q", rec.Code, rec.Body)
	}
	for _, path := range []string{"/pic.png", "/_katdown/media"} {
		if rec := get(path); rec.Code != http.StatusTeapot {
			t.Errorf("%s: status %d, want it passed on", path, rec.Code)
		}
	}
	for _, pattern := range []string{"assets/*.ttf", "assets/*.woff", "assets/katex-*.js"} {
		names, _ := fs.Glob(frontend, pattern)
		if max := strings.Count(pattern, "katex"); len(names) > max {
			t.Errorf("%d files match %s, want at most %d: %v", len(names), pattern, max, names)
		}
	}
}

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestListFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"notes.md", "notes.txt", "next.markdown", "image.png", ".hidden.md", "sub/deep.md"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(dir, "sub")

	tests := []struct {
		prefix string
		want   []string
	}{
		{"", []string{"next.markdown", "notes.md", "notes.txt", "sub/"}},
		{"no", []string{"notes.md", "notes.txt"}},
		{".", []string{".hidden.md"}},
		{"sub/", []string{"sub/deep.md"}},
		{"sub/d", []string{"sub/deep.md"}},
		{"~/", []string{"~/deep.md"}},
		{dir + "/su", []string{dir + "/sub/"}},
		{"zzz", nil},
	}
	for _, tt := range tests {
		got, err := listFiles(tt.prefix, dir, home)
		if err != nil {
			t.Errorf("listFiles(%q): %v", tt.prefix, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("listFiles(%q) = %q, want %q", tt.prefix, got, tt.want)
		}
	}

	if _, err := listFiles("missing/", dir, home); err == nil {
		t.Error("listFiles(missing/): want an error")
	}
}

// writeFiles creates each file (slash-separated, relative to dir) with its contents.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIsMarkdown(t *testing.T) {
	for name, want := range map[string]bool{
		"a.md": true, "A.MD": true, "a.markdown": true, "a.mdown": true, "a.mkd": true,
		"a.svx": true, "a.txt": true, "a.png": false, "md": false, "a.md.bak": false, "": false,
	} {
		if got := isMarkdown(name); got != want {
			t.Errorf("isMarkdown(%q) = %v, want %v", name, got, want)
		}
	}
	if got, want := markdownFilter[0].Pattern, "*.md;*.markdown;*.mdown;*.mkd;*.svx;*.txt"; got != want {
		t.Errorf("markdown filter pattern = %q, want %q", got, want)
	}
}

func TestResolveRelative(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	writeFiles(t, dir, map[string]string{
		"doc.md": "", "other.md": "", "my notes.md": "", "sub/deep.md": "", "home/h.md": "",
	})
	t.Setenv("HOME", home)

	a := NewApp("", false, false)
	if _, err := a.ResolveRelative("other.md"); err == nil {
		t.Error("with no file open: want an error")
	}

	a = NewApp(filepath.Join(dir, "doc.md"), false, false)
	tests := []struct{ href, want string }{
		{"other.md", "other.md"},
		{"other.md#intro", "other.md"},
		{"my%20notes.md", "my notes.md"},
		{"sub/deep.md", "sub/deep.md"},
		{"./sub/../other.md", "other.md"},
		{filepath.Join(dir, "other.md"), "other.md"},
		{"~/h.md", "home/h.md"},
	}
	for _, tt := range tests {
		got, err := a.ResolveRelative(tt.href)
		if err != nil {
			t.Errorf("ResolveRelative(%q): %v", tt.href, err)
			continue
		}
		if want := filepath.Join(dir, filepath.FromSlash(tt.want)); got != want {
			t.Errorf("ResolveRelative(%q) = %q, want %q", tt.href, got, want)
		}
	}
	for _, href := range []string{"missing.md", "%zz.md"} {
		if got, err := a.ResolveRelative(href); err == nil {
			t.Errorf("ResolveRelative(%q) = %q, want an error", href, got)
		}
	}
}

func TestResolvePath(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	writeFiles(t, dir, map[string]string{"doc.md": "", "C#/notes.md": "", "100%.md": "", "a%20b.md": "", "home/h.md": ""})
	t.Setenv("HOME", home)
	a := NewApp(filepath.Join(dir, "doc.md"), false, false)
	for typed, want := range map[string]string{
		"C#/notes.md":                     "C#/notes.md",
		"100%.md":                         "100%.md",
		"a%20b.md":                        "a%20b.md",
		"~/h.md":                          "home/h.md",
		filepath.Join(dir, "C#/notes.md"): "C#/notes.md",
	} {
		got, err := a.ResolvePath(typed)
		if want := filepath.Join(dir, filepath.FromSlash(want)); err != nil || got != want {
			t.Errorf("ResolvePath(%q) = %q, %v; want %q", typed, got, err, want)
		}
	}
	if _, err := a.ResolvePath("missing.md"); err == nil {
		t.Error("missing file: want an error")
	}
}

func TestOpenPathRejectsFolders(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "doc.md")
	writeFiles(t, dir, map[string]string{"doc.md": ""})
	a := NewApp(doc, false, false)
	if err := a.OpenPath(dir); err == nil || !strings.Contains(err.Error(), "is a folder") {
		t.Errorf("OpenPath(folder) = %v, want an error saying it is a folder", err)
	}
	if err := a.OpenPath(filepath.Join(dir, "gone.md")); err == nil {
		t.Error("OpenPath(missing file): want an error")
	}
	if a.currentPath() != doc {
		t.Errorf("the open file changed to %s", a.currentPath())
	}
	if err := checkFile(doc); err != nil {
		t.Errorf("checkFile(file) = %v", err)
	}
}

func TestGetDocumentByteOrderMark(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"h.md": "\ufeff# Title\n",
		"f.md": "\ufeff---\r\ntitle: x\r\n---\r\ntext\r\n",
	})
	for name, want := range map[string]string{"h.md": "Title</h1>", "f.md": "katdown-frontmatter"} {
		if d := NewApp(filepath.Join(dir, name), false, false).GetDocument(); !strings.Contains(d.HTML, want) {
			t.Errorf("%s: want %q in %s", name, want, d.HTML)
		}
	}
}

func TestStartEditorReportsFailure(t *testing.T) {
	err := startEditor(exec.Command("sh", "-c", "echo no display >&2; exit 3"), 10*time.Second)
	if err == nil || !strings.Contains(err.Error(), "no display") {
		t.Errorf("got %v, want the editor's own message", err)
	}
}

// The editor must outlive katdown even if it writes to stderr afterwards, so
// this runs startEditor in a process (this test again) that exits first.
func TestEditorSurvivesQuit(t *testing.T) {
	const env = "KATDOWN_TEST_EDITOR_MARKER"
	if marker := os.Getenv(env); marker != "" {
		cmd := exec.Command("sh", "-c", `sleep 0.5; echo warning >&2; echo saved > "$1"`, "sh", marker)
		if err := startEditor(cmd, 10*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		return
	}
	marker := filepath.Join(t.TempDir(), "marker")
	cmd := exec.Command(os.Args[0], "-test.run=^TestEditorSurvivesQuit$")
	cmd.Env = append(os.Environ(), env+"="+marker)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if data, _ := os.ReadFile(marker); len(data) > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("the editor died when it wrote to stderr after katdown quit")
}

func TestGetDocument(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"doc.md":                  "# Title\n\n<span onclick=\"x()\">hi</span>\n",
		"package.json":            "{}",
		"src/lib/assets/pic.svg":  "<svg/>",
		"src/lib/content/doc.svx": "<script>\n\timport pic from '$lib/assets/pic.svg';\n</script>\n\n<img src={pic} alt=\"p\" />\n",
	})
	doc := filepath.Join(dir, "doc.md")

	t.Run("no file", func(t *testing.T) {
		d := NewApp("", false, false).GetDocument()
		if d.Path != "" || d.HTML != "" || d.Error != "" {
			t.Errorf("got %+v, want only settings", d)
		}
		if d.Theme != "dark" || d.TOC != "overlay" || d.CSS == "" || d.CodeCSS.Dark == "" || d.CodeCSS.Light == "" {
			t.Errorf("defaults missing: theme %q toc %q", d.Theme, d.TOC)
		}
	})

	t.Run("sanitized", func(t *testing.T) {
		d := NewApp(doc, false, false).GetDocument()
		if d.Error != "" || d.ConfigError != "" {
			t.Fatalf("errors: %q, %q", d.Error, d.ConfigError)
		}
		if d.Name != "doc.md" || d.Path != doc {
			t.Errorf("name %q path %q", d.Name, d.Path)
		}
		if !strings.Contains(d.HTML, "Title</h1>") {
			t.Errorf("HTML missing heading: %s", d.HTML)
		}
		if strings.Contains(d.HTML, "onclick") {
			t.Errorf("onclick not removed: %s", d.HTML)
		}
	})

	t.Run("-html", func(t *testing.T) {
		if d := NewApp(doc, true, false).GetDocument(); !strings.Contains(d.HTML, "onclick") {
			t.Errorf("onclick removed with -html: %s", d.HTML)
		}
	})

	t.Run("svx imports", func(t *testing.T) {
		d := NewApp(filepath.Join(dir, "src", "lib", "content", "doc.svx"), false, false).GetDocument()
		want := `src="` + filepath.ToSlash(filepath.Join(dir, "src", "lib", "assets", "pic.svg")) + `"`
		if !strings.Contains(d.HTML, want) || strings.Contains(d.HTML, "import") {
			t.Errorf("want %s and no script in: %s", want, d.HTML)
		}
	})

	t.Run("-scripts", func(t *testing.T) {
		d := NewApp(doc, false, true).GetDocument()
		if !d.Scripts || !strings.Contains(d.HTML, "onclick") {
			t.Errorf("-scripts: want Scripts and raw HTML, got %v %s", d.Scripts, d.HTML)
		}
		if NewApp(doc, true, false).GetDocument().Scripts {
			t.Error("-html alone must not run scripts")
		}
	})

	t.Run("missing file", func(t *testing.T) {
		if d := NewApp(filepath.Join(dir, "gone.md"), false, false).GetDocument(); d.Error == "" {
			t.Error("want an error for a missing file")
		}
	})

	t.Run("config", func(t *testing.T) {
		writeFiles(t, cfg, map[string]string{
			"katdown/config.toml": "theme = \"light\"\n[toc]\nstyle = \"nope\"\n[html]\nunsafe = true\n",
			"katdown/style.css":   "body { color: red }",
		})
		d := NewApp(doc, false, false).GetDocument()
		if d.Theme != "light" {
			t.Errorf("theme %q, want light", d.Theme)
		}
		if d.TOC != "overlay" || !strings.Contains(d.ConfigError, "toc.style") {
			t.Errorf("bad toc.style: toc %q, config error %q", d.TOC, d.ConfigError)
		}
		if !d.CustomCSS || !strings.HasPrefix(d.CSS, "body { color: red }") {
			t.Errorf("custom CSS not used: %v %.40q", d.CustomCSS, d.CSS)
		}
		if !strings.Contains(d.HTML, "onclick") {
			t.Errorf("unsafe = true didn't keep onclick: %s", d.HTML)
		}
	})
}

func TestLocalFiles(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"docs/doc.md":        "",
		"docs/img.png":       "png",
		"docs/sub/pic.png":   "sub",
		"docs/two words.txt": "spaced",
		"docs/.env":          "secret",
		"docs/.ssh/id_rsa":   "secret",
		"docs/.github/a.png": "dotimg",
		"secret.txt":         "secret",
	})
	if err := os.Symlink(root, filepath.Join(root, "docs", "up")); err != nil {
		t.Fatal(err)
	}
	a := NewApp(filepath.Join(root, "docs", "doc.md"), false, false)

	tests := []struct {
		method, target string
		status         int
		body           string
	}{
		{"GET", "/img.png", 200, "png"},
		{"GET", "/sub/pic.png", 200, "sub"},
		{"GET", "/two%20words.txt", 200, "spaced"},
		{"GET", "/missing.png", 404, ""},
		// Cleaned to docs/secret.txt, which doesn't exist.
		{"GET", "/../secret.txt", 404, ""},
		{"GET", "/%2e%2e/secret.txt", 404, ""},
		{"GET", "/sub/../../secret.txt", 404, ""},
		{"GET", "/.env", 404, ""},
		{"GET", "/.ssh/id_rsa", 404, ""},
		{"GET", "/.github/a.png", 200, "dotimg"}, // hidden, but an image
		{"GET", "/up/secret.txt", 404, ""},       // symlink out of the folder
		{"POST", "/img.png", 404, ""},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(tt.method, "/", nil)
		// Set the path directly so httptest doesn't clean it first.
		r.URL.Path, _ = url.PathUnescape(tt.target)
		w := httptest.NewRecorder()
		a.localFiles(w, r)
		if w.Code != tt.status {
			t.Errorf("%s %s: status %d, want %d", tt.method, tt.target, w.Code, tt.status)
		}
		if tt.status == 200 && w.Body.String() != tt.body {
			t.Errorf("%s %s: body %q, want %q", tt.method, tt.target, w.Body.String(), tt.body)
		}
		if strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s %s: served a file outside the document folder", tt.method, tt.target)
		}
	}

	w := httptest.NewRecorder()
	NewApp("", false, false).localFiles(w, httptest.NewRequest("GET", "/img.png", nil))
	if w.Code != 404 {
		t.Errorf("with no file open: status %d, want 404", w.Code)
	}
}

func TestIsWebURL(t *testing.T) {
	for u, want := range map[string]bool{
		"https://example.com/x?y#z":   true,
		"HTTP://example.com":          true,
		"mailto:someone@example.com":  true,
		"https:///no-host":            false,
		"file:///C:/Windows/calc.exe": false,
		"C:\\Windows\\calc.exe":       false,
		"/usr/bin/xterm":              false,
		"javascript:alert(1)":         false,
		"-help":                       false,
		"":                            false,
	} {
		if got := isWebURL(u); got != want {
			t.Errorf("isWebURL(%q) = %v, want %v", u, got, want)
		}
	}
}

func TestWithFallback(t *testing.T) {
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-From", "fallback")
		io.WriteString(w, "fallback")
	})
	tests := []struct {
		name   string
		h      http.HandlerFunc
		status int
		body   string
		from   string
	}{
		{"found", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-From", "assets")
			w.WriteHeader(200)
			io.WriteString(w, "asset")
		}, 200, "asset", "assets"},
		{"write without WriteHeader", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "asset")
		}, 200, "asset", ""},
		{"other status", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "nope", http.StatusForbidden)
		}, 403, "nope\n", ""},
		{"not found", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-From", "assets")
			http.NotFound(w, r)
		}, 200, "fallback", "fallback"},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		withFallback(tt.h, fallback).ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
		if w.Code != tt.status || w.Body.String() != tt.body || w.Header().Get("X-From") != tt.from {
			t.Errorf("%s: got %d %q from %q, want %d %q from %q", tt.name,
				w.Code, w.Body.String(), w.Header().Get("X-From"), tt.status, tt.body, tt.from)
		}
	}
}

func TestMediaRoute(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	writeFiles(t, root, map[string]string{
		"notes/journal/day.md":       "",
		"notes/journal/here.png":     "here",
		"notes/assets/up.png":        "up",
		"notes/assets/two words.jpg": "spaced",
		"notes/secret.txt":           "secret",
		"home/pics/me.gif":           "home",
		"notes/dir.png/x":            "",
	})
	dir := filepath.Join(root, "notes", "journal")
	abs := filepath.ToSlash(filepath.Join(root, "notes", "assets", "up.png"))

	tests := []struct {
		src    string
		status int
		body   string
	}{
		{"here.png", 200, "here"},
		{"../assets/up.png", 200, "up"},
		{"../assets/two%20words.jpg", 200, "spaced"},
		{"../assets/up.png?v=2#x", 200, "up"},
		{"~/pics/me.gif", 200, "home"},
		{abs, 200, "up"},
		{"file://" + abs, 200, "up"},
		{"../secret.txt", 404, ""},
		{"../dir.png", 404, ""},
		{"missing.png", 404, ""},
		{"", 404, ""},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("GET", mediaRoute+"?src="+url.QueryEscape(tt.src), nil)
		w := httptest.NewRecorder()
		serveMedia(w, r, dir, home)
		if w.Code != tt.status {
			t.Errorf("%q: status %d, want %d", tt.src, w.Code, tt.status)
		}
		if tt.status == 200 && w.Body.String() != tt.body {
			t.Errorf("%q: body %q, want %q", tt.src, w.Body.String(), tt.body)
		}
	}

	// localFiles routes mediaRoute to serveMedia.
	a := NewApp(filepath.Join(dir, "day.md"), false, false)
	w := httptest.NewRecorder()
	a.localFiles(w, httptest.NewRequest("GET", mediaRoute+"?src=../assets/up.png", nil))
	if w.Code != 200 || w.Body.String() != "up" {
		t.Errorf("localFiles %s: %d %q", mediaRoute, w.Code, w.Body.String())
	}
}

func TestTitle(t *testing.T) {
	for _, c := range []struct {
		scripts bool
		name    string
		want    string
	}{
		{false, "", "katdown"},
		{false, "a.md", "katdown — a.md"},
		{true, "", "katdown" + scriptsWarning},
		{true, "a.md", "katdown — a.md" + scriptsWarning},
	} {
		if got := NewApp("", false, c.scripts).title(c.name); got != c.want {
			t.Errorf("title(%q) scripts=%v = %q, want %q", c.name, c.scripts, got, c.want)
		}
	}
}

// An image imported in an .svx file must survive sanitizing and lead back to
// the file, whatever its folder is called.
func TestSvxImageInOddFolder(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "my project #1 100%")
	writeFiles(t, dir, map[string]string{
		"pic.svg": "<svg/>",
		"doc.svx": "<script>\nimport pic from './pic.svg';\n</script>\n\n<img src={pic} alt=\"p\" />\n",
	})
	html := NewApp(filepath.Join(dir, "doc.svx"), false, false).GetDocument().HTML
	m := regexp.MustCompile(`src="([^"]*)"`).FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no image in %s", html)
	}
	if got, ok := mediaPath(m[1], "/", ""); !ok || got != filepath.Join(dir, "pic.svg") {
		t.Errorf("src %s leads to %q, %v", m[1], got, ok)
	}
	if got, ok := mediaPath("file:///C:/Users/a%20b/p.svg", "/", ""); !ok || !strings.HasSuffix(filepath.ToSlash(got), "C:/Users/a b/p.svg") {
		t.Errorf("Windows file URL leads to %q, %v", got, ok)
	}
}

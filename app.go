package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"katdown/internal/config"
	"katdown/internal/editor"
	"katdown/internal/recent"
	"katdown/internal/render"
	"katdown/internal/svx"
	"katdown/internal/watch"
)

// docChanged tells the frontend to fetch the document again.
const docChanged = "doc:changed"

// markdownExts are the extensions katdown lists in the file dialog and in :e
// completion.
var markdownExts = []string{".md", ".markdown", ".mdown", ".mkd", ".svx", ".txt"}

var markdownFilter = []application.FileFilter{
	{DisplayName: "Markdown", Pattern: "*" + strings.Join(markdownExts, ";*")},
	{DisplayName: "All files", Pattern: "*"},
}

// App is bound to the frontend; its exported methods are callable from JS.
type App struct {
	wails  *application.App
	window *application.WebviewWindow

	// rawHTML passes raw HTML in documents through to the page (-html).
	rawHTML bool
	// scripts runs <script> tags in documents (-scripts); it implies rawHTML.
	scripts bool

	mu      sync.Mutex
	path    string
	watcher *watch.Watcher
	// home is the page's own address, for webnav.go.
	home string

	// updates is nil if this build can't look for updates. The rest is for a
	// found release and a running InstallUpdate; see update.go.
	updates      updateEngine
	release      *updater.Release
	cancelUpdate context.CancelFunc
	updateDone   chan struct{}
}

// Document is everything the frontend needs to display the current file.
type Document struct {
	Path      string  `json:"path"`
	Name      string  `json:"name"`
	HTML      string  `json:"html"`
	CSS       string  `json:"css"`
	CustomCSS bool    `json:"customCss"`
	Theme     string  `json:"theme"` // dark, light or system
	TOC       string  `json:"toc"`   // overlay or sidebar
	CodeCSS   CodeCSS `json:"codeCss"`
	Error     string  `json:"error"`
	// Scripts tells the frontend to run the document's <script> tags.
	Scripts bool `json:"scripts"`
	// ConfigError describes a problem with config.toml; defaults were used
	// for the affected settings.
	ConfigError string `json:"configError"`
}

// CodeCSS is the syntax-highlighting stylesheet for each theme.
type CodeCSS struct {
	Dark  string `json:"dark"`
	Light string `json:"light"`
}

func NewApp(path string, rawHTML, scripts bool) *App {
	return &App{path: path, rawHTML: rawHTML || scripts, scripts: scripts}
}

// scriptsWarning is added to the window title while -scripts is on, so it is
// always clear that the document can run code.
const scriptsWarning = " — ⚠ scripts enabled"

// title is the window title for the file named name ("" for none).
func (a *App) title(name string) string {
	t := "katdown"
	if name != "" {
		t += " — " + name
	}
	if a.scripts {
		t += scriptsWarning
	}
	return t
}

// domReady runs once the page has loaded: it shows the file from the command
// line, or asks for one and quits if none is chosen.
func (a *App) domReady() {
	a.mu.Lock()
	p := a.path
	a.mu.Unlock()

	if p == "" {
		if p = a.pickFile(""); p == "" {
			a.wails.Quit()
			return
		}
	}
	a.setFile(p)
}

// pickFile shows the open-file dialog starting in dir (empty: the dialog's
// default) and returns the chosen file, or "" if it was cancelled.
func (a *App) pickFile(dir string) string {
	p, err := a.wails.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Open markdown file",
		Directory:      dir,
		CanChooseFiles: true,
		Filters:        markdownFilter,
		Window:         a.window,
	}).PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return p
}

// ServiceShutdown is called by Wails when the app quits.
func (a *App) ServiceShutdown() error {
	a.stopUpdate()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watcher != nil {
		a.watcher.Close()
	}
	return nil
}

// setFile makes p the displayed file, watches it, and tells the frontend.
func (a *App) setFile(p string) {
	a.mu.Lock()
	a.path = p
	if a.watcher != nil {
		a.watcher.Close()
		a.watcher = nil
	}
	w, err := watch.File(p, func() { a.wails.Event.Emit(docChanged) })
	if err != nil {
		log.Printf("watch %s: %v", p, err)
	}
	a.watcher = w
	a.mu.Unlock()

	a.window.SetTitle(a.title(filepath.Base(p)))
	a.wails.Event.Emit(docChanged)

	if f, err := recent.Path(); err == nil {
		if err := recent.Add(f, p); err != nil {
			log.Printf("katdown: saving recent files: %v", err)
		}
	}
}

// RecentFiles returns the files katdown has opened, newest first, without the
// current one or any that no longer exist.
func (a *App) RecentFiles() []string {
	f, err := recent.Path()
	if err != nil {
		return nil
	}
	return recent.List(f, a.currentPath())
}

func (a *App) currentPath() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.path
}

// GetDocument reads and renders the current file with the current settings
// and stylesheet. Both are re-read every time, so a reload picks up edits.
func (a *App) GetDocument() Document {
	settings, err := config.LoadSettings()
	css, custom := config.LoadCSS()
	dark, light := settings.CodeCSS()
	doc := Document{
		// The settings' variables come last so they apply to a custom style.css too.
		CSS:       css + "\n" + settings.CSSVars() + settings.CalloutCSS() + settings.HighlightCSS(),
		CustomCSS: custom,
		Theme:     settings.Theme,
		TOC:       settings.TOC.Style,
		CodeCSS:   CodeCSS{Dark: dark, Light: light},
		Scripts:   a.scripts,
	}
	if err != nil {
		doc.ConfigError = err.Error()
	}

	p := a.currentPath()
	if p == "" {
		return doc
	}
	doc.Path, doc.Name = p, filepath.Base(p)

	src, err := os.ReadFile(p)
	if err != nil {
		doc.Error = err.Error()
		return doc
	}
	// Some Windows editors start UTF-8 files with a byte order mark, which
	// would hide a heading or front matter on the first line.
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	if svx.IsSvx(p) {
		src = svx.Prepare(src, p)
	}
	html, err := render.Render(src, render.Options{
		Highlights: settings.Highlights(),
		Callouts:   settings.CalloutTypes(),
		RawHTML:    a.rawHTML || settings.HTML.Unsafe,
	})
	if err != nil {
		doc.Error = err.Error()
		return doc
	}
	doc.HTML = html
	return doc
}

// OpenFile shows the file dialog and displays the chosen file.
func (a *App) OpenFile() {
	dir := ""
	if p := a.currentPath(); p != "" {
		dir = filepath.Dir(p)
	}
	if p := a.pickFile(dir); p != "" {
		a.setFile(p)
	}
}

// ResolveRelative returns the file a link such as "other.md#intro" points to,
// relative to the current file's directory. The fragment is dropped; the
// frontend scrolls to it once the file is shown. For a path that isn't a URL,
// see ResolvePath.
func (a *App) ResolveRelative(href string) (string, error) {
	target, err := url.PathUnescape(strings.SplitN(href, "#", 2)[0])
	if err != nil {
		return "", err
	}
	return a.ResolvePath(target)
}

// ResolvePath returns the absolute path of the existing file p, as typed in :e
// or listed by RecentFiles: relative to the current file's directory, with a
// leading ~/ for the home folder. Unlike in a link, # and % are ordinary
// characters.
func (a *App) ResolvePath(p string) (string, error) {
	cur := a.currentPath()
	if cur == "" {
		return "", fmt.Errorf("no file open")
	}
	home, _ := os.UserHomeDir()
	target := resolveLocal(filepath.Dir(cur), p, home)
	if _, err := os.Stat(target); err != nil {
		return "", err
	}
	return target, nil
}

// resolveLocal turns target, a path from the document or :e, into an absolute
// path: a leading ~/ is home, and a relative path is relative to dir.
func resolveLocal(dir, target, home string) string {
	if rest, ok := strings.CutPrefix(target, "~/"); ok && home != "" {
		return filepath.Join(home, filepath.FromSlash(rest))
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Join(dir, filepath.FromSlash(target))
}

// checkFile returns an error unless p exists and isn't a folder.
func checkFile(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("%s is a folder", p)
	}
	return nil
}

// OpenPath displays the file at p, an absolute path such as one returned by
// ResolvePath, ResolveRelative or an earlier Document.Path.
func (a *App) OpenPath(p string) error {
	if err := checkFile(p); err != nil {
		return err
	}
	a.setFile(p)
	return nil
}

// OpenExternal opens a URL in the system browser. Under WSL there is usually
// no xdg-open, so the URL is handed to Windows to open in its default browser.
//
// Only http, https and mailto URLs are opened. The frontend sends no others,
// but with -html a document's own JavaScript can call this, and explorer.exe
// or xdg-open given a local path would run or open whatever it names.
func (a *App) OpenExternal(u string) error {
	if !isWebURL(u) {
		return fmt.Errorf("not a web or mailto link: %q", u)
	}
	if isWSL() {
		err := openWindows(u)
		if err == nil {
			return nil
		}
		log.Printf("katdown: opening %s via Windows: %v", u, err)
	}
	if err := a.wails.Browser.OpenURL(u); err != nil {
		log.Printf("katdown: opening %s: %v", u, err)
		return err
	}
	return nil
}

// isWebURL reports whether u is an http(s) URL with a host, or a mailto: URL.
func isWebURL(u string) bool {
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch strings.ToLower(p.Scheme) {
	case "http", "https":
		return p.Host != ""
	case "mailto":
		return true
	}
	return false
}

func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// openWindows prefers wslview (wslu) and falls back to explorer.exe, which
// opens a URL in the Windows default browser.
func openWindows(u string) error {
	name := "wslview"
	if _, err := exec.LookPath(name); err != nil {
		name = "explorer.exe"
	}
	cmd := exec.Command(name, u)
	if err := cmd.Start(); err != nil {
		return err
	}
	// explorer.exe exits non-zero even on success, so only reap the process.
	go cmd.Wait()
	return nil
}

// EditFile opens the current file in the user's editor; see editor.Command.
// The watcher reloads the view whenever the editor saves.
func (a *App) EditFile() error {
	p := a.currentPath()
	if p == "" {
		return fmt.Errorf("no file open")
	}
	return editPath(p)
}

// EditConfig opens config.toml ("config") or style.css ("style") in the
// user's editor. style.css is created from the default stylesheet first if it
// doesn't exist. Press Ctrl-r (or :reload) afterwards to apply the changes.
func (a *App) EditConfig(which string) error {
	var p string
	var err error
	switch which {
	case "config":
		if _, _, err = config.MakeSettings(); err == nil {
			p, err = config.SettingsPath()
		}
	case "style":
		p, _, err = config.MakeStyle()
	default:
		return fmt.Errorf("unknown config file %q", which)
	}
	if err != nil {
		return err
	}
	return editPath(p)
}

// ListFiles returns completions for a path typed in the :e command: the
// folders (with a trailing slash) and markdown files whose names start with
// what was typed after the last slash. A relative prefix is relative to the
// current file's folder, and a leading ~/ is the home folder. Each result is
// the prefix with the rest of the name added, so it can replace what was typed.
func (a *App) ListFiles(prefix string) ([]string, error) {
	dir := ""
	if cur := a.currentPath(); cur != "" {
		dir = filepath.Dir(cur)
	} else if wd, err := os.Getwd(); err == nil {
		dir = wd
	}
	home, _ := os.UserHomeDir()
	return listFiles(prefix, dir, home)
}

// maxCompletions caps how many entries ListFiles returns.
const maxCompletions = 100

func listFiles(prefix, dir, home string) ([]string, error) {
	typedDir, base := path.Split(filepath.ToSlash(prefix))
	target := filepath.FromSlash(typedDir)
	switch {
	case typedDir == "~/" || strings.HasPrefix(typedDir, "~/"):
		if home == "" {
			return nil, fmt.Errorf("no home folder")
		}
		target = filepath.Join(home, filepath.FromSlash(typedDir[2:]))
	case filepath.IsAbs(target):
	default:
		target = filepath.Join(dir, target)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, base) {
			continue
		}
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if fi, err := os.Stat(filepath.Join(target, name)); err == nil {
				isDir = fi.IsDir()
			}
		}
		switch {
		case isDir:
			out = append(out, typedDir+name+"/")
		case isMarkdown(name):
			out = append(out, typedDir+name)
		}
		if len(out) == maxCompletions {
			break
		}
	}
	return out, nil
}

// isMarkdown reports whether name has one of the extensions in markdownFilter.
func isMarkdown(name string) bool {
	return slices.Contains(markdownExts, strings.ToLower(filepath.Ext(name)))
}

// editPath opens p in the user's editor; see editor.Command.
func editPath(p string) error {
	settings, _ := config.LoadSettings()
	cmd, err := editor.Command(settings.Editor.Command, p, editor.Env{
		Getenv:   os.Getenv,
		LookPath: exec.LookPath,
		GOOS:     goruntime.GOOS,
		WSL:      isWSL(),
	})
	if err != nil {
		return err
	}
	return startEditor(cmd, editorGrace)
}

// startEditor starts cmd and waits up to grace to see whether it fails.
func startEditor(cmd *exec.Cmd, grace time.Duration) error {
	// Errors go to a file, not a pipe: a pipe would break when katdown quits,
	// and the editor could be killed (SIGPIPE) the next time it prints one.
	stderr, err := os.CreateTemp("", "katdown-editor-*.log")
	if err != nil {
		return err
	}
	cmd.Stderr = stderr
	err = cmd.Start()
	stderr.Close() // the editor has its own handle
	if err != nil {
		os.Remove(stderr.Name())
		return err
	}
	// An editor that can't run (say, a terminal editor with no terminal)
	// exits at once; report that rather than failing silently.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		msg, _ := os.ReadFile(stderr.Name())
		os.Remove(stderr.Name())
		if err != nil {
			if msg := strings.TrimSpace(string(msg)); msg != "" {
				return fmt.Errorf("%v: %s", err, msg)
			}
			return err
		}
	case <-time.After(grace):
		// Deleting an open file works on Unix; on Windows it has to wait for
		// the editor to exit.
		if os.Remove(stderr.Name()) != nil {
			go func() {
				<-done
				os.Remove(stderr.Name())
			}()
		}
	}
	return nil
}

// editorGrace is how long EditFile waits to see whether the editor fails.
const editorGrace = time.Second

// Quit closes the app.
func (a *App) Quit() {
	a.wails.Quit()
}

// localFiles serves files next to the current document (e.g. relative images)
// for requests the embedded frontend assets don't match. It is unexported so
// Wails doesn't bind it to the frontend.
func (a *App) localFiles(w http.ResponseWriter, r *http.Request) {
	cur := a.currentPath()
	if cur == "" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == mediaRoute {
		home, _ := os.UserHomeDir()
		serveMedia(w, r, filepath.Dir(cur), home)
		return
	}
	full, ok := localFile(filepath.Dir(cur), r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

// localFile returns the file under root that the URL path urlPath names, and
// false if it would be outside root once symlinks are followed, or if any
// part of it is hidden (.env, .ssh/id_rsa...) and it isn't one of mediaExts
// (READMEs often keep images in .github/). With -html a document's JavaScript
// can fetch from this route, and a document is often kept in a folder, such
// as the home folder, that holds files it has no business reading.
func localFile(root, urlPath string) (string, bool) {
	clean := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if clean == "" {
		return "", false
	}
	if !isMedia(clean) {
		for _, part := range strings.Split(clean, "/") {
			if strings.HasPrefix(part, ".") {
				return "", false
			}
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	full, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(clean)))
	if err != nil {
		return "", false
	}
	if !within(realRoot, full) {
		return "", false
	}
	return full, true
}

// within reports whether p is root or inside it; both must be clean.
func within(root, p string) bool {
	back, err := filepath.Rel(root, p)
	return err == nil && back != ".." && !strings.HasPrefix(back, ".."+string(filepath.Separator))
}

// mediaRoute serves the images, video and audio a document refers to. The
// frontend points each local src at mediaRoute?src=<original src>, because
// the page lives at / and the webview would otherwise resolve a src such as
// ../assets/pic.png against that rather than the document's folder.
const mediaRoute = "/_katdown/media"

// mediaExts are the file types mediaRoute serves. Unlike files next to the
// document, these can be anywhere on disk, so nothing else is served: a page
// opened with -html must not be able to read arbitrary files through it.
var mediaExts = []string{
	".apng", ".avif", ".bmp", ".gif", ".ico", ".jpeg", ".jpg", ".png", ".svg", ".webp",
	".m4a", ".mov", ".mp3", ".mp4", ".oga", ".ogg", ".ogv", ".wav", ".webm",
}

// isMedia reports whether name has one of mediaExts.
func isMedia(name string) bool {
	return slices.Contains(mediaExts, strings.ToLower(filepath.Ext(name)))
}

// serveMedia serves the media file that the src query parameter names: a
// path relative to dir, an absolute path, ~/path, or a file:// URL.
func serveMedia(w http.ResponseWriter, r *http.Request, dir, home string) {
	p, ok := mediaPath(r.URL.Query().Get("src"), dir, home)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if fi, err := os.Stat(p); err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, p)
}

// mediaPath returns the file src refers to, and false if src is empty or not
// one of mediaExts.
func mediaPath(src, dir, home string) (string, bool) {
	var target string
	if len(src) > 7 && strings.EqualFold(src[:7], "file://") {
		u, err := url.Parse(src)
		if err != nil {
			return "", false
		}
		target = u.Path
		// file:///C:/pic.png has the path /C:/pic.png.
		if len(target) > 2 && target[0] == '/' && target[2] == ':' {
			target = target[1:]
		}
		target = filepath.FromSlash(target)
	} else {
		// Markdown URLs are percent-encoded and may carry ?query or #fragment.
		raw := src
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		var err error
		if target, err = url.PathUnescape(raw); err != nil {
			return "", false
		}
	}
	if target == "" || !isMedia(target) {
		return "", false
	}
	return resolveLocal(dir, target, home), true
}

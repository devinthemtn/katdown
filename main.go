package main

import (
	"archive/zip"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"katdown/internal/config"
)

// assets is the built frontend, zipped by build/pack.
//
//go:embed frontend/dist.zip
var assets string

//go:embed build/appicon.png
var icon []byte

func main() {
	// Never returns in the process that swaps in an update.
	updater.HandleHelperMode()

	makeConfig := flag.Bool("makeconfig", false, "create config.toml with the default settings, then exit")
	makeStyle := flag.Bool("makestyle", false, "create style.css with the default stylesheet, then exit")
	updateConfig := flag.Bool("updateconfig", false, "add settings missing from an existing config.toml (e.g. new in this version) as comments, then exit")
	rawHTML := flag.Bool("html", false, "don't sanitize raw HTML in the document (allows styles and event handlers; <script> tags don't run); only for files you trust")
	scripts := flag.Bool("scripts", false, "like -html, and also run <script> tags in the document, for this session only; only for files you trust")
	checkUpdate := flag.Bool("checkupdate", false, "say whether a newer version has been released, then exit")
	var showVersion bool
	flag.BoolVar(&showVersion, "version", false, "print the version, then exit")
	flag.BoolVar(&showVersion, "v", false, "shorthand for -version")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: katdown [-html] [-scripts] [-makeconfig] [-makestyle] [-updateconfig] [-checkupdate] [-v | -version] [file.md]\n\n")
		flag.PrintDefaults()
		if p, err := config.SettingsPath(); err == nil {
			fmt.Fprintf(flag.CommandLine.Output(), "\nSettings:          %s\n", p)
		}
		if p, err := config.CSSPath(); err == nil {
			fmt.Fprintf(flag.CommandLine.Output(), "Custom stylesheet: %s\n", p)
		}
	}
	args, restarted := commandArgs()
	flag.CommandLine.Parse(args) // exits on an error

	if showVersion {
		fmt.Println("katdown", version)
		return
	}

	if *checkUpdate {
		if err := printUpdateCheck(); err != nil {
			fatal(err)
		}
		return
	}

	if *makeConfig || *makeStyle || *updateConfig {
		if *makeConfig {
			writeConfigFile(config.MakeSettings)
		}
		if *updateConfig {
			updateConfigFile()
		}
		if *makeStyle {
			writeConfigFile(config.MakeStyle)
		}
		return
	}

	var path string
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if flag.NArg() == 1 {
		abs, err := filepath.Abs(flag.Arg(0))
		if err == nil {
			err = checkFile(abs)
		}
		switch {
		case err == nil:
			path = abs
		case restarted: // the file is gone since; ask for another
		default:
			fatal(err)
		}
	}

	// First run: write the default config.toml so there is a file to edit.
	// MakeSettings never overwrites, and a read-only config folder just means
	// the defaults are used.
	if _, _, err := config.MakeSettings(); err != nil {
		log.Printf("katdown: creating settings file: %v", err)
	}
	// Problems with the file are shown in the window once it opens.
	settings, _ := config.LoadSettings()
	bg := application.NewRGB(13, 16, 23)
	if settings.Theme == "light" {
		bg = application.NewRGB(251, 251, 250)
	}

	frontend, err := zip.NewReader(strings.NewReader(assets), int64(len(assets)))
	if err != nil {
		fatal(err)
	}
	app := NewApp(path, *rawHTML, *scripts)
	app.wails = application.New(application.Options{
		Name:     "katdown",
		Icon:     icon,
		Services: []application.Service{application.NewService(app)},
		Assets: application.AssetOptions{
			Handler: withFallback(application.AssetFileServerFS(frontend), http.HandlerFunc(app.localFiles)),
		},
		Linux: application.LinuxOptions{
			ProgramName: "katdown",
		},
	})
	app.initUpdates()
	go finishUpdate()
	app.window = app.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            app.title(""),
		Width:            settings.Window.Width,
		Height:           settings.Window.Height,
		BackgroundColour: bg,
		URL:              "/",
	})
	app.window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		app.domReady()
	})
	app.watchNavigation()
	if err := app.wails.Run(); err != nil {
		fatal(err)
	}
}

// fatal reports err on stderr and exits.
func fatal(err error) {
	fmt.Fprintln(os.Stderr, "katdown:", err)
	os.Exit(1)
}

// writeConfigFile runs one of the config.Make* functions and reports the result.
func writeConfigFile(write func() (string, bool, error)) {
	path, created, err := write()
	if err != nil {
		fatal(err)
	}
	if created {
		fmt.Println("Wrote", path)
	} else {
		fmt.Println(path, "already exists, left untouched")
	}
}

// updateConfigFile runs config.UpdateSettings and reports the result.
func updateConfigFile() {
	path, added, created, err := config.UpdateSettings()
	switch {
	case err != nil:
		fatal(err)
	case created:
		fmt.Println("Wrote", path)
	case len(added) == 0:
		fmt.Println(path, "already has every setting")
	default:
		fmt.Printf("Added to %s as comments (uncomment to change):\n", path)
		for _, name := range added {
			fmt.Println("  " + name)
		}
	}
}

// withFallback serves requests with h, and hands those h answers with 404 to
// fallback instead, like Wails v2's AssetServer.Handler did.
func withFallback(h, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fw := &fallbackWriter{ResponseWriter: w}
		h.ServeHTTP(fw, r)
		if fw.notFound {
			fallback.ServeHTTP(w, r)
		}
	})
}

// fallbackWriter passes a response through unless its status is 404, in
// which case it drops the status and body so the fallback can answer.
type fallbackWriter struct {
	http.ResponseWriter
	wrote    bool
	notFound bool
}

func (w *fallbackWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	if code == http.StatusNotFound {
		w.notFound = true
		clear(w.Header())
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *fallbackWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.notFound {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

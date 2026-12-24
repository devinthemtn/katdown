package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"katdown/internal/render"
)

// Updates come from katdown's GitHub releases, and only when asked for: with
// :update, the button in the help, or -checkupdate. Wails' updater downloads
// the binary next to the running one, checks it against the release's
// SHA256SUMS, swaps the two once katdown has quit and starts the new one,
// putting the old one back if that fails.

const (
	updateRepo   = "devinthemtn/katdown"
	releasesPage = "https://github.com/" + updateRepo + "/releases"

	checkTimeout    = 30 * time.Second
	downloadTimeout = 30 * time.Minute
)

// updateAPI replaces GitHub's API address. Only test builds set it, with
// -ldflags; it isn't a setting, as whoever controls it chooses what gets
// installed.
var updateAPI = ""

// updateEngine is the part of *updater.Updater that App uses.
type updateEngine interface {
	Check(context.Context) (*updater.Release, error)
	DownloadAndInstall(context.Context) error
	DownloadedPath() string
	Restart(context.Context) error
}

// UpdateInfo is the result of CheckUpdate.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"` // empty if Current is up to date
	Notes   string `json:"notes"`  // the release notes as HTML
	URL     string `json:"url"`    // the release's webpage
	// Blocked says why katdown can't install the update itself; empty if it can.
	Blocked string `json:"blocked"`
}

var describedVersion = regexp.MustCompile(`^(\d+\.\d+\.\d+)(-\d+-g[0-9a-f]+)?(-dirty)?$`)

// releaseVersion returns the release that v, a version from `git describe`, is
// or was built on top of: 2.0.0 for 2.0.0-15-gea54352-dirty. Compared as it is,
// that would count as older than 2.0.0. It is "" if v names no release.
func releaseVersion(v string) string {
	if m := describedVersion.FindStringSubmatch(v); m != nil {
		return m[1]
	}
	return ""
}

func newUpdateProvider(api string) (updater.Provider, error) {
	// No overall timeout, which would cut off a slow download; the callers'
	// contexts have one.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = checkTimeout
	return github.New(github.Config{
		Repository:    updateRepo,
		BaseURL:       api,
		ChecksumAsset: "SHA256SUMS",
		HTTPClient:    &http.Client{Transport: transport},
		AssetMatcher: func(req updater.CheckRequest, assets []github.ReleaseAsset) int {
			want := assetName(req.Platform, req.Arch)
			for i, a := range assets {
				if a.Name == want {
					return i
				}
			}
			return -1
		},
	})
}

// assetName is the name `task release` gives the plain binary for a platform.
func assetName(goos, arch string) string {
	name := "katdown-" + goos + "-" + arch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// initUpdates sets up a.updates, unless this build isn't based on a release.
func (a *App) initUpdates() {
	current := releaseVersion(version)
	if current == "" {
		return
	}
	p, err := newUpdateProvider(updateAPI)
	if err == nil {
		err = a.wails.Updater.Init(updater.Config{
			CurrentVersion: current,
			Providers:      []updater.Provider{p},
			Window:         updater.WindowNone,
		})
	}
	if err != nil {
		log.Printf("katdown: setting up updates: %v", err)
		return
	}
	a.updates = a.wails.Updater
}

var errNoRelease = fmt.Errorf("this build (%s) isn't based on a release, so there is nothing to compare", version)

// CheckUpdate asks GitHub for the latest release.
func (a *App) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{Current: version, URL: releasesPage}
	if a.updates == nil {
		return info, errNoRelease
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	rel, err := a.updates.Check(ctx)
	if err != nil {
		return info, fmt.Errorf("could not check for updates: %w", err)
	}
	a.mu.Lock()
	a.release = rel
	a.mu.Unlock()
	if rel == nil {
		return info, nil
	}
	info.Latest = rel.Version
	info.URL = releasesPage + "/tag/v" + rel.Version
	if notes, err := render.Render([]byte(rel.Notes), render.Options{}); err == nil {
		info.Notes = notes
	}
	if err := installable(rel); err != nil {
		info.Blocked = err.Error()
	}
	return info, nil
}

// installable returns an error saying why rel can't be installed from here.
func installable(rel *updater.Release) error {
	if rel.Verification == nil || len(rel.Verification.Digest) == 0 {
		return errors.New("the release has no checksum to verify the download with")
	}
	if !releaseCompatible {
		return errors.New("this copy was built for GTK 4 and the release needs GTK 3; update it the way you installed it")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	f, err := os.CreateTemp(dir, ".katdown-*")
	if err != nil {
		return fmt.Errorf("katdown can't write to %s; update it the way you installed it", dir)
	}
	f.Close()
	return os.Remove(f.Name())
}

// InstallUpdate downloads and verifies the release CheckUpdate found, then
// restarts katdown as that version with the same file open. The updater sends
// download progress to the frontend as updater.EventDownloadProgress.
func (a *App) InstallUpdate() error {
	a.mu.Lock()
	rel := a.release
	if rel == nil {
		a.mu.Unlock()
		return errors.New("no update to install; check for one first")
	}
	if a.cancelUpdate != nil {
		a.mu.Unlock()
		return errors.New("an update is already being installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	done := make(chan struct{})
	a.cancelUpdate, a.updateDone = cancel, done
	a.mu.Unlock()

	err := installable(rel)
	if err == nil {
		err = a.updates.DownloadAndInstall(ctx)
	}

	// From here on it can't be cancelled, and quitting mustn't wait for it.
	a.mu.Lock()
	cancelled := errors.Is(ctx.Err(), context.Canceled)
	a.cancelUpdate = nil
	a.mu.Unlock()
	cancel()
	defer close(done)
	if cancelled {
		a.dropDownload()
		return errors.New("update cancelled")
	}
	if err != nil {
		if strings.Contains(err.Error(), "digest mismatch") {
			return errors.New("the download doesn't match the release's checksum, so it wasn't installed")
		}
		return err
	}

	if err := a.setRestartArgs(); err != nil {
		a.dropDownload()
		return err
	}
	if err := a.updates.Restart(context.Background()); err != nil {
		os.Unsetenv(restartEnv)
		a.dropDownload()
		if errors.Is(err, updater.ErrJobBreakawayDenied) {
			return errors.New("Windows didn't let katdown restart itself; start it from the Start Menu and update from there")
		}
		return err
	}
	return nil
}

// dropDownload deletes a finished download that won't be installed. The
// updater keeps it in a folder of its own next to the binary.
func (a *App) dropDownload() {
	p := a.updates.DownloadedPath()
	if dir := filepath.Dir(p); p != "" && strings.HasPrefix(filepath.Base(dir), "wails-update-") {
		os.RemoveAll(dir)
	}
}

// CancelUpdate stops a download started by InstallUpdate.
func (a *App) CancelUpdate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelUpdate != nil {
		a.cancelUpdate()
	}
}

// stopUpdate cancels a running download when katdown quits, and gives it a
// moment to delete the part it had.
func (a *App) stopUpdate() {
	a.mu.Lock()
	cancel, done := a.cancelUpdate, a.updateDone
	a.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

// restartEnv carries the arguments for the updated katdown, which the updater
// starts without any, as a JSON list.
const restartEnv = "KATDOWN_RESTART_ARGS"

func (a *App) setRestartArgs() error {
	args := []string{}
	if a.scripts {
		args = append(args, "-scripts")
	} else if a.rawHTML {
		args = append(args, "-html")
	}
	if p := a.currentPath(); p != "" {
		args = append(args, p)
	}
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return os.Setenv(restartEnv, string(data))
}

// commandArgs returns the command-line arguments, and whether they are those
// of a katdown that has just updated itself.
func commandArgs() (args []string, restarted bool) {
	data := os.Getenv(restartEnv)
	os.Unsetenv(restartEnv) // not for the programs katdown starts
	if data != "" && json.Unmarshal([]byte(data), &args) == nil {
		return args, true
	}
	return os.Args[1:], false
}

// printUpdateCheck is -checkupdate: it reports whether there is a newer release.
func printUpdateCheck() error {
	current := releaseVersion(version)
	if current == "" {
		return errNoRelease
	}
	p, err := newUpdateProvider(updateAPI)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	rel, err := p.Check(ctx, updater.CheckRequest{CurrentVersion: current, Platform: runtime.GOOS, Arch: runtime.GOARCH})
	if err != nil {
		return fmt.Errorf("could not check for updates: %w", err)
	}
	if rel == nil {
		fmt.Println("katdown", version, "is up to date")
		return nil
	}
	fmt.Printf("katdown %s is available (this is %s)\nTo install it, open katdown and type :update, or download it from\n%s/tag/v%s\n",
		rel.Version, version, releasesPage, rel.Version)
	return nil
}

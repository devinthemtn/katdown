package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func TestReleaseVersion(t *testing.T) {
	for v, want := range map[string]string{
		"2.10.1":                    "2.10.1",
		"2.10.1-dirty":              "2.10.1",
		"2.10.1-3-g517ff39":         "2.10.1",
		"2.0.0-15-gea54352-dirty":   "2.0.0",
		"517ff39":                   "",
		"":                          "",
		"2.10.1; rm -rf":            "",
		"release-2.10.1-3-g517ff39": "",
	} {
		if got := releaseVersion(v); got != want {
			t.Errorf("releaseVersion(%q) = %q, want %q", v, got, want)
		}
	}
}

// fakeGitHub serves a release with the given assets, all containing "binary".
func fakeGitHub(t *testing.T, tag, sums string, assets ...string) updater.Provider {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	list := []map[string]any{}
	for _, name := range append(assets, "SHA256SUMS") {
		if name == "SHA256SUMS" && sums == "" {
			continue
		}
		list = append(list, map[string]any{"name": name, "browser_download_url": srv.URL + "/dl/" + name})
	}
	mux.HandleFunc("/repos/"+updateRepo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "body": "notes", "assets": list})
	})
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SHA256SUMS") {
			fmt.Fprint(w, sums)
			return
		}
		fmt.Fprint(w, "binary")
	})
	p, err := newUpdateProvider(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUpdateProvider(t *testing.T) {
	sum := sha256.Sum256([]byte("binary"))
	sums := fmt.Sprintf("%064d  katdown-windows-amd64-installer.exe\n%x  katdown-windows-amd64.exe\n%x  katdown-linux-amd64\n", 0, sum, sum)
	p := fakeGitHub(t, "v2.11.0", sums, "katdown-windows-amd64-installer.exe", "katdown-windows-amd64.exe", "katdown-linux-amd64")
	ctx := context.Background()

	for goos, want := range map[string]string{"windows": "katdown-windows-amd64.exe", "linux": "katdown-linux-amd64"} {
		rel, err := p.Check(ctx, updater.CheckRequest{CurrentVersion: "2.10.1", Platform: goos, Arch: "amd64"})
		if err != nil || rel == nil {
			t.Fatalf("%s: %v, %v", goos, rel, err)
		}
		if rel.Version != "2.11.0" || rel.Artifact.Filename != want {
			t.Errorf("%s: version %s, file %s", goos, rel.Version, rel.Artifact.Filename)
		}
		if rel.Verification == nil || !reflect.DeepEqual(rel.Verification.Digest, sum[:]) {
			t.Errorf("%s: wrong checksum %+v", goos, rel.Verification)
		}
	}
	for _, current := range []string{"2.11.0", "2.12.0"} {
		if rel, err := p.Check(ctx, updater.CheckRequest{CurrentVersion: current, Platform: "linux", Arch: "amd64"}); rel != nil || err != nil {
			t.Errorf("from %s: got %v, %v; want no update", current, rel, err)
		}
	}
	if _, err := p.Check(ctx, updater.CheckRequest{CurrentVersion: "2.10.1", Platform: "linux", Arch: "arm64"}); err == nil {
		t.Error("no file for the platform: want an error")
	}
}

type fakeEngine struct {
	rel        *updater.Release
	path       string
	download   func(context.Context) error
	restartErr error
	restarted  string // restartEnv at the time
}

func (f *fakeEngine) Check(context.Context) (*updater.Release, error) { return f.rel, nil }
func (f *fakeEngine) DownloadedPath() string                          { return f.path }
func (f *fakeEngine) DownloadAndInstall(ctx context.Context) error {
	if f.download == nil {
		return nil
	}
	return f.download(ctx)
}
func (f *fakeEngine) Restart(context.Context) error {
	f.restarted = os.Getenv(restartEnv)
	return f.restartErr
}

func newRelease() *updater.Release {
	return &updater.Release{Version: "9.0.0", Notes: "### Added\n\n<script>x</script>\n",
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: []byte{1}}}
}

func TestCheckUpdate(t *testing.T) {
	a := NewApp("", false, false)
	if _, err := a.CheckUpdate(); err == nil {
		t.Error("a build without a release version: want an error")
	}
	f := &fakeEngine{}
	a.updates = f
	if info, err := a.CheckUpdate(); err != nil || info.Latest != "" {
		t.Errorf("up to date: got %+v, %v", info, err)
	}
	if err := a.InstallUpdate(); err == nil {
		t.Error("nothing found: InstallUpdate should fail")
	}

	f.rel = newRelease()
	info, err := a.CheckUpdate()
	if err != nil || info.Latest != "9.0.0" || info.URL != releasesPage+"/tag/v9.0.0" {
		t.Errorf("got %+v, %v", info, err)
	}
	if !strings.Contains(info.Notes, "Added</h3>") || strings.Contains(info.Notes, "<script") {
		t.Errorf("notes not rendered safely: %s", info.Notes)
	}

	// Nothing unverified gets installed.
	f.rel.Verification = nil
	f.download = func(context.Context) error { t.Error("downloaded without a checksum"); return nil }
	if info, _ := a.CheckUpdate(); info.Blocked == "" {
		t.Error("no checksum: want Blocked")
	}
	if err := a.InstallUpdate(); err == nil {
		t.Error("no checksum: InstallUpdate should fail")
	}
}

func TestInstallUpdate(t *testing.T) {
	if !releaseCompatible {
		t.Skip("this build can't update itself")
	}
	t.Setenv(restartEnv, "") // restored afterwards
	os.Unsetenv(restartEnv)
	staging := filepath.Join(t.TempDir(), "wails-update-1")
	stage := func(context.Context) error {
		writeFiles(t, staging, map[string]string{"katdown": "new"})
		return nil
	}
	f := &fakeEngine{rel: newRelease(), path: filepath.Join(staging, "katdown"), download: stage}
	a := NewApp("/d/a b.md", true, false)
	a.updates = f
	if _, err := a.CheckUpdate(); err != nil {
		t.Fatal(err)
	}

	if err := a.InstallUpdate(); err != nil {
		t.Fatal(err)
	}
	if args, restarted := commandArgs(); !restarted || !reflect.DeepEqual(args, []string{"-html", "/d/a b.md"}) {
		t.Errorf("restarted with %q, %v", args, restarted)
	}
	if _, restarted := commandArgs(); restarted {
		t.Error("the restart arguments were used twice")
	}

	f.restartErr = errors.New("no")
	if err := a.InstallUpdate(); err == nil {
		t.Error("failed restart: want an error")
	}
	if os.Getenv(restartEnv) != "" {
		t.Error("restart arguments left behind for programs katdown starts")
	}
	if _, err := os.Stat(staging); err == nil {
		t.Error("the download was left behind")
	}

	// Cancelling, by the user or by quitting.
	f.restartErr, f.restarted = nil, ""
	for name, stop := range map[string]func(){"CancelUpdate": a.CancelUpdate, "quit": a.stopUpdate} {
		started := make(chan struct{})
		f.download = func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}
		result := make(chan error, 1)
		go func() { result <- a.InstallUpdate() }()
		<-started
		if err := a.InstallUpdate(); err == nil {
			t.Error("a second install at the same time: want an error")
		}
		stop()
		select {
		case err := <-result:
			if err == nil || f.restarted != "" {
				t.Errorf("%s: err %v, restarted with %q", name, err, f.restarted)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s didn't stop the download", name)
		}
	}
}

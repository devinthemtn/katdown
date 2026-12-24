package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileNotifiesOnWriteAndRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}

	changed := make(chan struct{}, 10)
	w, err := File(path, func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	wait := func(what string) {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("no change reported after %s", what)
		}
	}

	if err := os.WriteFile(path, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	wait("write")

	// Editor-style save: write a temp file, rename it over the original.
	tmp := filepath.Join(dir, ".doc.md.swp")
	if err := os.WriteFile(tmp, []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	wait("rename")

	// Other files in the directory are ignored.
	if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
		t.Fatal("change reported for an unrelated file")
	case <-time.After(400 * time.Millisecond):
	}
}

func TestFileFollowsSymlink(t *testing.T) {
	dir, one, two := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(p string) {
		t.Helper()
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	first, second := filepath.Join(one, "real.md"), filepath.Join(two, "other.md")
	write(first)
	write(second)
	link := filepath.Join(dir, "doc.md")
	if err := os.Symlink(first, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	changed := make(chan struct{}, 10)
	w, err := File(link, func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	wait := func(what string) {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("no change reported after %s", what)
		}
	}
	write(first)
	wait("a write to the target")

	// Point the link at another file, then change that one.
	tmp := filepath.Join(dir, "tmp")
	if err := os.Symlink(second, tmp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, link); err != nil {
		t.Fatal(err)
	}
	wait("retargeting the link")
	write(second)
	wait("a write to the new target")
}

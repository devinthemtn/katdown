// Package watch reports changes to a single file.
package watch

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounce = 150 * time.Millisecond

// Watcher calls a function shortly after its file changes.
type Watcher struct {
	fs   *fsnotify.Watcher
	done chan struct{}
	once sync.Once
}

// File watches path and calls onChange after writes settle. It watches the
// parent directory because many editors save by writing a temp file and
// renaming it over the original, which drops a watch on the file itself. If
// path is a symlink, the file it points to is watched as well.
func File(path string, onChange func()) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := fw.Add(filepath.Dir(path)); err != nil {
		fw.Close()
		return nil, err
	}
	path = filepath.Clean(path)
	w := &Watcher{fs: fw, done: make(chan struct{})}
	go w.loop(path, w.watchTarget(path, path), onChange)
	return w, nil
}

// watchTarget returns the file path really is once symlinks are followed, and
// watches its folder too if that is another one. A link that leads nowhere
// (for now) gives prev.
func (w *Watcher) watchTarget(path, prev string) string {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return prev
	}
	if filepath.Dir(real) != filepath.Dir(path) {
		w.fs.Add(filepath.Dir(real)) // on failure, only the link is watched
	}
	return real
}

func (w *Watcher) loop(path, real string, onChange func()) {
	var timer *time.Timer
	for {
		select {
		case <-w.done:
			if timer != nil {
				timer.Stop()
			}
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			name := filepath.Clean(ev.Name)
			if (name != path && name != real) || !ev.Has(fsnotify.Write|fsnotify.Create|fsnotify.Rename) {
				continue
			}
			if name == path {
				real = w.watchTarget(path, real) // the link may point elsewhere now
			}
			if timer == nil {
				timer = time.AfterFunc(debounce, onChange)
			} else {
				timer.Reset(debounce)
			}
		case _, ok := <-w.fs.Errors:
			if !ok {
				return
			}
		}
	}
}

// Close stops watching. It is safe to call more than once.
func (w *Watcher) Close() error {
	var err error
	w.once.Do(func() {
		close(w.done)
		err = w.fs.Close()
	})
	return err
}

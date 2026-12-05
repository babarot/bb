//go:build darwin || linux

package fs

import (
	"github.com/fsnotify/fsnotify"
)

// Watch tells of every change in the directory at path on changes, until
// stop is called, which closes changes: an entry made, removed, renamed, or written to. It says
// only that something changed, as the reader reads the whole directory
// again anyway. entries is how many entries the directory has: on macOS a
// directory with more than watchMax is not watched (see watchLimit).
func (Disk) Watch(path string, entries int) (changes <-chan struct{}, stop func(), err error) {
	if err := watchLimit(entries); err != nil {
		return nil, nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}
	if err := w.Add(path); err != nil {
		w.Close()
		return nil, nil, err
	}
	ch := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Closed once stopped, so that whoever waits on it ends too.
		defer close(ch)
		for {
			select {
			case _, ok := <-w.Events:
				if !ok {
					return
				}
			case _, ok := <-w.Errors:
				// An overflow or a lost watch: reading again is the answer
				// to both.
				if !ok {
					return
				}
			}
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()
	return ch, func() {
		w.Close()
		<-done
	}, nil
}

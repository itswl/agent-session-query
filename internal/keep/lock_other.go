//go:build !unix

package keep

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// lockSettings takes the settings lock where there is no flock to take: whoever
// creates the lock file exclusively holds it, and the rest spin until it goes.
// A holder that died leaves the file behind — flock on unix releases itself, a
// created file cannot — so a lock older than any update takes is taken over.
func lockSettings(state string) (func(), error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(state, settingsFile+".lock")
	deadline := time.Now().Add(30 * time.Second)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err == nil {
			return func() {
				// Close before removing: on Windows an open file cannot be
				// deleted, and a lock file that survives its holder deadlocks
				// every later waiter. The file existing is the lock, so while
				// it stands nobody new can take it — no window opens here.
				f.Close() //nolint:errcheck
				for range 50 {
					if err := os.Remove(path); err == nil || errors.Is(err, fs.ErrNotExist) {
						break
					}
					time.Sleep(time.Millisecond)
				}
			}, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if info, serr := os.Stat(path); serr == nil && time.Since(info.ModTime()) > 30*time.Second {
			os.Remove(path) //nolint:errcheck // a newcomer may have just taken it; the create decides
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New(path + ": timed out waiting for the settings lock")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

//go:build unix

package keep

import (
	"os"
	"path/filepath"
	"syscall"
)

// lockSettings takes an exclusive flock on the lock file beside the settings, and
// returns what lets it go. The lock is per open file description, so two goroutines of
// one process exclude each other as two processes do.
func lockSettings(state string) (func(), error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(state, settingsFile+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:errcheck // closing releases it either way
		f.Close()
	}, nil
}

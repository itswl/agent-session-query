//go:build windows

package keep

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

// lockfileExclusiveLock is the one flag LockFileEx is given here: a lock no other
// handle shares. Its other flag asks it to answer at once and not to wait, which is
// not what a waiter wants.
const lockfileExclusiveLock = 0x2

// lockSettings takes an exclusive lock on the lock file beside the settings, and
// returns what lets it go: LockFileEx on its first byte, which is what flock is on
// unix. The lock is the handle's, let go when it is closed or when the process that
// held it ends — so a holder that died leaves nothing to take over — and it is per
// handle, so two goroutines of one process exclude each other as two processes do.
//
// It was a file created exclusively and removed to let it go (lock_other.go). Removing
// a file and its name's being gone are two moments on Windows, and a create that fell
// between them was refused with "Access is denied": the update failed and its change
// was lost.
func lockSettings(state string) (func(), error) {
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(state, settingsFile+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	// The file is not opened for overlapped I/O, so the call waits for the lock as flock
	// does. The OVERLAPPED says only where the one byte locked is: the start of the file
	if r1, _, err := procLockFileEx.Call(uintptr(f.Fd()), lockfileExclusiveLock, 0, 1, 0,
		uintptr(unsafe.Pointer(new(syscall.Overlapped)))); r1 == 0 {
		f.Close() //nolint:errcheck
		return nil, err
	}
	return func() {
		// Closing the handle lets the lock go were this not to: it is taken as it was
		// given, one byte at the start
		procUnlockFileEx.Call(uintptr(f.Fd()), 0, 1, 0, uintptr(unsafe.Pointer(new(syscall.Overlapped)))) //nolint:errcheck
		f.Close()                                                                                         //nolint:errcheck
	}, nil
}

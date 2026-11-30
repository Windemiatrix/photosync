package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrLocked is the error of Lock when another process holds the lock of the
// state directory.
var ErrLocked = errors.New("state: another photosync is changing the state")

// Lock takes the lock of the state directory dir for one run that changes the
// state. A missing dir is created with mode 0700 and a missing file lock in it
// with mode 0600. A lock that another process holds fails at once with
// ErrLocked. The lock lasts until unlock, called once, or the end of the
// process; the caller keeps unlock until the end of the run, since once unlock
// is unreachable the garbage collector may close the file and drop the lock.
// The file named lock stays in dir after unlock.
func Lock(dir string) (unlock func() error, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: the path is in the state directory that the user configures
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	// flock rather than fcntl: the kernel drops it with the last descriptor, so
	// a killed run leaves no stale lock, and closing another descriptor of the
	// file does not drop it.
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, errors.Join(ErrLocked, f.Close())
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("state: %w", err), f.Close())
	}
	return f.Close, nil
}

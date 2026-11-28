package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func takeLock(t *testing.T, dir string) func() error {
	t.Helper()
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatalf("Lock() error: %v", err)
	}
	return unlock
}

func TestLock(t *testing.T) {
	t.Parallel()

	t.Run("taken", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		u1 := takeLock(t, dir)
		for i := 2; i <= 3; i++ {
			unlock, err := Lock(dir)
			if !errors.Is(err, ErrLocked) {
				t.Errorf("Lock() #%d error = %v, want ErrLocked", i, err)
			}
			if unlock != nil {
				t.Errorf("Lock() #%d returned unlock with an error", i)
			}
		}
		if err := u1(); err != nil {
			t.Errorf("unlock #1 error: %v", err)
		}
		u4 := takeLock(t, dir)
		if err := u4(); err != nil {
			t.Errorf("unlock #4 error: %v", err)
		}
	})

	t.Run("creates", func(t *testing.T) {
		t.Parallel()
		dir := filepath.Join(t.TempDir(), "a", "state")
		u := takeLock(t, dir)
		if got := mode(t, dir); got != 0o700 {
			t.Errorf("mode of dir = %o, want 700", got)
		}
		file := filepath.Join(dir, "lock")
		info, err := os.Lstat(file)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() != 0 {
			t.Errorf("lock = mode %v, size %d; want a regular file 600 of size 0", info.Mode(), info.Size())
		}
		if err := u(); err != nil {
			t.Errorf("unlock error: %v", err)
		}
		if _, err := os.Lstat(file); err != nil {
			t.Errorf("lock after unlock: %v", err)
		}
		if err := takeLock(t, dir)(); err != nil {
			t.Errorf("second unlock error: %v", err)
		}
	})

	t.Run("state under the lock", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		u := takeLock(t, dir)
		d := openState(t, dir)
		started := time.Date(2026, 11, 13, 10, 0, 5, 0, time.UTC)
		run := Run{
			ID:         "2026-11-13T100005Z",
			Command:    "sync",
			ConfigHash: strings.Repeat("a", 64),
			StartedAt:  started,
		}
		if err := d.StartRun(t.Context(), run); err != nil {
			t.Fatalf("StartRun() error: %v", err)
		}
		runs, err := d.Runs(t.Context())
		if err != nil {
			t.Fatalf("Runs() error: %v", err)
		}
		if len(runs) != 1 || runs[0].ID != run.ID {
			t.Errorf("Runs() = %v, want one run %s", runs, run.ID)
		}
		if err := u(); err != nil {
			t.Errorf("unlock error: %v", err)
		}
	})

	t.Run("errors", func(t *testing.T) {
		t.Parallel()
		if err := takeLock(t, t.TempDir())(); err != nil {
			t.Fatalf("unlock error: %v", err)
		}

		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		dirLock := t.TempDir()
		if err := os.Mkdir(filepath.Join(dirLock, "lock"), 0o700); err != nil {
			t.Fatal(err)
		}
		for name, dir := range map[string]string{"dir is a file": file, "lock is a directory": dirLock} {
			unlock, err := Lock(dir)
			if err == nil {
				t.Errorf("%s: Lock() error = nil", name)
				continue
			}
			if errors.Is(err, ErrLocked) {
				t.Errorf("%s: error is ErrLocked: %v", name, err)
			}
			if !strings.HasPrefix(err.Error(), "state: ") {
				t.Errorf("%s: error %q has no prefix \"state: \"", name, err)
			}
			if unlock != nil {
				t.Errorf("%s: unlock returned with an error", name)
			}
		}
	})
}

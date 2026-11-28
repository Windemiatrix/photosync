package state

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var pruneBefore = time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

func pruneMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("MkdirAll(%q) error: %v", path, err)
	}
}

func pruneWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error: %v", path, err)
	}
}

func pruneLink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatalf("Symlink(%q) error: %v", path, err)
	}
}

func pruneNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q) error: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func pruneNow(t *testing.T, dir string) {
	t.Helper()
	if err := PruneRuns(dir, pruneBefore); err != nil {
		t.Fatalf("PruneRuns() error: %v", err)
	}
}

func pruneKept(t *testing.T, path string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, []byte("keep")) {
		t.Errorf("ReadFile(%q) = %q, %v; want keep", path, got, err)
	}
}

func pruneFixture(t *testing.T) (dir, out string) {
	t.Helper()
	dir, out = t.TempDir(), t.TempDir()
	pruneWrite(t, filepath.Join(out, "keep"))
	pruneMkdir(t, filepath.Join(out, "2026-08-01T100000Z"))
	pruneWrite(t, filepath.Join(out, "2026-08-01T100000Z", "keep"))
	return dir, out
}

func pruneOutsideKept(t *testing.T, out string) {
	t.Helper()
	pruneKept(t, filepath.Join(out, "keep"))
	pruneKept(t, filepath.Join(out, "2026-08-01T100000Z", "keep"))
}

func TestPruneRuns(t *testing.T) {
	t.Parallel()

	t.Run("ages", func(t *testing.T) {
		t.Parallel()
		dir, _ := pruneFixture(t)
		runsDir := filepath.Join(dir, "runs")
		old := filepath.Join(runsDir, "2026-08-01T100000Z")
		pruneMkdir(t, filepath.Join(old, "nested"))
		pruneWrite(t, filepath.Join(old, "file"))
		pruneWrite(t, filepath.Join(old, "nested", "file"))
		for _, name := range []string{
			"2026-08-01T100000Z-1", "2026-08-01T100000Z-12", "2026-11-13T095959Z",
		} {
			pruneMkdir(t, filepath.Join(runsDir, name))
		}
		want := []string{"2026-11-13T100000Z", "2026-11-13T100001Z", "2027-01-01T000000Z"}
		for _, name := range want {
			pruneMkdir(t, filepath.Join(runsDir, name))
		}

		pruneNow(t, dir)

		if got := pruneNames(t, runsDir); !slices.Equal(got, want) {
			t.Errorf("runs/ = %q, want %q", got, want)
		}
	})

	t.Run("foreign names", func(t *testing.T) {
		t.Parallel()
		dir, _ := pruneFixture(t)
		runsDir := filepath.Join(dir, "runs")
		foreign := []string{
			"2026-08-01T100000Z-0", "2026-08-01T100000Z-01", "2026-08-01T100000Z-",
			"2026-08-01T100000Z-+1", "2026-08-01T100000Z--1", "2026-08-01T100000Z-1x",
			"2026-08-01T100000Zx", "2026-08-01T100000Z_1", "x2026-08-01T100000Z",
			"2026-08-01T100000", "2026-08-02t100000z", "2026-02-30T100000Z",
			"2026-8-01T100000Z0", "2026-08-01T10:00:00Z", "notes",
			"2026-08-01T100000Z-1 ", "2026-08-01T100000Z-1-1",
			"2026-08-01T100000Z-99999999999999999999",
		}
		for _, name := range foreign {
			pruneMkdir(t, filepath.Join(runsDir, name))
		}
		pruneMkdir(t, filepath.Join(runsDir, "2026-08-01T100000Z"))

		pruneNow(t, dir)

		want := slices.Clone(foreign)
		slices.Sort(want)
		if got := pruneNames(t, runsDir); !slices.Equal(got, want) {
			t.Errorf("runs/ = %q, want %q", got, want)
		}
	})

	t.Run("not a directory", func(t *testing.T) {
		t.Parallel()
		dir, out := pruneFixture(t)
		runsDir := filepath.Join(dir, "runs")
		pruneMkdir(t, filepath.Join(runsDir, "notes"))
		pruneWrite(t, filepath.Join(runsDir, "notes", "keep"))
		pruneWrite(t, filepath.Join(runsDir, "2026-08-01T100000Z"))
		pruneLink(t, filepath.Join(out, "2026-08-01T100000Z"), filepath.Join(runsDir, "2026-08-02T100000Z"))
		pruneLink(t, filepath.Join(out, "keep"), filepath.Join(runsDir, "2026-08-03T100000Z"))
		pruneLink(t, "notes", filepath.Join(runsDir, "2026-08-04T100000Z"))

		pruneNow(t, dir)

		wantLinks := map[string]bool{
			"2026-08-01T100000Z": false, "2026-08-02T100000Z": true,
			"2026-08-03T100000Z": true, "2026-08-04T100000Z": true,
		}
		for name, link := range wantLinks {
			fi, err := os.Lstat(filepath.Join(runsDir, name))
			if err != nil {
				t.Errorf("Lstat(%q) error: %v", name, err)
				continue
			}
			if got := fi.Mode()&os.ModeSymlink != 0; got != link {
				t.Errorf("%q is a link = %v, want %v", name, got, link)
			}
		}
		pruneOutsideKept(t, out)
		pruneKept(t, filepath.Join(runsDir, "notes", "keep"))
	})

	t.Run("link inside", func(t *testing.T) {
		t.Parallel()
		dir, out := pruneFixture(t)
		runsDir := filepath.Join(dir, "runs")
		old := filepath.Join(runsDir, "2026-08-01T100000Z")
		pruneMkdir(t, old)
		pruneLink(t, filepath.Join(out, "2026-08-01T100000Z"), filepath.Join(old, "in-dir"))
		pruneLink(t, filepath.Join(out, "keep"), filepath.Join(old, "in-file"))

		pruneNow(t, dir)

		if got := pruneNames(t, runsDir); len(got) != 0 {
			t.Errorf("runs/ = %q, want empty", got)
		}
		pruneOutsideKept(t, out)
	})

	t.Run("outside runs", func(t *testing.T) {
		t.Parallel()
		dir, _ := pruneFixture(t)
		beside := filepath.Join(dir, "2026-08-01T100000Z")
		pruneMkdir(t, beside)
		pruneMkdir(t, filepath.Join(dir, "runs", "2026-08-01T100000Z"))

		pruneNow(t, dir)

		if _, err := os.Stat(beside); err != nil {
			t.Errorf("Stat(%q) error: %v", beside, err)
		}
		if got := pruneNames(t, filepath.Join(dir, "runs")); len(got) != 0 {
			t.Errorf("runs/ = %q, want empty", got)
		}
	})

	t.Run("runs is a link", func(t *testing.T) {
		t.Parallel()
		dir, out := pruneFixture(t)
		moved := filepath.Join(out, "runs")
		pruneMkdir(t, filepath.Join(moved, "2026-08-01T100000Z"))
		pruneMkdir(t, filepath.Join(moved, "2026-11-13T100001Z"))
		pruneLink(t, moved, filepath.Join(dir, "runs"))

		pruneNow(t, dir)

		want := []string{"2026-11-13T100001Z"}
		if got := pruneNames(t, moved); !slices.Equal(got, want) {
			t.Errorf("out/runs = %q, want %q", got, want)
		}
		fi, err := os.Lstat(filepath.Join(dir, "runs"))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("runs is a link = %v, %v; want a link", fi, err)
		}
	})

	t.Run("no runs", func(t *testing.T) {
		t.Parallel()
		dir, _ := pruneFixture(t)

		pruneNow(t, dir)

		if got := pruneNames(t, dir); len(got) != 0 {
			t.Errorf("state dir = %q, want empty", got)
		}
	})

	t.Run("runs is a file", func(t *testing.T) {
		t.Parallel()
		dir, _ := pruneFixture(t)
		runsPath := filepath.Join(dir, "runs")
		pruneMkdir(t, runsPath)
		pruneNow(t, dir)
		if err := os.Remove(runsPath); err != nil {
			t.Fatalf("Remove() error: %v", err)
		}
		pruneWrite(t, runsPath)

		err := PruneRuns(dir, pruneBefore)

		if err == nil || !strings.HasPrefix(err.Error(), "state:") {
			t.Errorf("PruneRuns() error = %v, want a state: error", err)
		}
		pruneKept(t, runsPath)
	})

	t.Run("a failed removal", func(t *testing.T) {
		t.Parallel()
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory modes")
		}
		dir, _ := pruneFixture(t)
		runsDir := filepath.Join(dir, "runs")
		pruneMkdir(t, filepath.Join(runsDir, "2026-08-01T100000Z"))
		pruneNow(t, dir)
		if got := pruneNames(t, runsDir); len(got) != 0 {
			t.Fatalf("runs/ = %q, want empty", got)
		}
		sub := filepath.Join(runsDir, "2026-08-02T100000Z", "sub")
		pruneMkdir(t, sub)
		pruneWrite(t, filepath.Join(sub, "keep"))
		if err := os.Chmod(sub, 0o500); err != nil { //nolint:gosec // G302: a directory without the write bit makes the removal fail
			t.Fatalf("Chmod() error: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(sub, 0o700) }) //nolint:gosec // G302: TempDir cleanup needs the write bit back
		later := filepath.Join(runsDir, "2026-08-03T100000Z", "keep")
		pruneMkdir(t, filepath.Dir(later))
		pruneWrite(t, later)

		err := PruneRuns(dir, pruneBefore)

		if err == nil || !strings.HasPrefix(err.Error(), "state:") {
			t.Errorf("PruneRuns() error = %v, want a state: error", err)
		}
		pruneKept(t, filepath.Join(sub, "keep"))
		pruneKept(t, later)
	})
}

package state

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	v1  = "CREATE TABLE t (x INTEGER) STRICT; INSERT INTO t VALUES (1);"
	v2  = "CREATE TABLE u (y INTEGER) STRICT;"
	v3  = "CREATE TABLE w (z INTEGER) STRICT;"
	bad = "CREATE TABLE b (y INTEGER) STRICT; INSERT INTO nosuch VALUES (1);"
)

func TestMigrationNames(t *testing.T) {
	t.Parallel()
	scripts, err := embedded()
	if err != nil {
		t.Fatalf("embedded() error: %v", err)
	}
	if len(scripts) == 0 {
		t.Fatal("embedded() gave no migrations")
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range entries {
		if prefix := fmt.Sprintf("%04d_", i+1); !strings.HasPrefix(e.Name(), prefix) || filepath.Ext(e.Name()) != ".sql" {
			t.Errorf("migration %d is %q, want %s*.sql", i+1, e.Name(), prefix)
		}
	}
}

func hasTable(t *testing.T, d *DB, name string) bool {
	t.Helper()
	return queryInt(t, d, "SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?", name) == 1
}

func checkVersion(t *testing.T, d *DB, want string) {
	t.Helper()
	if got := pragma(t, d, "user_version"); got != want {
		t.Errorf("user_version = %q, want %q", got, want)
	}
}

func checkRowOfT(t *testing.T, d *DB) {
	t.Helper()
	if got := queryInt(t, d, "SELECT count(*) FROM t WHERE x = 1"); got != 1 {
		t.Errorf("table t has %d rows of 1, want 1", got)
	}
}

func failOpen(t *testing.T, dir string, n int, scripts ...string) {
	t.Helper()
	d, err := open(t.Context(), dir, scripts)
	if err == nil {
		closeDB(t, d)
		t.Fatalf("open() error = nil, want migration %d to fail", n)
	}
	if want := fmt.Sprintf("migration %d", n); !strings.Contains(err.Error(), want) {
		t.Errorf("open() error = %v, want it to name %s", err, want)
	}
}

func TestMigrate(t *testing.T) {
	t.Parallel()
	t.Run("new database", func(t *testing.T) {
		t.Parallel()
		d := openWith(t, t.TempDir(), v1, v2)
		checkVersion(t, d, "2")
		checkRowOfT(t, d)
		if !hasTable(t, d, "u") {
			t.Error("table u is missing")
		}
	})
	t.Run("one new script", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		d := openWith(t, dir, v1, v2)
		checkVersion(t, d, "2")
		checkRowOfT(t, d)
	})
	t.Run("failed script", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		failOpen(t, dir, 2, v1, bad)
		d := openWith(t, dir, v1)
		checkVersion(t, d, "1")
		if hasTable(t, d, "b") {
			t.Error("table b of the failed script is there")
		}
	})
	t.Run("scripts before the failed one", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		failOpen(t, dir, 3, v1, v2, bad)
		// Read without migrating: open would apply v2 again and hide that the
		// failure of bad rolled it back.
		d := &DB{db: raw(t, filepath.Join(dir, "state.db"), "")}
		checkVersion(t, d, "2")
		if !hasTable(t, d, "u") {
			t.Error("table u of the script before the failed one is missing")
		}
		if hasTable(t, d, "b") {
			t.Error("table b of the failed script is there")
		}
	})
	t.Run("scripts after the failed one", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		failOpen(t, dir, 2, v1, bad, v3)
		d := openWith(t, dir, v1)
		checkVersion(t, d, "1")
		if hasTable(t, d, "w") {
			t.Error("table w of the script after the failed one is there")
		}
	})
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func backups(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "state.db.bak-") {
			names = append(names, e.Name())
		}
	}
	return names
}

func checkBackup(t *testing.T, dir, version string) *DB {
	t.Helper()
	path := filepath.Join(dir, "state.db.bak-"+version)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Fatalf("%s is %v, want a regular file with mode 0600", path, info.Mode())
	}
	d := &DB{db: raw(t, path, "")}
	checkVersion(t, d, version)
	return d
}

func TestBackup(t *testing.T) {
	t.Parallel()
	t.Run("copy before migration", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		closeDB(t, openWith(t, dir, v1, v2))
		d := checkBackup(t, dir, "1")
		checkRowOfT(t, d)
		if hasTable(t, d, "u") {
			t.Error("the copy has table u of the migration")
		}
	})
	t.Run("no migration", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1, v2))
		closeDB(t, openWith(t, dir, v1, v2))
		if got := backups(t, dir); len(got) != 0 {
			t.Errorf("copies = %v, want none", got)
		}
	})
	t.Run("one copy per open", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		closeDB(t, openWith(t, dir, v1, v2, v3))
		if got, want := backups(t, dir), []string{"state.db.bak-1"}; !slices.Equal(got, want) {
			t.Errorf("copies = %v, want %v", got, want)
		}
	})
	t.Run("copy after a failed migration", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		failOpen(t, dir, 2, v1, bad)
		if got, want := backups(t, dir), []string{"state.db.bak-1"}; !slices.Equal(got, want) {
			t.Errorf("copies after the failed migration = %v, want %v", got, want)
		}
		closeDB(t, openWith(t, dir, v1, v2))
		checkBackup(t, dir, "1")
	})
	t.Run("copy in place of a symbolic link", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		target := filepath.Join(t.TempDir(), "file")
		content := []byte("not a copy\n")
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
		closeDB(t, openWith(t, dir, v1))
		if err := os.Symlink(target, filepath.Join(dir, "state.db.bak-1")); err != nil {
			t.Fatal(err)
		}
		closeDB(t, openWith(t, dir, v1, v2))
		if !bytes.Equal(readFile(t, target), content) {
			t.Error("Open() changed the file that the link points to")
		}
		checkBackup(t, dir, "1")
	})
	t.Run("failed copy", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		closeDB(t, openWith(t, dir, v1))
		blocker := filepath.Join(dir, "state.db.bak-1")
		if err := os.Mkdir(blocker, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(blocker, "x"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		d, err := open(t.Context(), dir, []string{v1, v2})
		if err == nil {
			closeDB(t, d)
			t.Fatal("open() error = nil, want one when the copy fails")
		}
		if !strings.HasPrefix(err.Error(), "state:") {
			t.Errorf("open() error = %v, want the prefix state:", err)
		}
		d = openWith(t, dir, v1)
		checkVersion(t, d, "1")
		if hasTable(t, d, "u") {
			t.Error("migration 2 ran after the copy failed")
		}
	})
}

func TestOpenNewer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	closeDB(t, openWith(t, dir, v1, v2))
	before := readFile(t, path)
	d, err := open(t.Context(), dir, []string{v1})
	if err == nil {
		closeDB(t, d)
	}
	if !errors.Is(err, ErrNewerSchema) || !strings.Contains(fmt.Sprint(err), "version 2, known 1") {
		t.Errorf("open() error = %v, want %v with version 2, known 1", err, ErrNewerSchema)
	}
	if !bytes.Equal(readFile(t, path), before) {
		t.Error("open() changed the bytes of state.db")
	}
	if got := backups(t, dir); len(got) != 0 {
		t.Errorf("copies = %v, want none", got)
	}
	checkRowOfT(t, openWith(t, dir, v1, v2))
}

func writeForeign(t *testing.T, path, script string) {
	t.Helper()
	db := raw(t, path, "")
	if _, err := db.ExecContext(t.Context(), script); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenForeign(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	for _, tc := range []struct {
		name     string
		prepare  func(t *testing.T, path string)
		notState bool
	}{
		{
			name: "tables at version 0",
			prepare: func(t *testing.T, path string) {
				t.Helper()
				writeForeign(t, path, "CREATE TABLE x (a); INSERT INTO x VALUES ('"+marker+"');")
			},
			notState: true,
		},
		{
			name: "version of another program",
			prepare: func(t *testing.T, path string) {
				t.Helper()
				writeForeign(t, path, "CREATE TABLE x (a); INSERT INTO x VALUES ('"+marker+"'); PRAGMA user_version = 1;")
			},
			notState: true,
		},
		{
			name: "not SQLite",
			prepare: func(t *testing.T, path string) {
				t.Helper()
				if err := os.WriteFile(path, []byte("not a database, "+marker+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "state.db")
			tc.prepare(t, path)
			before := readFile(t, path)
			d, err := Open(t.Context(), dir)
			if err == nil {
				closeDB(t, d)
				t.Fatal("Open() error = nil, want an error")
			}
			if errors.Is(err, ErrNotState) != tc.notState || errors.Is(err, ErrNewerSchema) {
				t.Errorf("Open() error = %v, want ErrNotState %v and not ErrNewerSchema", err, tc.notState)
			}
			if strings.Contains(err.Error(), marker) {
				t.Errorf("Open() error = %v, want it without the content of the file", err)
			}
			if !bytes.Equal(readFile(t, path), before) {
				t.Error("Open() changed the bytes of state.db")
			}
			if _, err := os.Lstat(path + "-wal"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("state.db-wal: %v, want it missing", err)
			}
			if got := backups(t, dir); len(got) != 0 {
				t.Errorf("copies = %v, want none", got)
			}
		})
	}
	t.Run("own database", func(t *testing.T) {
		t.Parallel()
		if got := pragma(t, openState(t, t.TempDir()), "application_id"); got != "1349014393" {
			t.Errorf("PRAGMA application_id = %q, want 1349014393", got)
		}
	})
}

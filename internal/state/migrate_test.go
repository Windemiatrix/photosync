package state

import (
	"fmt"
	"path/filepath"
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

package state

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func openState(t *testing.T, dir string) *DB {
	t.Helper()
	d, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	t.Cleanup(func() { closeDB(t, d) })
	return d
}

func openWith(t *testing.T, dir string, scripts ...string) *DB {
	t.Helper()
	d, err := open(t.Context(), dir, scripts)
	if err != nil {
		t.Fatalf("open() error: %v", err)
	}
	t.Cleanup(func() { closeDB(t, d) })
	return d
}

// The cleanup of openState and openWith closes a DB again after a test has
// closed it; sql.DB.Close allows that.
func closeDB(t *testing.T, d *DB) {
	t.Helper()
	if err := d.Close(); err != nil {
		t.Errorf("Close() error: %v", err)
	}
}

func pragma(t *testing.T, d *DB, name string) string {
	t.Helper()
	var s string
	if err := d.db.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&s); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}
	return s
}

func queryInt(t *testing.T, d *DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.db.QueryRowContext(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func mode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func raw(t *testing.T, path, query string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func setMeta(t *testing.T, d *DB, key, value string) {
	t.Helper()
	err := d.Update(t.Context(), func(tx *Tx) error {
		return tx.SetMeta(t.Context(), key, value)
	})
	if err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func meta(t *testing.T, d *DB, key string) (string, bool) {
	t.Helper()
	value, ok, err := d.Meta(t.Context(), key)
	if err != nil {
		t.Fatalf("Meta(%q) error: %v", key, err)
	}
	return value, ok
}

func TestOpenNew(t *testing.T) {
	t.Parallel()
	parent := filepath.Join(t.TempDir(), "a")
	dir := filepath.Join(parent, "state")
	path := filepath.Join(dir, "state.db")
	d := openState(t, dir)
	for _, p := range []string{parent, dir} {
		if got := mode(t, p); got != 0o700 {
			t.Errorf("mode of %s = %v, want 0700", p, got)
		}
	}
	setMeta(t, d, "k", "v")
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if got := mode(t, p); got != 0o600 {
			t.Errorf("mode of %s = %v, want 0600", p, got)
		}
	}
	for name, want := range map[string]string{
		"journal_mode": "wal",
		"foreign_keys": "1",
		"busy_timeout": "5000",
		"user_version": "1",
	} {
		if got := pragma(t, d, name); got != want {
			t.Errorf("PRAGMA %s = %q, want %q", name, got, want)
		}
	}
	if got := d.db.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("MaxOpenConnections = %d, want 1", got)
	}
	id, ok := meta(t, d, "state_id")
	if !ok || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id) {
		t.Errorf("Meta(state_id) = %q, %v; want 32 lowercase hex digits", id, ok)
	}
}

func TestOpenOddPath(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "a #?%b")
	d := openState(t, dir)
	setMeta(t, d, "k", "v")
	// A URI cut at "#" or "?" would leave the state.db made by create empty and
	// put the database into another file.
	info, err := os.Stat(filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("state.db is empty after a write")
	}
	var names []string
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		names = append(names, f.Name())
	}
	if want := []string{"state.db", "state.db-shm", "state.db-wal"}; !slices.Equal(names, want) {
		t.Errorf("entries of the state directory = %v, want %v", names, want)
	}
	closeDB(t, d)
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "a #?%b" {
		t.Errorf("entries of the parent = %v, want only the state directory", entries)
	}
}

func TestOpenStateID(t *testing.T) {
	t.Parallel()
	a, _ := meta(t, openState(t, t.TempDir()), "state_id")
	b, _ := meta(t, openState(t, t.TempDir()), "state_id")
	if a == b {
		t.Errorf("state_id = %q in both databases, want different", a)
	}
}

func TestOpenAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	d := openState(t, dir)
	first, _ := meta(t, d, "state_id")
	closeDB(t, d)
	d = openState(t, dir)
	if got, _ := meta(t, d, "state_id"); got != first {
		t.Errorf("state_id = %q after reopening, want %q", got, first)
	}
	if got := pragma(t, d, "user_version"); got != "1" {
		t.Errorf("user_version = %q, want 1", got)
	}
}

// The modes are set by Chmod: a umask of 077 would narrow them as arguments of
// Mkdir and WriteFile to the modes that Open creates.
func TestOpenKeepsModes(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(dir, "state.db")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // G302: the test needs a mode wider than the one Open creates
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // G302: the test needs a mode wider than the one Open creates
		t.Fatal(err)
	}
	openState(t, dir)
	if got := mode(t, dir); got != 0o755 {
		t.Errorf("mode of the directory = %v, want 0755", got)
	}
	if got := mode(t, path); got != 0o644 {
		t.Errorf("mode of state.db = %v, want 0644", got)
	}
}

func TestForeignKeys(t *testing.T) {
	t.Parallel()
	d := openWith(t, t.TempDir(), "CREATE TABLE p (id INTEGER PRIMARY KEY) STRICT; CREATE TABLE c (p INTEGER REFERENCES p) STRICT;")
	err := d.Update(t.Context(), func(tx *Tx) error {
		_, err := tx.tx.ExecContext(t.Context(), "INSERT INTO c (p) VALUES (7)")
		return err
	})
	if err == nil {
		t.Error("Update() inserted a row that references no row, want an error")
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	d := openState(t, dir)

	errBoom := errors.New("boom")
	err := d.Update(ctx, func(tx *Tx) error {
		if err := tx.SetMeta(ctx, "k", "v"); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Errorf("Update() error = %v, want %v", err, errBoom)
	}
	// A transaction left open by Update holds the only connection, so Meta
	// would wait for it until go test kills the run.
	timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if value, ok, err := d.Meta(timeout, "k"); ok || err != nil {
		t.Fatalf("Meta(k) = %q, %v, %v after a failed Update; want \"\", false, nil", value, ok, err)
	}

	setMeta(t, d, "k", "v")
	if value, ok := meta(t, d, "k"); !ok || value != "v" {
		t.Errorf("Meta(k) = %q, %v; want \"v\", true", value, ok)
	}

	err = d.Update(ctx, func(*Tx) error {
		c, err := raw(t, filepath.Join(dir, "state.db"), "_pragma=busy_timeout(0)").Conn(ctx)
		if err != nil {
			return err
		}
		if _, err := c.ExecContext(ctx, "BEGIN IMMEDIATE"); err == nil {
			t.Error("another connection took the write lock inside Update, want it held from the start")
			if _, err := c.ExecContext(ctx, "ROLLBACK"); err != nil {
				t.Error(err)
			}
		}
		return c.Close()
	})
	if err != nil {
		t.Errorf("Update() error: %v", err)
	}
}

func TestMeta(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	value, ok, err := d.Meta(t.Context(), "k")
	if value != "" || ok || err != nil {
		t.Errorf("Meta(k) = %q, %v, %v; want \"\", false, nil", value, ok, err)
	}
	setMeta(t, d, "k", "v")
	setMeta(t, d, "k", "w")
	if value, ok := meta(t, d, "k"); !ok || value != "w" {
		t.Errorf("Meta(k) = %q, %v; want \"w\", true", value, ok)
	}
	setMeta(t, d, "e", "")
	value, ok, err = d.Meta(t.Context(), "e")
	if value != "" || !ok || err != nil {
		t.Errorf("Meta(e) = %q, %v, %v; want \"\", true, nil", value, ok, err)
	}
	odd := `it's "q" ñ`
	setMeta(t, d, odd, odd)
	if value, ok := meta(t, d, odd); !ok || value != odd {
		t.Errorf("Meta(%q) = %q, %v; want %q, true", odd, value, ok, odd)
	}
}

func TestClosed(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	closeDB(t, d)
	if _, _, err := d.Meta(t.Context(), "state_id"); err == nil {
		t.Error("Meta() after Close error = nil, want an error")
	}
	if err := d.Update(t.Context(), func(*Tx) error { return nil }); err == nil {
		t.Error("Update() after Close error = nil, want an error")
	}
}

func TestOpenErrors(t *testing.T) {
	t.Parallel()
	notSQLite := []byte(strings.Repeat("not a database\n", 100))
	for _, tc := range []struct {
		name    string
		prepare func(t *testing.T, tmp string) (dir string)
		keep    []byte
	}{
		{
			name: "dir under a file",
			prepare: func(t *testing.T, tmp string) string {
				t.Helper()
				file := filepath.Join(tmp, "file")
				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(file, "state")
			},
		},
		{
			name: "state.db is a directory",
			prepare: func(t *testing.T, tmp string) string {
				t.Helper()
				if err := os.Mkdir(filepath.Join(tmp, "state.db"), 0o700); err != nil {
					t.Fatal(err)
				}
				return tmp
			},
		},
		{
			name: "state.db is not SQLite",
			prepare: func(t *testing.T, tmp string) string {
				t.Helper()
				if err := os.WriteFile(filepath.Join(tmp, "state.db"), notSQLite, 0o600); err != nil {
					t.Fatal(err)
				}
				return tmp
			},
			keep: notSQLite,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := tc.prepare(t, t.TempDir())
			d, err := Open(t.Context(), dir)
			if err == nil {
				closeDB(t, d)
				t.Fatal("Open() error = nil, want an error")
			}
			if !strings.HasPrefix(err.Error(), "state:") {
				t.Errorf("Open() error = %v, want the prefix \"state:\"", err)
			}
			if tc.keep == nil {
				return
			}
			got, err := os.ReadFile(filepath.Join(dir, "state.db"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, tc.keep) {
				t.Error("Open() changed the bytes of state.db")
			}
		})
	}
}

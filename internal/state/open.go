package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// DB is an open state database. It has one connection, so a call on the DB
// from inside the function of Update waits forever.
type DB struct {
	db *sql.DB
}

// Tx is the transaction of one Update.
type Tx struct {
	tx *sql.Tx
}

// Open opens the database state.db in dir and migrates it to the schema of
// this photosync. A missing dir is created with mode 0700 and a missing
// state.db with mode 0600; an existing directory or file keeps its mode. A new
// database gets a random state_id in its meta. Before it migrates an existing
// database, Open copies it to state.db.bak-<version> with mode 0600, in place
// of an earlier copy of that version. A database of another program fails
// with ErrNotState and a database of a newer photosync with ErrNewerSchema;
// Open changes neither.
func Open(ctx context.Context, dir string) (*DB, error) {
	scripts, err := embedded()
	if err != nil {
		return nil, err
	}
	return open(ctx, dir, scripts)
}

func open(ctx context.Context, dir string, scripts []string) (*DB, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	path := filepath.Join(dir, "state.db")
	// SQLite would create the file 0644, and its -wal and -shm take the mode of
	// the file.
	if err := create(path, 0); err != nil {
		return nil, err
	}
	// A URI built by net/url, so that a "#", "?" or "%" in the path cannot end
	// it or add parameters. Another photosync, such as plan recording its run
	// while sync writes, holds the lock for milliseconds; a transaction that
	// takes the lock at its start waits for it instead of failing midway.
	query := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: query}).String())
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	db.SetMaxOpenConns(1)
	d := &DB{db: db}
	if err := d.migrate(ctx, path, scripts); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return d, nil
}

func create(path string, flag int) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|flag, 0o600) //nolint:gosec // G304: the path is in the state directory that the user configures
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return nil
}

// Close closes the database.
func (d *DB) Close() error {
	if err := d.db.Close(); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return nil
}

// Update runs fn in one transaction and commits what fn wrote when fn returns
// nil. An error of fn rolls back everything that fn wrote and is returned as
// is, joined with an error of the rollback.
func (d *DB) Update(ctx context.Context, fn func(*Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if err := fn(&Tx{tx: tx}); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return nil
}

// Meta is the value of key in the meta of the database; ok is false when the
// key is missing.
func (d *DB) Meta(ctx context.Context, key string) (value string, ok bool, err error) {
	err = d.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&value)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("state: meta: %w", err)
	}
	return value, true, nil
}

// SetMeta sets the value of key in the meta of the database, in place of an
// earlier value.
func (t *Tx) SetMeta(ctx context.Context, key, value string) error {
	if _, err := t.tx.ExecContext(ctx, "INSERT OR REPLACE INTO meta (key, value) VALUES (?, ?)", key, value); err != nil {
		return fmt.Errorf("state: meta: %w", err)
	}
	return nil
}

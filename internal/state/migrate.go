package state

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
)

//go:embed migrations/*.sql
var migrations embed.FS

// "PhSy" in ASCII: a state database tells itself from a database of another
// program that the state directory may hold.
const applicationID = 0x50685379

// ErrNewerSchema is the error of Open for a database that a newer photosync
// has migrated beyond the schema that this one knows.
var ErrNewerSchema = errors.New("state: the database is newer than this photosync")

// ErrNotState is the error of Open for a database that is not a photosync
// state.
var ErrNotState = errors.New("state: the database is not a photosync state")

func embedded() ([]string, error) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	scripts := make([]string, len(entries))
	for i, e := range entries {
		b, err := migrations.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, fmt.Errorf("state: %w", err)
		}
		scripts[i] = string(b)
	}
	return scripts, nil
}

// scripts[i] takes the schema from version i to i+1; the version is PRAGMA
// user_version.
func (d *DB) migrate(ctx context.Context, path string, scripts []string) error {
	var version, app, tables int
	err := d.db.QueryRowContext(ctx, `SELECT (SELECT user_version FROM pragma_user_version),
		(SELECT application_id FROM pragma_application_id), (SELECT count(*) FROM sqlite_schema)`).Scan(&version, &app, &tables)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	switch {
	case (version > 0 || tables > 0) && app != applicationID:
		return ErrNotState
	case version > len(scripts):
		return fmt.Errorf("%w: version %d, known %d", ErrNewerSchema, version, len(scripts))
	}
	// The mode is written into the file: set once rather than per connection,
	// and only after the checks, so that a foreign or newer database stays
	// unchanged.
	if _, err := d.db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if version > 0 && version < len(scripts) {
		if err := d.backup(ctx, fmt.Sprintf("%s.bak-%d", path, version)); err != nil {
			return err
		}
	}
	for v := version + 1; v <= len(scripts); v++ {
		err := d.Update(ctx, func(tx *Tx) error {
			if _, err := tx.tx.ExecContext(ctx, scripts[v-1]); err != nil {
				return err
			}
			_, err := tx.tx.ExecContext(ctx, fmt.Sprintf("PRAGMA application_id = %d; PRAGMA user_version = %d", applicationID, v))
			return err
		})
		if err != nil {
			return fmt.Errorf("state: migration %d: %w", v, err)
		}
	}
	return nil
}

// A copy before a migration lets the user go back to the photosync that wrote
// the database. VACUUM INTO takes the rows of the -wal too, writes only into an
// empty file and would create it 0644. A copy of the same version is left only
// by a migration that failed, and the database has not changed since. The old
// copy is removed rather than truncated: O_TRUNC would follow a symbolic link
// in its place and cut the file it points to.
func (d *DB) backup(ctx context.Context, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("state: %w", err)
	}
	if err := create(path, os.O_EXCL); err != nil {
		return err
	}
	if _, err := d.db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("state: copy before migration: %w", err)
	}
	return nil
}

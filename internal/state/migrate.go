package state

import (
	"context"
	"embed"
	"fmt"
	"strconv"
)

//go:embed migrations/*.sql
var migrations embed.FS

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
func (d *DB) migrate(ctx context.Context, scripts []string) error {
	var version int
	if err := d.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	// The mode is kept by the file, so it is set once here rather than on each
	// connection.
	if _, err := d.db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	for v := version + 1; v <= len(scripts); v++ {
		err := d.Update(ctx, func(tx *Tx) error {
			if _, err := tx.tx.ExecContext(ctx, scripts[v-1]); err != nil {
				return err
			}
			_, err := tx.tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(v))
			return err
		})
		if err != nil {
			return fmt.Errorf("state: migration %d: %w", v, err)
		}
	}
	return nil
}

package state

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// Run is a run of a command of photosync as the state records it. A zero
// FinishedAt is a run that has not finished: it goes on or ended without
// FinishRun.
type Run struct {
	ID          string
	Command     string
	ConfigHash  string
	StartedAt   time.Time
	FinishedAt  time.Time
	ExitCode    int
	PlanDigest  string
	SummaryJSON string
}

// StartRun adds r to the runs of the state with every field as it is. It
// needs no lock of the state directory. A taken ID fails with
// domain.ErrExists and changes nothing; a time outside the years 1 to 9999 is
// an error.
func (d *DB) StartRun(ctx context.Context, r Run) error {
	started, err := stamp(r.StartedAt)
	if err != nil {
		return err
	}
	finished, err := stamp(r.FinishedAt)
	if err != nil {
		return err
	}
	res, err := d.db.ExecContext(ctx, `INSERT INTO runs (run_id, command, config_hash, started_at, finished_at,
		exit_code, plan_digest, summary_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (run_id) DO NOTHING`,
		r.ID, r.Command, r.ConfigHash, started, finished, r.ExitCode, r.PlanDigest, r.SummaryJSON)
	if err != nil {
		return fmt.Errorf("state: runs: %w", err)
	}
	return changed(res, domain.ErrExists)
}

// FinishRun writes FinishedAt, ExitCode, PlanDigest and SummaryJSON of r into
// the run of the state with the ID of r, in place of what was there; the other
// fields of r are not read. An ID that names no run fails with
// domain.ErrNotFound; a time outside the years 1 to 9999 is an error.
func (d *DB) FinishRun(ctx context.Context, r Run) error {
	finished, err := stamp(r.FinishedAt)
	if err != nil {
		return err
	}
	res, err := d.db.ExecContext(ctx, `UPDATE runs SET finished_at = ?, exit_code = ?, plan_digest = ?,
		summary_json = ? WHERE run_id = ?`, finished, r.ExitCode, r.PlanDigest, r.SummaryJSON, r.ID)
	if err != nil {
		return fmt.Errorf("state: runs: %w", err)
	}
	return changed(res, domain.ErrNotFound)
}

func changed(res sql.Result, none error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("state: runs: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("state: runs: %w", none)
	}
	return nil
}

// Runs returns the runs of the state in the order in which StartRun added
// them, with times in UTC; nil when there is none.
func (d *DB) Runs(ctx context.Context) ([]Run, error) {
	var runs []Run
	err := d.Update(ctx, func(t *Tx) error {
		var err error
		// Neither the RFC 3339 text, which drops the trailing zeros of a
		// fraction, nor a run ID, whose suffix -10 sorts before -2, sorts by
		// time; no row is ever deleted.
		runs, err = list(ctx, t, `SELECT run_id, command, config_hash, started_at, finished_at, exit_code,
			plan_digest, summary_json FROM runs ORDER BY rowid`, func(r *Run) []any {
			return []any{&r.ID, &r.Command, &r.ConfigHash, moment{&r.StartedAt}, moment{&r.FinishedAt},
				&r.ExitCode, &r.PlanDigest, &r.SummaryJSON}
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return runs, nil
}

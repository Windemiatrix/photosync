package state

import (
	"context"
	"fmt"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// PutConflicts writes conflicts, each in place of the conflict of the state
// for its AssetID and Remote, if any; a resolved one leaves the state, and of
// two conflicts of the call for one asset in one remote the later wins. An
// AssetID that names no asset is an error.
func (t *Tx) PutConflicts(ctx context.Context, conflicts []domain.Conflict) error {
	for _, c := range conflicts {
		if _, err := t.tx.ExecContext(ctx, "DELETE FROM conflicts WHERE asset_id = ? AND remote = ?", c.AssetID, c.Remote); err != nil {
			return fmt.Errorf("state: conflicts: %w", err)
		}
		if c.Status == domain.ConflictStatusResolved {
			continue
		}
		_, err := t.tx.ExecContext(ctx, "INSERT INTO conflicts (asset_id, remote, status, resolution) VALUES (?, ?, ?, ?)",
			c.AssetID, c.Remote, c.Status, c.Resolution)
		if err != nil {
			return fmt.Errorf("state: conflicts: %w", err)
		}
	}
	return nil
}

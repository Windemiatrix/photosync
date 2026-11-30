package state

import (
	"context"
	"fmt"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// PutSnapshot writes delta before the operations of a run: its albums as
// PutAlbums writes them, then each of its assets that the state holds in
// place of the row with its ID, with the resources and memberships of delta,
// then its History in place of the whole history of the state. An asset that
// the state lacks is not added: a new asset enters the state with its first
// link. An AlbumID or an AssetID that names no row and a time outside the
// years 1 to 9999 are errors.
func (t *Tx) PutSnapshot(ctx context.Context, delta domain.SnapshotDelta) error {
	if err := t.PutAlbums(ctx, delta.Albums); err != nil {
		return err
	}
	for _, a := range delta.Assets {
		taken, err := stamp(a.Taken)
		if err != nil {
			return err
		}
		r, err := t.tx.ExecContext(ctx, `UPDATE assets SET cloud_asset_guid = ?, uuid = ?, library = ?, target_library = ?,
			original_name = ?, taken = ?, tz_offset = ?, subsec = ?, date_source = ?, width = ?, height = ?, is_video = ?,
			hidden = ?, burst_unselected = ?, in_trash = ?, missing = ?, in_cloud = ?, has_caption_or_keywords = ?
			WHERE asset_id = ?`,
			a.Key.CloudAssetGUID, a.Key.UUID, a.Library, a.TargetLibrary, a.OriginalName, taken, a.TZOffset, a.SubSec,
			a.DateSource, a.Width, a.Height, a.IsVideo, a.Hidden, a.BurstUnselected, a.InTrash, a.Missing, a.InCloud,
			a.HasCaptionOrKeywords, a.ID)
		if err != nil {
			return fmt.Errorf("state: assets: %w", err)
		}
		n, err := r.RowsAffected()
		if err != nil {
			return fmt.Errorf("state: assets: %w", err)
		}
		if n == 0 {
			continue
		}
		for _, q := range []string{"DELETE FROM asset_resources WHERE asset_id = ?", "DELETE FROM asset_albums WHERE asset_id = ?"} {
			if _, err := t.tx.ExecContext(ctx, q, a.ID); err != nil {
				return fmt.Errorf("state: assets: %w", err)
			}
		}
		if err := t.addParts(ctx, a); err != nil {
			return err
		}
	}
	if _, err := t.tx.ExecContext(ctx, "DELETE FROM asset_history"); err != nil {
		return fmt.Errorf("state: history: %w", err)
	}
	for _, h := range delta.History {
		_, err := t.tx.ExecContext(ctx, "INSERT INTO asset_history (asset_id, cloud_asset_guid, uuid, deleted) VALUES (?, ?, ?, ?)",
			h.AssetID, h.Key.CloudAssetGUID, h.Key.UUID, h.Deleted)
		if err != nil {
			return fmt.Errorf("state: history: %w", err)
		}
	}
	return nil
}

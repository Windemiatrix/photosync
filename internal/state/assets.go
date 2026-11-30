package state

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

var errTime = errors.New("state: a time outside the years 1 to 9999")

func (t *Tx) addAsset(ctx context.Context, a domain.Asset) error {
	taken, err := stamp(a.Taken)
	if err != nil {
		return err
	}
	// The snapshot, not a link, writes an asset that the state holds.
	r, err := t.tx.ExecContext(ctx, `INSERT INTO assets (asset_id, cloud_asset_guid, uuid, library, target_library,
		original_name, taken, tz_offset, subsec, date_source, width, height, is_video, hidden, burst_unselected,
		in_trash, missing, in_cloud, has_caption_or_keywords)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (asset_id) DO NOTHING`,
		a.ID, a.Key.CloudAssetGUID, a.Key.UUID, a.Library, a.TargetLibrary, a.OriginalName, taken, a.TZOffset,
		a.SubSec, a.DateSource, a.Width, a.Height, a.IsVideo, a.Hidden, a.BurstUnselected, a.InTrash, a.Missing,
		a.InCloud, a.HasCaptionOrKeywords)
	if err != nil {
		return fmt.Errorf("state: assets: %w", err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return fmt.Errorf("state: assets: %w", err)
	}
	if n == 0 {
		return nil
	}
	return t.addParts(ctx, a)
}

func (t *Tx) addParts(ctx context.Context, a domain.Asset) error {
	for i, x := range a.Resources {
		_, err := t.tx.ExecContext(ctx, `INSERT INTO asset_resources (asset_id, pos, role, filename, size, sha256, md5)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, a.ID, i, x.Role, x.Filename, x.Size, x.SHA256, x.MD5)
		if err != nil {
			return fmt.Errorf("state: assets: %w", err)
		}
	}
	for _, m := range a.Memberships {
		_, err := t.tx.ExecContext(ctx, "INSERT INTO asset_albums (asset_id, album_id, first_seen_run) VALUES (?, ?, ?)",
			a.ID, m.AlbumID, m.FirstSeenRun)
		if err != nil {
			return fmt.Errorf("state: assets: %w", err)
		}
	}
	return nil
}

// RFC 3339 holds no other year, and Load could not read one back.
func stamp(t time.Time) (string, error) {
	t = t.UTC()
	if y := t.Year(); y < 1 || y > 9999 {
		return "", errTime
	}
	return t.Format(time.RFC3339Nano), nil
}

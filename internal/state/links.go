package state

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// PutLinks writes links by ID: a link with an empty Status leaves the state,
// any other takes the place of the link of the state with its ID or is added.
// Before a link with a Status, the asset that it names is added from
// delta.Assets, which are in the order of ID, with its resources and
// memberships there, unless the state holds that asset; an asset of the state
// is left as it is. Links of the call may trade paths. A zero ID, one ID twice
// in the call, an asset that neither the state nor delta holds, two links left
// on one path of a root of a remote outside quarantine, an AlbumID that names
// no album and a time outside the years 1 to 9999 are errors.
func (t *Tx) PutLinks(ctx context.Context, links []domain.Link, delta domain.SnapshotDelta) error {
	// The old rows go first, so that two links that trade paths, or a link that
	// goes to quarantine after a link that takes its path, do not meet on the
	// unique path midway.
	for _, l := range links {
		if l.ID == 0 {
			return errors.New("state: links: a link without ID")
		}
		if _, err := t.tx.ExecContext(ctx, "DELETE FROM links WHERE link_id = ?", l.ID); err != nil {
			return fmt.Errorf("state: links: %w", err)
		}
	}
	for _, l := range links {
		if l.Status == "" {
			continue
		}
		i, ok := slices.BinarySearchFunc(delta.Assets, l.AssetID, func(a domain.Asset, id domain.AssetID) int {
			return cmp.Compare(a.ID, id)
		})
		if ok {
			if err := t.addAsset(ctx, delta.Assets[i]); err != nil {
				return err
			}
		}
		mtime, err := stamp(l.MTime)
		if err != nil {
			return err
		}
		_, err = t.tx.ExecContext(ctx, `INSERT INTO links (link_id, asset_id, remote, root, path, role, album_id, size,
			sha256, md5, etag, mtime, match_level, status, quarantine_path)
			VALUES (?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.ID, l.AssetID, l.Remote, l.Root, l.Path, l.Role, l.AlbumID, l.Size, l.SHA256, l.MD5, l.ETag, mtime,
			l.Level, l.Status, l.QuarantinePath)
		if err != nil {
			return fmt.Errorf("state: links: %w", err)
		}
	}
	return nil
}

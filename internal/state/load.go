package state

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// Load reads the state that the last applied run left. It holds the albums,
// in the order of ID, the album pairs, in the order of AlbumID, Remote and
// Root, the assets, in the order of ID, each with its resources in the order
// in which they were written and its memberships in the order of AlbumID, and
// the links, in the order of ID, the history, in the order of AssetID and then
// of AssetKey.Compare, and the conflicts, in the order of AssetID and Remote;
// a slice with no rows is nil. Times are in UTC. Start, ParentUUID and
// FolderTitles of an album and AlbumUUIDs of an asset are empty: only a
// snapshot fills them.
func (d *DB) Load(ctx context.Context) (domain.State, error) {
	var s domain.State
	// One transaction, so that a run writing meanwhile cannot give tables of
	// two moments.
	err := d.Update(ctx, func(t *Tx) error {
		var err error
		s.Albums, err = list(ctx, t, `SELECT album_id, uuid, key, key_source, kind, title, in_trash, ifnull(parent_id, 0)
			FROM albums ORDER BY album_id`, func(a *domain.Album) []any {
			return []any{&a.ID, &a.UUID, &a.Key, &a.KeySource, &a.Kind, &a.Title, &a.InTrash, &a.ParentID}
		})
		if err != nil {
			return err
		}
		s.AlbumPairs, err = list(ctx, t, `SELECT album_id, remote, root, dir_path, created_by, named_after
			FROM album_map ORDER BY album_id, remote, root`, func(x *domain.AlbumPair) []any {
			return []any{&x.AlbumID, &x.Remote, &x.Root, &x.DirPath, &x.CreatedBy, &x.NamedAfter}
		})
		if err != nil {
			return err
		}
		s.Assets, err = list(ctx, t, `SELECT asset_id, cloud_asset_guid, uuid, library, target_library,
			original_name, taken, tz_offset, subsec, date_source, width, height, is_video, hidden, burst_unselected,
			in_trash, missing, in_cloud, has_caption_or_keywords FROM assets ORDER BY asset_id`, func(a *domain.Asset) []any {
			return []any{&a.ID, &a.Key.CloudAssetGUID, &a.Key.UUID, &a.Library, &a.TargetLibrary, &a.OriginalName,
				moment{&a.Taken}, &a.TZOffset, &a.SubSec, &a.DateSource, &a.Width, &a.Height, &a.IsVideo, &a.Hidden,
				&a.BurstUnselected, &a.InTrash, &a.Missing, &a.InCloud, &a.HasCaptionOrKeywords}
		})
		if err != nil {
			return err
		}
		resources, err := list(ctx, t, `SELECT asset_id, role, filename, size, sha256, md5
			FROM asset_resources ORDER BY asset_id, pos`, func(x *owned[domain.Resource]) []any {
			return []any{&x.id, &x.v.Role, &x.v.Filename, &x.v.Size, &x.v.SHA256, &x.v.MD5}
		})
		if err != nil {
			return err
		}
		members, err := list(ctx, t, `SELECT asset_id, album_id, first_seen_run
			FROM asset_albums ORDER BY asset_id, album_id`, func(x *owned[domain.Membership]) []any {
			return []any{&x.id, &x.v.AlbumID, &x.v.FirstSeenRun}
		})
		if err != nil {
			return err
		}
		s.Links, err = list(ctx, t, `SELECT link_id, asset_id, remote, root, path, role, ifnull(album_id, 0), size, sha256,
			md5, etag, mtime, match_level, status, quarantine_path FROM links ORDER BY link_id`, func(l *domain.Link) []any {
			return []any{&l.ID, &l.AssetID, &l.Remote, &l.Root, &l.Path, &l.Role, &l.AlbumID, &l.Size, &l.SHA256,
				&l.MD5, &l.ETag, moment{&l.MTime}, &l.Level, &l.Status, &l.QuarantinePath}
		})
		if err != nil {
			return err
		}
		// AssetKey.Compare puts the keys without a cloud GUID last.
		s.History, err = list(ctx, t, `SELECT asset_id, cloud_asset_guid, uuid, deleted FROM asset_history
			ORDER BY asset_id, cloud_asset_guid = '', cloud_asset_guid, uuid`, func(h *domain.AssetHistory) []any {
			return []any{&h.AssetID, &h.Key.CloudAssetGUID, &h.Key.UUID, &h.Deleted}
		})
		if err != nil {
			return err
		}
		s.Conflicts, err = list(ctx, t, `SELECT asset_id, remote, status, resolution FROM conflicts
			ORDER BY asset_id, remote`, func(c *domain.Conflict) []any {
			return []any{&c.AssetID, &c.Remote, &c.Status, &c.Resolution}
		})
		if err != nil {
			return err
		}
		at := make(map[domain.AssetID]*domain.Asset, len(s.Assets))
		for i := range s.Assets {
			at[s.Assets[i].ID] = &s.Assets[i]
		}
		for _, x := range resources {
			at[x.id].Resources = append(at[x.id].Resources, x.v)
		}
		for _, x := range members {
			at[x.id].Memberships = append(at[x.id].Memberships, x.v)
		}
		return nil
	})
	if err != nil {
		return domain.State{}, err
	}
	return s, nil
}

func list[T any](ctx context.Context, t *Tx, query string, fields func(*T) []any) ([]T, error) {
	rows, err := t.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("state: load: %w", err)
	}
	var out []T
	for rows.Next() {
		var v T
		if err := rows.Scan(fields(&v)...); err != nil {
			return nil, fmt.Errorf("state: load: %w", errors.Join(err, rows.Close()))
		}
		out = append(out, v)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("state: load: %w", err)
	}
	return out, nil
}

type owned[T any] struct {
	id domain.AssetID
	v  T
}

type moment struct{ t *time.Time }

func (m moment) Scan(v any) error {
	s, _ := v.(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return errTime
	}
	*m.t = t
	return nil
}

package state

import (
	"context"
	"errors"
	"fmt"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// Load reads the state that the last applied run left. It holds the albums,
// in the order of ID, and the album pairs, in the order of AlbumID, Remote and
// Root; a slice with no rows is nil. Start, ParentUUID and FolderTitles of an
// album are empty: only a snapshot fills them.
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
		return err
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

package state

import (
	"context"
	"fmt"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// PutAlbums writes albums by ID: an album that the state holds is replaced,
// any other is added. A parent may come after its child, and a cloud key may
// pass from one album to another within the call. Two albums left with one
// cloud key and a ParentID that names no album are errors. Start, ParentUUID
// and FolderTitles are not kept.
func (t *Tx) PutAlbums(ctx context.Context, albums []domain.Album) error {
	// The first pass writes every album with a path key and no parent: a path
	// key is outside the unique index, so a cloud key that passes to another
	// album meets no stale holder midway, and the parents of the second pass
	// exist by then, whatever the order of albums.
	for _, a := range albums {
		_, err := t.tx.ExecContext(ctx, `INSERT INTO albums (album_id, uuid, key, key_source, kind, title, in_trash)
			VALUES (?, ?, ?, 'path', ?, ?, ?) ON CONFLICT (album_id) DO UPDATE SET uuid = excluded.uuid,
			key = excluded.key, key_source = 'path', kind = excluded.kind, title = excluded.title,
			in_trash = excluded.in_trash`, a.ID, a.UUID, a.Key, a.Kind, a.Title, a.InTrash)
		if err != nil {
			return fmt.Errorf("state: albums: %w", err)
		}
	}
	for _, a := range albums {
		_, err := t.tx.ExecContext(ctx, "UPDATE albums SET key_source = ?, parent_id = nullif(?, 0) WHERE album_id = ?",
			a.KeySource, a.ParentID, a.ID)
		if err != nil {
			return fmt.Errorf("state: albums: %w", err)
		}
	}
	return nil
}

// PutPairs writes pairs, each in place of the pair of the state for its album,
// remote and root, if any; of two pairs of the call for one album, remote and
// root, the later wins. Pairs of the call may trade directories. A directory
// of a root of a remote left with two pairs and an AlbumID that names no album
// are errors.
func (t *Tx) PutPairs(ctx context.Context, pairs []domain.AlbumPair) error {
	// The old pairs go first, so that two pairs that trade directories do not
	// meet on the unique directory midway.
	for _, x := range pairs {
		_, err := t.tx.ExecContext(ctx, "DELETE FROM album_map WHERE album_id = ? AND remote = ? AND root = ?",
			x.AlbumID, x.Remote, x.Root)
		if err != nil {
			return fmt.Errorf("state: pairs: %w", err)
		}
	}
	for _, x := range pairs {
		_, err := t.tx.ExecContext(ctx, `INSERT INTO album_map (album_id, remote, root, dir_path, created_by, named_after)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (album_id, remote, root) DO UPDATE SET dir_path = excluded.dir_path,
			created_by = excluded.created_by, named_after = excluded.named_after`,
			x.AlbumID, x.Remote, x.Root, x.DirPath, x.CreatedBy, x.NamedAfter)
		if err != nil {
			return fmt.Errorf("state: pairs: %w", err)
		}
	}
	return nil
}

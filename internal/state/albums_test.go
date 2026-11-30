package state

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

func putErr(t *testing.T, d *DB, albums []domain.Album, pairs []domain.AlbumPair) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		if err := tx.PutAlbums(t.Context(), albums); err != nil {
			return err
		}
		return tx.PutPairs(t.Context(), pairs)
	})
}

func put(t *testing.T, d *DB, albums []domain.Album, pairs []domain.AlbumPair) {
	t.Helper()
	if err := putErr(t, d, albums, pairs); err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func load(t *testing.T, d *DB) domain.State {
	t.Helper()
	s, err := d.Load(t.Context())
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	return s
}

func check[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

func album(id domain.AlbumID, uuid, key string, source domain.KeySource) domain.Album {
	return domain.Album{ID: id, UUID: uuid, Key: key, KeySource: source, Kind: domain.KindEvent, Title: "Holidays"}
}

func pair(id domain.AlbumID, remote string, root domain.LibraryKind, dir string) domain.AlbumPair {
	return domain.AlbumPair{AlbumID: id, Remote: remote, Root: root, DirPath: dir, CreatedBy: domain.OriginICloud, NamedAfter: "Trips/Holidays"}
}

func stored(albums ...domain.Album) []domain.Album {
	out := make([]domain.Album, len(albums))
	for i, a := range albums {
		a.Start, a.ParentUUID, a.FolderTitles = time.Time{}, "", nil
		out[i] = a
	}
	return out
}

// A child before its parent and with a smaller ID, so that a write in the
// order of the slice meets a parent that does not exist yet.
func sample() (holidays, trips, thematic domain.Album, pairs []domain.AlbumPair) {
	start := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	holidays = domain.Album{
		ID: 1, UUID: "album-0001", Key: "guid-0001", KeySource: domain.KeyCloudGUID, Kind: domain.KindEvent,
		Title: "Holidays", InTrash: true, Start: start, ParentID: 3, ParentUUID: "album-0003", FolderTitles: []string{"Trips"},
	}
	trips = domain.Album{ID: 3, UUID: "album-0003", Key: "Trips", KeySource: domain.KeyPath, Kind: domain.KindFolder, Title: "Trips"}
	thematic = domain.Album{
		ID: 2, UUID: "album-0002", Key: "guid-0002", KeySource: domain.KeyCloudID, Kind: domain.KindThematic,
		Title: "2024", Start: start, ParentID: 3, ParentUUID: "album-0003", FolderTitles: []string{"Trips"},
	}
	pairs = []domain.AlbumPair{
		{AlbumID: 2, Remote: "other", Root: domain.LibraryPersonal, DirPath: "Trips/2024", CreatedBy: domain.OriginRemote},
		{AlbumID: 1, Remote: "disk", Root: domain.LibraryShared, DirPath: "2024/05-01 - Holidays", CreatedBy: domain.OriginICloud, NamedAfter: "Trips/Holidays"},
		{AlbumID: 1, Remote: "disk", Root: domain.LibraryPersonal, DirPath: "2024/05-01 - Holidays", CreatedBy: domain.OriginImport, NamedAfter: "Trips/Holidays"},
	}
	return holidays, trips, thematic, pairs
}

func TestAlbumsRoundTrip(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	check(t, "Load() of a new database", load(t, d), domain.State{})

	holidays, trips, thematic, pairs := sample()
	put(t, d, []domain.Album{holidays, trips, thematic}, pairs)
	check(t, "Load()", load(t, d), domain.State{
		Albums:     stored(holidays, thematic, trips),
		AlbumPairs: []domain.AlbumPair{pairs[2], pairs[1], pairs[0]},
	})
}

func TestPutAlbumsUpdate(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	holidays, trips, thematic, pairs := sample()
	put(t, d, []domain.Album{holidays, trips, thematic}, pairs)

	holidays = domain.Album{ID: 1, UUID: "album-0004", Key: "guid-0004", KeySource: domain.KeyCloudID, Kind: domain.KindThematic, Title: "Holidays 2"}
	thematic = domain.Album{ID: 2, UUID: "album-0005", Key: "Trips/Trips 2", KeySource: domain.KeyPath, Kind: domain.KindEvent, Title: "Trips 2", InTrash: true, ParentID: 3}
	put(t, d, []domain.Album{holidays, thematic}, nil)
	check(t, "Load()", load(t, d), domain.State{
		Albums:     stored(holidays, thematic, trips),
		AlbumPairs: []domain.AlbumPair{pairs[2], pairs[1], pairs[0]},
	})
}

func TestPutAlbumsSwap(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	put(t, d, []domain.Album{
		album(1, "album-0001", "guid-0001", domain.KeyCloudGUID),
		album(2, "album-0002", "guid-0002", domain.KeyCloudGUID),
	}, nil)

	swapped := []domain.Album{
		album(1, "album-0002", "guid-0002", domain.KeyCloudGUID),
		album(2, "album-0001", "guid-0001", domain.KeyCloudGUID),
	}
	put(t, d, swapped, nil)
	check(t, "Load().Albums", load(t, d).Albums, swapped)
}

func TestPutAlbumsParent(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	before := []domain.Album{album(1, "album-0001", "guid-0001", domain.KeyCloudGUID)}
	put(t, d, before, nil)

	orphan := album(2, "album-0002", "guid-0002", domain.KeyCloudGUID)
	orphan.ParentID = 99
	if err := putErr(t, d, []domain.Album{orphan}, nil); err == nil {
		t.Error("PutAlbums() of an album with a missing parent error = nil, want an error")
	}
	check(t, "Load().Albums", load(t, d).Albums, before)
}

func TestAlbumsKey(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	shared := func(source domain.KeySource) []domain.Album {
		a, b := album(2, "album-0002", marker, source), album(3, "album-0003", marker, source)
		a.Title, b.Title = marker, marker
		return []domain.Album{a, b}
	}
	for _, tc := range []struct {
		name    string
		call    []domain.Album
		wantErr bool
	}{
		{
			name: "one path key for two albums",
			call: []domain.Album{
				album(2, "album-0002", "2024/Trip", domain.KeyPath),
				album(3, "album-0003", "2024/Trip", domain.KeyPath),
			},
		},
		{name: "one cloud key for two albums of the call", call: shared(domain.KeyCloudGUID), wantErr: true},
		{name: "the cloud key of an album of the state", call: []domain.Album{album(2, "album-0002", "guid-0001", domain.KeyCloudGUID)}, wantErr: true},
		{name: "the cloud key of the state from another source", call: []domain.Album{album(2, "album-0002", "guid-0001", domain.KeyCloudID)}, wantErr: true},
		{name: "the cloud key of the state as a path key", call: []domain.Album{album(2, "album-0002", "guid-0001", domain.KeyPath)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openState(t, t.TempDir())
			before := []domain.Album{album(1, "album-0001", "guid-0001", domain.KeyCloudGUID)}
			put(t, d, before, nil)

			err := putErr(t, d, tc.call, nil)
			want := slices.Concat(before, tc.call)
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutAlbums() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("PutAlbums() error = %v, want no value of a row in it", err)
				}
				want = before
			case err != nil:
				t.Errorf("PutAlbums() error: %v", err)
			}
			check(t, "Load().Albums", load(t, d).Albums, want)
		})
	}
}

func TestPutPairs(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	albums := []domain.Album{
		album(1, "album-0001", "guid-0001", domain.KeyCloudGUID),
		album(2, "album-0002", "guid-0002", domain.KeyCloudGUID),
		{ID: 3, UUID: "album-0003", Key: "2024", KeySource: domain.KeyPath, Kind: domain.KindFolder, Title: "2024"},
	}
	personal, shared := domain.LibraryPersonal, domain.LibraryShared
	replaced := domain.AlbumPair{AlbumID: 1, Remote: "disk", Root: personal, DirPath: "b", CreatedBy: domain.OriginRemote, NamedAfter: "x"}
	later := pair(2, "disk", personal, "d")
	later.CreatedBy, later.NamedAfter = domain.OriginImport, ""
	for _, tc := range []struct {
		name    string
		before  []domain.AlbumPair
		call    []domain.AlbumPair
		want    []domain.AlbumPair
		wantErr bool
	}{
		{
			name:   "replace",
			before: []domain.AlbumPair{pair(1, "disk", personal, "a")},
			call:   []domain.AlbumPair{replaced},
			want:   []domain.AlbumPair{replaced},
		},
		{
			name:   "trade directories",
			before: []domain.AlbumPair{pair(1, "disk", personal, "a"), pair(2, "disk", personal, "b")},
			call:   []domain.AlbumPair{pair(1, "disk", personal, "b"), pair(2, "disk", personal, "a")},
			want:   []domain.AlbumPair{pair(1, "disk", personal, "b"), pair(2, "disk", personal, "a")},
		},
		{
			name:    "a directory of a pair of the state",
			before:  []domain.AlbumPair{pair(1, "disk", personal, marker)},
			call:    []domain.AlbumPair{pair(3, "disk", personal, marker)},
			wantErr: true,
		},
		{
			name:   "one directory in another root and remote",
			before: []domain.AlbumPair{pair(1, "disk", personal, "a")},
			call:   []domain.AlbumPair{pair(2, "disk", shared, "a"), pair(3, "other", personal, "a")},
			want:   []domain.AlbumPair{pair(1, "disk", personal, "a"), pair(2, "disk", shared, "a"), pair(3, "other", personal, "a")},
		},
		{
			name:    "a missing album",
			before:  []domain.AlbumPair{pair(1, "disk", personal, "a")},
			call:    []domain.AlbumPair{pair(99, "disk", personal, "c")},
			wantErr: true,
		},
		{
			name:   "one key twice in the call",
			before: []domain.AlbumPair{pair(1, "disk", personal, "a")},
			call:   []domain.AlbumPair{pair(2, "disk", personal, "c"), later},
			want:   []domain.AlbumPair{pair(1, "disk", personal, "a"), later},
		},
		{
			name:   "order",
			before: []domain.AlbumPair{pair(1, "disk", personal, "a")},
			call: []domain.AlbumPair{
				pair(2, "a", personal, "e"), pair(2, "B", shared, "f"), pair(2, "B", personal, "g"), pair(1, "a", personal, "h"),
			},
			want: []domain.AlbumPair{
				pair(1, "a", personal, "h"), pair(1, "disk", personal, "a"),
				pair(2, "B", personal, "g"), pair(2, "B", shared, "f"), pair(2, "a", personal, "e"),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openState(t, t.TempDir())
			put(t, d, albums, tc.before)

			err := putErr(t, d, nil, tc.call)
			want := tc.want
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutPairs() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("PutPairs() error = %v, want no value of a row in it", err)
				}
				want = tc.before
			case err != nil:
				t.Errorf("PutPairs() error: %v", err)
			}
			check(t, "Load().AlbumPairs", load(t, d).AlbumPairs, want)
		})
	}
}

package state

import (
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

const (
	pathP = "2024/05-01 - Holidays/IMG_0001.HEIC"
	pathQ = "2024/05-01 - Holidays/IMG_0002.HEIC"
	pathR = "2024/05-01 - Holidays/IMG_0003.HEIC"
)

func putLinksErr(t *testing.T, d *DB, links []domain.Link, delta domain.SnapshotDelta) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		return tx.PutLinks(t.Context(), links, delta)
	})
}

func putLinks(t *testing.T, d *DB, links []domain.Link, delta domain.SnapshotDelta) {
	t.Helper()
	if err := putLinksErr(t, d, links, delta); err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func link(id domain.LinkID, asset domain.AssetID, path string) domain.Link {
	return domain.Link{
		ID: id, AssetID: asset, Remote: "disk", Root: domain.LibraryPersonal, Path: path,
		Role: domain.RoleOriginal, Level: domain.LevelExact, Status: domain.StatusActive,
	}
}

func leaving(l domain.Link) domain.Link {
	l.Status = ""
	return l
}

func baseAsset() domain.Asset {
	return asset(1, "guid-a-0001", "asset-0001")
}

func base(t *testing.T) *DB {
	t.Helper()
	d := openState(t, t.TempDir())
	twoAlbums(t, d)
	add(t, d, baseAsset())
	putLinks(t, d, []domain.Link{link(1, 1, pathP)}, domain.SnapshotDelta{})
	return d
}

func TestLinksRoundTrip(t *testing.T) {
	t.Parallel()
	d := base(t)
	full := link(3, 1, pathR)
	full.Role, full.AlbumID, full.Size, full.Level = domain.RoleLiveVideo, 2, 2000, domain.LevelUploaded
	full.SHA256, full.MD5, full.ETag = strings.Repeat("a", 64), strings.Repeat("b", 32), "etag-0003"
	full.MTime = time.Date(2024, 5, 1, 13, 0, 0, 500_000_000, time.FixedZone("", 3*3600))
	empty := link(1, 1, pathP)
	empty.Level, empty.Status = domain.LevelProbable, domain.StatusQuarantinedRemote
	empty.QuarantinePath = ".photosync/quarantine/2024/IMG_0001.HEIC"
	other := link(2, 1, pathQ)
	other.Remote, other.Root, other.Role, other.Status = "other", domain.LibraryShared, domain.RoleDerived, domain.StatusDetached

	putLinks(t, d, []domain.Link{full, empty, other}, domain.SnapshotDelta{})
	full.MTime = full.MTime.UTC()
	s := load(t, d)
	check(t, "Load().Links", s.Links, []domain.Link{empty, other, full})
	check(t, "Load().Assets", s.Assets, kept(baseAsset()))
}

func TestPutLinks(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	replaced := link(1, 1, pathQ)
	replaced.SHA256, replaced.MD5 = strings.Repeat("a", 64), strings.Repeat("b", 32)
	replaced.ETag, replaced.Level = "etag-0001", domain.LevelSameShot
	taken := link(2, 1, marker)
	taken.ETag = marker
	shared := link(2, 1, pathP)
	shared.Root = domain.LibraryShared
	other := link(3, 1, pathP)
	other.Remote = "other"
	quarantined := link(1, 1, pathP)
	quarantined.Status, quarantined.QuarantinePath = domain.StatusQuarantinedRemote, ".photosync/quarantine/2024/IMG_0001.HEIC"
	icloud := link(1, 1, pathP)
	icloud.Status = domain.StatusQuarantinedICloud
	farFuture := link(2, 1, pathQ)
	farFuture.MTime = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	orphan := link(2, 1, pathQ)
	orphan.AlbumID = 99
	detached := link(2, 1, pathP)
	detached.Status = domain.StatusDetached
	for _, tc := range []struct {
		name    string
		before  []domain.Link
		call    []domain.Link
		want    []domain.Link
		wantErr bool
	}{
		{name: "delete", call: []domain.Link{leaving(link(1, 1, pathP))}},
		{name: "replace", call: []domain.Link{replaced}, want: []domain.Link{replaced}},
		{
			name:   "trade paths",
			before: []domain.Link{link(1, 1, pathP), link(2, 1, pathQ)},
			call:   []domain.Link{link(1, 1, pathQ), link(2, 1, pathP)},
			want:   []domain.Link{link(1, 1, pathQ), link(2, 1, pathP)},
		},
		{
			name:    "the path of a link of the state",
			before:  []domain.Link{link(1, 1, marker)},
			call:    []domain.Link{taken},
			wantErr: true,
		},
		{
			name: "another root and remote",
			call: []domain.Link{shared, other},
			want: []domain.Link{link(1, 1, pathP), shared, other},
		},
		{
			name: "quarantine frees the path",
			call: []domain.Link{link(2, 1, pathP), quarantined},
			want: []domain.Link{quarantined, link(2, 1, pathP)},
		},
		{
			name:    "back from quarantine onto a taken path",
			before:  []domain.Link{icloud, link(2, 1, pathP)},
			call:    []domain.Link{link(1, 1, pathP)},
			wantErr: true,
		},
		{name: "a missing album", call: []domain.Link{orphan}, wantErr: true},
		{name: "ID 0", call: []domain.Link{link(0, 1, pathQ)}, wantErr: true},
		{name: "a time outside the years", call: []domain.Link{farFuture}, wantErr: true},
		{name: "one ID twice", call: []domain.Link{link(2, 1, pathQ), link(2, 1, pathR)}, wantErr: true},
		{name: "detached holds its path", call: []domain.Link{detached}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := base(t)
			putLinks(t, d, tc.before, domain.SnapshotDelta{})
			prior := load(t, d).Links

			err := putLinksErr(t, d, tc.call, domain.SnapshotDelta{})
			want := tc.want
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutLinks() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("PutLinks() error = %v, want no value of a row in it", err)
				}
				want = prior
			case err != nil:
				t.Errorf("PutLinks() error: %v", err)
			}
			s := load(t, d)
			check(t, "Load().Links", s.Links, want)
			check(t, "Load().Assets", s.Assets, kept(baseAsset()))
		})
	}
}

func TestPutLinksAssets(t *testing.T) {
	t.Parallel()
	changed := baseAsset()
	changed.OriginalName = "IMG_0002.HEIC"
	five := asset(5, "guid-a-0005", "asset-0005")
	five.Resources = append(five.Resources, domain.Resource{Role: domain.ResourceLiveVideo, Filename: "IMG_0005.MOV", Size: 2000})
	five.Memberships = []domain.Membership{{AlbumID: 2, FirstSeenRun: "run-0001"}}
	five.AlbumUUIDs = []string{"album-0002"}
	six := asset(6, "guid-a-0006", "asset-0006")
	delta := domain.SnapshotDelta{Assets: []domain.Asset{changed, five, six}}
	detached := link(3, 5, pathR)
	detached.Status = domain.StatusDetached
	inMissingAlbum := asset(8, "guid-a-0008", "asset-0008")
	inMissingAlbum.Memberships = []domain.Membership{{AlbumID: 99, FirstSeenRun: "run-0001"}}
	for _, tc := range []struct {
		name       string
		call       []domain.Link
		delta      domain.SnapshotDelta
		wantAssets []domain.Asset
		wantLinks  []domain.Link
		wantErr    bool
	}{
		{
			name:       "a new asset with only a link that leaves",
			call:       []domain.Link{leaving(link(2, 5, pathQ))},
			delta:      delta,
			wantAssets: kept(baseAsset()),
			wantLinks:  []domain.Link{link(1, 1, pathP)},
		},
		{
			name:       "a new asset with two links",
			call:       []domain.Link{link(2, 5, pathQ), detached},
			delta:      delta,
			wantAssets: kept(baseAsset(), five),
			wantLinks:  []domain.Link{link(1, 1, pathP), link(2, 5, pathQ), detached},
		},
		{
			name:       "a link that leaves adds no asset",
			call:       []domain.Link{leaving(link(2, 6, pathQ)), link(3, 5, pathR)},
			delta:      delta,
			wantAssets: kept(baseAsset(), five),
			wantLinks:  []domain.Link{link(1, 1, pathP), link(3, 5, pathR)},
		},
		{
			name:       "an asset of the state",
			call:       []domain.Link{link(2, 1, pathQ)},
			delta:      delta,
			wantAssets: kept(baseAsset()),
			wantLinks:  []domain.Link{link(1, 1, pathP), link(2, 1, pathQ)},
		},
		{
			name:       "an asset of the state outside the snapshot",
			call:       []domain.Link{link(2, 1, pathQ)},
			wantAssets: kept(baseAsset()),
			wantLinks:  []domain.Link{link(1, 1, pathP), link(2, 1, pathQ)},
		},
		{
			name:    "an asset that neither the state nor the delta holds",
			call:    []domain.Link{link(2, 7, pathQ)},
			delta:   delta,
			wantErr: true,
		},
		{
			name:    "an asset in a missing album",
			call:    []domain.Link{link(2, 8, pathQ)},
			delta:   domain.SnapshotDelta{Assets: []domain.Asset{inMissingAlbum}},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := base(t)
			prior := load(t, d)

			err := putLinksErr(t, d, tc.call, tc.delta)
			wantAssets, wantLinks := tc.wantAssets, tc.wantLinks
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutLinks() error = nil, want an error")
			case tc.wantErr:
				wantAssets, wantLinks = prior.Assets, prior.Links
			case err != nil:
				t.Errorf("PutLinks() error: %v", err)
			}
			s := load(t, d)
			check(t, "Load().Assets", s.Assets, wantAssets)
			check(t, "Load().Links", s.Links, wantLinks)
		})
	}
}

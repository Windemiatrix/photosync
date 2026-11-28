package state

import (
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

func addErr(t *testing.T, d *DB, assets ...domain.Asset) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		for _, a := range assets {
			if err := tx.addAsset(t.Context(), a); err != nil {
				return err
			}
		}
		return nil
	})
}

func add(t *testing.T, d *DB, assets ...domain.Asset) {
	t.Helper()
	if err := addErr(t, d, assets...); err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func asset(id domain.AssetID, guid, uuid string) domain.Asset {
	return domain.Asset{
		ID: id, Key: domain.AssetKey{CloudAssetGUID: guid, UUID: uuid},
		Library: domain.LibraryPersonal, TargetLibrary: domain.LibraryPersonal,
		OriginalName: "IMG_0001.HEIC", DateSource: domain.DateMetadata,
		Resources: []domain.Resource{{Role: domain.ResourceOriginal, Filename: "IMG_0001.HEIC", Size: 1000}},
	}
}

func kept(assets ...domain.Asset) []domain.Asset {
	out := make([]domain.Asset, len(assets))
	for i, a := range assets {
		a.AlbumUUIDs, a.Taken = nil, a.Taken.UTC()
		out[i] = a
	}
	return out
}

func twoAlbums(t *testing.T, d *DB) {
	t.Helper()
	put(t, d, []domain.Album{
		album(1, "album-0001", "guid-0001", domain.KeyCloudGUID),
		album(2, "album-0002", "guid-0002", domain.KeyCloudGUID),
	}, nil)
}

func TestAssetsRoundTrip(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	twoAlbums(t, d)
	utc, east, no, yes := 0, 3*3600, false, true
	sha, md5 := strings.Repeat("a", 64), strings.Repeat("b", 32)

	full := domain.Asset{
		ID: 2, Key: domain.AssetKey{CloudAssetGUID: "guid-a-0002", UUID: "asset-0002"},
		Library: domain.LibraryShared, TargetLibrary: domain.LibraryPersonal, OriginalName: "IMG_0002.HEIC",
		Taken: time.Date(2024, 5, 1, 10, 0, 0, 75_000_000, time.UTC), TZOffset: &utc, SubSec: "075",
		DateSource: domain.DateICloud, Width: 4032, Height: 3024,
		Hidden: true, BurstUnselected: true, InTrash: true, Missing: true, InCloud: &no, HasCaptionOrKeywords: true,
		Resources: []domain.Resource{
			{Role: domain.ResourceOriginal, Filename: "IMG_0002.HEIC", Size: 2000, SHA256: sha, MD5: md5},
			{Role: domain.ResourceRAWPair, Filename: "IMG_0002.DNG", Size: 3000, SHA256: sha, MD5: md5},
			{Role: domain.ResourceLiveVideo, Filename: "IMG_0002.MOV", Size: 4000, SHA256: sha, MD5: md5},
		},
		AlbumUUIDs: []string{"album-0001"},
		Memberships: []domain.Membership{
			{AlbumID: 2, FirstSeenRun: "run-0002"},
			{AlbumID: 1, FirstSeenRun: "run-0001"},
		},
	}
	empty := asset(1, "", "asset-0001")
	empty.IsVideo = true
	// The same UUID and GUID as ID 2: an asset gone from the library stays in
	// the state with its key.
	twin := asset(3, "guid-a-0002", "asset-0002")
	twin.Taken = time.Date(2024, 5, 1, 13, 0, 0, 0, time.FixedZone("", east))
	twin.TZOffset, twin.InCloud, twin.Resources = &east, &yes, nil

	add(t, d, full, empty, twin)
	want := kept(empty, full, twin)
	want[1].Memberships = []domain.Membership{
		{AlbumID: 1, FirstSeenRun: "run-0001"},
		{AlbumID: 2, FirstSeenRun: "run-0002"},
	}
	check(t, "Load().Assets", load(t, d).Assets, want)
}

func TestAddAssetOnce(t *testing.T) {
	t.Parallel()
	d := openState(t, t.TempDir())
	twoAlbums(t, d)
	first := asset(1, "guid-a-0001", "asset-0001")
	first.Memberships = []domain.Membership{{AlbumID: 1, FirstSeenRun: "run-0001"}}
	add(t, d, first)

	again := asset(1, "guid-a-0001", "asset-0001")
	again.OriginalName = "IMG_0002.HEIC"
	again.Resources = []domain.Resource{
		{Role: domain.ResourceOriginal, Filename: "IMG_0002.HEIC", Size: 2000},
		{Role: domain.ResourceLiveVideo, Filename: "IMG_0002.MOV", Size: 3000},
	}
	again.Memberships = []domain.Membership{{AlbumID: 2, FirstSeenRun: "run-0002"}}
	second := asset(2, "guid-a-0002", "asset-0002")
	add(t, d, again, second)
	check(t, "Load().Assets", load(t, d).Assets, kept(first, second))
}

func TestAddAssetTime(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	for _, tc := range []struct {
		name    string
		taken   time.Time
		wantErr bool
	}{
		{name: "year 0", taken: time.Date(0, 12, 31, 23, 59, 59, 999_999_999, time.UTC), wantErr: true},
		{name: "year 10000", taken: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), wantErr: true},
		{name: "year 10000 in UTC only", taken: time.Date(9999, 12, 31, 23, 30, 0, 0, time.FixedZone("", -3600)), wantErr: true},
		{name: "year 1600 with a nanosecond", taken: time.Date(1600, 1, 1, 0, 0, 0, 1, time.UTC)},
		{name: "year 9999", taken: time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openState(t, t.TempDir())
			first := asset(1, "guid-a-0001", "asset-0001")
			add(t, d, first)

			next := asset(2, "guid-a-0002", "asset-0002")
			next.Taken = tc.taken
			if tc.wantErr {
				next.Key = domain.AssetKey{CloudAssetGUID: marker, UUID: marker}
				next.OriginalName, next.Resources[0].Filename = marker, marker
			}
			err := addErr(t, d, next)
			want := kept(first, next)
			switch {
			case tc.wantErr && err == nil:
				t.Error("addAsset() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("addAsset() error = %v, want no value of a row in it", err)
				}
				want = kept(first)
			case err != nil:
				t.Errorf("addAsset() error: %v", err)
			}
			check(t, "Load().Assets", load(t, d).Assets, want)
		})
	}
}

func TestAddAssetAlbum(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	d := openState(t, t.TempDir())
	twoAlbums(t, d)
	first := asset(1, "guid-a-0001", "asset-0001")
	first.Memberships = []domain.Membership{{AlbumID: 1, FirstSeenRun: "run-0001"}}
	add(t, d, first)

	orphan := asset(2, marker, marker)
	orphan.OriginalName, orphan.Resources[0].Filename = marker, marker
	orphan.Memberships = []domain.Membership{{AlbumID: 99, FirstSeenRun: "run-0002"}}
	switch err := addErr(t, d, orphan); {
	case err == nil:
		t.Error("addAsset() of an asset in a missing album error = nil, want an error")
	case strings.Contains(err.Error(), marker):
		t.Errorf("addAsset() error = %v, want no value of a row in it", err)
	}
	check(t, "Load().Assets", load(t, d).Assets, kept(first))
}

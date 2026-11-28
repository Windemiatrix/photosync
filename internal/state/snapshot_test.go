package state

import (
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

func snapErr(t *testing.T, d *DB, delta domain.SnapshotDelta) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		return tx.PutSnapshot(t.Context(), delta)
	})
}

func snap(t *testing.T, d *DB, delta domain.SnapshotDelta) {
	t.Helper()
	if err := snapErr(t, d, delta); err != nil {
		t.Fatalf("Update() error: %v", err)
	}
}

func history(id domain.AssetID, guid, uuid string, deleted bool) domain.AssetHistory {
	return domain.AssetHistory{AssetID: id, Key: domain.AssetKey{CloudAssetGUID: guid, UUID: uuid}, Deleted: deleted}
}

func TestPutSnapshot(t *testing.T) {
	t.Parallel()
	const marker = "not-a-secret-5e1c"
	holidays := album(1, "album-0001", "guid-0001", domain.KeyCloudGUID)
	trips := album(2, "album-0002", "guid-0002", domain.KeyCloudGUID)
	renamed := holidays
	renamed.Title = "Holidays 2"
	beach := album(3, "album-0003", "guid-0003", domain.KeyCloudGUID)
	beach.Start = time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)

	inHolidays := []domain.Membership{{AlbumID: 1, FirstSeenRun: "run-0001"}}
	one := asset(1, "guid-a-0001", "asset-0001")
	one.Memberships = inHolidays
	two := asset(2, "", "asset-0002")

	offset, yes := 3600, true
	changed := domain.Asset{
		ID: 1, Key: domain.AssetKey{CloudAssetGUID: "guid-a-0101", UUID: "asset-0101"},
		Library: domain.LibraryShared, TargetLibrary: domain.LibraryShared, OriginalName: "IMG_0101.HEIC",
		Taken: time.Date(2024, 5, 1, 13, 0, 0, 123_456_789, time.FixedZone("", offset)), TZOffset: &offset, SubSec: "123",
		DateSource: domain.DateICloud, Width: 4032, Height: 3024, IsVideo: true,
		Hidden: true, BurstUnselected: true, InTrash: true, Missing: true, InCloud: &yes, HasCaptionOrKeywords: true,
		Resources: []domain.Resource{
			{Role: domain.ResourceLiveVideo, Filename: "IMG_0101.MOV", Size: 3000},
			{Role: domain.ResourceOriginal, Filename: "IMG_0101.HEIC", Size: 2000},
		},
		AlbumUUIDs: []string{"album-0002"},
		Memberships: []domain.Membership{
			{AlbumID: 2, FirstSeenRun: "run-0002"},
			{AlbumID: 3, FirstSeenRun: "run-0003"},
		},
	}
	five := asset(5, "guid-a-0005", "asset-0005")
	five.Resources = append(five.Resources, domain.Resource{Role: domain.ResourceLiveVideo, Filename: "IMG_0005.MOV", Size: 2000})
	five.Memberships = []domain.Membership{{AlbumID: 2, FirstSeenRun: "run-0002"}}
	six := asset(6, "guid-a-0006", "asset-0006")
	waiting := asset(2, "guid-a-0002", "asset-0002")
	renewedOne := asset(1, "guid-a-0001", "asset-0101")
	renewedOne.Memberships = inHolidays
	renewedTwo := asset(2, "guid-a-0002", "asset-0102")
	twin := asset(1, "guid-a-0001", "asset-0002")
	twin.Memberships = inHolidays

	marked := func() domain.Asset {
		a := asset(1, marker, marker)
		a.OriginalName, a.Resources[0].Filename = marker, marker
		return a
	}
	far := marked()
	far.Taken = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	orphan := marked()
	orphan.Memberships = []domain.Membership{{AlbumID: 99, FirstSeenRun: "run-0002"}}

	older := []domain.AssetHistory{history(1, "", "asset-0009", false), history(1, "guid-a-0008", "asset-0008", false)}
	newer := []domain.AssetHistory{
		history(2, "", "asset-0007", false), history(1, "", "asset-0006", true),
		history(1, "guid-a-0005", "asset-0005", false), history(1, "", "asset-0004", false),
	}
	held := func(h []domain.AssetHistory, assets ...domain.Asset) domain.State {
		return domain.State{Albums: stored(holidays, trips), Assets: kept(assets...), History: h}
	}
	for _, tc := range []struct {
		name    string
		prior   domain.SnapshotDelta
		call    domain.SnapshotDelta
		want    domain.State
		wantErr bool
	}{
		{
			name: "update",
			call: domain.SnapshotDelta{Albums: []domain.Album{renamed, beach}, Assets: []domain.Asset{changed}},
			want: domain.State{Albums: stored(renamed, trips, beach), Assets: kept(changed, two)},
		},
		// A new asset before a held one: skipping it must not end the loop.
		{name: "no new asset", call: domain.SnapshotDelta{Assets: []domain.Asset{five, waiting, six}}, want: held(nil, one, waiting)},
		{name: "GUID for a waiting asset", call: domain.SnapshotDelta{Assets: []domain.Asset{waiting}}, want: held(nil, one, waiting)},
		{
			name:  "new UUIDs, old GUIDs",
			prior: domain.SnapshotDelta{Assets: []domain.Asset{waiting}},
			call:  domain.SnapshotDelta{Assets: []domain.Asset{renewedOne, renewedTwo}},
			want:  held(nil, renewedOne, renewedTwo),
		},
		{name: "a key of a gone asset", call: domain.SnapshotDelta{Assets: []domain.Asset{twin}}, want: held(nil, twin, two)},
		{
			name:  "history",
			prior: domain.SnapshotDelta{History: older},
			call:  domain.SnapshotDelta{History: newer},
			want: held([]domain.AssetHistory{
				history(1, "guid-a-0005", "asset-0005", false), history(1, "", "asset-0004", false),
				history(1, "", "asset-0006", true), history(2, "", "asset-0007", false),
			}, one, two),
		},
		{name: "history cleared", prior: domain.SnapshotDelta{History: newer}, want: held(nil, one, two)},
		{name: "a time outside the years", call: domain.SnapshotDelta{Assets: []domain.Asset{far}}, wantErr: true},
		{name: "a missing album", call: domain.SnapshotDelta{Assets: []domain.Asset{orphan}}, wantErr: true},
		{
			name:    "history of a missing asset",
			call:    domain.SnapshotDelta{History: []domain.AssetHistory{history(99, "guid-a-0099", marker, false)}},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := openState(t, t.TempDir())
			twoAlbums(t, d)
			add(t, d, one, two)
			snap(t, d, tc.prior)
			before := load(t, d)

			err := snapErr(t, d, tc.call)
			want := tc.want
			switch {
			case tc.wantErr && err == nil:
				t.Error("PutSnapshot() error = nil, want an error")
			case tc.wantErr:
				if strings.Contains(err.Error(), marker) {
					t.Errorf("PutSnapshot() error = %v, want no value of a row in it", err)
				}
				want = before
			case err != nil:
				t.Errorf("PutSnapshot() error: %v", err)
			}
			check(t, "Load()", load(t, d), want)
			var resources, members int
			for _, a := range want.Assets {
				resources, members = resources+len(a.Resources), members+len(a.Memberships)
			}
			check(t, "rows of assets", queryInt(t, d, "SELECT count(*) FROM assets"), len(want.Assets))
			check(t, "rows of asset_resources", queryInt(t, d, "SELECT count(*) FROM asset_resources"), resources)
			check(t, "rows of asset_albums", queryInt(t, d, "SELECT count(*) FROM asset_albums"), members)
		})
	}
}

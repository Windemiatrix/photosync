package state

import (
	"cmp"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/go-libs/osxphotos/template"

	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/domain/plan"
	"github.com/Windemiatrix/photosync/internal/testkit/gen"
)

// Each run is cut off after phase 0: the state records operations only with
// their journal, so with them it could not keep up with Simulate.
func TestPhase0Oracle(t *testing.T) {
	t.Parallel()
	tmpl, err := template.Parse("{event_path}/{original_name}")
	if err != nil {
		t.Fatalf("template.Parse() error: %v", err)
	}
	policies := domain.DefaultPolicies()
	policies.Deletes, policies.Conflict = domain.DeletesQuarantine, domain.ConflictAsk
	var wrote, updated, born, left, goneAlbum, goneAsset, albumsAdded, pairsHeld, conflicted, twins, retitledPaired int
	count := func(n *int, ok bool) {
		if ok {
			*n++
		}
	}
	i := 0
	for seed := uint64(1); seed <= 8; seed++ {
		for _, syncMode := range []domain.Mode{domain.ModeTwoWay, domain.ModeUploadOnly} {
			for _, kind := range []domain.HashKind{domain.HashMD5, domain.HashNone} {
				i++
				hash := cmp.Or(string(kind), "none")
				t.Run(fmt.Sprintf("seed=%d/%v/%s", seed, syncMode, hash), func(t *testing.T) {
					d := openState(t, t.TempDir())
					w := gen.New(seed, gen.Config{Frames: 16, Perturb: gen.PerturbAll})
					in := plan.Input{
						Remotes:  []domain.RemoteSpec{{Name: "alpha", Mode: syncMode, Capabilities: domain.Capabilities{ContentHash: kind}}},
						Policies: policies, Template: tmpl,
					}
					var retitled string
					for run := 1; run <= 3; run++ {
						at := fmt.Sprintf("seed %d %v %s run %d", seed, syncMode, hash, run)
						before := load(t, d)
						snapshot, files := withHashes(kind, w.Snapshot, w.Files)
						in.State, in.Snapshot, in.Fields = before, snapshot, fields(snapshot)
						in.Scans = map[string][]domain.RemoteEntry{"alpha": files}
						in.Now = time.Date(2026, 11, 13, 1, 0, 0, 0, time.UTC).Add(time.Duration(run-1) * 15 * time.Minute)
						in.RunID = fmt.Sprintf("run-%d", run)
						p, delta, err := plan.Build(in)
						if err != nil {
							t.Fatalf("%s: Build() error: %v", at, err)
						}
						p0 := phase0(before, p, delta)
						if err := writePhase0(t, d, p0, delta); err != nil {
							t.Fatalf("%s: phase 0: %v", at, err)
						}
						want, _, _ := plan.Simulate(in, p0, delta)
						got := load(t, d)
						check(t, at+": Load()", got, keptState(want))

						was, now := map[domain.AssetID]domain.Asset{}, map[domain.AssetID]bool{}
						for _, a := range before.Assets {
							was[a.ID] = a
						}
						changed, fresh, twin, uuids := false, false, false, map[string]bool{}
						for _, a := range got.Assets {
							now[a.ID] = true
							old, ok := was[a.ID]
							fresh = fresh || !ok
							changed = changed || ok && !reflect.DeepEqual(old, a)
							twin = twin || uuids[a.Key.UUID]
							uuids[a.Key.UUID] = true
						}
						b := slices.IndexFunc(delta.Albums, func(a domain.Album) bool { return a.UUID == retitled })
						count(&wrote, !reflect.DeepEqual(got, before))
						count(&updated, changed)
						count(&born, fresh)
						count(&left, slices.ContainsFunc(delta.Assets, func(a domain.Asset) bool { return !now[a.ID] }))
						count(&albumsAdded, len(p.Albums) > 0)
						count(&conflicted, len(p0.Conflicts) > 0)
						count(&twins, twin)
						count(&retitledPaired, retitled != "" && b >= 0 && slices.ContainsFunc(p.Pairs, func(x domain.AlbumPair) bool { return x.AlbumID == delta.Albums[b].ID }))
						pairsHeld += len(p.Pairs) - len(p0.Pairs)

						if run < 3 {
							w = w.Apply(gen.Actions(w).Example(i*10 + run)...)
						}
						if run == 2 {
							var byAsset bool
							w, retitled, byAsset = gone(w, got)
							count(&goneAlbum, retitled != "")
							count(&goneAsset, byAsset)
						}
					}
				})
			}
		}
	}
	t.Logf("wrote=%d updated=%d born=%d left=%d goneAlbum=%d goneAsset=%d albumsAdded=%d pairsHeld=%d conflicts=%d twins=%d retitledPaired=%d",
		wrote, updated, born, left, goneAlbum, goneAsset, albumsAdded, pairsHeld, conflicted, twins, retitledPaired)
	if t.Failed() {
		return
	}
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"wrote", wrote, 32}, {"updated", updated, 1}, {"born", born, 1}, {"left", left, 1},
		{"goneAlbum", goneAlbum, 1}, {"goneAsset", goneAsset, 1}, {"albumsAdded", albumsAdded, 1},
		{"twins", twins, 1}, {"retitledPaired", retitledPaired, 1},
	} {
		if c.got < c.want {
			t.Errorf("%s = %d, want at least %d", c.name, c.got, c.want)
		}
	}
}

// The state takes a pair of an album of p.Albums with the OpAlbumCreate of
// that album, and the caller numbers a link without ID by the rule of
// Simulate.
func phase0(s domain.State, p domain.Plan, delta domain.SnapshotDelta) domain.Plan {
	last := domain.LinkID(0)
	for _, l := range slices.Concat(s.Links, p.Links) {
		last = max(last, l.ID)
	}
	links := slices.Clone(p.Links)
	for i := range links {
		if links[i].ID == 0 {
			last++
			links[i].ID = last
		}
	}
	known := map[domain.AlbumID]bool{}
	for _, a := range slices.Concat(s.Albums, delta.Albums) {
		known[a.ID] = true
	}
	pairs := slices.DeleteFunc(slices.Clone(p.Pairs), func(x domain.AlbumPair) bool { return !known[x.AlbumID] })
	return domain.Plan{Pairs: pairs, Links: links, Conflicts: p.Conflicts}
}

func writePhase0(t *testing.T, d *DB, p0 domain.Plan, delta domain.SnapshotDelta) error {
	t.Helper()
	return d.Update(t.Context(), func(tx *Tx) error {
		if err := tx.PutSnapshot(t.Context(), delta); err != nil {
			return err
		}
		if err := tx.PutPairs(t.Context(), p0.Pairs); err != nil {
			return err
		}
		if err := tx.PutLinks(t.Context(), p0.Links, delta); err != nil {
			return err
		}
		return tx.PutConflicts(t.Context(), p0.Conflicts)
	})
}

// keptState works on copies: the state of Simulate may share its slices with
// its input.
func keptState(s domain.State) domain.State {
	assets := kept(s.Assets...)
	for i, a := range assets {
		assets[i].Resources, assets[i].Memberships = none(a.Resources), none(a.Memberships)
	}
	links := slices.Clone(s.Links)
	for i, l := range links {
		links[i].MTime = l.MTime.UTC()
	}
	return domain.State{
		Assets: none(assets), Albums: none(stored(s.Albums...)), AlbumPairs: none(s.AlbumPairs),
		Links: none(links), History: none(s.History), Conflicts: none(s.Conflicts),
	}
}

func none[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}

type photoFields map[string]template.Value

func (f photoFields) Field(name string) (template.Value, bool) {
	v, ok := f[name]
	return v, ok
}

func fields(s domain.LibrarySnapshot) func(domain.AssetKey) template.Photo {
	byKey := map[domain.AssetKey]template.Photo{}
	for _, a := range s.Assets {
		byKey[a.Key] = photoFields{"original_name": {Strings: []string{a.OriginalName}}}
	}
	return func(k domain.AssetKey) template.Photo {
		if f, ok := byKey[k]; ok {
			return f
		}
		return photoFields{}
	}
}

// withHashes repeats the helper of the tests of package plan: files of gen
// carry no hash, and without one the worlds of HashMD5 and HashNone would be
// the same. The hash comes of the size and extension, so a photo and its RAW
// file or Live Photo video of one size stay two contents.
func withHashes(kind domain.HashKind, s domain.LibrarySnapshot, files []domain.RemoteEntry) (domain.LibrarySnapshot, []domain.RemoteEntry) {
	hash := func(size int64, name string) string {
		if kind != domain.HashMD5 {
			return ""
		}
		return fmt.Sprintf("%032x%s", size, strings.ToLower(path.Ext(name)))
	}
	files = slices.Clone(files)
	for i, e := range files {
		if !e.IsDir {
			files[i].MD5 = hash(e.Size, e.Path)
		}
	}
	s.Assets = slices.Clone(s.Assets)
	for i, a := range s.Assets {
		s.Assets[i].Resources = slices.Clone(a.Resources)
		for j, r := range a.Resources {
			s.Assets[i].Resources[j].MD5 = hash(r.Size, r.Filename)
		}
	}
	return s, files
}

// Nothing leaves a world of package gen, so without gone the unique directory
// of a pair, the unique cloud key of an album and the keys of assets left in
// the state would go unchecked. It takes only what s holds, or it would check
// nothing. It returns the UUID of the album that took the title of the one
// gone, empty when the album part was not done, so that the next run can tell
// whether the plan wrote a pair of it, and whether the asset part was done.
func gone(w gen.World, s domain.State) (gen.World, string, bool) {
	w.Snapshot.Albums, w.Snapshot.Assets = slices.Clone(w.Snapshot.Albums), slices.Clone(w.Snapshot.Assets)
	uuids, paired := map[domain.AlbumID]string{}, map[string]bool{}
	for _, a := range s.Albums {
		uuids[a.ID] = a.UUID
	}
	for _, x := range s.AlbumPairs {
		paired[uuids[x.AlbumID]] = true
	}
	var events []int
	for i, a := range w.Snapshot.Albums {
		if a.Kind == "" && !a.Start.IsZero() && paired[a.UUID] {
			events = append(events, i)
		}
	}
	retitled := ""
	day := func(t time.Time) string { return t.UTC().Format(time.DateOnly) }
pick:
	for n, i := range events {
		for _, j := range events[n+1:] {
			a, b := w.Snapshot.Albums[i], w.Snapshot.Albums[j]
			if day(a.Start) != day(b.Start) || a.Title == b.Title {
				continue
			}
			w.Snapshot.Albums[j].Title = a.Title
			w.Snapshot.Albums = slices.Delete(w.Snapshot.Albums, i, i+1)
			for k := range w.Snapshot.Assets {
				w.Snapshot.Assets[k].AlbumUUIDs = slices.DeleteFunc(slices.Clone(w.Snapshot.Assets[k].AlbumUUIDs), func(u string) bool { return u == a.UUID })
			}
			retitled = b.UUID
			break pick
		}
	}
	held := map[domain.AssetKey]bool{}
	for _, a := range s.Assets {
		held[a.Key] = true
	}
	assets := w.Snapshot.Assets
	y := slices.IndexFunc(assets, func(a domain.Asset) bool { return !a.InTrash && held[a.Key] })
	if y < 0 {
		return w, retitled, false
	}
	x := slices.IndexFunc(assets, func(a domain.Asset) bool {
		return a.Key != assets[y].Key && a.Key.CloudAssetGUID != "" && held[a.Key]
	})
	if x < 0 {
		return w, retitled, false
	}
	assets[x].Key.UUID = assets[y].Key.UUID
	w.Snapshot.Assets = slices.Delete(assets, y, y+1)
	return w, retitled, true
}

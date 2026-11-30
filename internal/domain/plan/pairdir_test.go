package plan_test

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/domain/layout"
	"github.com/Windemiatrix/photosync/internal/domain/plan"
	"github.com/Windemiatrix/photosync/internal/testkit/gen"
)

func shown(in plan.Input, id domain.AlbumID) (domain.Album, bool) {
	i := slices.IndexFunc(in.State.Albums, func(x domain.Album) bool { return x.ID == id })
	if i < 0 {
		return domain.Album{}, false
	}
	j := slices.IndexFunc(in.Snapshot.Albums, func(x domain.Album) bool { return x.UUID == in.State.Albums[i].UUID })
	if j < 0 || in.Snapshot.Albums[j].Kind == domain.KindFolder || in.Snapshot.Albums[j].InTrash {
		return domain.Album{}, false
	}
	return in.Snapshot.Albums[j], true
}

// Simulate keeps the pairs in the order of AlbumID, so the first ones are
// those of the lowest IDs.
func paired(in plan.Input) []domain.AlbumPair {
	return slices.DeleteFunc(slices.Clone(in.State.AlbumPairs), func(x domain.AlbumPair) bool {
		_, there := shown(in, x.AlbumID)
		return x.Remote != "alpha" || x.Root != domain.LibraryPersonal || !there
	})
}

func contestants(in plan.Input) (a, b domain.AlbumPair, ok bool) {
	ps := paired(in)
	i := slices.IndexFunc(ps, func(x domain.AlbumPair) bool { return x.DirPath != ps[0].DirPath })
	if i < 0 {
		return a, b, false
	}
	return ps[0], ps[i], true
}

// B takes the folder too: the directory does not depend on Start, and the
// albums of package gen lie in the folder of their year.
func albumGone(in plan.Input, pa, pb domain.AlbumPair) (plan.Input, bool) {
	gone, _ := shown(in, pa.AlbumID)
	b, _ := shown(in, pb.AlbumID)
	b.Title, b.FolderTitles, b.ParentUUID = gone.Title, gone.FolderTitles, gone.ParentUUID
	if layout.DirFor(b, in.Policies) != pa.DirPath {
		return in, false
	}
	out := in
	out.Snapshot.Albums = slices.DeleteFunc(slices.Clone(in.Snapshot.Albums), func(x domain.Album) bool { return x.UUID == gone.UUID })
	out.Snapshot.Albums[slices.IndexFunc(out.Snapshot.Albums, func(x domain.Album) bool { return x.UUID == b.UUID })] = b
	out.Snapshot.Assets = slices.Clone(in.Snapshot.Assets)
	for i, x := range out.Snapshot.Assets {
		out.Snapshot.Assets[i].AlbumUUIDs = slices.DeleteFunc(slices.Clone(x.AlbumUUIDs), func(u string) bool { return u == gone.UUID })
	}
	out.Fields = fieldsByKey(out.Snapshot)
	return out, true
}

// The album that left is made up: RenamedDirs gives a pair a directory only
// in the folders of its album or under its title, and two albums of package
// gen seldom share a year.
func dirGoneTaken(in plan.Input, pb domain.AlbumPair) (plan.Input, domain.AlbumPair, bool) {
	b, _ := shown(in, pb.AlbumID)
	dir := layout.DirFor(domain.Album{Title: b.Title + " 2", FolderTitles: b.FolderTitles}, in.Policies)
	scan := in.Scans["alpha"]
	if dir == "" || slices.ContainsFunc(in.State.AlbumPairs, func(x domain.AlbumPair) bool { return x.DirPath == dir }) ||
		slices.ContainsFunc(scan, func(e domain.RemoteEntry) bool { return strings.HasPrefix(e.Path+"/", dir+"/") }) ||
		!slices.ContainsFunc(scan, func(e domain.RemoteEntry) bool { return strings.HasPrefix(e.Path, pb.DirPath+"/") }) {
		return in, domain.AlbumPair{}, false
	}
	// The files of package gen carry no hash, and ReadScan follows a moved file
	// only by its hash (MovesByContent).
	scan, links := slices.Clone(scan), slices.Clone(in.State.Links)
	for i, e := range scan {
		if !strings.HasPrefix(e.Path, pb.DirPath+"/") {
			continue
		}
		scan[i].MD5 = "md5 " + e.Path
		for j, l := range links {
			if l.Remote == pb.Remote && l.Root == e.Root && l.Path == e.Path {
				links[j].MD5 = scan[i].MD5
			}
		}
	}
	was := in.State.Albums[slices.IndexFunc(in.State.Albums, func(x domain.Album) bool { return x.ID == pb.AlbumID })]
	last := slices.MaxFunc(in.State.Albums, func(x, y domain.Album) int { return cmp.Compare(x.ID, y.ID) }).ID
	g := domain.Album{ID: last + 1, UUID: "uuid-GONE", Kind: was.Kind, Title: b.Title + " 2", ParentID: was.ParentID, FolderTitles: was.FolderTitles}
	g.Key, g.KeySource = layout.Key(g)
	pg := domain.AlbumPair{AlbumID: g.ID, Remote: pb.Remote, Root: pb.Root, DirPath: dir, CreatedBy: pb.CreatedBy, NamedAfter: g.Key}
	out := in
	out.State.Albums, out.State.Links = append(slices.Clone(in.State.Albums), g), links
	out.State.AlbumPairs = append(slices.Clone(in.State.AlbumPairs), pg)
	w := gen.World{Snapshot: in.Snapshot, Files: scan}.Apply(gen.Action{Side: gen.Remote, Kind: gen.AlbumRename, Path: pb.DirPath, To: dir})
	out.Scans = map[string][]domain.RemoteEntry{"alpha": w.Files}
	return out, pg, true
}

// Without the pair of the album that left, and with its files gone too where
// they still lie there, the same world must give its directory to b, or the
// check of a held directory goes untested. In the cloud the files there are
// those of b, which the check needs.
func claimed(t *testing.T, in plan.Input, gone, b domain.AlbumPair, cloud bool) bool {
	t.Helper()
	in.State.AlbumPairs = slices.DeleteFunc(slices.Clone(in.State.AlbumPairs), func(x domain.AlbumPair) bool { return x.AlbumID == gone.AlbumID })
	if !cloud {
		in.Scans = map[string][]domain.RemoteEntry{"alpha": slices.DeleteFunc(slices.Clone(in.Scans["alpha"]), func(e domain.RemoteEntry) bool {
			return strings.HasPrefix(e.Path+"/", gone.DirPath+"/")
		})}
	}
	p, d, err := plan.Build(in)
	if err != nil {
		t.Fatalf("Build without the pair of the album that left: %v", err)
	}
	return slices.ContainsFunc(after(in, p, d).State.AlbumPairs, func(x domain.AlbumPair) bool {
		return x.AlbumID == b.AlbumID && x.DirPath == gone.DirPath
	})
}

// Fixed seeds rather than rapid.Check: the nightly repeat multiplies the
// checks of rapid, not this test, and genCases stays as it is, so the seeds
// of the properties do not move.
func TestPairDirHeldOnceAfterAlbumGone(t *testing.T) {
	t.Parallel()
	const cases = 100
	var photos, cloud, contested, claims int
	for seed := range cases {
		c := genCases().Example(seed)
		for _, v := range []struct {
			name  string
			cloud bool
		}{{"photos", false}, {"cloud", true}} {
			t.Run(fmt.Sprintf("seed=%d/%s", seed, v.name), func(t *testing.T) {
				var in plan.Input
				var gone, pb domain.AlbumPair
				ok := false
				if v.cloud {
					if ps := paired(c.in); len(ps) > 0 {
						pb = ps[0]
						in, gone, ok = dirGoneTaken(c.in, pb)
					}
				} else if gone, pb, ok = contestants(c.in); ok {
					in, ok = albumGone(c.in, gone, pb)
				}
				if !ok {
					return
				}
				won := claimed(t, in, gone, pb, v.cloud)
				if v.cloud {
					cloud++
					if won {
						claims++
					}
				} else {
					photos++
					if won {
						contested++
					}
				}
				for run := range 2 {
					p, d, err := plan.Build(in)
					if err != nil {
						t.Fatalf("Build of run %d: %v", run, err)
					}
					in = after(in, p, d)
					onePairPerDir(t, in.State.AlbumPairs)
				}
			})
		}
	}
	t.Logf("of %d cases another album takes the directory of an album that left in Photos in %d and in the cloud in %d; without the pair that holds it, the directory goes to the album renamed in Photos in %d and to the album whose files moved there in the cloud in %d",
		cases, photos, cloud, contested, claims)
	if min(photos, cloud, contested, claims) < 10 {
		t.Errorf("want at least 10 cases of each")
	}
}

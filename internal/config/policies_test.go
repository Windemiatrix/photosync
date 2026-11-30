package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
)

func fullConfig(t *testing.T) config.Config {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "full.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, string(data))
}

func TestPolicies(t *testing.T) {
	t.Parallel()
	t.Run("full file", func(t *testing.T) {
		t.Parallel()
		want := domain.Policies{
			Conflict:           domain.ConflictICloudWins,
			Deletes:            domain.DeletesQuarantine,
			DerivedCopy:        domain.DerivedKeepBoth,
			MultiAlbum:         domain.MultiAlbumKeepOthers,
			UnsupportedFormats: domain.UnsupportedRemoteOnly,
			EditedFiles:        domain.EditedQuarantine,
			Hidden:             domain.HiddenSkip,
			Burst:              domain.BurstSelectedOnly,
			DeleteEmptyAlbums:  true,
			AlbumsForPersonal:  false,
			RemotePriority:     []string{"backup", "disk"},
			EditedDirs:         []string{"retouched"},
			SettleMinutes:      5,
			QuarantineKeepDays: 30,
			Templates: domain.Templates{
				Photos: []string{"{YYYY}", "{MM}-{DD} {Description}"},
				Cloud:  []string{"Events", "{YYYY}-{MM}-{DD} {Description}"},
				Names:  "en",
			},
		}
		if got := fullConfig(t).Policies(); !reflect.DeepEqual(got, want) {
			t.Errorf("Policies() = %+v, want %+v", got, want)
		}
	})
	t.Run("remote priority", func(t *testing.T) {
		t.Parallel()
		remotes := []config.Remote{{Name: "a"}, {Name: "b"}}
		tests := []struct {
			name     string
			remotes  []config.Remote
			priority []string
			want     []string
		}{
			{"left out", remotes, nil, []string{"a", "b"}},
			{"left out without remotes", nil, nil, nil},
			{"empty list", remotes, []string{}, []string{}},
			{"one remote", remotes, []string{"b"}, []string{"b"}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				cfg := wantDefaults()
				cfg.Remotes = tt.remotes
				cfg.Sync.RemotePriority = tt.priority
				if got := cfg.Policies().RemotePriority; !reflect.DeepEqual(got, tt.want) {
					t.Errorf("Policies().RemotePriority = %#v, want %#v", got, tt.want)
				}
			})
		}
	})
}

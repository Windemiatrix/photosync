package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
)

// The marker stands for a secret in a file that --config names by mistake; it
// matches no real token format, so that secret scanners stay quiet.
const marker = "not-a-secret-7f3a"

// The keys of photosync are spelled here, while the policies come
// from the domain, which owns them: the package must not be its own oracle.
func wantDefaults() config.Config {
	p := domain.DefaultPolicies()
	return config.Config{
		Library:  "auto",
		Lang:     "ru",
		StateDir: "~/Library/Application Support/photosync",
		Sync: config.Sync{
			PathTemplate:       "{event_path}/{original_name}",
			SettleMinutes:      p.SettleMinutes,
			QuarantineKeepDays: p.QuarantineKeepDays,
			EditedDirs:         p.EditedDirs,
			Templates:          config.Templates{Photos: p.Templates.Photos, Cloud: p.Templates.Cloud},
			Policies: config.Policies{
				Conflict:           p.Conflict,
				DerivedCopy:        p.DerivedCopy,
				MultiAlbum:         p.MultiAlbum,
				UnsupportedFormats: p.UnsupportedFormats,
				EditedFiles:        p.EditedFiles,
				Hidden:             p.Hidden,
				Burst:              p.Burst,
				DeleteEmptyAlbums:  p.DeleteEmptyAlbums,
				AlbumsForPersonal:  p.AlbumsForPersonal,
			},
		},
		Space:    config.Space{MinFreeGB: 20, LocalBudgetGB: 30, Strategy: "pause"},
		Network:  config.Network{AvoidExpensive: true},
		PhotoKit: config.PhotoKit{Parallel: 2},
	}
}

func parse(t *testing.T, data string) config.Config {
	t.Helper()
	cfg, err := config.Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	return cfg
}

func parseErrors(t *testing.T, data string) []config.Error {
	t.Helper()
	cfg, err := config.Parse([]byte(data))
	return configErrors(t, cfg, err)
}

func configErrors(t *testing.T, cfg config.Config, err error) []config.Error {
	t.Helper()
	if err == nil {
		t.Fatal("error = nil, want one")
	}
	if !reflect.DeepEqual(cfg, config.Config{Lang: cfg.Lang}) {
		t.Errorf("Config = %+v, want zero except Lang", cfg)
	}
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error %q holds the value of a key", err)
	}
	errs := []error{err}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		errs = joined.Unwrap()
	}
	got := make([]config.Error, 0, len(errs))
	for _, e := range errs {
		var ce *config.Error
		if !errors.As(e, &ce) {
			t.Fatalf("error %v is not a *config.Error", e)
		}
		if !slices.Contains(config.Codes(), ce.Code) {
			t.Errorf("Code %q is missing from config.Codes()", ce.Code)
		}
		got = append(got, *ce)
	}
	return got
}

// laughs is the billion laughs attack under an unknown key: expanded, its last
// list would hold 9^9 strings.
func laughs() string {
	var b strings.Builder
	b.WriteString("bogus:\n  a: &a [x, x, x, x, x, x, x, x, x]\n")
	for c := 'b'; c <= 'i'; c++ {
		refs := strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*%c, ", c-1), 9), ", ")
		fmt.Fprintf(&b, "  %c: &%c [%s]\n", c, c, refs)
	}
	return b.String()
}

func TestParseFull(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "full.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Library:  "/Users/Shared/Example.photoslibrary",
		Lang:     "en",
		StateDir: "/Users/Shared/Example/state",
		Sync: config.Sync{
			PathTemplate:       "{event_path}/photo-{original_name}",
			Exclude:            []string{"Photos/Personal", "*.tmp"},
			RemotePriority:     []string{"backup", "disk"},
			SettleMinutes:      5,
			QuarantineKeepDays: 30,
			EditedDirs:         []string{"retouched"},
			Templates: config.Templates{
				Photos: []string{"{YYYY}", "{MM}-{DD} {Description}"},
				Cloud:  []string{"Events", "{YYYY}-{MM}-{DD} {Description}"},
				Names:  "en",
			},
			Policies: config.Policies{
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
			},
		},
		Space:    config.Space{MinFreeGB: 50, LocalBudgetGB: 100, Strategy: "pressure"},
		Network:  config.Network{AvoidExpensive: false},
		PhotoKit: config.PhotoKit{Parallel: 4},
		Remotes: []config.Remote{
			{
				Name:    "disk",
				Type:    "yandex",
				Mode:    domain.ModeTwoWay,
				Targets: config.Targets{Shared: "Photos/Shared", Personal: "Photos/Personal"},
				Limits:  config.Limits{Parallel: 16, MaxMbps: 80},
			},
			{
				Name:    "backup",
				Type:    "yandex",
				Mode:    domain.ModeUploadOnly,
				Targets: config.Targets{Personal: "Backup/Photos"},
				Limits:  config.Limits{Parallel: 256},
			},
		},
	}
	if got := parse(t, string(data)); !reflect.DeepEqual(got, want) {
		t.Errorf("Parse() = %+v, want %+v", got, want)
	}
}

func TestParseDefaults(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, data string }{
		{"empty file", ""},
		{"comment only", "# lang: en\n"},
		{"document start", "---\n"},
		{"null document", "~\n"},
		{"empty section", "sync:\n"},
		{"empty string", "lang:\n"},
		{"null string", "lang: null\n"},
		{"null number", "sync:\n  settle_minutes: ~\n"},
		{"null list", "sync:\n  edited_dirs: ~\n"},
		{"empty inner sections", "sync:\n  templates:\n  policies: ~\n"},
		{"empty space", "space:\n"},
		{"empty remotes", "remotes:\n"},
		{"empty sections after sync", "network:\nphotokit: ~\nremotes: null\n"},
		{"null boolean", "network:\n  avoid_expensive: ~\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, want := parse(t, tt.data), wantDefaults(); !reflect.DeepEqual(got, want) {
				t.Errorf("Parse() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestParseOverlay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data string
		change     func(*config.Config)
	}{
		{"one policy", "sync:\n  policies: {conflict: skip}\n", func(c *config.Config) {
			c.Sync.Policies.Conflict = domain.ConflictSkip
		}},
		{"empty list", "sync:\n  edited_dirs: []\n", func(c *config.Config) {
			c.Sync.EditedDirs = []string{}
		}},
		{"alias in a list", "sync:\n  exclude: [&x tmp]\n  edited_dirs: [*x]\n", func(c *config.Config) {
			c.Sync.Exclude = []string{"tmp"}
			c.Sync.EditedDirs = []string{"tmp"}
		}},
		{"document start before the only document", "---\nlang: en\n", func(c *config.Config) {
			c.Lang = "en"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want := wantDefaults()
			tt.change(&want)
			if got := parse(t, tt.data); !reflect.DeepEqual(got, want) {
				t.Errorf("Parse() = %+v, want %+v", got, want)
			}
		})
	}
}

// Repeating a long value through aliases is valid YAML: only the size of the
// file limits it.
func TestParseRepeatedAlias(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 64<<10)
	cfg := parse(t, "sync:\n  exclude: [&x "+long+strings.Repeat(", *x", 1000)+"]\n")
	if len(cfg.Sync.Exclude) != 1001 {
		t.Fatalf("len(Exclude) = %d, want 1001", len(cfg.Sync.Exclude))
	}
	for i, s := range cfg.Sync.Exclude {
		if s != long {
			t.Fatalf("Exclude[%d] has %d bytes, want %d", i, len(s), len(long))
		}
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()
	earlier := "flavor: " + marker + "\n" +
		"full_scan: true\n" +
		"client_id: " + marker + "\n" +
		"client_secret_ref: " + marker + "\n" +
		"token_ref: {account: " + marker + "}\n" +
		"password_ref: {account: " + marker + "}\n" +
		"rest: {url: " + marker + "}\n" +
		"url: https://user:" + marker + "@example.com\n" +
		"endpoint: " + marker + "\n"
	secrets := "client_secret_ref: {account: " + marker + "}\n" +
		"token_ref: " + marker + "\n" +
		"password_ref: " + marker + "\n"
	remote := "remotes:\n" +
		"  - name: disk\n" +
		"    flavor: " + marker + "\n" +
		"    client_id: " + marker + "\n" +
		"    client_secret_ref: " + marker + "\n" +
		"    token_ref: {account: " + marker + "}\n" +
		"    password_ref: " + marker + "\n" +
		"    rest: {url: " + marker + "}\n" +
		"    url: https://user:" + marker + "@example.com\n" +
		"    endpoint: " + marker + "\n"
	tests := []struct {
		name, data string
		want       []config.Error
	}{
		{"key in another case", "Lang: en\nspace:\n  MinFreeGB: 1\n", []config.Error{
			{Key: "Lang", Code: "unknown_key", Line: 1},
			{Key: "space.MinFreeGB", Code: "unknown_key", Line: 3},
		}},
		{"unknown key in the root", "bogus: 1\n", []config.Error{
			{Key: "bogus", Code: "unknown_key", Line: 1},
		}},
		{"unknown key in sync", "sync:\n  bogus: 1\n", []config.Error{
			{Key: "sync.bogus", Code: "unknown_key", Line: 2},
		}},
		{"unknown key in policies", "sync:\n  policies:\n    bogus: x\n", []config.Error{
			{Key: "sync.policies.bogus", Code: "unknown_key", Line: 3},
		}},
		{"unknown key in templates", "sync:\n  templates:\n    bogus: x\n", []config.Error{
			{Key: "sync.templates.bogus", Code: "unknown_key", Line: 3},
		}},
		{"removed untitled_event", "sync:\n  untitled_event: x\n", []config.Error{
			{Key: "sync.untitled_event", Code: "untitled_event_removed", Line: 2},
		}},
		{"removed albums_root", "sync:\n  albums_root: x\n", []config.Error{
			{Key: "sync.albums_root", Code: "albums_root_removed", Line: 2},
		}},
		{"removed album_template", "sync:\n  album_template: x\n", []config.Error{
			{Key: "sync.album_template", Code: "album_template_removed", Line: 2},
		}},
		{"removed nested_separator", "sync:\n  nested_separator: x\n", []config.Error{
			{Key: "sync.nested_separator", Code: "nested_separator_removed", Line: 2},
		}},
		{"removed key outside its section", "untitled_event: x\n", []config.Error{
			{Key: "untitled_event", Code: "unknown_key", Line: 1},
		}},
		{"keys of earlier designs", earlier, []config.Error{
			{Key: "flavor", Code: "unknown_key", Line: 1},
			{Key: "full_scan", Code: "unknown_key", Line: 2},
			{Key: "client_id", Code: "unknown_key", Line: 3},
			{Key: "client_secret_ref", Code: "unknown_key", Line: 4},
			{Key: "token_ref", Code: "unknown_key", Line: 5},
			{Key: "password_ref", Code: "unknown_key", Line: 6},
			{Key: "rest", Code: "unknown_key", Line: 7},
			{Key: "url", Code: "unknown_key", Line: 8},
			{Key: "endpoint", Code: "unknown_key", Line: 9},
		}},
		{"secrets as scalars and sections", secrets, []config.Error{
			{Key: "client_secret_ref", Code: "unknown_key", Line: 1},
			{Key: "token_ref", Code: "unknown_key", Line: 2},
			{Key: "password_ref", Code: "unknown_key", Line: 3},
		}},
		{"token file", `{"access_token": "` + marker + `", "refresh_token": "` + marker + `"}` + "\n", []config.Error{
			{Key: "access_token", Code: "unknown_key", Line: 1},
			{Key: "refresh_token", Code: "unknown_key", Line: 1},
		}},
		{"repeated key in the root", "lang: ru\nlang: en\n", []config.Error{
			{Key: "lang", Code: "duplicate_key", Line: 2},
		}},
		{"repeated key in sync", "sync:\n  exclude: [a]\n  exclude: [b]\n", []config.Error{
			{Key: "sync.exclude", Code: "duplicate_key", Line: 3},
		}},
		{"word for a number", "sync:\n  settle_minutes: ten\n", []config.Error{
			{Key: "sync.settle_minutes", Code: "not_integer", Value: "ten", Line: 2},
		}},
		{"fraction for a number", "sync:\n  settle_minutes: 1.5\n", []config.Error{
			{Key: "sync.settle_minutes", Code: "not_integer", Value: "1.5", Line: 2},
		}},
		{"word for a boolean", "sync:\n  policies:\n    delete_empty_albums: maybe\n", []config.Error{
			{Key: "sync.policies.delete_empty_albums", Code: "not_boolean", Value: "maybe", Line: 3},
		}},
		{"list for a string", "lang: [ru]\n", []config.Error{
			{Key: "lang", Code: "not_string", Line: 1},
		}},
		{"section for a list", "sync:\n  exclude: {a: 1}\n", []config.Error{
			{Key: "sync.exclude", Code: "not_list", Line: 2},
		}},
		{"scalar for a list", "sync:\n  exclude: tmp\n", []config.Error{
			{Key: "sync.exclude", Code: "not_list", Value: "tmp", Line: 2},
		}},
		{"scalar for a section", "sync: 5\n", []config.Error{
			{Key: "sync", Code: "not_section", Value: "5", Line: 1},
		}},
		{"scalar file", "hello\n", []config.Error{
			{Code: "not_section", Line: 1},
		}},
		{"list file", "- a\n", []config.Error{
			{Code: "not_section", Line: 1},
		}},
		{"env file", "KEY=" + marker + "\nOTHER=x\n", []config.Error{
			{Code: "not_section", Line: 1},
		}},
		{"private key file", "-----BEGIN PRIVATE KEY-----\n" + marker + "\n-----END PRIVATE KEY-----\n", []config.Error{
			{Code: "not_section", Line: 1},
		}},
		{"errors in the order of the file", "bogus: 1\nsync:\n  settle_minutes: ten\nlang: [ru]\n", []config.Error{
			{Key: "bogus", Code: "unknown_key", Line: 1},
			{Key: "sync.settle_minutes", Code: "not_integer", Value: "ten", Line: 3},
			{Key: "lang", Code: "not_string", Line: 4},
		}},
		{"keys through an alias", "sync:\n  templates: &t\n    photos: [x]\n    bogus: 1\n  policies: *t\n", []config.Error{
			{Key: "sync.templates.bogus", Code: "unknown_key", Line: 4},
			{Key: "sync.policies.photos", Code: "unknown_key", Line: 3},
			{Key: "sync.policies.bogus", Code: "unknown_key", Line: 4},
		}},
		{"merge key", "sync:\n  templates: &t\n    photos: [x]\n  policies:\n    <<: *t\n", []config.Error{
			{Key: "sync.policies.<<", Code: "unknown_key", Line: 5},
		}},
		{"alias to its own section", "sync: &s\n  templates: *s\n", []config.Error{
			{Key: "sync.templates.templates", Code: "unknown_key", Line: 2},
		}},
		{"empty key", "\"\": 1\n", []config.Error{
			{Code: "unknown_key", Line: 1},
		}},
		{"complex key", "? [a]\n: 1\n", []config.Error{
			{Code: "unknown_key", Line: 1},
		}},
		{"alias as a key", "library: &lang lang\n*lang : en\n", []config.Error{
			{Key: "lang", Code: "unknown_key", Line: 2},
		}},
		{"null tag on a section", "sync: !!null {bogus: 1}\n", []config.Error{
			{Key: "sync.bogus", Code: "unknown_key", Line: 1},
		}},
		{"billion laughs under an unknown key", laughs(), []config.Error{
			{Key: "bogus", Code: "unknown_key", Line: 1},
		}},
		{"billion laughs in a list", laughs() + "sync:\n  exclude: *i\n", []config.Error{
			{Key: "bogus", Code: "unknown_key", Line: 1},
			{Key: "sync.exclude", Code: "not_list", Line: 12},
		}},
		{"unknown key in space", "space:\n  bogus: 1\n", []config.Error{
			{Key: "space.bogus", Code: "unknown_key", Line: 2},
		}},
		{"unknown key in network", "network:\n  bogus: 1\n", []config.Error{
			{Key: "network.bogus", Code: "unknown_key", Line: 2},
		}},
		{"unknown key in photokit", "photokit:\n  bogus: 1\n", []config.Error{
			{Key: "photokit.bogus", Code: "unknown_key", Line: 2},
		}},
		{"unknown key in a remote", "remotes:\n  - name: disk\n    bogus: 1\n", []config.Error{
			{Key: "remotes[0].bogus", Code: "unknown_key", Line: 3},
		}},
		{"unknown key in the limits of the second remote", "remotes:\n  - name: a\n  - name: b\n    limits:\n      bogus: 1\n", []config.Error{
			{Key: "remotes[1].limits.bogus", Code: "unknown_key", Line: 5},
		}},
		{"unknown key in targets", "remotes:\n  - targets: {bogus: x}\n", []config.Error{
			{Key: "remotes[0].targets.bogus", Code: "unknown_key", Line: 2},
		}},
		{"keys of earlier designs in a remote", remote, []config.Error{
			{Key: "remotes[0].flavor", Code: "unknown_key", Line: 3},
			{Key: "remotes[0].client_id", Code: "unknown_key", Line: 4},
			{Key: "remotes[0].client_secret_ref", Code: "unknown_key", Line: 5},
			{Key: "remotes[0].token_ref", Code: "unknown_key", Line: 6},
			{Key: "remotes[0].password_ref", Code: "unknown_key", Line: 7},
			{Key: "remotes[0].rest", Code: "unknown_key", Line: 8},
			{Key: "remotes[0].url", Code: "unknown_key", Line: 9},
			{Key: "remotes[0].endpoint", Code: "unknown_key", Line: 10},
		}},
		{"repeated key in a remote", "remotes:\n  - name: a\n    name: b\n", []config.Error{
			{Key: "remotes[0].name", Code: "duplicate_key", Line: 3},
		}},
		{"keys of a remote through an alias", "remotes:\n  - &r {name: a, bogus: 1}\n  - *r\n", []config.Error{
			{Key: "remotes[0].bogus", Code: "unknown_key", Line: 2},
			{Key: "remotes[1].bogus", Code: "unknown_key", Line: 2},
		}},
		{"section for remotes", "remotes: {name: a}\n", []config.Error{
			{Key: "remotes", Code: "not_list", Line: 1},
		}},
		{"scalar for a remote", "remotes: [x]\n", []config.Error{
			{Key: "remotes[0]", Code: "not_section", Value: "x", Line: 1},
		}},
		{"list for a mode", "remotes:\n  - mode: [two-way]\n", []config.Error{
			{Key: "remotes[0].mode", Code: "not_string", Line: 2},
		}},
		{"word for parallel", "remotes:\n  - limits: {parallel: many}\n", []config.Error{
			{Key: "remotes[0].limits.parallel", Code: "not_integer", Value: "many", Line: 2},
		}},
		{"fraction for max_mbps", "remotes:\n  - limits: {max_mbps: 0.5}\n", []config.Error{
			{Key: "remotes[0].limits.max_mbps", Code: "not_integer", Value: "0.5", Line: 2},
		}},
		{"fraction for gigabytes", "space:\n  min_free_gb: 2.5\n", []config.Error{
			{Key: "space.min_free_gb", Code: "not_integer", Value: "2.5", Line: 2},
		}},
		{"word for avoid_expensive", "network:\n  avoid_expensive: sometimes\n", []config.Error{
			{Key: "network.avoid_expensive", Code: "not_boolean", Value: "sometimes", Line: 2},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := parseErrors(t, tt.data); !slices.Equal(got, tt.want) {
				t.Errorf("Parse() errors = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseRemotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data string
		want       []config.Remote
	}{
		{"no limits", "remotes:\n  - name: disk\n    type: yandex\n    mode: upload-only\n", []config.Remote{
			{Name: "disk", Type: "yandex", Mode: domain.ModeUploadOnly, Limits: config.Limits{Parallel: 256}},
		}},
		{"only max_mbps", "remotes:\n  - limits: {max_mbps: 5}\n", []config.Remote{
			{Limits: config.Limits{Parallel: 256, MaxMbps: 5}},
		}},
		{"empty limits", "remotes:\n  - limits:\n", []config.Remote{
			{Limits: config.Limits{Parallel: 256}},
		}},
		// Validation rejects 0; reading it as the default would hide what the user wrote.
		{"explicit zero", "remotes:\n  - limits: {parallel: 0}\n", []config.Remote{
			{Limits: config.Limits{Parallel: 0}},
		}},
		{"each item", "remotes:\n  - name: a\n    limits: {parallel: 8}\n  - name: b\n", []config.Remote{
			{Name: "a", Limits: config.Limits{Parallel: 8}},
			{Name: "b", Limits: config.Limits{Parallel: 256}},
		}},
		{"alias", "remotes:\n  - &r {name: a, limits: {max_mbps: 5}}\n  - *r\n", []config.Remote{
			{Name: "a", Limits: config.Limits{Parallel: 256, MaxMbps: 5}},
			{Name: "a", Limits: config.Limits{Parallel: 256, MaxMbps: 5}},
		}},
		{"empty list", "remotes: []\n", []config.Remote{}},
		{"null item", "remotes: [~]\n", []config.Remote{{Limits: config.Limits{Parallel: 256}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want := wantDefaults()
			want.Remotes = tt.want
			if got := parse(t, tt.data); !reflect.DeepEqual(got, want) {
				t.Errorf("Parse() = %+v, want %+v", got, want)
			}
		})
	}
}

func keys(indent string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%sk%03d: 1\n", indent, i)
	}
	return b.String()
}

func unknownKeys(prefix string, n, line int) []config.Error {
	errs := make([]config.Error, 0, n)
	for i := range n {
		errs = append(errs, config.Error{Key: fmt.Sprintf("%sk%03d", prefix, i), Code: "unknown_key", Line: line + i})
	}
	return errs
}

func TestParseErrorLimit(t *testing.T) {
	t.Parallel()
	scalars := make([]config.Error, 0, 100)
	for i := range 100 {
		scalars = append(scalars, config.Error{Key: fmt.Sprintf("remotes[%d]", i), Code: "not_section", Value: "x", Line: 1})
	}
	tests := []struct {
		name, data string
		want       []config.Error
	}{
		{"one section", "sync:\n" + keys("  ", 150), unknownKeys("sync.", 100, 2)},
		{
			"a section and its alias",
			"sync:\n  templates: &t\n" + keys("    ", 60) + "  policies: *t\n",
			append(unknownKeys("sync.templates.", 60, 3), unknownKeys("sync.policies.", 40, 3)...),
		},
		// Without one count for the whole file, 10^3 aliases of a remote with
		// 10^3 unknown keys would give 10^6 errors from a file of 20 KB.
		{
			"a remote repeated by alias",
			"remotes:\n  - &r\n" + keys("    ", 1000) + strings.Repeat("  - *r\n", 999),
			unknownKeys("remotes[0].", 100, 3),
		},
		{"scalars for remotes", "remotes: [" + strings.Repeat("x, ", 199) + "x]\n", scalars},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := parseErrors(t, tt.data)
			if len(got) != len(tt.want) {
				t.Fatalf("Parse() gave %d errors, want %d", len(got), len(tt.want))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Parse() errors = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func writeFile(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func padded(size int) string {
	head := "lang: en\n# "
	return head + strings.Repeat("x", size-len(head))
}

func TestLoad(t *testing.T) {
	t.Parallel()
	tooLarge := []config.Error{{Code: "too_large", Value: "1048576"}}
	t.Run("exactly the limit", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(writeFile(t, padded(1<<20)))
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		want := wantDefaults()
		want.Lang = "en"
		if !reflect.DeepEqual(cfg, want) {
			t.Errorf("Load() = %+v, want %+v", cfg, want)
		}
	})
	t.Run("one byte over the limit", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(writeFile(t, padded(1<<20+1)))
		if got := configErrors(t, cfg, err); !slices.Equal(got, tooLarge) {
			t.Errorf("Load() errors = %+v, want %+v", got, tooLarge)
		}
	})
	t.Run("endless source", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load("/dev/zero")
		if got := configErrors(t, cfg, err); !slices.Equal(got, tooLarge) {
			t.Errorf("Load() errors = %+v, want %+v", got, tooLarge)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(filepath.Join(t.TempDir(), "config.yaml"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Load() error = %v, want fs.ErrNotExist", err)
		}
		var ce *config.Error
		if errors.As(err, &ce) {
			t.Errorf("Load() error %v is a *config.Error", err)
		}
		if !reflect.DeepEqual(cfg, config.Config{}) {
			t.Errorf("Load() Config = %+v, want zero", cfg)
		}
	})
	t.Run("directory", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(t.TempDir())
		if err == nil {
			t.Fatal("Load() error = nil, want one")
		}
		var ce *config.Error
		if errors.As(err, &ce) {
			t.Errorf("Load() error %v is a *config.Error", err)
		}
		var pe *fs.PathError
		if !errors.As(err, &pe) {
			t.Errorf("Load() error %v does not wrap an *fs.PathError", err)
		}
		if !reflect.DeepEqual(cfg, config.Config{}) {
			t.Errorf("Load() Config = %+v, want zero", cfg)
		}
	})
	t.Run("faulty file", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(writeFile(t, "lang: en\nbogus: "+marker+"\n"))
		want := []config.Error{{Key: "bogus", Code: "unknown_key", Line: 2}}
		if got := configErrors(t, cfg, err); !slices.Equal(got, want) {
			t.Errorf("Load() errors = %+v, want %+v", got, want)
		}
	})
	t.Run("valid file", func(t *testing.T) {
		t.Parallel()
		cfg, err := config.Load(writeFile(t, "lang: en\nphotokit:\n  parallel: 4\n"))
		if err != nil {
			t.Fatalf("Load() error: %v", err)
		}
		want := wantDefaults()
		want.Lang = "en"
		want.PhotoKit.Parallel = 4
		if !reflect.DeepEqual(cfg, want) {
			t.Errorf("Load() = %+v, want %+v", cfg, want)
		}
	})
}

func TestParseWhole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data, code string
		line             int
	}{
		{"second document", "lang: ru\n---\nlang: en\n", "multiple_documents", 2},
		{"secret in the second document", "lang: ru\n---\npassword_ref: " + marker + "\n", "multiple_documents", 2},
		{"unclosed list", "sync: [\n", "syntax", 1},
		// The parser names the line where it gave up on the enclosing node, at
		// or before the fault; these rows catch a change of that in the library.
		{"broken indent", "lang: ru\nsync:\n  edited_dirs: []\n settle_minutes: 1\n", "syntax", 3},
		{"unclosed list in the middle", "lang: ru\nexclude: [a\nlang: en\n", "syntax", 1},
		{"tab", "lang: ru\nsync:\n\tlang: x\n", "syntax", 3},
		{"secret before a colon", "lang: ru\na: " + marker + ": b\n", "syntax", 2},
		{"secret in an unclosed list", "exclude: [" + marker + "\n", "syntax", 1},
		{"undefined anchor", "password_ref: *" + marker + "\n", "syntax", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := parseErrors(t, tt.data)
			if len(got) != 1 {
				t.Fatalf("Parse() errors = %+v, want one", got)
			}
			e := got[0]
			if e.Code != tt.code || e.Key != "" || e.Value != "" {
				t.Errorf("Parse() error = %+v, want Code %q, no Key and no Value", e, tt.code)
			}
			if e.Line != tt.line {
				t.Errorf("Parse() error line = %d, want %d", e.Line, tt.line)
			}
		})
	}
}

// The Config of an error of keys holds the Lang of the file and nothing else:
// the other fields have not been through Validate. The language is not checked.
func TestParseLang(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, data, want string }{
		{"unknown key after lang", "lang: en\nbogus: 1\n", "en"},
		{"unknown key before lang", "bogus: 1\nlang: en\n", "en"},
		{"language not checked", "lang: de\nbogus: 1\n", "de"},
		{"upper case as read", "lang: EN\nbogus: 1\n", "EN"},
		{"other fields read", "lang: en\nsync:\n  settle_minutes: 7\nbogus: 1\n", "en"},
		{"removed key", "lang: en\nsync:\n  albums_root: x\n", "en"},
		{"wrong kind of another key", "lang: en\nsync:\n  settle_minutes: ten\n", "en"},
		{"duplicate of another key", "lang: en\nspace:\n  min_free_gb: 1\n  min_free_gb: 2\n", "en"},
		{"repeated lang, first wins", "lang: en\nlang: ru\n", "en"},
		{"repeated lang, first wins, ru first", "lang: ru\nlang: en\n", "ru"},
		{"no lang", "bogus: 1\n", "ru"},
		{"empty lang", "lang:\nbogus: 1\n", "ru"},
		{"null lang", "lang: null\nbogus: 1\n", "ru"},
		{"list for lang", "lang: [en]\nbogus: 1\n", "ru"},
		{"section for lang", "lang: {en: 1}\n", "ru"},
		{"scalar file", "hello\n", "ru"},
		{"lang after the 100th error", keys("", 100) + "lang: en\n", "ru"},
		{"lang before the 100th error", keys("", 99) + "lang: en\nlast: 1\n", "en"},
		{"lang in the first 100 of 150", "lang: en\n" + keys("", 150), "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Parse([]byte(tt.data))
			if err == nil {
				t.Fatal("Parse() error = nil, want one")
			}
			if want := (config.Config{Lang: tt.want}); !reflect.DeepEqual(cfg, want) {
				t.Errorf("Parse() Config = %+v, want %+v", cfg, want)
			}
		})
	}
}

// An error of the whole file leaves nothing to read, the Lang included.
func TestParseWholeIsZero(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, data string }{
		{"syntax", "lang: en\nsync: [\n"},
		{"tab", "lang: en\nsync:\n\tlang: x\n"},
		{"undefined anchor", "lang: en\nx: *nope\n"},
		{"second document", "lang: en\n---\nlang: en\n"},
		{"second document of another key", "lang: en\n---\nbogus: 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Parse([]byte(tt.data))
			if err == nil {
				t.Fatal("Parse() error = nil, want one")
			}
			if !reflect.DeepEqual(cfg, config.Config{}) {
				t.Errorf("Parse() Config = %+v, want zero", cfg)
			}
		})
	}
}

func TestLoadLang(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path func(t *testing.T) string
		want config.Config
	}{
		{"unknown key", func(t *testing.T) string { return writeFile(t, "lang: en\nbogus: "+marker+"\n") }, config.Config{Lang: "en"}},
		{"unknown key, no lang", func(t *testing.T) string { return writeFile(t, "bogus: 1\n") }, config.Config{Lang: "ru"}},
		{"syntax", func(t *testing.T) string { return writeFile(t, "lang: en\nsync: [\n") }, config.Config{}},
		{"second document", func(t *testing.T) string { return writeFile(t, "lang: en\n---\nlang: en\n") }, config.Config{}},
		{"too large", func(t *testing.T) string { return writeFile(t, padded(1<<20+1)) }, config.Config{}},
		{"missing file", func(t *testing.T) string { return filepath.Join(t.TempDir(), "config.yaml") }, config.Config{}},
		{"directory", func(t *testing.T) string { return t.TempDir() }, config.Config{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.Load(tt.path(t))
			if err == nil {
				t.Fatal("Load() error = nil, want one")
			}
			if !reflect.DeepEqual(cfg, tt.want) {
				t.Errorf("Load() Config = %+v, want %+v", cfg, tt.want)
			}
		})
	}
}

func TestErrorString(t *testing.T) {
	t.Parallel()
	err := &config.Error{Key: "sync.settle_minutes", Code: "not_integer", Value: "ten", Line: 3}
	want := `config: not_integer: key "sync.settle_minutes", line 3, value "ten"`
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

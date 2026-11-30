package config_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
)

func valid() config.Config {
	cfg := wantDefaults()
	cfg.Sync.Policies.Deletes = domain.DeletesQuarantine
	return cfg
}

func fault(key, code, value string) []config.Error {
	return []config.Error{{Key: key, Code: code, Value: value}}
}

func checkValidate(t *testing.T, cfg config.Config, want []config.Error) {
	t.Helper()
	err := cfg.Validate()
	if len(want) == 0 {
		if err != nil {
			t.Errorf("Validate() error = %v, want nil", err)
		}
		return
	}
	if got := configErrors(t, config.Config{}, err); !slices.Equal(got, want) {
		t.Errorf("Validate() errors = %+v, want %+v", got, want)
	}
}

func cloudText(x string) []string {
	return []string{"{YYYY}", "{MM}-{DD} " + x + " {Description}"}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*config.Config)
		want   []config.Error
	}{
		{"base", func(*config.Config) {}, nil},
		{"conflict", func(c *config.Config) { c.Sync.Policies.Conflict = "bogus" }, fault("sync.policies.conflict", "conflict_invalid", "bogus")},
		{"deletes missing", func(c *config.Config) { c.Sync.Policies.Deletes = "" }, fault("sync.policies.deletes", "deletes_invalid", "")},
		{"deletes case", func(c *config.Config) { c.Sync.Policies.Deletes = "Quarantine" }, fault("sync.policies.deletes", "deletes_invalid", "Quarantine")},
		{"derived_copy", func(c *config.Config) { c.Sync.Policies.DerivedCopy = "bogus" }, fault("sync.policies.derived_copy", "derived_copy_invalid", "bogus")},
		{"multi_album", func(c *config.Config) { c.Sync.Policies.MultiAlbum = "bogus" }, fault("sync.policies.multi_album", "multi_album_invalid", "bogus")},
		{"unsupported_formats", func(c *config.Config) { c.Sync.Policies.UnsupportedFormats = "bogus" }, fault("sync.policies.unsupported_formats", "unsupported_formats_invalid", "bogus")},
		{"edited_files", func(c *config.Config) { c.Sync.Policies.EditedFiles = "bogus" }, fault("sync.policies.edited_files", "edited_files_invalid", "bogus")},
		{"hidden", func(c *config.Config) { c.Sync.Policies.Hidden = "bogus" }, fault("sync.policies.hidden", "hidden_invalid", "bogus")},
		{"burst", func(c *config.Config) { c.Sync.Policies.Burst = "bogus" }, fault("sync.policies.burst", "burst_invalid", "bogus")},
		{"settle_minutes negative", func(c *config.Config) { c.Sync.SettleMinutes = -1 }, fault("sync.settle_minutes", "settle_minutes_invalid", "-1")},
		{"settle_minutes zero", func(c *config.Config) { c.Sync.SettleMinutes = 0 }, nil},
		{"settle_minutes at the limit", func(c *config.Config) { c.Sync.SettleMinutes = 525600 }, nil},
		{"settle_minutes over the limit", func(c *config.Config) { c.Sync.SettleMinutes = 525601 }, fault("sync.settle_minutes", "settle_minutes_invalid", "525601")},
		{"quarantine_keep_days zero", func(c *config.Config) { c.Sync.QuarantineKeepDays = 0 }, fault("sync.quarantine_keep_days", "quarantine_keep_days_invalid", "0")},
		{"quarantine_keep_days one", func(c *config.Config) { c.Sync.QuarantineKeepDays = 1 }, nil},
		{"quarantine_keep_days at the limit", func(c *config.Config) { c.Sync.QuarantineKeepDays = 36500 }, nil},
		{"quarantine_keep_days over the limit", func(c *config.Config) { c.Sync.QuarantineKeepDays = 36501 }, fault("sync.quarantine_keep_days", "quarantine_keep_days_invalid", "36501")},
		{"names unknown", func(c *config.Config) { c.Sync.Templates.Names = "de" }, fault("sync.templates.names", "names_invalid", "de")},
		{"names missing", func(c *config.Config) {
			c.Sync.Templates.Photos = []string{"{year}", "{month} {DD} {Description}"}
		}, fault("sync.templates.names", "names_invalid", "")},
		{"names given", func(c *config.Config) {
			c.Sync.Templates.Photos = []string{"{year}", "{month} {DD} {Description}"}
			c.Sync.Templates.Names = "en"
		}, nil},
		{"photos unknown field", func(c *config.Config) {
			c.Sync.Templates.Photos = []string{"{YYYY}", "{MM}/{DD} {Bogus}"}
		}, fault("sync.templates.photos[1]", "template_unknown_field", "{Bogus}")},
		{"cloud empty level", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "", "{MM}-{DD} - {Description}"}
		}, fault("sync.templates.cloud[1]", "template_empty_level", "")},
		{"cloud missing field", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}-{DD}"}
		}, fault("sync.templates.cloud", "template_missing_field", "{Description}")},
		{"photos repeated field", func(c *config.Config) {
			c.Sync.Templates.Photos = []string{"{YYYY}", "{MM}/{DD} {year} {Description}"}
		}, fault("sync.templates.photos[1]", "template_repeated_field", "{year}")},
		{"cloud adjacent fields", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}{DD} - {Description}"}
		}, fault("sync.templates.cloud[1]", "template_adjacent_fields", "{DD}")},
		{"cloud digit after number", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}-{DD}1 {Description}"}
		}, fault("sync.templates.cloud[1]", "template_digit_after_number", "1 ")},
		{"cloud description place", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{Description} {YYYY}", "{MM}-{DD}"}
		}, fault("sync.templates.cloud[0]", "template_description_place", "{Description}")},
		{"cloud slash", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}/{DD} - {Description}"}
		}, fault("sync.templates.cloud[1]", "template_slash", "/")},
		{"cloud dot and space inside", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}-{DD}. {Description}"}
		}, nil},
		{"cloud level of text only", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"Events", "{YYYY}-{MM}-{DD} {Description}"}
		}, nil},
		{"cloud reserved name", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"CON", "{YYYY}-{MM}-{DD} {Description}"}
		}, fault("sync.templates.cloud[0]", "cloud_template_char", "CON")},
		{"cloud trailing dot", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{"{YYYY}.", "{MM}-{DD} - {Description}"}
		}, fault("sync.templates.cloud[0]", "cloud_template_char", ".")},
		{"cloud leading dot", func(c *config.Config) {
			c.Sync.Templates.Cloud = []string{".{YYYY}", "{MM}-{DD} - {Description}"}
		}, fault("sync.templates.cloud[0]", "cloud_template_char", ".")},
		{"photos colon", func(c *config.Config) {
			c.Sync.Templates.Photos = []string{"{YYYY}", "{MM}/{DD} : {Description}"}
		}, nil},
		{"edited_dirs colon", func(c *config.Config) {
			c.Sync.EditedDirs = []string{"edited", "a:b"}
		}, fault("sync.edited_dirs[1]", "edited_dirs_invalid", "a:b")},
	}
	for _, x := range []string{`\`, ":", "*", "?", `"`, "<", ">", "|", "\x01", "\t"} {
		tests = append(tests, struct {
			name   string
			change func(*config.Config)
			want   []config.Error
		}{"cloud char " + x, func(c *config.Config) {
			c.Sync.Templates.Cloud = cloudText(x)
		}, fault("sync.templates.cloud[1]", "cloud_template_char", " "+x+" ")})
	}
	for _, d := range []string{"", ".", "edited ", "CON"} {
		tests = append(tests, struct {
			name   string
			change func(*config.Config)
			want   []config.Error
		}{"edited_dirs " + d, func(c *config.Config) {
			c.Sync.EditedDirs = []string{d}
		}, fault("sync.edited_dirs[0]", "edited_dirs_invalid", d)})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			tt.change(&cfg)
			checkValidate(t, cfg, tt.want)
		})
	}
}

func TestValidateMany(t *testing.T) {
	t.Parallel()
	cfg := valid()
	cfg.Sync.Policies.Conflict = "bogus"
	cfg.Sync.QuarantineKeepDays = 36501
	cfg.Sync.EditedDirs = []string{"a:b"}
	cfg.Sync.Templates.Cloud = []string{"{YYYY}", "{MM}/{DD} - {Description}"}
	want := []config.Error{
		{Key: "sync.policies.conflict", Code: "conflict_invalid", Value: "bogus"},
		{Key: "sync.quarantine_keep_days", Code: "quarantine_keep_days_invalid", Value: "36501"},
		{Key: "sync.edited_dirs[0]", Code: "edited_dirs_invalid", Value: "a:b"},
		{Key: "sync.templates.cloud[1]", Code: "template_slash", Value: "/"},
	}
	err := cfg.Validate()
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != len(want) {
		t.Fatalf("Validate() error = %v, want a join of %d errors", err, len(want))
	}
	if got := configErrors(t, config.Config{}, err); !slices.Equal(got, want) {
		t.Errorf("Validate() errors = %+v, want %+v", got, want)
	}
}

func TestValidateDefaults(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cfg  config.Config
		want []config.Error
	}{
		{"empty file", parse(t, ""), fault("sync.policies.deletes", "deletes_invalid", "")},
		{"deletes given", parse(t, "sync: {policies: {deletes: none}}"), nil},
		{"full file", fullConfig(t), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			checkValidate(t, tt.cfg, tt.want)
		})
	}
}

func TestValidateRemotePriority(t *testing.T) {
	t.Parallel()
	cfg := valid()
	cfg.Remotes = []config.Remote{remote("a"), remote("b")}
	checkValidate(t, cfg, nil)
}

func TestValidateSettings(t *testing.T) {
	t.Parallel()
	two := func(c *config.Config) {
		c.Remotes = []config.Remote{remote("a"), remote("b")}
		c.Remotes[0].Mode = domain.ModeTwoWay
	}
	onePath := func(tmpl string) func(*config.Config) {
		return func(c *config.Config) {
			c.Remotes = []config.Remote{remote("disk")}
			c.Sync.PathTemplate = tmpl
		}
	}
	tests := []struct {
		name   string
		change func(*config.Config)
		want   []config.Error
	}{
		{"library absolute", func(c *config.Config) { c.Library = "/Users/Shared/X.photoslibrary" }, nil},
		{"library home", func(c *config.Config) { c.Library = "~/Pictures/X.photoslibrary" }, nil},
		{"library empty", func(c *config.Config) { c.Library = "" }, fault("library", "library_invalid", "")},
		{"library Auto", func(c *config.Config) { c.Library = "Auto" }, fault("library", "library_invalid", "Auto")},
		{"library relative", func(c *config.Config) { c.Library = "Pictures/X" }, fault("library", "library_invalid", "Pictures/X")},
		{"library tilde", func(c *config.Config) { c.Library = "~" }, fault("library", "library_invalid", "~")},
		{"lang en", func(c *config.Config) { c.Lang = "en" }, nil},
		{"lang empty", func(c *config.Config) { c.Lang = "" }, fault("lang", "lang_invalid", "")},
		{"lang de", func(c *config.Config) { c.Lang = "de" }, fault("lang", "lang_invalid", "de")},
		{"lang RU", func(c *config.Config) { c.Lang = "RU" }, fault("lang", "lang_invalid", "RU")},
		{"state_dir absolute", func(c *config.Config) { c.StateDir = "/var/x" }, nil},
		{"state_dir home", func(c *config.Config) { c.StateDir = "~/x" }, nil},
		{"state_dir empty", func(c *config.Config) { c.StateDir = "" }, fault("state_dir", "state_dir_invalid", "")},
		{"state_dir relative", func(c *config.Config) { c.StateDir = "state" }, fault("state_dir", "state_dir_invalid", "state")},
		{"state_dir tilde", func(c *config.Config) { c.StateDir = "~" }, fault("state_dir", "state_dir_invalid", "~")},
		{"path_template unclosed", func(c *config.Config) { c.Sync.PathTemplate = "{bad" }, fault("sync.path_template", "path_template_syntax", "{bad")},
		{"path_template comma", func(c *config.Config) { c.Sync.PathTemplate = "{event_path}/IMG, {original_name}" }, fault("sync.path_template", "path_template_syntax", "{event_path}/IMG, {original_name}")},
		{"path_template question mark", func(c *config.Config) { c.Sync.PathTemplate = "{event_path}/what?{original_name}" }, fault("sync.path_template", "path_template_syntax", "{event_path}/what?{original_name}")},
		{"path_template without event_path", onePath("{original_name}"), fault("sync.path_template", "path_template_mode", "{original_name}")},
		{"path_template second slash", onePath("{event_path}/a/{original_name}"), fault("sync.path_template", "path_template_mode", "{event_path}/a/{original_name}")},
		{"path_template empty", onePath(""), fault("sync.path_template", "path_template_mode", "")},
		{"path_template default", onePath("{event_path}/{original_name}"), nil},
		{"path_template prefix in name", onePath("{event_path}/photo-{original_name}"), nil},
		{"path_template without remotes", func(c *config.Config) { c.Sync.PathTemplate = "{original_name}" }, nil},
		{"path_template two modes one error", func(c *config.Config) {
			two(c)
			c.Sync.PathTemplate = "{original_name}"
		}, fault("sync.path_template", "path_template_mode", "{original_name}")},
		{"path_template unknown mode", func(c *config.Config) {
			onePath("{original_name}")(c)
			c.Remotes[0].Mode = ""
		}, fault("remotes[0].mode", "remote_mode_invalid", "")},
		{"priority nil", func(c *config.Config) { two(c); c.Sync.RemotePriority = nil }, nil},
		{"priority empty", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{} }, nil},
		{"priority all", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{"b", "a"} }, nil},
		{"priority partial", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{"b"} }, nil},
		{"priority foreign", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{"c"} }, fault("sync.remote_priority[0]", "remote_priority_invalid", "c")},
		{"priority repeated", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{"a", "a"} }, fault("sync.remote_priority[1]", "remote_priority_invalid", "a")},
		{"priority foreign and repeated", func(c *config.Config) { two(c); c.Sync.RemotePriority = []string{"a", "c", "a"} }, []config.Error{
			{Key: "sync.remote_priority[1]", Code: "remote_priority_invalid", Value: "c"},
			{Key: "sync.remote_priority[2]", Code: "remote_priority_invalid", Value: "a"},
		}},
		{"priority without remotes", func(c *config.Config) { c.Sync.RemotePriority = []string{"a"} }, fault("sync.remote_priority[0]", "remote_priority_invalid", "a")},
		{"duplicate names without priority", func(c *config.Config) {
			c.Remotes = []config.Remote{remote("a"), remote("a")}
			c.Sync.RemotePriority = nil
		}, fault("remotes[1].name", "remote_name_duplicate", "a")},
		{"min_free_gb zero", func(c *config.Config) { c.Space.MinFreeGB = 0 }, nil},
		{"min_free_gb at the limit", func(c *config.Config) { c.Space.MinFreeGB = 1000000 }, nil},
		{"min_free_gb negative", func(c *config.Config) { c.Space.MinFreeGB = -1 }, fault("space.min_free_gb", "min_free_gb_invalid", "-1")},
		{"min_free_gb over the limit", func(c *config.Config) { c.Space.MinFreeGB = 1000001 }, fault("space.min_free_gb", "min_free_gb_invalid", "1000001")},
		{"local_budget_gb one", func(c *config.Config) { c.Space.LocalBudgetGB = 1 }, nil},
		{"local_budget_gb at the limit", func(c *config.Config) { c.Space.LocalBudgetGB = 1000000 }, nil},
		{"local_budget_gb zero", func(c *config.Config) { c.Space.LocalBudgetGB = 0 }, fault("space.local_budget_gb", "local_budget_gb_invalid", "0")},
		{"local_budget_gb over the limit", func(c *config.Config) { c.Space.LocalBudgetGB = 1000001 }, fault("space.local_budget_gb", "local_budget_gb_invalid", "1000001")},
		{"strategy pressure", func(c *config.Config) { c.Space.Strategy = "pressure" }, nil},
		{"strategy rebuild_library", func(c *config.Config) { c.Space.Strategy = "rebuild_library" }, nil},
		{"strategy empty", func(c *config.Config) { c.Space.Strategy = "" }, fault("space.strategy", "strategy_invalid", "")},
		{"strategy Pause", func(c *config.Config) { c.Space.Strategy = "Pause" }, fault("space.strategy", "strategy_invalid", "Pause")},
		{"photokit parallel one", func(c *config.Config) { c.PhotoKit.Parallel = 1 }, nil},
		{"photokit parallel 1024", func(c *config.Config) { c.PhotoKit.Parallel = 1024 }, nil},
		{"photokit parallel zero", func(c *config.Config) { c.PhotoKit.Parallel = 0 }, fault("photokit.parallel", "photokit_parallel_invalid", "0")},
		{"photokit parallel 1025", func(c *config.Config) { c.PhotoKit.Parallel = 1025 }, fault("photokit.parallel", "photokit_parallel_invalid", "1025")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			tt.change(&cfg)
			checkValidate(t, cfg, tt.want)
		})
	}
}

func TestValidateExclude(t *testing.T) {
	t.Parallel()
	good := []string{"_sync", "/_sync/", "_sync/", "*/черновики", "*/*/*.tmp", "Photos/Personal", "*.tmp", "[2019] Trip", `\[2019\] Trip`, ".hidden", "~/x"}
	bad := []string{"", "/", "//", "///", "a//b", "//a", "a//", ".", "./a", "a/..", "..", "/../", "a\tb", "a\x7f", "a" + string(rune(0x85)), "[a", `a\`, `a\/`, `a\/b`, "[a/b]", "x/[]"}
	for _, p := range good {
		t.Run("good "+p, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			cfg.Sync.Exclude = []string{p}
			checkValidate(t, cfg, nil)
		})
	}
	for _, p := range bad {
		t.Run("bad "+p, func(t *testing.T) {
			t.Parallel()
			cfg := valid()
			cfg.Sync.Exclude = []string{p}
			checkValidate(t, cfg, fault("sync.exclude[0]", "exclude_invalid", p))
		})
	}
	t.Run("all good in one list", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		cfg.Sync.Exclude = good
		checkValidate(t, cfg, nil)
	})
	t.Run("only bad items reported", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		cfg.Sync.Exclude = []string{"ok", "[a", "", "b"}
		checkValidate(t, cfg, []config.Error{
			{Key: "sync.exclude[1]", Code: "exclude_invalid", Value: "[a"},
			{Key: "sync.exclude[2]", Code: "exclude_invalid", Value: ""},
		})
	})
	t.Run("control characters are escaped in the message", func(t *testing.T) {
		t.Parallel()
		for _, p := range []string{"a\tb", "a\x7f", "a" + string(rune(0x85))} {
			cfg := valid()
			cfg.Sync.Exclude = []string{p}
			err := cfg.Validate()
			if err == nil {
				t.Errorf("Validate() error = nil for %q, want an error", p)
				continue
			}
			if strings.ContainsAny(err.Error(), "\t\x7f"+string(rune(0x85))) {
				t.Errorf("Validate() message %q has a raw control character", err.Error())
			}
		}
	})
	t.Run("errors are capped", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		cfg.Sync.Exclude = slices.Repeat([]string{"[a"}, 150)
		var joined interface{ Unwrap() []error }
		err := cfg.Validate()
		if !errors.As(err, &joined) || len(joined.Unwrap()) != 100 {
			t.Fatalf("Validate() error = %v, want a join of 100 errors", err)
		}
	})
}

func TestValidateOrder(t *testing.T) {
	t.Parallel()
	cfg := valid()
	cfg.Sync.Policies.Conflict = "bogus"
	cfg.Sync.PathTemplate = "{bad"
	cfg.Remotes = []config.Remote{remote("a")}
	cfg.Remotes[0].Type = ""
	cfg.Sync.RemotePriority = []string{"c"}
	cfg.Sync.Exclude = []string{".."}
	cfg.Library, cfg.Lang, cfg.StateDir = "x", "de", "x"
	cfg.Space.MinFreeGB, cfg.Space.LocalBudgetGB, cfg.Space.Strategy = -1, 0, "x"
	cfg.PhotoKit.Parallel = 0
	want := []config.Error{
		{Key: "sync.policies.conflict", Code: "conflict_invalid", Value: "bogus"},
		{Key: "sync.path_template", Code: "path_template_syntax", Value: "{bad"},
		{Key: "sync.remote_priority[0]", Code: "remote_priority_invalid", Value: "c"},
		{Key: "sync.exclude[0]", Code: "exclude_invalid", Value: ".."},
		{Key: "library", Code: "library_invalid", Value: "x"},
		{Key: "lang", Code: "lang_invalid", Value: "de"},
		{Key: "state_dir", Code: "state_dir_invalid", Value: "x"},
		{Key: "space.min_free_gb", Code: "min_free_gb_invalid", Value: "-1"},
		{Key: "space.local_budget_gb", Code: "local_budget_gb_invalid", Value: "0"},
		{Key: "space.strategy", Code: "strategy_invalid", Value: "x"},
		{Key: "photokit.parallel", Code: "photokit_parallel_invalid", Value: "0"},
		{Key: "remotes[0].type", Code: "remote_type_invalid", Value: ""},
	}
	checkValidate(t, cfg, want)
}

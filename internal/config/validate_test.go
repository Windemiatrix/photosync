package config_test

import (
	"errors"
	"slices"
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
	cfg.Remotes = []config.Remote{{Name: "a"}, {Name: "b"}}
	checkValidate(t, cfg, nil)
}

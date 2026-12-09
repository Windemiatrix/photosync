package config_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Windemiatrix/go-libs/osxphotos/template"

	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
)

func remote(name string) config.Remote {
	return config.Remote{
		Name:    name,
		Type:    "yandex",
		Mode:    domain.ModeUploadOnly,
		Targets: config.Targets{Personal: "Photos/" + name},
		Limits:  config.Limits{Parallel: 256},
	}
}

func withRemotes(names ...string) config.Config {
	cfg := valid()
	for _, n := range names {
		cfg.Remotes = append(cfg.Remotes, remote(n))
	}
	return cfg
}

func TestValidateRemotes(t *testing.T) {
	t.Parallel()
	type row struct {
		name   string
		change func(*config.Config)
		want   []config.Error
	}
	edit := func(f func(*config.Remote)) func(*config.Config) {
		return func(c *config.Config) { f(&c.Remotes[0]) }
	}
	fail := func(key, code, value string) []config.Error {
		return fault("remotes[0]."+key, code, value)
	}
	rows := []row{
		{"base", func(*config.Config) {}, nil},
		{"duplicate names", func(c *config.Config) { *c = withRemotes("disk", "disk", "disk") }, []config.Error{
			{Key: "remotes[1].name", Code: "remote_name_duplicate", Value: "disk"},
			{Key: "remotes[2].name", Code: "remote_name_duplicate", Value: "disk"},
		}},
		{"invalid names are not duplicates", func(c *config.Config) { *c = withRemotes("Disk", "Disk") }, []config.Error{
			{Key: "remotes[0].name", Code: "remote_name_invalid", Value: "Disk"},
			{Key: "remotes[1].name", Code: "remote_name_invalid", Value: "Disk"},
		}},
		{"targets missing", edit(func(r *config.Remote) { r.Targets = config.Targets{} }), fail("targets", "targets_missing", "")},
		{"shared with a slash at the end", edit(func(r *config.Remote) {
			r.Targets = config.Targets{Shared: "Photos/", Personal: "Photos"}
		}), fail("targets.shared", "target_invalid", "Photos/")},
		{"both targets invalid", edit(func(r *config.Remote) {
			r.Targets = config.Targets{Shared: "/", Personal: "x\x00"}
		}), []config.Error{
			{Key: "remotes[0].targets.shared", Code: "target_invalid", Value: "/"},
			{Key: "remotes[0].targets.personal", Code: "target_invalid", Value: "x\x00"},
		}},
		{"order", edit(func(r *config.Remote) {
			*r = config.Remote{Limits: config.Limits{MaxMbps: -1}}
		}), []config.Error{
			{Key: "remotes[0].name", Code: "remote_name_invalid", Value: ""},
			{Key: "remotes[0].type", Code: "remote_type_invalid", Value: ""},
			{Key: "remotes[0].mode", Code: "remote_mode_invalid", Value: ""},
			{Key: "remotes[0].targets", Code: "targets_missing", Value: ""},
			{Key: "remotes[0].limits.parallel", Code: "parallel_invalid", Value: "0"},
			{Key: "remotes[0].limits.max_mbps", Code: "max_mbps_invalid", Value: "-1"},
		}},
	}
	add := func(name string, change func(*config.Remote), want []config.Error) {
		rows = append(rows, row{name, edit(change), want})
	}
	for _, n := range []string{"a", "0-a_b", "a" + strings.Repeat("b", 63)} {
		add("name "+n, func(r *config.Remote) { r.Name = n }, nil)
	}
	for _, n := range []string{"", "Disk", "-disk", "_disk", "disk.x", "../x", "диск", "disk\n", "a" + strings.Repeat("b", 64)} {
		add(fmt.Sprintf("name %q", n), func(r *config.Remote) { r.Name = n }, fail("name", "remote_name_invalid", n))
	}
	for _, v := range []string{"", "Yandex", "webdav"} {
		add(fmt.Sprintf("type %q", v), func(r *config.Remote) { r.Type = v }, fail("type", "remote_type_invalid", v))
	}
	for _, m := range []domain.Mode{domain.ModeTwoWay, domain.ModeUploadOnly, domain.ModeDownloadOnly} {
		add("mode "+string(m), func(r *config.Remote) { r.Mode = m }, nil)
	}
	for _, m := range []domain.Mode{"", "two_way", "Upload-only"} {
		add(fmt.Sprintf("mode %q", m), func(r *config.Remote) { r.Mode = m }, fail("mode", "remote_mode_invalid", string(m)))
	}
	for _, tg := range []config.Targets{
		{Shared: "Photos"},
		{Shared: "A", Personal: "B"},
		{Personal: "/Photos"},
		{Personal: ".photos"},
		{Personal: "A/.hidden"},
		{Shared: "Photos", Personal: "PhotosPersonal"},
		{Personal: `A\B`},
		{Personal: "A B"},
		{Personal: "Фото/2024"},
	} {
		add(fmt.Sprintf("targets %+v", tg), func(r *config.Remote) { r.Targets = tg }, nil)
	}
	for _, v := range []string{"/", "//Photos", "Photos/", "Photos//A", "./A", "A/.", "A/..", "..", "A\x00B", "A\nB", "A\tB", "A\x1bB", "A\x7fB", "A\u0085B"} {
		add(fmt.Sprintf("personal %q", v), func(r *config.Remote) { r.Targets = config.Targets{Personal: v} }, fail("targets.personal", "target_invalid", v))
	}
	for _, tg := range []config.Targets{
		{Shared: "Photos", Personal: "Photos"},
		{Shared: "/Photos", Personal: "Photos"},
		{Shared: "Photos", Personal: "Photos/Personal"},
		{Shared: "Photos/Shared", Personal: "Photos"},
	} {
		add(fmt.Sprintf("nested %+v", tg), func(r *config.Remote) { r.Targets = tg }, fail("targets.personal", "targets_nested", tg.Personal))
	}
	for _, n := range []int{1, 1024} {
		add("parallel "+strconv.Itoa(n), func(r *config.Remote) { r.Limits.Parallel = n }, nil)
	}
	for _, n := range []int{0, -1, 1025} {
		add("parallel "+strconv.Itoa(n), func(r *config.Remote) { r.Limits.Parallel = n }, fail("limits.parallel", "parallel_invalid", strconv.Itoa(n)))
	}
	for _, n := range []int{0, 100000} {
		add("max_mbps "+strconv.Itoa(n), func(r *config.Remote) { r.Limits.MaxMbps = n }, nil)
	}
	for _, n := range []int{-1, 100001} {
		add("max_mbps "+strconv.Itoa(n), func(r *config.Remote) { r.Limits.MaxMbps = n }, fail("limits.max_mbps", "max_mbps_invalid", strconv.Itoa(n)))
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := withRemotes("disk")
			tt.change(&cfg)
			checkValidate(t, cfg, tt.want)
		})
	}
}

func TestIsRemoteName(t *testing.T) {
	t.Parallel()
	valid := []string{"a", "yandex", "0-a_b", "a" + strings.Repeat("b", 63)}
	invalid := []string{"", "Disk", "-disk", "_disk", "disk.x", "../x", "a/b", "диск", "disk\n", "a" + strings.Repeat("b", 64)}
	for _, n := range valid {
		if !config.IsRemoteName(n) {
			t.Errorf("IsRemoteName(%q) = false, want true", n)
		}
	}
	for _, n := range invalid {
		if config.IsRemoteName(n) {
			t.Errorf("IsRemoteName(%q) = true, want false", n)
		}
	}
}

func TestRemoteSpecs(t *testing.T) {
	t.Parallel()
	t.Run("full file", func(t *testing.T) {
		t.Parallel()
		want := []domain.RemoteSpec{
			{Name: "disk", Mode: domain.ModeTwoWay, Targets: map[domain.LibraryKind]string{
				domain.LibraryShared:   "Photos/Shared",
				domain.LibraryPersonal: "Photos/Personal",
			}},
			{Name: "backup", Mode: domain.ModeUploadOnly, Targets: map[domain.LibraryKind]string{
				domain.LibraryPersonal: "Backup/Photos",
			}},
		}
		if got := fullConfig(t).RemoteSpecs(); !reflect.DeepEqual(got, want) {
			t.Errorf("RemoteSpecs() = %+v, want %+v", got, want)
		}
	})
	t.Run("leading slash", func(t *testing.T) {
		t.Parallel()
		cfg := withRemotes("disk")
		cfg.Remotes[0].Targets.Personal = "/Photos"
		want := []domain.RemoteSpec{{Name: "disk", Mode: domain.ModeUploadOnly, Targets: map[domain.LibraryKind]string{
			domain.LibraryPersonal: "Photos",
		}}}
		if got := cfg.RemoteSpecs(); !reflect.DeepEqual(got, want) {
			t.Errorf("RemoteSpecs() = %+v, want %+v", got, want)
		}
	})
	t.Run("no remotes", func(t *testing.T) {
		t.Parallel()
		if got := valid().RemoteSpecs(); got == nil || len(got) != 0 {
			t.Errorf("RemoteSpecs() = %#v, want an empty slice", got)
		}
	})
}

func TestTemplate(t *testing.T) {
	t.Parallel()
	t.Run("default", func(t *testing.T) {
		t.Parallel()
		want := &template.Template{Segments: []template.Segment{
			{Field: &template.Field{Name: "event_path"}, Post: "/"},
			{Field: &template.Field{Name: "original_name"}},
		}}
		got, err := valid().Template()
		if err != nil {
			t.Fatalf("Template() error: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Template() = %+v, want %+v", got, want)
		}
	})
	t.Run("syntax error", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		cfg.Sync.PathTemplate = "{bad"
		if _, err := cfg.Template(); !errors.Is(err, template.ErrSyntax) {
			t.Errorf("Template() error = %v, want template.ErrSyntax", err)
		}
	})
}

func TestValidateLimit(t *testing.T) {
	t.Parallel()
	t.Run("remotes", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		cfg.Sync.Policies.Conflict = "bogus"
		cfg.Remotes = slices.Repeat([]config.Remote{{Name: "Bad", Limits: config.Limits{MaxMbps: -1}}}, 2000)
		got := configErrors(t, config.Config{}, cfg.Validate())
		if len(got) != 100 {
			t.Fatalf("Validate() gave %d errors, want 100", len(got))
		}
		if want := (config.Error{Key: "sync.policies.conflict", Code: "conflict_invalid", Value: "bogus"}); got[0] != want {
			t.Errorf("first error = %+v, want %+v", got[0], want)
		}
		if want := (config.Error{Key: "remotes[16].mode", Code: "remote_mode_invalid"}); got[99] != want {
			t.Errorf("last error = %+v, want %+v", got[99], want)
		}
	})
	t.Run("remote_priority", func(t *testing.T) {
		t.Parallel()
		cfg := valid()
		for i := range 200000 {
			cfg.Sync.RemotePriority = append(cfg.Sync.RemotePriority, "n"+strconv.Itoa(i))
		}
		got := configErrors(t, config.Config{}, cfg.Validate())
		if len(got) != 100 {
			t.Fatalf("Validate() gave %d errors, want 100", len(got))
		}
		for i, e := range got {
			want := config.Error{Key: fmt.Sprintf("sync.remote_priority[%d]", i), Code: "remote_priority_invalid", Value: "n" + strconv.Itoa(i)}
			if e != want {
				t.Fatalf("error %d = %+v, want %+v", i, e, want)
			}
		}
	})
}

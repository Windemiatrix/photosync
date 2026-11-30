package config_test

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/Windemiatrix/photosync/internal/config"
)

func leaves(v reflect.Value, path string, f func(path string, v reflect.Value)) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			name := v.Type().Field(i).Name
			if path != "" {
				name = path + "." + name
			}
			leaves(v.Field(i), name, f)
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Struct {
			for i := range v.Len() {
				leaves(v.Index(i), fmt.Sprintf("%s[%d]", path, i), f)
			}
			return
		}
		f(path, v)
	default:
		f(path, v)
	}
}

func change(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(v.String() + "x")
	case reflect.Int:
		v.SetInt(v.Int() + 1)
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Slice:
		v.Set(reflect.Append(v, reflect.ValueOf("x")))
	default:
		panic("unsupported leaf " + v.Kind().String())
	}
}

func TestHashKeys(t *testing.T) {
	t.Parallel()
	base := fullConfig(t).Hash()
	var paths []string
	cfg := fullConfig(t)
	leaves(reflect.ValueOf(&cfg).Elem(), "", func(path string, _ reflect.Value) {
		paths = append(paths, path)
	})
	if len(paths) != 41 {
		t.Errorf("Config has %d leaves, want 41", len(paths))
	}
	for _, want := range []string{
		"Library", "Sync.Policies.Deletes", "Sync.Templates.Names",
		"Remotes[0].Targets.Shared", "Remotes[1].Limits.Parallel",
	} {
		if !slices.Contains(paths, want) {
			t.Errorf("leaves have no %s", want)
		}
	}
	for i, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			cfg := fullConfig(t)
			n := 0
			leaves(reflect.ValueOf(&cfg).Elem(), "", func(_ string, v reflect.Value) {
				if n == i {
					change(v)
				}
				n++
			})
			if cfg.Hash() == base {
				t.Errorf("Hash() does not change with %s", path)
			}
		})
	}
}

func TestHashLists(t *testing.T) {
	t.Parallel()
	base := fullConfig(t).Hash()
	tests := []struct {
		name string
		got  config.Config
		base string
	}{
		{"remotes reversed", func() config.Config {
			c := fullConfig(t)
			slices.Reverse(c.Remotes)
			return c
		}(), base},
		{"last remote removed", func() config.Config {
			c := fullConfig(t)
			c.Remotes = c.Remotes[:1]
			return c
		}(), base},
		{"empty remote_priority", func() config.Config {
			c := wantDefaults()
			c.Sync.RemotePriority = []string{}
			return c
		}(), wantDefaults().Hash()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got.Hash() == tt.base {
				t.Errorf("Hash() = %q, the same as before the change", tt.base)
			}
		})
	}
}

func TestHashForm(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, a, b string }{
		{
			"style, order, quotes, comments",
			"# one\nlang: en\nsync:\n  # two\n  settle_minutes: 5\n  policies:\n    conflict: skip\n    deletes: quarantine\n" +
				"remotes:\n  - name: disk\n    type: yandex\n    limits:\n      parallel: 8\n",
			"{remotes: [{limits: {parallel: 8}, type: 'yandex', name: \"disk\"}], # three\n" +
				" sync: {policies: {deletes: quarantine, conflict: skip}, settle_minutes: 5}, lang: \"en\"}\n",
		},
		{
			"defaults written out",
			"",
			"lang: ru\nphotokit: {parallel: 2}\nspace: {strategy: pause}\n",
		},
		{
			"default limits written out",
			"remotes:\n  - name: a\n",
			"remotes:\n  - name: a\n    limits: {parallel: 256}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if a, b := parse(t, tt.a).Hash(), parse(t, tt.b).Hash(); a != b {
				t.Errorf("Hash() = %q and %q, want the same", a, b)
			}
		})
	}
}

func TestHashFormat(t *testing.T) {
	t.Parallel()
	got := wantDefaults().Hash()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(got) {
		t.Errorf("Hash() = %q, want 64 lowercase hex digits", got)
	}
	if again := wantDefaults().Hash(); got != again {
		t.Errorf("Hash() = %q and %q for equal values", got, again)
	}
}

func TestHashUTF8(t *testing.T) {
	t.Parallel()
	got := parseErrors(t, "lang: \xff\n")
	if len(got) != 1 || got[0].Code != "syntax" {
		t.Errorf("Parse() errors = %+v, want one syntax", got)
	}
	cfg := parse(t, "lang: \"\\xff\"\n")
	if !utf8.ValidString(cfg.Lang) || cfg.Lang != "\u00ff" {
		t.Errorf("Lang = %q, want %q", cfg.Lang, "\u00ff")
	}
}

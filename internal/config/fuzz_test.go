package config_test

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
)

func FuzzParse(f *testing.F) {
	full, err := os.ReadFile(filepath.Join("testdata", "full.yaml"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(full)
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := config.Parse(data)
		if err != nil {
			return
		}
		err = cfg.Validate()
		specs := cfg.RemoteSpecs()
		if len(specs) != len(cfg.Remotes) {
			t.Fatalf("RemoteSpecs() has %d items, want %d", len(specs), len(cfg.Remotes))
		}
		if err != nil {
			var joined interface{ Unwrap() []error }
			if !errors.As(err, &joined) {
				t.Fatalf("Validate() error %v is not a join", err)
			}
			list := joined.Unwrap()
			if len(list) > 100 {
				t.Fatalf("Validate() gave %d errors, want at most 100", len(list))
			}
			for _, e := range list {
				var ce *config.Error
				if !errors.As(e, &ce) || ce.Code == "" || ce.Line != 0 {
					t.Fatalf("Validate() error %v is not a *config.Error with a Code and Line 0", e)
				}
			}
			return
		}
		for _, p := range cfg.Sync.Exclude {
			q := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")
			if _, err := path.Match(q, q); err != nil || q == "" || path.Clean("/"+q) != "/"+q || strings.ContainsFunc(q, func(c rune) bool { return c < 0x20 || c >= 0x7f && c <= 0x9f }) {
				t.Fatalf("exclude pattern %q passed Validate", p)
			}
		}
		names := map[string]bool{}
		for _, s := range specs {
			if len(s.Targets) == 0 {
				t.Fatalf("spec %q has no targets", s.Name)
			}
			for _, r := range s.Targets {
				if r == "" || strings.HasPrefix(r, "/") {
					t.Fatalf("spec %q has root %q", s.Name, r)
				}
				if path.Clean("/"+r) != "/"+r || strings.ContainsFunc(r, func(c rune) bool { return c < 0x20 || c >= 0x7f && c <= 0x9f }) {
					t.Fatalf("spec %q has root %q", s.Name, r)
				}
			}
			if s.Name == "" || s.Name != strings.ToLower(s.Name) || filepath.Dir(filepath.Join("tokens", s.Name+".json")) != "tokens" || names[s.Name] {
				t.Fatalf("spec has name %q", s.Name)
			}
			names[s.Name] = true
		}
	})
}

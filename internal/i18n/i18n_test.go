package i18n

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
)

const probe = "err.config.syntax"

func TestNew(t *testing.T) {
	t.Parallel()
	if ru[probe] == "" || en[probe] == "" {
		t.Fatalf("no text of %q in ru or en", probe)
	}
	tests := []struct {
		lang string
		want map[string]string
	}{
		{"en", en},
		{"ru", ru},
		{"", ru},
		{"de", ru},
		{"EN", ru},
	}
	for _, tt := range tests {
		t.Run(tt.lang, func(t *testing.T) {
			t.Parallel()
			if got := New(tt.lang).T(probe); got != tt.want[probe] {
				t.Errorf("New(%q).T(%q) = %q, want %q", tt.lang, probe, got, tt.want[probe])
			}
		})
	}
}

func TestT(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ lang, arg string }{{"ru", "1 МБ"}, {"en", "1 MB"}} {
		got := New(tt.lang).T("err.config.too_large", tt.arg)
		if !strings.Contains(got, tt.arg) || strings.Contains(got, "%") {
			t.Errorf("New(%q).T(too_large) = %q, want the limit %q and no verb", tt.lang, got, tt.arg)
		}
	}
	if got := New("en").T(probe); got == New("ru").T(probe) {
		t.Errorf("en and ru give one text %q", got)
	}
	if got := New("en").T("err.config.no_such_code"); got != "err.config.no_such_code" {
		t.Errorf("T(unknown key) = %q, want the key", got)
	}
	if got := (Catalog{}).T(probe, "x"); got != probe {
		t.Errorf("Catalog{}.T() = %q, want the key", got)
	}
}

func TestConfigCodes(t *testing.T) {
	t.Parallel()
	codes := config.Codes()
	if len(codes) == 0 {
		t.Fatal("config.Codes() is empty")
	}
	for lang, msgs := range map[string]map[string]string{"ru": ru, "en": en} {
		for _, code := range codes {
			t.Run(lang+"/"+code, func(t *testing.T) {
				t.Parallel()
				for _, key := range []string{"err.config." + code, "err.config." + code + ".fix"} {
					if strings.TrimSpace(msgs[key]) == "" {
						t.Errorf("%s has no text of %q", lang, key)
					}
				}
			})
		}
	}
}

func TestStaleKeys(t *testing.T) {
	t.Parallel()
	codes := config.Codes()
	for key := range ru {
		code, ok := strings.CutPrefix(key, "err.config.")
		if !ok {
			continue
		}
		code = strings.TrimSuffix(code, ".fix")
		if !slices.Contains(codes, code) {
			t.Errorf("key %q has no code in config.Codes()", key)
		}
	}
}

func TestKeysMatch(t *testing.T) {
	t.Parallel()
	for key := range ru {
		if _, ok := en[key]; !ok {
			t.Errorf("key %q is missing from en", key)
		}
	}
	for key := range en {
		if _, ok := ru[key]; !ok {
			t.Errorf("key %q is missing from ru", key)
		}
	}
}

var verb = regexp.MustCompile(`%(\[(\d+)\][sd]|%)`)

func indexes(t *testing.T, lang, key, text string) []string {
	t.Helper()
	if strings.Contains(verb.ReplaceAllString(text, ""), "%") {
		t.Errorf("%s %q: %q has a verb other than %%%%, %%[n]s and %%[n]d", lang, key, text)
	}
	var idx []string
	for _, m := range verb.FindAllStringSubmatch(text, -1) {
		if m[2] != "" {
			idx = append(idx, m[2])
		}
	}
	slices.Sort(idx)
	return slices.Compact(idx)
}

func TestVerbs(t *testing.T) {
	t.Parallel()
	for key, text := range ru {
		inRU := indexes(t, "ru", key, text)
		inEN := indexes(t, "en", key, en[key])
		if !slices.Equal(inRU, inEN) {
			t.Errorf("key %q takes %v in ru and %v in en", key, inRU, inEN)
		}
		if !strings.HasPrefix(key, "err.config.") {
			continue
		}
		for lang, msg := range map[string]string{"ru": text, "en": en[key]} {
			if strings.Contains(msg, "`") {
				t.Errorf("%s %q: %q has a backquote", lang, key, msg)
			}
			if strings.HasSuffix(msg, ".") {
				t.Errorf("%s %q: %q ends with a period", lang, key, msg)
			}
		}
		want := []string(nil)
		if key == "err.config.too_large" {
			want = []string{"1"}
		}
		if !slices.Equal(inRU, want) {
			t.Errorf("key %q takes %v, want %v", key, inRU, want)
		}
	}
}

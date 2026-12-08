package i18n

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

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

func enKey(key string) string {
	if stem, ok := strings.CutSuffix(key, ".few"); ok {
		return stem + ".many"
	}
	return key
}

func keyDiff(ruMsgs, enMsgs map[string]string) []string {
	var diff []string
	for key := range ruMsgs {
		if _, ok := enMsgs[enKey(key)]; !ok {
			diff = append(diff, "en lacks "+enKey(key))
		}
	}
	for key := range enMsgs {
		if _, ok := ruMsgs[key]; !ok {
			diff = append(diff, "ru lacks "+key)
		}
	}
	slices.Sort(diff)
	return slices.Compact(diff)
}

func formProblems(ruMsgs, enMsgs map[string]string) []string {
	forms := []string{".one", ".few", ".many"}
	stems := map[string]bool{}
	for _, msgs := range []map[string]string{ruMsgs, enMsgs} {
		for key := range msgs {
			for _, form := range forms {
				if stem, ok := strings.CutSuffix(key, form); ok {
					stems[stem] = true
				}
			}
		}
	}
	var problems []string
	for stem := range stems {
		for _, form := range forms {
			if _, ok := ruMsgs[stem+form]; !ok {
				problems = append(problems, "ru lacks "+stem+form)
			}
			_, ok := enMsgs[stem+form]
			if form == ".few" && ok {
				problems = append(problems, "en has "+stem+form)
			}
			if form != ".few" && !ok {
				problems = append(problems, "en lacks "+stem+form)
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestEnKey(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{"a.few": "a.many", "a.one": "a.one", "a": "a"} {
		if got := enKey(key); got != want {
			t.Errorf("enKey(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestKeysMatch(t *testing.T) {
	t.Parallel()
	if diff := keyDiff(ru, en); len(diff) != 0 {
		t.Errorf("keys differ: %v", diff)
	}
	full := map[string]string{"a.one": "", "a.few": "", "a.many": ""}
	tests := []struct {
		name string
		ru   map[string]string
		en   map[string]string
		want []string
	}{
		{"forms", full, map[string]string{"a.one": "", "a.many": ""}, nil},
		{"extra in en", full, map[string]string{"a.one": "", "a.many": "", "b": ""}, []string{"ru lacks b"}},
		{"no many in en", full, map[string]string{"a.one": ""}, []string{"en lacks a.many"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := keyDiff(tt.ru, tt.en); !slices.Equal(got, tt.want) {
				t.Errorf("keyDiff() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestForms(t *testing.T) {
	t.Parallel()
	if problems := formProblems(ru, en); len(problems) != 0 {
		t.Errorf("forms are incomplete: %v", problems)
	}
	enFull := map[string]string{"a.one": "", "a.many": ""}
	tests := []struct {
		name string
		ru   map[string]string
		en   map[string]string
		want []string
	}{
		{"full", map[string]string{"a.one": "", "a.few": "", "a.many": ""}, enFull, nil},
		{"no few in ru", map[string]string{"a.one": "", "a.many": ""}, enFull, []string{"ru lacks a.few"}},
		{"no one in en", map[string]string{"a.one": "", "a.few": "", "a.many": ""}, map[string]string{"a.many": ""}, []string{"en lacks a.one"}},
		{"few in en", map[string]string{"a.one": "", "a.few": "", "a.many": ""}, map[string]string{"a.one": "", "a.few": "", "a.many": ""}, []string{"en has a.few"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := formProblems(tt.ru, tt.en); !slices.Equal(got, tt.want) {
				t.Errorf("formProblems() = %v, want %v", got, tt.want)
			}
		})
	}
}

const sp = string(rune(0x00a0))

func spaced(s string) string { return strings.ReplaceAll(s, "_", sp) }

func TestN(t *testing.T) {
	t.Parallel()
	text := func(form string) string { return "%[1]s " + form }
	ruF := Catalog{msgs: map[string]string{"t.one": text("one"), "t.few": text("few"), "t.many": text("many")}}
	enF := Catalog{msgs: map[string]string{"t.one": text("one"), "t.many": text("many")}, english: true}
	tests := []struct {
		n      int64
		ru, en string
	}{
		{0, "many", "many"},
		{5, "many", "many"},
		{11, "many", "many"},
		{12, "many", "many"},
		{14, "many", "many"},
		{25, "many", "many"},
		{111, "many", "many"},
		{112, "many", "many"},
		{-1, "many", "many"},
		{1, "one", "one"},
		{21, "one", "many"},
		{101, "one", "many"},
		{2, "few", "many"},
		{4, "few", "many"},
		{22, "few", "many"},
	}
	for _, tt := range tests {
		if got, want := ruF.N("t", tt.n, "n"), "n "+tt.ru; got != want {
			t.Errorf("ru N(%d) = %q, want %q", tt.n, got, want)
		}
		if got, want := enF.N("t", tt.n, "n"), "n "+tt.en; got != want {
			t.Errorf("en N(%d) = %q, want %q", tt.n, got, want)
		}
	}
	if got := ruF.N("t", 21, "21"); got != "21 one" {
		t.Errorf("N(21, %q) = %q, want %q", "21", got, "21 one")
	}
	if got := ruF.N("absent", 2); got != "absent.few" {
		t.Errorf("ru N(absent, 2) = %q, want %q", got, "absent.few")
	}
	if got := enF.N("absent", 2); got != "absent.many" {
		t.Errorf("en N(absent, 2) = %q, want %q", got, "absent.many")
	}
	if got := (Catalog{}).N("x", 2); got != "x.few" {
		t.Errorf("Catalog{}.N(x, 2) = %q, want %q", got, "x.few")
	}
}

type numCase struct {
	in     int64
	ru, en string
}

func checkNum(t *testing.T, name string, tests []numCase, f func(Catalog, int64) string) {
	t.Helper()
	for _, tt := range tests {
		if got, want := f(New("ru"), tt.in), spaced(tt.ru); got != want {
			t.Errorf("ru %s(%d) = %q, want %q", name, tt.in, got, want)
		}
		if got, want := f(New("en"), tt.in), spaced(tt.en); got != want {
			t.Errorf("en %s(%d) = %q, want %q", name, tt.in, got, want)
		}
	}
}

func TestNum(t *testing.T) {
	t.Parallel()
	checkNum(t, "Num", []numCase{
		{0, "0", "0"},
		{999, "999", "999"},
		{-999, "-999", "-999"},
		{1000, "1_000", "1,000"},
		{4210, "4_210", "4,210"},
		{1234567, "1_234_567", "1,234,567"},
		{-4210, "-4_210", "-4,210"},
		{math.MinInt64, "-9_223_372_036_854_775_808", "-9,223,372,036,854,775,808"},
	}, Catalog.Num)
	if got, want := (Catalog{}).Num(4210), spaced("4_210"); got != want {
		t.Errorf("Catalog{}.Num(4210) = %q, want %q", got, want)
	}
}

func TestSize(t *testing.T) {
	t.Parallel()
	checkNum(t, "Size", []numCase{
		{0, "0_Б", "0_B"},
		{999, "999_Б", "999_B"},
		{-5, "-5_Б", "-5_B"},
		{-5000, "-5_000_Б", "-5,000_B"},
		{1000, "1,0_КБ", "1.0_KB"},
		{1549, "1,5_КБ", "1.5_KB"},
		{1550, "1,6_КБ", "1.6_KB"},
		{950_000, "950,0_КБ", "950.0_KB"},
		{999_949, "999,9_КБ", "999.9_KB"},
		{999_950, "1,0_МБ", "1.0_MB"},
		{1_048_576, "1,0_МБ", "1.0_MB"},
		{18_400_000_000, "18,4_ГБ", "18.4_GB"},
		{120_000_000_000, "120,0_ГБ", "120.0_GB"},
		{2_500_000_000_000, "2,5_ТБ", "2.5_TB"},
		{1_500_000_000_000_000, "1_500,0_ТБ", "1,500.0_TB"},
		{math.MaxInt64, "9_223_372,0_ТБ", "9,223,372.0_TB"},
	}, Catalog.Size)
	if got, want := (Catalog{}).Size(1500), spaced("1,5_ui.unit.kb"); got != want {
		t.Errorf("Catalog{}.Size(1500) = %q, want %q", got, want)
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in     time.Duration
		ru, en string
	}{
		{-5 * time.Second, "0_с", "0_s"},
		{0, "0_с", "0_s"},
		{400 * time.Millisecond, "0_с", "0_s"},
		{500 * time.Millisecond, "1_с", "1_s"},
		{45 * time.Second, "45_с", "45_s"},
		{59500 * time.Millisecond, "1_мин", "1_min"},
		{90 * time.Second, "1_мин_30_с", "1_min_30_s"},
		{10 * time.Minute, "10_мин", "10_min"},
		{59*time.Minute + 59500*time.Millisecond, "1_ч", "1_h"},
		{time.Hour + 30*time.Second, "1_ч", "1_h"},
		{time.Hour + 12*time.Minute + 40*time.Second, "1_ч_12_мин", "1_h_12_min"},
		{3*time.Hour + 10*time.Minute, "3_ч_10_мин", "3_h_10_min"},
		{30*time.Hour + 5*time.Minute, "30_ч_5_мин", "30_h_5_min"},
	}
	for _, tt := range tests {
		if got, want := New("ru").Duration(tt.in), spaced(tt.ru); got != want {
			t.Errorf("ru Duration(%v) = %q, want %q", tt.in, got, want)
		}
		if got, want := New("en").Duration(tt.in), spaced(tt.en); got != want {
			t.Errorf("en Duration(%v) = %q, want %q", tt.in, got, want)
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

func TestAuthPairs(t *testing.T) {
	t.Parallel()
	wantKeys := []string{
		"err.auth.already", "err.auth.code_expired", "err.auth.denied", "err.auth.home_unknown",
		"err.auth.no_client", "err.auth.not_revoked", "err.auth.token_file_permissions",
		"err.cli.remote_missing", "err.cli.remote_name_invalid",
	}
	for lang, msgs := range map[string]map[string]string{"ru": ru, "en": en} {
		for _, key := range wantKeys {
			if strings.TrimSpace(msgs[key]) == "" || strings.TrimSpace(msgs[key+".fix"]) == "" {
				t.Errorf("%s lacks the pair %q and %q", lang, key, key+".fix")
				continue
			}
			inKey := indexes(t, lang, key, msgs[key])
			inFix := indexes(t, lang, key+".fix", msgs[key+".fix"])
			if !slices.Equal(inKey, inFix) {
				t.Errorf("%s %q takes %v, its .fix takes %v", lang, key, inKey, inFix)
			}
			args := make([]any, len(inKey))
			for i := range args {
				args[i] = "x"
			}
			for _, text := range []string{msgs[key], msgs[key+".fix"]} {
				if got := fmt.Sprintf(text, args...); strings.Contains(got, "%!") {
					t.Errorf("%s %q formats as %q", lang, key, got)
				}
			}
		}
		for _, key := range []string{"ui.auth.logout_not_revoked", "ui.auth.allow"} {
			if strings.TrimSpace(msgs[key]) == "" {
				t.Errorf("%s has no text of %q", lang, key)
			}
		}
		if got := msgs["err.auth.token_file_permissions.fix"]; !strings.Contains(got, "id.yandex.ru") {
			t.Errorf("%s token_file_permissions.fix does not tell to revoke the old access by hand: %q", lang, got)
		}
	}
}

func TestVerbs(t *testing.T) {
	t.Parallel()
	for key, text := range ru {
		inRU := indexes(t, "ru", key, text)
		inEN := indexes(t, "en", key, en[enKey(key)])
		if !slices.Equal(inRU, inEN) {
			t.Errorf("key %q takes %v in ru and %v in en", key, inRU, inEN)
		}
		if strings.HasPrefix(key, "err.config.") || strings.HasPrefix(key, "err.config_file.") || strings.HasPrefix(key, "err.cli.") || strings.HasPrefix(key, "err.auth.") || strings.HasPrefix(key, "err.unexpected") {
			for lang, msg := range map[string]string{"ru": text, "en": en[enKey(key)]} {
				if strings.Contains(msg, "`") {
					t.Errorf("%s %q: %q has a backquote", lang, key, msg)
				}
				if strings.HasSuffix(msg, ".") {
					t.Errorf("%s %q: %q ends with a period", lang, key, msg)
				}
			}
		}
		if !strings.HasPrefix(key, "err.config.") {
			continue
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

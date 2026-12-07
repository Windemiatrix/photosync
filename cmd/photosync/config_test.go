package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// validFile passes Parse and Validate; deletes has no default.
const validFile = "sync:\n  policies:\n    deletes: quarantine\n"

func withPolicy(lines string) string {
	return strings.Replace(validFile, "    deletes:", lines+"    deletes:", 1)
}

// yamlEvil is evil+s as a YAML string: the parser rejects a raw ESC or U+009B
// as a syntax error, which would pass assertClean without any Escape.
func yamlEvil(s string) string {
	return `"\e[31m` + rlo + `\x9b` + s + `"`
}

// fault is the expected block of one fault of the file. Its texts come from
// the catalog: the test holds the place, the arguments and the layout.
type fault struct {
	place, code string
	args        []any
	value       string // escaped; "" for no details
}

func faultBlocks(t *testing.T, c i18n.Catalog, faults []fault) string {
	t.Helper()
	var b strings.Builder
	for _, f := range faults {
		key := "err.config." + f.code
		b.WriteString(msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.error"), f.place+": "+msg(t, c, key, f.args...)) + "\n  " +
			msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.fix"), msg(t, c, key+".fix")) + "\n")
		if f.value != "" {
			b.WriteString("  " + msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.details"), msg(t, c, "ui.config.value", f.value)) + "\n")
		}
	}
	return b.String()
}

func summary(t *testing.T, c i18n.Catalog, path string, faults int) string {
	t.Helper()
	if faults == 0 {
		return msg(t, c, "ui.config.ok", path) + "\n"
	}
	return msg(t, c, "ui.config.failed", path, c.Num(int64(faults))) + "\n"
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	evilFile := "x" + evil + ".yaml"
	tests := []struct {
		name, file, data, lang string
		faults                 []fault
	}{
		{name: "valid", data: validFile},
		{name: "unknown key", data: "sync:\n  polices: {}\n", faults: []fault{
			{place: "config.yaml:2, sync.polices", code: "unknown_key"},
		}},
		{name: "removed key", data: "sync:\n  albums_root: Albums\n", faults: []fault{
			{place: "config.yaml:2, sync.albums_root", code: "albums_root_removed"},
		}},
		{name: "value of Validate", data: withPolicy("    conflict: remote_win\n"), faults: []fault{
			{place: "config.yaml, sync.policies.conflict", code: "conflict_invalid", value: "remote_win"},
		}},
		{name: "syntax", data: "sync: [\n", faults: []fault{
			{place: "config.yaml:1", code: "syntax"},
		}},
		{name: "too large", data: strings.Repeat("#", 1<<20+1), faults: []fault{
			{place: "config.yaml", code: "too_large", args: []any{ru.Size(1 << 20)}},
		}},
		{name: "two faults of Parse", data: "bogus: 1\nother: 2\n", faults: []fault{
			{place: "config.yaml:1, bogus", code: "unknown_key"},
			{place: "config.yaml:2, other", code: "unknown_key"},
		}},
		{name: "two faults of Validate", data: withPolicy("    conflict: remote_win\n") + "space:\n  strategy: bogus\n", faults: []fault{
			{place: "config.yaml, sync.policies.conflict", code: "conflict_invalid", value: "remote_win"},
			{place: "config.yaml, space.strategy", code: "strategy_invalid", value: "bogus"},
		}},
		{name: "control characters in a key and a value", data: yamlEvil("key") + ": 1\nsync:\n  settle_minutes: " + yamlEvil("ten") + "\n", faults: []fault{
			{place: "config.yaml:1, " + i18n.Escape(evil+"key"), code: "unknown_key"},
			{place: "config.yaml:3, sync.settle_minutes", code: "not_integer", value: i18n.Escape(evil + "ten")},
		}},
		{name: "control characters in a value of Validate", data: withPolicy("    conflict: " + yamlEvil("x") + "\n"), faults: []fault{
			{place: "config.yaml, sync.policies.conflict", code: "conflict_invalid", value: i18n.Escape(evil + "x")},
		}},
		{name: "control characters in the file name", file: evilFile, data: "bogus: 1\n", faults: []fault{
			{place: i18n.Escape(evilFile) + ":1, bogus", code: "unknown_key"},
		}},
		{name: "language of the file", data: "lang: en\nbogus: 1\n", lang: "en", faults: []fault{
			{place: "config.yaml:2, bogus", code: "unknown_key"},
		}},
	}
	for _, tt := range tests {
		for _, format := range []string{"text", "json"} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				t.Parallel()
				path := writeConfig(t, filepath.Join(t.TempDir(), cmp.Or(tt.file, "config.yaml")), tt.data)
				e, stdout, stderr := testEnv([]string{"--output", format, "config", "validate", "--config", path}, nil, false)
				if code, want := run(e), min(len(tt.faults), 1); code != want {
					t.Errorf("exit code = %d, want %d", code, want)
				}
				c := i18n.New(tt.lang)
				got := stderr.String()
				assertClean(t, got)
				if want := faultBlocks(t, c, tt.faults); got != want {
					t.Errorf("stderr = %q, want %q", got, want)
				}
				if format != "text" {
					return
				}
				// cliout escapes the summary line itself.
				if got, want := stdout.String(), summary(t, c, i18n.Escape(path), len(tt.faults)); got != want {
					t.Errorf("stdout = %q, want %q", got, want)
				}
			})
		}
	}
}

// The words as the user reads them: TestConfigValidate takes its texts from
// the catalog and would follow a wrong one.
func TestConfigValidateText(t *testing.T) {
	t.Parallel()

	nbsp := string(rune(0xa0))
	tests := []struct{ name, data, stderr, stdout string }{
		{
			name: "unknown key",
			data: "sync:\n  polices: {}\n",
			stderr: "Ошибка: config.yaml:2, sync.polices: такого ключа нет в этой версии.\n" +
				"  Что делать: проверьте написание по docs/config.md или удалите строку.\n",
			stdout: "Файл конфигурации %s — ошибок: 1\n",
		},
		{
			name: "value",
			data: withPolicy("    conflict: remote_win\n"),
			stderr: "Ошибка: config.yaml, sync.policies.conflict: нет такой политики конфликтов.\n" +
				"  Что делать: напишите «remote_wins», «icloud_wins», «ask» или «skip».\n" +
				"  Подробности: «remote_win».\n",
			stdout: "Файл конфигурации %s — ошибок: 1\n",
		},
		{
			name: "too large",
			data: strings.Repeat("#", 1<<20+1),
			stderr: "Ошибка: config.yaml: файл больше 1,0" + nbsp + "МБ, а файл конфигурации занимает килобайты.\n" +
				"  Что делать: проверьте, что --config или PHOTOSYNC_CONFIG указывает на файл конфигурации, а не на другой файл.\n",
			stdout: "Файл конфигурации %s — ошибок: 1\n",
		},
		{
			name: "en",
			data: "lang: en\nbogus: 1\n",
			stderr: "Error: config.yaml:2, bogus: this version has no such key.\n" +
				"  What to do: check the spelling in docs/config.md or delete the line.\n",
			stdout: "Configuration file %s — errors: 1\n",
		},
		{name: "valid", data: validFile, stdout: "Файл конфигурации %s — ошибок нет\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := fileWith(tt.data)(t)
			e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path}, nil, false)
			run(e)
			if got := stderr.String(); got != tt.stderr {
				t.Errorf("stderr = %q, want %q", got, tt.stderr)
			}
			if got, want := stdout.String(), fmt.Sprintf(tt.stdout, path); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

func TestConfigValidateColor(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	path := fileWith("bogus: 1\n")(t)
	e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path}, colorTerm, true)
	if code := run(e); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := esc + "[31m" + msg(t, ru, "ui.msg.error") + esc + "[0m config.yaml:1, bogus: "
	if got := stderr.String(); !strings.HasPrefix(got, want) || strings.Count(got, esc) != 2 {
		t.Errorf("stderr = %q, want it to start with %q and have no other ESC", got, want)
	}
	if got, want := stdout.String(), summary(t, ru, path, 1); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// Faults before the file is read are text in stderr with any --output, and
// stdout stays empty: there is no document to print.
func TestConfigValidateNoFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) (args []string, vars map[string]string, home, path string)
		key   string
	}{
		{"default place", func(t *testing.T) ([]string, map[string]string, string, string) {
			home := t.TempDir()
			return nil, nil, home, filepath.Join(home, ".config", "photosync", "config.yaml")
		}, "err.config_file.missing"},
		{"--config", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := missingFile(t)
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.missing"},
		{"PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := missingFile(t)
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path
		}, "err.config_file.missing"},
		{"control characters in the name", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(t.TempDir(), "x"+evil+".yaml")
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.missing"},
		{"no home", func(*testing.T) ([]string, map[string]string, string, string) {
			return nil, nil, "", ""
		}, "err.config_file.home_unknown"},
		{"relative home", func(*testing.T) ([]string, map[string]string, string, string) {
			return nil, nil, "rel", ""
		}, "err.config_file.home_unknown"},
		{"folder", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(t.TempDir(), "x"+evil)
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			return []string{"--config", path}, nil, "", path
		}, "err.unexpected"},
	}
	for _, tt := range tests {
		for _, format := range []string{"text", "json"} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				t.Parallel()
				args, vars, home, path := tt.setup(t)
				e, stdout, stderr := testEnv(append([]string{"--output", format, "config", "validate"}, args...), vars, false)
				e.home = home
				if code := run(e); code != 1 {
					t.Errorf("exit code = %d, want 1", code)
				}
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want empty", stdout.String())
				}
				got := stderr.String()
				assertClean(t, got)
				c := i18n.New("ru")
				var a []any
				if tt.key == "err.config_file.missing" {
					a = []any{i18n.Escape(path)}
				}
				rest, ok := strings.CutPrefix(got, errorBlock(t, c, tt.key, a, a))
				switch {
				case !ok:
					t.Errorf("stderr = %q, want it to start with %q", got, errorBlock(t, c, tt.key, a, a))
				case tt.key == "err.unexpected":
					label := "  " + msg(t, c, "ui.msg.details") + " "
					if !strings.HasPrefix(rest, label) || strings.Count(rest, "\n") != 1 || !strings.HasSuffix(rest, "\n") {
						t.Errorf("stderr after the fix = %q, want one line that starts with %q", rest, label)
					}
				case rest != "":
					t.Errorf("stderr = %q, want no more than the block", got)
				}
			})
		}
	}
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(list))
	for i, d := range list {
		names[i] = d.Name()
	}
	return names
}

// A relative home would read and write in the current directory; the test is
// not parallel because Chdir changes it for the whole process. The files say
// lang: en, so a Russian message also shows that neither was read.
func TestConfigValidateRelativeHome(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeConfig(t, filepath.Join(dir, "rel", ".config", "photosync", "config.yaml"), "lang: en\n"+validFile)
	writeConfig(t, filepath.Join(dir, ".config", "photosync", "config.yaml"), "lang: en\n"+validFile)
	before := entries(t, dir)
	want := errorBlock(t, i18n.New("ru"), "err.config_file.home_unknown", nil, nil)
	for _, home := range []string{"", ".", "rel", "./rel"} {
		t.Run(home, func(t *testing.T) {
			e, stdout, stderr := testEnv([]string{"config", "validate"}, nil, false)
			e.home = home
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			if got := stderr.String(); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
	if after := entries(t, dir); !slices.Equal(after, before) {
		t.Errorf("the current directory holds %q, want %q", after, before)
	}
}

// The home folder matters only to the default place.
func TestConfigValidatePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) (args []string, vars map[string]string, home, path string)
	}{
		{"default place", func(t *testing.T) ([]string, map[string]string, string, string) {
			home := t.TempDir()
			return nil, nil, home, writeConfig(t, filepath.Join(home, ".config", "photosync", "config.yaml"), validFile)
		}},
		{"--config without a home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, nil, "", path
		}},
		{"--config with a relative home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, nil, "rel", path
		}},
		{"PHOTOSYNC_CONFIG without a home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path
		}},
		{"--config beats PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, map[string]string{"PHOTOSYNC_CONFIG": fileWith("bogus: 1\n")(t)}, t.TempDir(), path
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			args, vars, home, path := tt.setup(t)
			e, stdout, stderr := testEnv(append([]string{"config", "validate"}, args...), vars, false)
			e.home = home
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got, want := stdout.String(), summary(t, i18n.New("ru"), path, 0); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// A file that --config names by mistake must not reach the output: only the
// keys, values and lines of *config.Error do, and these files give none.
func TestConfigValidateForeignFile(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"tokens": `{"access_token": "` + marker + `", "refresh_token": "` + marker + `"}` + "\n",
		"env":    "KEY=" + marker + "\n",
		"pem":    "-----BEGIN PRIVATE KEY-----\n" + marker + "\n-----END PRIVATE KEY-----\n",
	}
	start := msg(t, i18n.New("ru"), "ui.msg.error") + " config.yaml:1"
	for name, data := range files {
		for _, format := range []string{"text", "json", "yaml"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				t.Parallel()
				e, stdout, stderr := testEnv([]string{"--output", format, "config", "validate", "--config", fileWith(data)(t)}, nil, false)
				if code := run(e); code != 1 {
					t.Errorf("exit code = %d, want 1", code)
				}
				if got := stderr.String(); !strings.HasPrefix(got, start) || strings.Contains(got, marker) {
					t.Errorf("stderr = %q, want it to start with %q and lack %q", got, start, marker)
				}
				if got := stdout.String(); !strings.Contains(got, "config.yaml") || strings.Contains(got, marker) {
					t.Errorf("stdout = %q, want the file and no %q", got, marker)
				}
			})
		}
	}
}

func TestConfigValidateFormats(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	message, fix := msg(t, ru, "err.config.unknown_key"), msg(t, ru, "err.config.unknown_key.fix")
	// The expected JSON and YAML are literals with %[1]s for the path: the test
	// must not repeat the encoding under test.
	tests := []struct {
		name, data       string
		faults           []fault
		jsonOut, yamlOut string
	}{
		{
			name:    "valid",
			data:    validFile,
			jsonOut: "{\n  \"file\": \"%[1]s\",\n  \"errors\": []\n}\n",
			yamlOut: "file: %[1]s\nerrors: []\n",
		},
		{
			name:   "fault",
			data:   "sync:\n  polices: {}\n",
			faults: []fault{{place: "config.yaml:2, sync.polices", code: "unknown_key"}},
			jsonOut: "{\n" +
				"  \"file\": \"%[1]s\",\n" +
				"  \"errors\": [\n" +
				"    {\n" +
				"      \"code\": \"config.unknown_key\",\n" +
				"      \"params\": {\n" +
				"        \"key\": \"sync.polices\",\n" +
				"        \"value\": \"\",\n" +
				"        \"line\": 2\n" +
				"      },\n" +
				"      \"message\": \"" + message + "\",\n" +
				"      \"fix\": \"" + fix + "\"\n" +
				"    }\n" +
				"  ]\n" +
				"}\n",
			yamlOut: "file: %[1]s\n" +
				"errors:\n" +
				"  - code: config.unknown_key\n" +
				"    params:\n" +
				"      key: sync.polices\n" +
				"      value: \"\"\n" +
				"      line: 2\n" +
				"    message: " + message + "\n" +
				"    fix: " + fix + "\n",
		},
	}
	for _, tt := range tests {
		layouts := map[string]string{"json": tt.jsonOut, "yaml": tt.yamlOut}
		for _, format := range []string{"text", "table", "json", "yaml"} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				t.Parallel()
				path := fileWith(tt.data)(t)
				e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path, "--output", format}, nil, false)
				if code, want := run(e), min(len(tt.faults), 1); code != want {
					t.Errorf("exit code = %d, want %d", code, want)
				}
				if got, want := stderr.String(), faultBlocks(t, ru, tt.faults); got != want {
					t.Errorf("stderr = %q, want %q", got, want)
				}
				want := summary(t, ru, path, len(tt.faults))
				if layout, ok := layouts[format]; ok {
					want = fmt.Sprintf(layout, path)
				}
				if got := stdout.String(); got != want {
					t.Errorf("stdout = %q, want %q", got, want)
				}
			})
		}
	}

	// Text and table escape what json and yaml keep as it is.
	name, value := "x"+evil+".yaml", evil+"x"
	for _, format := range []string{"text", "table"} {
		t.Run("control characters in a valid file/"+format, func(t *testing.T) {
			t.Parallel()
			path := writeConfig(t, filepath.Join(t.TempDir(), name), validFile)
			e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path, "--output", format}, nil, false)
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			got := stdout.String()
			assertClean(t, got)
			if want := summary(t, ru, i18n.Escape(path), 0); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
	for _, format := range []string{"text", "table", "json", "yaml"} {
		t.Run("control characters/"+format, func(t *testing.T) {
			t.Parallel()
			path := writeConfig(t, filepath.Join(t.TempDir(), name), withPolicy("    conflict: "+yamlEvil("x")+"\n"))
			e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path, "--output", format}, nil, false)
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			assertClean(t, stderr.String())
			got := stdout.String()
			switch format {
			case "text", "table":
				assertClean(t, got)
				if want := summary(t, ru, i18n.Escape(path), 1); got != want {
					t.Errorf("stdout = %q, want %q", got, want)
				}
			case "json":
				var doc struct {
					File   string `json:"file"`
					Errors []struct {
						Code   string `json:"code"`
						Params struct {
							Value string `json:"value"`
						} `json:"params"`
					} `json:"errors"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
					t.Fatalf("stdout %q: %v", got, err)
				}
				if doc.File != path || len(doc.Errors) != 1 || doc.Errors[0].Code != "config.conflict_invalid" || doc.Errors[0].Params.Value != value {
					t.Errorf("document = %+v, want file %q and one config.conflict_invalid with value %q", doc, path, value)
				}
			case "yaml":
				if !strings.Contains(got, "\n  - code: config.conflict_invalid\n") {
					t.Errorf("stdout = %q, want the fault config.conflict_invalid", got)
				}
			}
			if strings.Contains(got, esc) {
				t.Errorf("stdout = %q, want no ESC", got)
			}
		})
	}
}

// json and yaml print every exported field: one without equal tags would
// reach the output under its name in Go, and the catalog must stay inside.
func TestReportTags(t *testing.T) {
	t.Parallel()

	for _, typ := range []reflect.Type{reflect.TypeFor[report](), reflect.TypeFor[finding](), reflect.TypeFor[params]()} {
		for i := range typ.NumField() {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			if tag := f.Tag.Get("json"); tag == "" || tag != f.Tag.Get("yaml") {
				t.Errorf("%s.%s: json tag %q, yaml tag %q; want equal and not empty", typ.Name(), f.Name, tag, f.Tag.Get("yaml"))
			}
		}
	}
}

// The last line is a literal: help.more gains the path of the group, and an
// expectation from the catalog would follow a catalog that lost it.
var configMore = map[string]string{
	"ru": "Справка о команде: photosync help config <команда>\n",
	"en": "Help for a command: photosync help config <command>\n",
}

func commandHelp(t *testing.T, lang, id string) string {
	t.Helper()
	c := i18n.New(lang)
	_, flags, _ := strings.Cut(versionHelp[lang], msg(t, c, "help.global_flags")+"\n")
	s := msg(t, c, "help."+id+".long") + "\n\n" + msg(t, c, "help.usage") + "\n  " + msg(t, c, "help."+id+".usage") + "\n"
	if id == "config" {
		s += "\n" + msg(t, c, "help.commands") + "\n  validate    " + msg(t, c, "help.config.validate.short") + "\n"
	}
	s += "\n" + msg(t, c, "help.global_flags") + "\n" + flags
	if id == "config" {
		s += "\n" + configMore[lang]
	}
	return s
}

func TestConfigGroup(t *testing.T) {
	t.Parallel()

	helps := []struct {
		args     []string
		lang, id string
	}{
		{[]string{"config"}, "ru", "config"},
		{[]string{"config", "--help"}, "ru", "config"},
		{[]string{"help", "config"}, "ru", "config"},
		{[]string{"config", "-h", "--lang", "en"}, "en", "config"},
		{[]string{"help", "config", "validate"}, "ru", "config.validate"},
		{[]string{"config", "validate", "--help"}, "ru", "config.validate"},
		{[]string{"--lang", "en", "help", "config", "validate"}, "en", "config.validate"},
	}
	for _, tt := range helps {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, colorTerm, true)
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got, want := stdout.String(), commandHelp(t, tt.lang, tt.id); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}

	unknown := []any{"bogus", "photosync config"}
	mistyped := []any{"valdate", "config validate"}
	extra := []any{"config validate", "extra"}
	faults := []struct {
		args  []string
		key   string
		kargs []any
	}{
		{[]string{"config", "bogus"}, "err.cli.unknown_command", unknown},
		{[]string{"help", "config", "bogus"}, "err.cli.unknown_command", unknown},
		{[]string{"config", "x" + evil}, "err.cli.unknown_command", []any{i18n.Escape("x" + evil), "photosync config"}},
		{[]string{"config", "valdate"}, "err.cli.unknown_command_typo", mistyped},
		{[]string{"help", "config", "valdate"}, "err.cli.unknown_command_typo", mistyped},
		{[]string{"config", "validate", "extra"}, "err.cli.extra_args", extra},
		{[]string{"help", "config", "validate", "extra"}, "err.cli.extra_args", extra},
	}
	for _, tt := range faults {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, nil, false)
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			got := stderr.String()
			assertClean(t, got)
			if want := errorBlock(t, i18n.New("ru"), tt.key, tt.kargs, tt.kargs); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

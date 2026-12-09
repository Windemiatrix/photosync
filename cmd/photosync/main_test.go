package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

func TestResolve(t *testing.T) {
	t.Parallel()

	revision := debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef"}
	info := func(mainVersion string, settings ...debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: mainVersion}, Settings: settings}
	}

	dirty := debug.BuildSetting{Key: "vcs.modified", Value: "true"}

	tests := []struct {
		name    string
		version string
		commit  string
		info    *debug.BuildInfo
		want    string
	}{
		{
			name:    "link-time values win over build info",
			version: "v1.2.3",
			commit:  "abc123",
			info:    info("v9.9.9", debug.BuildSetting{Key: "vcs.revision", Value: "ffff"}),
			want:    "v1.2.3 abc123",
		},
		{
			name: "empty values fall back to build info",
			info: info("v0.4.0-alpha.1", revision),
			want: "v0.4.0-alpha.1 0123456789abcdef",
		},
		{
			name:    "only the commit is missing",
			version: "v1.2.3",
			info:    info("v9.9.9", revision),
			want:    "v1.2.3 0123456789abcdef",
		},
		{
			name:   "only the version is missing",
			commit: "abc123",
			info:   info("v0.5.0", revision),
			want:   "v0.5.0 abc123",
		},
		{
			name: "dirty tree is marked on the vcs revision",
			info: info("v0.4.0", revision, dirty),
			want: "v0.4.0 0123456789abcdef+dirty",
		},
		{
			name:   "dirty tree does not mark the link-time commit",
			commit: "abc123",
			info:   info("v0.4.0", revision, dirty),
			want:   "v0.4.0 abc123",
		},
		{
			name: "devel build without vcs data",
			info: info("(devel)"),
			want: "devel unknown",
		},
		{
			name: "build info unavailable",
			want: "devel unknown",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ver, rev := resolve(tt.version, tt.commit, tt.info)
			if got := ver + " " + rev; got != tt.want {
				t.Errorf("resolve() = %q, want %q", got, tt.want)
			}
		})
	}
}

const marker = "not-a-secret-v3r"

var goPart = runtime.Version() + ", " + runtime.GOOS + "/" + runtime.GOARCH

// The expected JSON and YAML are literals, not an encoding of the value: the
// test must not repeat the code under test.
var (
	jsonTail = `  "go": "` + runtime.Version() + `",` + "\n" +
		`  "os": "` + runtime.GOOS + `",` + "\n" +
		`  "arch": "` + runtime.GOARCH + `",` + "\n"
	yamlTail = "go: " + runtime.Version() + "\nos: " + runtime.GOOS + "\narch: " + runtime.GOARCH + "\n"
)

func buildInfo(settings ...debug.BuildSetting) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: settings}
}

func TestVersionLine(t *testing.T) {
	t.Parallel()

	buildTime := debug.BuildSetting{Key: "vcs.time", Value: "2024-05-01T10:00:00Z"}
	cgo := debug.BuildSetting{Key: "CGO_ENABLED", Value: "1"}

	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{
			name: "full build info",
			info: buildInfo(buildTime, cgo),
			want: "photosync v1.2.3 (commit abc123, 2024-05-01T10:00:00Z, " + goPart + ", CGO_ENABLED=1)",
		},
		{
			name: "cgo disabled",
			info: buildInfo(buildTime, debug.BuildSetting{Key: "CGO_ENABLED", Value: "0"}),
			want: "photosync v1.2.3 (commit abc123, 2024-05-01T10:00:00Z, " + goPart + ", CGO_ENABLED=0)",
		},
		{
			name: "no vcs time",
			info: buildInfo(cgo),
			want: "photosync v1.2.3 (commit abc123, " + goPart + ", CGO_ENABLED=1)",
		},
		{
			name: "no CGO_ENABLED",
			info: buildInfo(buildTime),
			want: "photosync v1.2.3 (commit abc123, 2024-05-01T10:00:00Z, " + goPart + ")",
		},
		{
			name: "build info unavailable",
			want: "photosync v1.2.3 (commit abc123, " + goPart + ")",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := newVersion("v1.2.3", "abc123", tt.info).Document()
			if want := (cliout.Document{Title: tt.want}); !reflect.DeepEqual(got, want) {
				t.Errorf("Document() = %#v, want %#v", got, want)
			}
		})
	}
}

func TestVersionWhitelist(t *testing.T) {
	t.Parallel()

	info := &debug.BuildInfo{
		Path: marker,
		Main: debug.Module{Path: marker, Version: "v1.0.0", Sum: marker},
		Deps: []*debug.Module{{Path: marker, Version: marker, Sum: marker}},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.time", Value: "2024-05-01T10:00:00Z"},
			{Key: "vcs.modified", Value: "false"},
			{Key: "CGO_ENABLED", Value: "1"},
			{Key: "-ldflags", Value: "-X main.yandexClientSecret=" + marker},
			{Key: "-tags", Value: marker},
			{Key: "-gcflags", Value: marker},
			{Key: "-asmflags", Value: marker},
			{Key: "CGO_CFLAGS", Value: marker},
			{Key: "CGO_LDFLAGS", Value: marker},
			{Key: "DefaultGODEBUG", Value: marker},
			{Key: "vcs", Value: marker},
		},
	}
	line := "photosync v1.0.0 (commit abc123, 2024-05-01T10:00:00Z, " + goPart + ", CGO_ENABLED=1)\n"
	want := map[cliout.Format]string{
		cliout.FormatText:  line,
		cliout.FormatTable: line,
		cliout.FormatJSON: "{\n" +
			`  "version": "v1.0.0",` + "\n" +
			`  "commit": "abc123",` + "\n" +
			`  "commit_time": "2024-05-01T10:00:00Z",` + "\n" +
			jsonTail +
			`  "cgo_enabled": "1"` + "\n}\n",
		cliout.FormatYAML: "version: v1.0.0\n" +
			"commit: abc123\n" +
			`commit_time: "2024-05-01T10:00:00Z"` + "\n" +
			yamlTail +
			`cgo_enabled: "1"` + "\n",
	}
	// Both orders: a leak that the first or the last match wins must show.
	for range 2 {
		for format, wantOut := range want {
			var buf bytes.Buffer
			if err := cliout.Write(&buf, format, newVersion("", "", info)); err != nil {
				t.Fatalf("Write(%s) error = %v", format, err)
			}
			got := buf.String()
			if got != wantOut {
				t.Errorf("%s output = %q, want %q", format, got, wantOut)
			}
			if strings.Contains(got, marker) {
				t.Errorf("%s output = %q, want no %q", format, got, marker)
			}
		}
		slices.Reverse(info.Settings)
	}
}

func TestVersionDirtyCommit(t *testing.T) {
	t.Parallel()

	info := buildInfo(
		debug.BuildSetting{Key: "vcs.revision", Value: "abc123"},
		debug.BuildSetting{Key: "vcs.modified", Value: "true"},
	)
	want := map[cliout.Format]string{
		cliout.FormatJSON: `  "commit": "abc123+dirty",` + "\n",
		cliout.FormatYAML: "\ncommit: abc123+dirty\n",
	}
	for format, line := range want {
		var buf bytes.Buffer
		if err := cliout.Write(&buf, format, newVersion("v1.0.0", "", info)); err != nil {
			t.Fatalf("Write(%s) error = %v", format, err)
		}
		if got := buf.String(); !strings.Contains(got, line) {
			t.Errorf("%s output = %q, want it to contain %q", format, got, line)
		}
	}
}

func TestVersionTags(t *testing.T) {
	t.Parallel()

	exportedFields(t, reflect.TypeFor[versionInfo]())
}

// exportedFields fails on an exported field of a result whose json and yaml
// keys differ: json and yaml print the same keys.
func exportedFields(t *testing.T, typ reflect.Type) []string {
	t.Helper()
	var names []string
	for i := range typ.NumField() {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		names = append(names, f.Name)
		if json := f.Tag.Get("json"); json == "" || json != f.Tag.Get("yaml") {
			t.Errorf("field %s: json tag %q, yaml tag %q; want equal and not empty", f.Name, json, f.Tag.Get("yaml"))
		}
	}
	return names
}

const (
	esc  = string(rune(0x1b))
	rlo  = string(rune(0x202e))
	csi  = string(rune(0x9b))
	evil = esc + "[31m" + rlo + csi
	typo = "verison" //nolint:misspell // the typo is the input under test
)

// colorTerm allows color as far as the environment goes, so that a test of
// stdout also shows that stdout is never colored.
var colorTerm = map[string]string{"TERM": "xterm-256color"}

func testEnv(args []string, vars map[string]string, tty bool) (e env, stdout, stderr *bytes.Buffer) {
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	return env{
		args:      args,
		getenv:    func(key string) string { return vars[key] },
		stdout:    stdout,
		stderr:    stderr,
		stderrTTY: tty,
		version:   "v1.2.3",
		commit:    "abc123",
		info:      buildInfo(debug.BuildSetting{Key: "CGO_ENABLED", Value: "1"}),
	}, stdout, stderr
}

// msg fails on a key that the catalog lacks: T gives such a key back, and the
// code and the test would then agree on it. It fails on "%!" too: the code
// would print that mark of a wrong argument just as the test expects it.
func msg(t *testing.T, c i18n.Catalog, key string, args ...any) string {
	t.Helper()
	s := c.T(key, args...)
	if s == key || strings.Contains(s, "%!") {
		t.Fatalf("T(%q, %q) = %q: no such key or wrong arguments", key, args, s)
	}
	return s
}

func errorBlock(t *testing.T, c i18n.Catalog, key string, textArgs, fixArgs []any) string {
	t.Helper()
	return msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.error"), msg(t, c, key, textArgs...)) + "\n  " +
		msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.fix"), msg(t, c, key+".fix", fixArgs...)) + "\n"
}

// assertClean takes the runes, not the bytes: the byte 0x9b is also a part of
// Cyrillic letters, such as Л. A lone 0x9b byte is invalid UTF-8.
func assertClean(t *testing.T, stderr string) {
	t.Helper()
	if !utf8.ValidString(stderr) || strings.ContainsAny(stderr, esc+rlo+csi) {
		t.Errorf("stderr = %q, want valid UTF-8 without ESC, U+202E and U+009B", stderr)
	}
}

func golden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHelp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		vars map[string]string
		lang string
	}{
		{name: "no arguments", lang: "ru"},
		{name: "--help", args: []string{"--help"}, lang: "ru"},
		{name: "-h", args: []string{"-h"}, lang: "ru"},
		{name: "help", args: []string{"help"}, lang: "ru"},
		{name: "--lang ru", args: []string{"--lang", "ru", "--help"}, vars: map[string]string{"PHOTOSYNC_LANG": "en"}, lang: "ru"},
		{name: "--lang en", args: []string{"--lang", "en", "--help"}, lang: "en"},
		{name: "--lang=en", args: []string{"--lang=en", "-h"}, lang: "en"},
		{name: "help --lang en", args: []string{"help", "--lang", "en"}, lang: "en"},
		{name: "PHOTOSYNC_LANG", args: []string{"--help"}, vars: map[string]string{"PHOTOSYNC_LANG": "en"}, lang: "en"},
		{name: "--output json", args: []string{"--output", "json"}, lang: "ru"},
		{name: "--output json --help", args: []string{"--output", "json", "--help"}, lang: "ru"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			vars := maps.Clone(colorTerm)
			maps.Copy(vars, tt.vars)
			e, stdout, stderr := testEnv(tt.args, vars, true)
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got, want := stdout.String(), golden(t, "help."+tt.lang+".golden"); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// The help of a command without subcommands has no list of commands and no
// flags of its own: --version belongs to the root only.
var versionHelp = map[string]string{
	"ru": "Печатает одной строкой версию photosync, коммит, версию Go, систему\n" +
		"и архитектуру. Приложите эту строку к сообщению об ошибке.\n\n" +
		"Использование:\n  photosync version [флаги]\n\n" +
		"Флаги для всех команд:\n" +
		"      --config       путь к файлу конфигурации (иначе PHOTOSYNC_CONFIG)\n" +
		"  -h, --help         показать справку\n" +
		"      --lang ru|en   язык интерфейса (иначе PHOTOSYNC_LANG, lang: в файле, ru)\n" +
		"      --no-color     не раскрашивать вывод (так же действует NO_COLOR)\n" +
		"      --output       формат вывода: text (по умолчанию), table, json или yaml\n",
	"en": "Prints the photosync version, commit, Go version, system and\n" +
		"architecture on one line. Attach this line to a bug report.\n\n" +
		"Usage:\n  photosync version [flags]\n\n" +
		"Flags for all commands:\n" +
		"      --config       path to the configuration file (else PHOTOSYNC_CONFIG)\n" +
		"  -h, --help         show help\n" +
		"      --lang ru|en   UI language (else PHOTOSYNC_LANG, lang: in the file, ru)\n" +
		"      --no-color     do not color the output (NO_COLOR does the same)\n" +
		"      --output       output format: text (default), table, json or yaml\n",
}

func TestVersionHelp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args []string
		lang string
	}{
		{[]string{"help", "version"}, "ru"},
		{[]string{"version", "-h"}, "ru"},
		{[]string{"version", "--lang", "en", "--help"}, "en"},
		{[]string{"help", "--output", "yaml", "version"}, "ru"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, colorTerm, true)
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got, want := stdout.String(), versionHelp[tt.lang]; got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

func langErr(value, source string) usageError {
	return usageError{key: "err.cli.lang_invalid", args: []any{value, source}}
}

func writeConfig(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The paths are made in the subtest, whose t owns the folder.
func fileWith(data string) func(*testing.T) string {
	return func(t *testing.T) string {
		t.Helper()
		return writeConfig(t, filepath.Join(t.TempDir(), "config.yaml"), data)
	}
}

func missingFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "config.yaml")
}

func folder(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func TestLanguage(t *testing.T) {
	t.Parallel()

	ruVar := map[string]string{"PHOTOSYNC_LANG": "ru"}
	enVar := map[string]string{"PHOTOSYNC_LANG": "en"}
	enFile := fileWith("lang: en\n")
	tests := []struct {
		name    string
		args    []string
		vars    map[string]string
		path    func(*testing.T) string // nil: no path
		want    string
		wantErr usageError
	}{
		{name: "nothing", want: "ru"},
		{name: "flag", args: []string{"--lang", "en"}, want: "en"},
		{name: "flag with =", args: []string{"--lang=en"}, want: "en"},
		{name: "flag after the command", args: []string{"version", "--lang", "en"}, want: "en"},
		{name: "after another flag", args: []string{"--no-color", "--lang", "en"}, want: "en"},
		{name: "variable", vars: enVar, want: "en"},
		{name: "flag ru beats the variable", args: []string{"--lang", "ru"}, vars: enVar, want: "ru"},
		{name: "flag en beats the variable", args: []string{"--lang", "en"}, vars: ruVar, want: "en"},
		{name: "empty variable", vars: map[string]string{"PHOTOSYNC_LANG": ""}, want: "ru"},
		{name: "not a flag after --", args: []string{"version", "--", "--lang", "en"}, want: "ru"},
		// cobra reports the flag; its error is in the language of the variable.
		{name: "flag without a value", args: []string{"--lang"}, vars: enVar, want: "en"},
		{name: "valid flag, unknown variable", args: []string{"--lang", "en"}, vars: map[string]string{"PHOTOSYNC_LANG": "de"}, want: "en"},
		{name: "unknown flag value", args: []string{"--lang", "de"}, wantErr: langErr("de", "--lang")},
		{name: "unknown flag value, valid variable", args: []string{"--lang", "de"}, vars: enVar, wantErr: langErr("de", "--lang")},
		{name: "upper case", args: []string{"--lang", "EN"}, wantErr: langErr("EN", "--lang")},
		{name: "unknown variable", vars: map[string]string{"PHOTOSYNC_LANG": "de"}, wantErr: langErr("de", "PHOTOSYNC_LANG")},

		{name: "file", path: enFile, want: "en"},
		{name: "file ru", path: fileWith("lang: ru\n"), want: "ru"},
		{name: "file without lang", path: fileWith("sync: {}\n"), want: "ru"},
		{name: "empty file", path: fileWith(""), want: "ru"},
		{name: "flag ru beats the file", args: []string{"--lang", "ru"}, path: enFile, want: "ru"},
		{name: "variable ru beats the file", vars: ruVar, path: enFile, want: "ru"},
		{name: "flag en beats a file ru", args: []string{"--lang", "en"}, path: fileWith("lang: ru\n"), want: "en"},
		{name: "variable en beats a file ru", vars: enVar, path: fileWith("lang: ru\n"), want: "en"},
		{name: "unknown flag value, file en", args: []string{"--lang", "de"}, path: enFile, wantErr: langErr("de", "--lang")},
		{name: "unknown variable, file en", vars: map[string]string{"PHOTOSYNC_LANG": "de"}, path: enFile, wantErr: langErr("de", "PHOTOSYNC_LANG")},
		{name: "unknown key", path: fileWith("lang: en\nbogus: 1\n"), want: "en"},
		{name: "unknown key before lang", path: fileWith("bogus: 1\nlang: en\n"), want: "en"},
		{name: "removed key", path: fileWith("lang: en\nsync:\n  albums_root: x\n"), want: "en"},
		{name: "wrong kind of another key", path: fileWith("lang: en\nsync:\n  settle_minutes: ten\n"), want: "en"},
		{name: "repeated key", path: fileWith("lang: en\nlang: ru\n"), want: "en"},
		{name: "unknown language in the file", path: fileWith("lang: de\n"), want: "ru"},
		{name: "unknown language and an unknown key", path: fileWith("lang: de\nbogus: 1\n"), want: "ru"},
		{name: "upper case in the file", path: fileWith("lang: EN\n"), want: "ru"},
		{name: "list for lang", path: fileWith("lang: [en]\n"), want: "ru"},
		{name: "syntax error", path: fileWith("lang: en\nsync: [\n"), want: "ru"},
		{name: "second document", path: fileWith("lang: en\n---\nlang: en\n"), want: "ru"},
		{name: "missing file", path: missingFile, want: "ru"},
		{name: "folder", path: folder, want: "ru"},
		{name: "empty path", path: func(*testing.T) string { return "" }, want: "ru"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var path string
			if tt.path != nil {
				path = tt.path(t)
			}
			got, err := language(previewFlags(tt.args), func(key string) string { return tt.vars[key] }, path)
			if tt.wantErr.key != "" {
				var ue usageError
				if !errors.As(err, &ue) || !reflect.DeepEqual(ue, tt.wantErr) {
					t.Errorf("language(%q) error = %#v, want %#v", tt.args, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("language(%q) = %q, %v; want %q, nil", tt.args, got, err, tt.want)
			}
		})
	}
}

func TestConfigPath(t *testing.T) {
	t.Parallel()

	const home = "/home/u"
	const byDefault = "/home/u/.config/photosync/config.yaml"
	fromVar := map[string]string{"PHOTOSYNC_CONFIG": "/b/c.yaml"}
	const flag, variable = "--config", "PHOTOSYNC_CONFIG"
	tests := []struct {
		name         string
		args         []string
		vars         map[string]string
		home         string
		want, source string
	}{
		{name: "flag", args: []string{"--config", "/a/c.yaml"}, home: home, want: "/a/c.yaml", source: flag},
		{name: "flag with =", args: []string{"--config=/a/c.yaml"}, home: home, want: "/a/c.yaml", source: flag},
		{name: "flag after the command", args: []string{"version", "--config=/a/c.yaml"}, home: home, want: "/a/c.yaml", source: flag},
		{name: "variable", vars: fromVar, home: home, want: "/b/c.yaml", source: variable},
		{name: "flag beats the variable", args: []string{"--config", "/a/c.yaml"}, vars: fromVar, home: home, want: "/a/c.yaml", source: flag},
		{name: "empty flag, variable", args: []string{"--config="}, vars: fromVar, home: home, want: "/b/c.yaml", source: variable},
		{name: "empty flag, no variable", args: []string{"--config="}, home: home, want: byDefault},
		{name: "empty variable", vars: map[string]string{"PHOTOSYNC_CONFIG": ""}, home: home, want: byDefault},
		{name: "default", home: home, want: byDefault},
		{name: "relative flag", args: []string{"--config", "rel.yaml"}, home: home, want: "rel.yaml", source: flag},
		{name: "tilde stays", args: []string{"--config", "~/c.yaml"}, home: home, want: "~/c.yaml", source: flag},
		{name: "not a flag after --", args: []string{"version", "--", "--config", "/a/c.yaml"}, home: home, want: byDefault},
		{name: "no home", want: ""},
		{name: "relative home", home: "rel", want: ""},
		{name: "dot as home", home: ".", want: ""},
		{name: "no home, flag", args: []string{"--config", "/a/c.yaml"}, want: "/a/c.yaml", source: flag},
		{name: "no home, variable", vars: fromVar, want: "/b/c.yaml", source: variable},
		{name: "relative home, flag", args: []string{"--config", "/a/c.yaml"}, home: "rel", want: "/a/c.yaml", source: flag},
		{name: "relative home, variable", vars: fromVar, home: "rel", want: "/b/c.yaml", source: variable},
		{name: "no home, empty flag", args: []string{"--config="}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, source := configPath(previewFlags(tt.args), func(key string) string { return tt.vars[key] }, tt.home)
			if got != tt.want || source != tt.source {
				t.Errorf("configPath(%q, %q, %q) = %q, %q; want %q, %q", tt.args, tt.vars, tt.home, got, source, tt.want, tt.source)
			}
		})
	}
}

// The language comes from the file at every place that names it, and the help
// shows it in the golden.
func TestConfigFileLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T) (args []string, vars map[string]string, home string)
		lang  string
	}{
		{"--config", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config", fileWith("lang: en\n")(t), "--help"}, nil, ""
		}, "en"},
		{"--config=", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config=" + fileWith("lang: en\n")(t), "--help"}, nil, ""
		}, "en"},
		{"--config after help", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"help", "--config", fileWith("lang: en\n")(t)}, nil, ""
		}, "en"},
		{"PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--help"}, map[string]string{"PHOTOSYNC_CONFIG": fileWith("lang: en\n")(t)}, ""
		}, "en"},
		{"flag beats the variable", func(t *testing.T) ([]string, map[string]string, string) {
			vars := map[string]string{"PHOTOSYNC_CONFIG": fileWith("lang: en\n")(t)}
			return []string{"--config", fileWith("lang: ru\n")(t), "--help"}, vars, ""
		}, "ru"},
		{"variable beats the default file", func(t *testing.T) ([]string, map[string]string, string) {
			home := t.TempDir()
			writeConfig(t, filepath.Join(home, ".config", "photosync", "config.yaml"), "lang: ru\n")
			return []string{"--help"}, map[string]string{"PHOTOSYNC_CONFIG": fileWith("lang: en\n")(t)}, home
		}, "en"},
		{"default file", func(t *testing.T) ([]string, map[string]string, string) {
			home := t.TempDir()
			writeConfig(t, filepath.Join(home, ".config", "photosync", "config.yaml"), "lang: en\n")
			return []string{"--help"}, nil, home
		}, "en"},
		{"--lang beats the file", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--lang", "ru", "--config", fileWith("lang: en\n")(t), "--help"}, nil, ""
		}, "ru"},
		{"PHOTOSYNC_LANG beats the file", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config", fileWith("lang: ru\n")(t), "--help"}, map[string]string{"PHOTOSYNC_LANG": "en"}, ""
		}, "en"},
		{"unknown key in the file", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config", fileWith("lang: en\nbogus: 1\n")(t), "--help"}, nil, ""
		}, "en"},
		{"syntax error in the file", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config", fileWith("lang: en\nsync: [\n")(t), "--help"}, nil, ""
		}, "ru"},
		{"no file", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--config", missingFile(t), "--help"}, nil, ""
		}, "ru"},
		{"no file in the default place", func(t *testing.T) ([]string, map[string]string, string) {
			return []string{"--help"}, nil, t.TempDir()
		}, "ru"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			args, vars, home := tt.setup(t)
			all := maps.Clone(colorTerm)
			maps.Copy(all, vars)
			e, stdout, stderr := testEnv(args, all, true)
			e.home = home
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got, want := stdout.String(), golden(t, "help."+tt.lang+".golden"); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// The file is read for the language only: its faults are for config validate,
// and version must stay quiet about them, whatever the file holds.
func TestConfigFileFaultsAreQuiet(t *testing.T) {
	t.Parallel()

	evilKey := `"\e[31m` + rlo + `\x9b` + marker + `"`
	files := map[string]string{
		"evil key":               evilKey + ": 1\n",
		"evil key and syntax":    evilKey + ": 1\nsync: [\n",
		"evil key under lang en": "lang: en\n" + evilKey + ": " + marker + "\n",
		"marker as a value":      "lang: en\nsync:\n  settle_minutes: " + marker + "\n",
	}
	line := "photosync v1.2.3 (commit abc123, " + goPart + ", CGO_ENABLED=1)\n"
	for name, data := range files {
		for _, viaVar := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/variable=%t", name, viaVar), func(t *testing.T) {
				t.Parallel()
				path := fileWith(data)(t)
				args, vars := []string{"version", "--config", path}, colorTerm
				if viaVar {
					args, vars = []string{"version"}, map[string]string{"PHOTOSYNC_CONFIG": path, "TERM": "xterm-256color"}
				}
				e, stdout, stderr := testEnv(args, vars, true)
				if code := run(e); code != 0 {
					t.Errorf("exit code = %d, want 0", code)
				}
				if got := stdout.String(); got != line {
					t.Errorf("stdout = %q, want %q", got, line)
				}
				if stderr.Len() != 0 {
					t.Errorf("stderr = %q, want empty", stderr.String())
				}
			})
		}
	}
}

// A relative home would put the file in the current directory; the test is not
// parallel because Chdir changes it for the whole process.
func TestConfigPathRelativeHome(t *testing.T) {
	want := golden(t, "help.ru.golden")
	dir := t.TempDir()
	t.Chdir(dir)
	writeConfig(t, filepath.Join(dir, "rel", ".config", "photosync", "config.yaml"), "lang: en\n")
	writeConfig(t, filepath.Join(dir, ".config", "photosync", "config.yaml"), "lang: en\n")
	for _, home := range []string{"", ".", "rel", "./rel"} {
		t.Run(home, func(t *testing.T) {
			e, stdout, stderr := testEnv([]string{"--help"}, colorTerm, true)
			e.home = home
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if got := stdout.String(); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

func outputErr(value string) usageError {
	return usageError{key: "err.cli.output_format", args: []any{value, "--output"}}
}

func TestOutputFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		want    cliout.Format
		wantErr usageError
	}{
		{name: "nothing", want: cliout.FormatText},
		{name: "json", args: []string{"--output", "json"}, want: cliout.FormatJSON},
		{name: "yaml with =", args: []string{"--output=yaml"}, want: cliout.FormatYAML},
		{name: "table after the command", args: []string{"version", "--output", "table"}, want: cliout.FormatTable},
		{name: "json before the command", args: []string{"--output", "json", "version"}, want: cliout.FormatJSON},
		{name: "text", args: []string{"--output", "text"}, want: cliout.FormatText},
		{name: "the last one wins", args: []string{"--output", "yaml", "--output", "json"}, want: cliout.FormatJSON},
		{name: "not a flag after --", args: []string{"version", "--", "--output", "json"}, want: cliout.FormatText},
		// cobra reports the flag.
		{name: "flag without a value", args: []string{"--output"}, want: cliout.FormatText},
		{name: "unknown format", args: []string{"--output", "xml"}, wantErr: outputErr("xml")},
		{name: "upper case", args: []string{"--output", "JSON"}, wantErr: outputErr("JSON")},
		{name: "empty value", args: []string{"--output="}, wantErr: outputErr("")},
		{name: "control characters", args: []string{"--output", evil}, wantErr: outputErr(i18n.Escape(evil))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := outputFormat(previewFlags(tt.args))
			if tt.wantErr.key != "" {
				var ue usageError
				if !errors.As(err, &ue) || !reflect.DeepEqual(ue, tt.wantErr) {
					t.Errorf("outputFormat(%q) error = %#v, want %#v", tt.args, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("outputFormat(%q) = %q, %v; want %q, nil", tt.args, got, err, tt.want)
			}
		})
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()

	lone := "x" + string([]byte{0x9b})
	tests := []struct {
		name      string
		args      []string
		vars      map[string]string
		lang      string
		key       string
		kargs     []any
		fixArgs   []any // nil: kargs
		detail    string
		anyDetail bool // pflag words the detail: only its label is pinned
	}{
		{name: "unknown command", args: []string{"unknown-command"}, key: "err.cli.unknown_command", kargs: []any{"unknown-command", "photosync"}},
		{name: "typo", args: []string{typo}, key: "err.cli.unknown_command_typo", kargs: []any{typo, "version"}},
		{name: "help with a typo", args: []string{"help", typo}, key: "err.cli.unknown_command_typo", kargs: []any{typo, "version"}},
		{name: "completion", args: []string{"completion"}, key: "err.cli.unknown_command", kargs: []any{"completion", "photosync"}},
		{name: "in English", args: []string{"--lang", "en", "unknown-command"}, lang: "en", key: "err.cli.unknown_command", kargs: []any{"unknown-command", "photosync"}},
		{name: "unknown flag", args: []string{"--bogus"}, key: "err.cli.flag", fixArgs: []any{"photosync"}, detail: "unknown flag: --bogus"},
		{name: "flag without a value", args: []string{"--lang"}, key: "err.cli.flag", fixArgs: []any{"photosync"}, anyDetail: true},
		{name: "extra argument", args: []string{"version", "extra"}, key: "err.cli.extra_args", kargs: []any{"version", "extra"}},
		{name: "help with an extra argument", args: []string{"help", "version", "extra"}, key: "err.cli.extra_args", kargs: []any{"version", "extra"}},
		{name: "flag after --", args: []string{"version", "--", "--lang", "en"}, key: "err.cli.extra_args", kargs: []any{"version", "--lang"}},
		{name: "unknown language in the flag", args: []string{"--lang", "de"}, key: "err.cli.lang_invalid", kargs: []any{"de", "--lang"}},
		{name: "unknown language in the variable", vars: map[string]string{"PHOTOSYNC_LANG": "de"}, key: "err.cli.lang_invalid", kargs: []any{"de", "PHOTOSYNC_LANG"}},
		{name: "control characters in a command", args: []string{"x" + evil}, key: "err.cli.unknown_command", kargs: []any{i18n.Escape("x" + evil), "photosync"}},
		{name: "control characters in an argument", args: []string{"version", "extra" + evil}, key: "err.cli.extra_args", kargs: []any{"version", i18n.Escape("extra" + evil)}},
		{name: "invalid UTF-8 in a command", args: []string{lone}, key: "err.cli.unknown_command", kargs: []any{i18n.Escape(lone), "photosync"}},
		{name: "control characters in a flag", args: []string{"--bo" + evil + "gus"}, key: "err.cli.flag", fixArgs: []any{"photosync"}, detail: "unknown flag: --bo" + i18n.Escape(evil) + "gus"},
		{name: "control characters in the flag value", args: []string{"--lang", evil}, key: "err.cli.lang_invalid", kargs: []any{i18n.Escape(evil), "--lang"}},
		{name: "control characters in the variable", vars: map[string]string{"PHOTOSYNC_LANG": evil}, key: "err.cli.lang_invalid", kargs: []any{i18n.Escape(evil), "PHOTOSYNC_LANG"}},
		{name: "unknown format before the command", args: []string{"--output", "xml", "version"}, key: "err.cli.output_format", kargs: []any{"xml", "--output"}},
		{name: "unknown format after the command", args: []string{"version", "--output", "xml"}, key: "err.cli.output_format", kargs: []any{"xml", "--output"}},
		{name: "unknown format without a command", args: []string{"--output", "xml"}, key: "err.cli.output_format", kargs: []any{"xml", "--output"}},
		{name: "unknown format with --help", args: []string{"--output", "xml", "--help"}, key: "err.cli.output_format", kargs: []any{"xml", "--output"}},
		{name: "unknown format in English", args: []string{"--lang", "en", "--output", "xml"}, lang: "en", key: "err.cli.output_format", kargs: []any{"xml", "--output"}},
		{name: "control characters in the format", args: []string{"--output", evil}, key: "err.cli.output_format", kargs: []any{i18n.Escape(evil), "--output"}},
		{name: "invalid UTF-8 in the format", args: []string{"--output", lone}, key: "err.cli.output_format", kargs: []any{i18n.Escape(lone), "--output"}},
		{name: "format without a value", args: []string{"version", "--output"}, key: "err.cli.flag", fixArgs: []any{"photosync version"}, anyDetail: true},
		{name: "unknown command with a format", args: []string{"--output", "json", "unknown-command"}, key: "err.cli.unknown_command", kargs: []any{"unknown-command", "photosync"}},
		{name: "unknown language and format", args: []string{"--lang", "de", "--output", "xml"}, key: "err.cli.lang_invalid", kargs: []any{"de", "--lang"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, tt.vars, false)
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			got := stderr.String()
			assertClean(t, got)
			fixArgs := tt.fixArgs
			if fixArgs == nil {
				fixArgs = tt.kargs
			}
			c := i18n.New(tt.lang)
			want := errorBlock(t, c, tt.key, tt.kargs, fixArgs)
			if tt.key == "err.cli.lang_invalid" {
				want += errorBlock(t, i18n.New("en"), tt.key, tt.kargs, fixArgs)
			}
			if tt.detail != "" {
				want += "  " + msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.details"), tt.detail) + "\n"
			}
			rest, ok := strings.CutPrefix(got, want)
			switch {
			case !ok:
				t.Errorf("stderr = %q, want it to start with %q", got, want)
			case tt.anyDetail:
				label := "  " + msg(t, c, "ui.msg.details") + " "
				if !strings.HasPrefix(rest, label) || strings.Count(rest, "\n") != 1 || !strings.HasSuffix(rest, "\n") {
					t.Errorf("stderr after the fix = %q, want one line that starts with %q", rest, label)
				}
			case rest != "":
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

func TestUsageErrorText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		vars map[string]string
		want string
	}{
		{
			name: "ru",
			args: []string{typo},
			want: "Ошибка: в этой версии нет команды «" + typo + "».\n" +
				"  Что делать: вероятно, вы имели в виду photosync version.\n",
		},
		{
			name: "en",
			args: []string{"--lang", "en", "--bogus"},
			want: "Error: a flag is unknown or its value does not fit.\n" +
				"  What to do: check the flags against the help: photosync --help.\n" +
				"  Details: unknown flag: --bogus.\n",
		},
		{
			name: "unknown format, ru",
			args: []string{"--output", "xml", "version"},
			want: "Ошибка: формат «xml» в --output неизвестен.\n" +
				"  Что делать: укажите в --output «text», «table», «json» или «yaml».\n",
		},
		{
			name: "unknown format, en",
			args: []string{"--lang", "en", "version", "--output", "xml"},
			want: "Error: the format “xml” in --output is unknown.\n" +
				"  What to do: set --output to “text”, “table”, “json” or “yaml”.\n",
		},
		{
			name: "unknown language, in both",
			vars: map[string]string{"PHOTOSYNC_LANG": "de"},
			want: "Ошибка: язык «de» в PHOTOSYNC_LANG неизвестен.\n" +
				"  Что делать: укажите в PHOTOSYNC_LANG «ru» или «en».\n" +
				"Error: the language “de” in PHOTOSYNC_LANG is unknown.\n" +
				"  What to do: set PHOTOSYNC_LANG to “ru” or “en”.\n",
		},
		{
			name: "unknown command of the root",
			args: []string{"bogus"},
			want: "Ошибка: в этой версии нет команды «bogus».\n" +
				"  Что делать: сверьте «bogus» со списком команд: photosync --help.\n",
		},
		{
			name: "unknown command of config",
			args: []string{"config", "bogus"},
			want: "Ошибка: в этой версии нет команды «bogus».\n" +
				"  Что делать: сверьте «bogus» со списком команд: photosync config --help.\n",
		},
		{
			name: "unknown command of config, en",
			args: []string{"--lang", "en", "help", "config", "bogus"},
			want: "Error: this version has no command “bogus”.\n" +
				"  What to do: compare “bogus” with the list of commands: photosync config --help.\n",
		},
		{
			name: "typo in a command of config",
			args: []string{"config", "valdate"},
			want: "Ошибка: в этой версии нет команды «valdate».\n" +
				"  Что делать: вероятно, вы имели в виду photosync config validate.\n",
		},
		{
			name: "extra argument of config validate",
			args: []string{"config", "validate", "extra"},
			want: "Ошибка: лишний аргумент «extra»: команда config validate его не ждёт.\n" +
				"  Что делать: уберите его; справка: photosync help config validate.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, tt.vars, false)
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			if got := stderr.String(); got != tt.want {
				t.Errorf("stderr = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestColor(t *testing.T) {
	t.Parallel()

	for _, tty := range []bool{false, true} {
		for _, flag := range []bool{false, true} {
			for _, noColor := range []string{"", "1"} {
				for _, term := range []string{"xterm-256color", "dumb"} {
					args := []string{"unknown-command"}
					if flag {
						args = append([]string{"--no-color"}, args...)
					}
					name := fmt.Sprintf("tty=%t/--no-color=%t/NO_COLOR=%s/TERM=%s", tty, flag, noColor, term)
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						e, stdout, stderr := testEnv(args, map[string]string{"NO_COLOR": noColor, "TERM": term}, tty)
						if code := run(e); code != 1 || stdout.Len() != 0 {
							t.Errorf("exit code = %d, stdout = %q; want 1 and empty", code, stdout.String())
						}
						label := msg(t, i18n.New("ru"), "ui.msg.error")
						want := label + " "
						if tty && !flag && noColor == "" && term != "dumb" {
							want = esc + "[31m" + label + esc + "[0m "
						}
						got := stderr.String()
						if !strings.HasPrefix(got, want) || strings.Count(got, esc) != strings.Count(want, esc) {
							t.Errorf("stderr = %q, want it to start with %q and have no other ESC", got, want)
						}
					})
				}
			}
		}
	}
}

func TestExitCode(t *testing.T) {
	t.Parallel()

	cfg := &config.Error{Key: "lang", Code: "lang_invalid"}
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"plain", errors.New("x"), 1},
		{"usage", usageError{key: "err.cli.flag"}, 1},
		{"wrapped usage", fmt.Errorf("x: %w", usageError{key: "err.cli.flag"}), 1},
		{"config", cfg, 1},
		{"joined config", errors.Join(cfg, &config.Error{Key: "sync", Code: "not_section"}), 1},
		{"missing file", fmt.Errorf("x: %w", fs.ErrNotExist), 1},
		// No signal handler is set: on Ctrl+C Go itself exits with 130.
		{"canceled", context.Canceled, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := exitCode(tt.err); got != tt.want {
				t.Errorf("exitCode(%v) = %d, want %d", tt.err, got, tt.want)
			}
		})
	}
}

func TestVersionCommand(t *testing.T) {
	t.Parallel()

	line := "photosync v1.2.3 (commit abc123, " + goPart + ", CGO_ENABLED=1)\n"
	// The test env has no vcs.time: the key is left out.
	jsonOut := "{\n" +
		`  "version": "v1.2.3",` + "\n" +
		`  "commit": "abc123",` + "\n" +
		jsonTail +
		`  "cgo_enabled": "1"` + "\n}\n"
	yamlOut := "version: v1.2.3\ncommit: abc123\n" + yamlTail + `cgo_enabled: "1"` + "\n"
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"version"}, line},
		{[]string{"--version"}, line},
		{[]string{"version", "--output", "text"}, line},
		{[]string{"version", "--output", "table"}, line},
		{[]string{"--output=table", "--version"}, line},
		{[]string{"--output", "json", "version"}, jsonOut},
		{[]string{"--version", "--output", "json"}, jsonOut},
		{[]string{"version", "--output", "json", "--lang", "en"}, jsonOut},
		{[]string{"version", "--output=yaml"}, yamlOut},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, colorTerm, true)
			if code := run(e); code != 0 {
				t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, stderr.String())
			}
			if got := stdout.String(); got != tt.want {
				t.Errorf("stdout = %q, want %q", got, tt.want)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestVersionWriteFailure(t *testing.T) {
	t.Parallel()

	e, _, stderr := testEnv([]string{"version"}, nil, false)
	e.stdout = failingWriter{}
	if code := run(e); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	want := "Ошибка: не удалось завершить команду.\n" +
		"  Что делать: повторите команду; если ошибка не уйдёт — сообщите об ошибке на github.com/Windemiatrix/photosync/issues и приложите вывод photosync version и строку «Подробности».\n" +
		"  Подробности: write failed.\n"
	if got := stderr.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

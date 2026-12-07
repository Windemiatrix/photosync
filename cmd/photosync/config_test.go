package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Windemiatrix/go-libs/cliout"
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

func summary(t *testing.T, c i18n.Catalog, path, source string, faults, warnings int) string {
	t.Helper()
	if source != "" {
		path = msg(t, c, "ui.config.source", path, source)
	}
	n, w := c.Num(int64(faults)), c.Num(int64(warnings))
	switch {
	case faults == 0 && warnings == 0:
		return msg(t, c, "ui.config.ok", path) + "\n"
	case warnings == 0:
		return msg(t, c, "ui.config.failed", path, n) + "\n"
	case faults == 0:
		return msg(t, c, "ui.config.ok_warnings", path, w) + "\n"
	}
	return msg(t, c, "ui.config.failed_warnings", path, n, w) + "\n"
}

// warningBlock takes the label as printed: colored or not, the test tells.
func warningBlock(t *testing.T, c i18n.Catalog, label, code, command, value string) string {
	t.Helper()
	key := "err.config." + code
	s := msg(t, c, "ui.msg.line", label, msg(t, c, key)) + "\n  " +
		msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.fix"), msg(t, c, key+".fix")) + "\n"
	if command != "" {
		s += "    " + command + "\n"
	}
	if value != "" {
		s += "  " + msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.details"), msg(t, c, "ui.config.value", value)) + "\n"
	}
	return s
}

// wideFile writes a file that the group and other users may change: git keeps
// no file modes, and the umask would narrow the mode given to WriteFile.
func wideFile(t *testing.T, path, data string) string {
	t.Helper()
	writeConfig(t, path, data)
	if err := os.Chmod(path, 0o666); err != nil { //nolint:gosec // G302: the wide mode is the input under test
		t.Fatal(err)
	}
	return path
}

// realDir is t.TempDir with symbolic links resolved: on macOS it lies under
// /var, a link to /private/var, and the command names the resolved file.
func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func remoteItem(name, personal string) string {
	return "  - name: " + name + "\n    type: yandex\n    mode: upload-only\n    targets:\n      personal: " + personal + "\n"
}

func remotesFile(items ...string) string {
	return validFile + "remotes:\n" + strings.Join(items, "")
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
			{place: "config.yaml, " + ru.T("ui.config.whole_file"), code: "too_large", args: []any{ru.Size(1 << 20)}},
		}},
		{name: "not a section at the root", data: "text\n", faults: []fault{
			{place: "config.yaml:1", code: "not_section"},
		}},
		{name: "name of the cloud", data: remotesFile(remoteItem("yandex", "Photos/Personal"), remoteItem("second", "Photos//Personal")), faults: []fault{
			{place: "config.yaml, remotes[1].targets.personal " + ru.T("ui.config.remote_name", "second"), code: "target_invalid", value: "Photos//Personal"},
		}},
		{name: "name of the cloud equal to the value", data: remotesFile(remoteItem("Bad Name", "Photos/Personal")), faults: []fault{
			{place: "config.yaml, remotes[0].name", code: "remote_name_invalid", value: "Bad Name"},
		}},
		{name: "empty name of the cloud", data: remotesFile(remoteItem(`""`, "Photos//Personal")), faults: []fault{
			{place: "config.yaml, remotes[0].name", code: "remote_name_invalid"},
			{place: "config.yaml, remotes[0].targets.personal", code: "target_invalid", value: "Photos//Personal"},
		}},
		{name: "control characters in the name of the cloud", data: remotesFile(remoteItem(yamlEvil("x"), "Photos//Personal")), faults: []fault{
			{place: "config.yaml, remotes[0].name", code: "remote_name_invalid", value: i18n.Escape(evil + "x")},
			{place: "config.yaml, remotes[0].targets.personal " + ru.T("ui.config.remote_name", i18n.Escape(evil+"x")), code: "target_invalid", value: "Photos//Personal"},
		}},
		{name: "key that looks like a remote with no remotes", data: "remotes[-1]: 1\n", faults: []fault{
			{place: "config.yaml:1, remotes[-1]", code: "unknown_key"},
		}},
		{name: "no name of the cloud in a fault of Parse", data: "remotes:\n  - name: yandex\n    bogus: 1\n", faults: []fault{
			{place: "config.yaml:3, remotes[0].bogus", code: "unknown_key"},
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
				if got, want := stdout.String(), summary(t, c, i18n.Escape(path), "--config", len(tt.faults), 0); got != want {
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
			stdout: "Файл конфигурации %s (задан --config) — ошибок: 1\n",
		},
		{
			name: "value",
			data: withPolicy("    conflict: remote_win\n"),
			stderr: "Ошибка: config.yaml, sync.policies.conflict: нет такой политики конфликтов.\n" +
				"  Что делать: напишите «remote_wins», «icloud_wins», «ask» или «skip».\n" +
				"  Подробности: «remote_win».\n",
			stdout: "Файл конфигурации %s (задан --config) — ошибок: 1\n",
		},
		{
			name: "too large",
			data: strings.Repeat("#", 1<<20+1),
			stderr: "Ошибка: config.yaml, весь файл: файл больше 1,0" + nbsp + "МБ, а файл конфигурации занимает килобайты.\n" +
				"  Что делать: проверьте, что --config или PHOTOSYNC_CONFIG указывает на файл конфигурации, а не на другой файл.\n",
			stdout: "Файл конфигурации %s (задан --config) — ошибок: 1\n",
		},
		{
			name: "syntax",
			data: "sync: [\n",
			stderr: "Ошибка: config.yaml:1: файл не читается как YAML.\n" +
				"  Что делать: ищите ошибку в строке, номер которой стоит после имени файла, или ниже; если номера нет — во всём файле. " +
				"Частые причины: отступ табуляцией вместо пробелов, нет двоеточия и пробела после ключа, ссылка *name на якорь &name, которого нет.\n",
			stdout: "Файл конфигурации %s (задан --config) — ошибок: 1\n",
		},
		{
			name: "cloud",
			data: remotesFile(remoteItem("yandex", "Photos/Personal"), remoteItem("second", "Photos//Personal")),
			stderr: "Ошибка: config.yaml, remotes[1].targets.personal (облако «second»): путь папки в облаке записан неверно.\n" +
				"  Что делать: напишите путь через «/», например «Photos/Personal»: без «/» в конце, без двух «/» подряд, " +
				"без частей «.» и «..» и без невидимых управляющих символов (табуляция, перевод строки); одна «/» — это всё облако, а не папка.\n" +
				"  Подробности: «Photos//Personal».\n",
			stdout: "Файл конфигурации %s (задан --config) — ошибок: 1\n",
		},
		{
			name: "cloud en",
			data: "lang: en\n" + remotesFile(remoteItem("second", "Photos//Personal")),
			stderr: "Error: config.yaml, remotes[0].targets.personal (cloud “second”): the path of the cloud folder is written wrongly.\n" +
				"  What to do: write the path with “/”, such as “Photos/Personal”: no “/” at the end, no two “/” in a row, " +
				"no “.” or “..” parts and no invisible control characters (tab, line break); a single “/” is the whole cloud, not a folder.\n" +
				"  Details: “Photos//Personal”.\n",
			stdout: "Configuration file %s (set by --config) — errors: 1\n",
		},
		{
			name: "en",
			data: "lang: en\nbogus: 1\n",
			stderr: "Error: config.yaml:2, bogus: this version has no such key.\n" +
				"  What to do: check the spelling in docs/config.md or delete the line.\n",
			stdout: "Configuration file %s (set by --config) — errors: 1\n",
		},
		{name: "valid", data: validFile, stdout: "Файл конфигурации %s (задан --config) — ошибок нет\n"},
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

// Parse stops at 100 faults, so a file of more keys reports exactly 100: the
// line about the rest then says "or more". The text shows 20 of them, json all.
func TestConfigValidateLong(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	for _, n := range []int{20, 21, 99, 100, 150} {
		total := min(n, 100)
		var data strings.Builder
		faults := make([]fault, total)
		for i := range faults {
			fmt.Fprintf(&data, "key%03d: 1\n", i+1)
			faults[i] = fault{place: fmt.Sprintf("config.yaml:%d, key%03d", i+1, i+1), code: "unknown_key"}
		}
		for _, format := range []string{"text", "json"} {
			t.Run(fmt.Sprintf("%d/%s", n, format), func(t *testing.T) {
				t.Parallel()
				path := fileWith(data.String())(t)
				e, stdout, stderr := testEnv([]string{"--output", format, "config", "validate", "--config", path}, nil, false)
				if code := run(e); code != 1 {
					t.Errorf("exit code = %d, want 1", code)
				}
				want := faultBlocks(t, ru, faults[:min(total, 20)])
				switch {
				case total == 100:
					want += msg(t, ru, "ui.config.more_cap", ru.Num(80)) + "\n"
				case total > 20:
					want += msg(t, ru, "ui.config.more", ru.Num(int64(total-20))) + "\n"
				}
				if got := stderr.String(); got != want {
					t.Errorf("stderr = %q, want %q", got, want)
				}
				if format == "text" {
					if got, want := stdout.String(), summary(t, ru, path, "--config", total, 0); got != want {
						t.Errorf("stdout = %q, want %q", got, want)
					}
					return
				}
				var doc struct {
					Errors []json.RawMessage `json:"errors"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
					t.Fatalf("stdout %q: %v", stdout.String(), err)
				}
				if len(doc.Errors) != total {
					t.Errorf("errors in the document = %d, want %d", len(doc.Errors), total)
				}
			})
		}
	}
}

// The words as the user reads them, as TestConfigValidateText.
func TestConfigValidateLongText(t *testing.T) {
	t.Parallel()

	keys := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "key%03d: 1\n", i+1)
		}
		return b.String()
	}
	tests := []struct {
		name, data, lang, last string
	}{
		{"21 ru", keys(21), "ru", "Не показано ошибок: 1\n"},
		{"21 en", "lang: en\n" + keys(21), "en", "Errors not shown: 1\n"},
		{"150 ru", keys(150), "ru", "Не показано ошибок: 80 или больше\n"},
		{"150 en", "lang: en\n" + keys(150), "en", "Errors not shown: 80 or more\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, stderr := testEnv([]string{"config", "validate", "--config", fileWith(tt.data)(t)}, nil, false)
			run(e)
			got := stderr.String()
			label := msg(t, i18n.New(tt.lang), "ui.msg.error") + " config.yaml:"
			if !strings.HasSuffix(got, tt.last) || strings.Count(got, label) != 20 {
				t.Errorf("stderr = %q, want 20 blocks that start with %q and the last line %q", got, label, tt.last)
			}
		})
	}
}

func TestUnreadableOtherError(t *testing.T) {
	t.Parallel()

	err := errors.New("x")
	if got := unreadable(i18n.New("ru"), "/a/c.yaml", "", err); !errors.Is(got, err) {
		t.Errorf("unreadable() = %#v, want the error as it is", got)
	}
}

// A file that cannot be read is no fault of its keys: the user fixes the path
// or the right to read it.
func TestConfigValidateUnreadableText(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	e, stdout, stderr := testEnv([]string{"config", "validate", "--config", dir}, nil, false)
	if code := run(e); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	want := "Ошибка: файл конфигурации " + dir + " (задан --config) не читается.\n" +
		"  Что делать: проверьте, что " + dir + " (задан --config) — файл, а не папка, и что у вас есть право его читать.\n" +
		"  Подробности: "
	if got := stderr.String(); !strings.HasPrefix(got, want) {
		t.Errorf("stderr = %q, want it to start with %q", got, want)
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
	if got, want := stdout.String(), summary(t, ru, path, "--config", 1, 0); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// Faults before the file is read are text in stderr with any --output, and
// stdout stays empty: there is no document to print.
func TestConfigValidateNoFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		setup  func(t *testing.T) (args []string, vars map[string]string, home, path string)
		key    string
		source string
	}{
		{"default place", func(t *testing.T) ([]string, map[string]string, string, string) {
			home := t.TempDir()
			return nil, nil, home, filepath.Join(home, ".config", "photosync", "config.yaml")
		}, "err.config_file.missing", ""},
		{"--config", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := missingFile(t)
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.missing", "--config"},
		{"PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := missingFile(t)
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path
		}, "err.config_file.missing", "PHOTOSYNC_CONFIG"},
		{"control characters in the name", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(t.TempDir(), "x"+evil+".yaml")
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.missing", "--config"},
		{"control characters in PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(t.TempDir(), "x"+evil+".yaml")
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path
		}, "err.config_file.missing", "PHOTOSYNC_CONFIG"},
		{"no home", func(*testing.T) ([]string, map[string]string, string, string) {
			return nil, nil, "", ""
		}, "err.config_file.home_unknown", ""},
		{"relative home", func(*testing.T) ([]string, map[string]string, string, string) {
			return nil, nil, "rel", ""
		}, "err.config_file.home_unknown", ""},
		{"folder", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(t.TempDir(), "x"+evil)
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.unreadable", "--config"},
		{"inside a regular file", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := filepath.Join(writeConfig(t, filepath.Join(t.TempDir(), "x"+evil), validFile), "config.yaml")
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.unreadable", "--config"},
		{"no right to read", func(t *testing.T) ([]string, map[string]string, string, string) {
			if os.Geteuid() == 0 {
				t.Skip("root reads any file")
			}
			path := writeConfig(t, filepath.Join(t.TempDir(), "x"+evil+".yaml"), validFile)
			if err := os.Chmod(path, 0o000); err != nil {
				t.Fatal(err)
			}
			return []string{"--config", path}, nil, "", path
		}, "err.config_file.unreadable", "--config"},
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
				if tt.key == "err.config_file.missing" || tt.key == "err.config_file.unreadable" {
					a = []any{i18n.Escape(path)}
					if tt.source != "" {
						a = []any{msg(t, c, "ui.config.source", i18n.Escape(path), tt.source)}
					}
				}
				rest, ok := strings.CutPrefix(got, errorBlock(t, c, tt.key, a, a))
				switch {
				case !ok:
					t.Errorf("stderr = %q, want it to start with %q", got, errorBlock(t, c, tt.key, a, a))
				case tt.key == "err.config_file.unreadable":
					label := "  " + msg(t, c, "ui.msg.details") + " "
					if !strings.HasPrefix(rest, label) || strings.Count(rest, "\n") != 1 || !strings.HasSuffix(rest, "\n") || !strings.Contains(rest, i18n.Escape(path)) {
						t.Errorf("stderr after the fix = %q, want one line that starts with %q and names %q", rest, label, i18n.Escape(path))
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
		name   string
		setup  func(t *testing.T) (args []string, vars map[string]string, home, path string)
		source string
	}{
		{"default place", func(t *testing.T) ([]string, map[string]string, string, string) {
			home := t.TempDir()
			return nil, nil, home, writeConfig(t, filepath.Join(home, ".config", "photosync", "config.yaml"), validFile)
		}, ""},
		{"--config without a home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, nil, "", path
		}, "--config"},
		{"--config with a relative home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, nil, "rel", path
		}, "--config"},
		{"PHOTOSYNC_CONFIG without a home", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path
		}, "PHOTOSYNC_CONFIG"},
		{"--config beats PHOTOSYNC_CONFIG", func(t *testing.T) ([]string, map[string]string, string, string) {
			path := fileWith(validFile)(t)
			return []string{"--config", path}, map[string]string{"PHOTOSYNC_CONFIG": fileWith("bogus: 1\n")(t)}, t.TempDir(), path
		}, "--config"},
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
			if got, want := stdout.String(), summary(t, i18n.New("ru"), path, tt.source, 0, 0); got != want {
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
			jsonOut: "{\n  \"file\": \"%[1]s\",\n  \"errors\": [],\n  \"warnings\": []\n}\n",
			yamlOut: "file: %[1]s\nerrors: []\nwarnings: []\n",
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
				"  ],\n" +
				"  \"warnings\": []\n" +
				"}\n",
			yamlOut: "file: %[1]s\n" +
				"errors:\n" +
				"  - code: config.unknown_key\n" +
				"    params:\n" +
				"      key: sync.polices\n" +
				"      value: \"\"\n" +
				"      line: 2\n" +
				"    message: " + message + "\n" +
				"    fix: " + fix + "\n" +
				"warnings: []\n",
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
				want := summary(t, ru, path, "--config", len(tt.faults), 0)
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
			if want := summary(t, ru, i18n.Escape(path), "--config", 0, 0); got != want {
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
				if want := summary(t, ru, i18n.Escape(path), "--config", 1, 0); got != want {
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

// The warnings come before the faults with any --output, also when Load fails,
// and leave the exit code alone. The command names the file that symbolic
// links lead to: that is the file chmod changes.
func TestConfigWarnings(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	warning := msg(t, ru, "ui.msg.warning")
	viaFlag := func(name, data string) func(*testing.T) ([]string, map[string]string, string, string, string) {
		return func(t *testing.T) ([]string, map[string]string, string, string, string) {
			path := wideFile(t, filepath.Join(realDir(t), name), data)
			return []string{"--config", path}, nil, "", path, path
		}
	}
	// The summary names the file as the user does, the command the file that
	// changes.
	tests := []struct {
		name   string
		setup  func(t *testing.T) (args []string, vars map[string]string, home, path, target string)
		source string
		faults []fault
		quoted bool
	}{
		{name: "valid file", setup: viaFlag("config.yaml", validFile), source: "--config"},
		{name: "syntax", setup: viaFlag("config.yaml", "sync: [\n"), source: "--config", faults: []fault{
			{place: "config.yaml:1", code: "syntax"},
		}},
		{name: "value of Validate", setup: viaFlag("config.yaml", withPolicy("    conflict: remote_win\n")), source: "--config", faults: []fault{
			{place: "config.yaml, sync.policies.conflict", code: "conflict_invalid", value: "remote_win"},
		}},
		{name: "symbolic link", source: "--config", setup: func(t *testing.T) ([]string, map[string]string, string, string, string) {
			dir := realDir(t)
			target := wideFile(t, filepath.Join(dir, "real.yaml"), validFile)
			link := filepath.Join(dir, "config.yaml")
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			return []string{"--config", link}, nil, "", link, target
		}},
		{name: "default place", setup: func(t *testing.T) ([]string, map[string]string, string, string, string) {
			home := realDir(t)
			path := wideFile(t, filepath.Join(home, ".config", "photosync", "config.yaml"), validFile)
			return nil, nil, home, path, path
		}},
		{name: "PHOTOSYNC_CONFIG", source: "PHOTOSYNC_CONFIG", setup: func(t *testing.T) ([]string, map[string]string, string, string, string) {
			path := wideFile(t, filepath.Join(realDir(t), "config.yaml"), validFile)
			return nil, map[string]string{"PHOTOSYNC_CONFIG": path}, "", path, path
		}},
		{name: "control characters in the name", setup: viaFlag("x"+evil+".yaml", validFile), source: "--config", quoted: true},
	}
	for _, tt := range tests {
		for _, format := range []string{"text", "json"} {
			t.Run(tt.name+"/"+format, func(t *testing.T) {
				t.Parallel()
				args, vars, home, path, target := tt.setup(t)
				e, stdout, stderr := testEnv(append([]string{"--output", format, "config", "validate"}, args...), vars, false)
				e.home = home
				if code, want := run(e), min(len(tt.faults), 1); code != want {
					t.Errorf("exit code = %d, want %d", code, want)
				}
				command := "chmod 600 " + target
				if tt.quoted {
					command = "chmod 600 '" + i18n.Escape(target) + "'"
				}
				got := stderr.String()
				assertClean(t, got)
				if want := warningBlock(t, ru, warning, "file_mode_wide", command, "0666") + faultBlocks(t, ru, tt.faults); got != want {
					t.Errorf("stderr = %q, want %q", got, want)
				}
				if format != "text" {
					return
				}
				if got, want := stdout.String(), summary(t, ru, i18n.Escape(path), tt.source, len(tt.faults), 1); got != want {
					t.Errorf("stdout = %q, want %q", got, want)
				}
			})
		}
	}
}

// The words as the user reads them, as TestConfigValidateText.
func TestConfigWarningText(t *testing.T) {
	t.Parallel()

	tests := []struct{ lang, stderr, stdout string }{
		{
			lang: "ru",
			stderr: "Предупреждение: файл конфигурации могут менять другие пользователи этого Mac, а от него зависит, что photosync меняет в «Фото» и в облаке.\n" +
				"  Что делать: оставьте чтение и запись только себе — выполните в Терминале команду ниже.\n" +
				"    chmod 600 %[1]s\n" +
				"  Подробности: «0666».\n",
			stdout: "Файл конфигурации %[1]s (задан --config) — ошибок нет, предупреждений: 1\n",
		},
		{
			lang: "en",
			stderr: "Warning: other users of this Mac can change the configuration file, and it decides what photosync changes in Photos and in the cloud.\n" +
				"  What to do: allow reading and writing to yourself only — run the command below in Terminal.\n" +
				"    chmod 600 %[1]s\n" +
				"  Details: “0666”.\n",
			stdout: "Configuration file %[1]s (set by --config) — no errors, warnings: 1\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.lang, func(t *testing.T) {
			t.Parallel()
			path := wideFile(t, filepath.Join(realDir(t), "config.yaml"), validFile)
			e, stdout, stderr := testEnv([]string{"config", "validate", "--config", path, "--lang", tt.lang}, nil, false)
			if code := run(e); code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if got, want := stderr.String(), fmt.Sprintf(tt.stderr, path); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
			if got, want := stdout.String(), fmt.Sprintf(tt.stdout, path); got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

func TestConfigWarningsJSON(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	path := wideFile(t, filepath.Join(realDir(t), "config.yaml"), validFile)
	e, stdout, stderr := testEnv([]string{"--output", "json", "config", "validate", "--config", path}, nil, false)
	if code := run(e); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if got, want := stderr.String(), warningBlock(t, ru, msg(t, ru, "ui.msg.warning"), "file_mode_wide", "chmod 600 "+path, "0666"); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	want := "{\n" +
		"  \"file\": \"" + path + "\",\n" +
		"  \"errors\": [],\n" +
		"  \"warnings\": [\n" +
		"    {\n" +
		"      \"code\": \"config.file_mode_wide\",\n" +
		"      \"params\": {\n" +
		"        \"key\": \"\",\n" +
		"        \"value\": \"0666\",\n" +
		"        \"line\": 0\n" +
		"      },\n" +
		"      \"message\": \"" + msg(t, ru, "err.config.file_mode_wide") + "\",\n" +
		"      \"fix\": \"" + msg(t, ru, "err.config.file_mode_wide.fix") + "\",\n" +
		"      \"fix_command\": \"chmod 600 " + path + "\"\n" +
		"    }\n" +
		"  ]\n" +
		"}\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// Yellow marks the warning only where red would mark an error: in stderr and
// under the same condition. stdout stays plain in any format.
func TestConfigWarningsColor(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	warning, errLabel := msg(t, ru, "ui.msg.warning"), msg(t, ru, "ui.msg.error")
	terms := []struct {
		name         string
		vars         map[string]string
		warn, failed string
	}{
		{"color", colorTerm, esc + "[33m" + warning + esc + "[0m", esc + "[31m" + errLabel + esc + "[0m"},
		{"NO_COLOR", map[string]string{"TERM": "xterm-256color", "NO_COLOR": "1"}, warning, errLabel},
	}
	files := []struct {
		name, data string
		faults     []fault
	}{
		{"valid file", validFile, nil},
		{"fault", "bogus: 1\n", []fault{{place: "config.yaml:1, bogus", code: "unknown_key"}}},
	}
	for _, term := range terms {
		for _, file := range files {
			for _, format := range []string{"text", "json", "yaml"} {
				t.Run(term.name+"/"+file.name+"/"+format, func(t *testing.T) {
					t.Parallel()
					path := wideFile(t, filepath.Join(realDir(t), "config.yaml"), file.data)
					e, stdout, stderr := testEnv([]string{"--output", format, "config", "validate", "--config", path}, term.vars, true)
					if code, want := run(e), min(len(file.faults), 1); code != want {
						t.Errorf("exit code = %d, want %d", code, want)
					}
					want := warningBlock(t, ru, term.warn, "file_mode_wide", "chmod 600 "+path, "0666") +
						strings.Replace(faultBlocks(t, ru, file.faults), errLabel, term.failed, 1)
					if got := stderr.String(); got != want {
						t.Errorf("stderr = %q, want %q", got, want)
					}
					if got := stdout.String(); got == "" || strings.Contains(got, esc) {
						t.Errorf("stdout = %q, want a document without ESC", got)
					}
				})
			}
		}
	}
}

// The user may paste the command in another folder, so a relative --config
// gives an absolute path. Not parallel: Chdir changes the directory of the
// whole process.
func TestConfigWarningsRelativePath(t *testing.T) {
	ru := i18n.New("ru")
	dir := realDir(t)
	t.Chdir(dir)
	wideFile(t, filepath.Join(dir, "config.yaml"), validFile)
	e, stdout, stderr := testEnv([]string{"config", "validate", "--config", "config.yaml"}, nil, false)
	if code := run(e); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := warningBlock(t, ru, msg(t, ru, "ui.msg.warning"), "file_mode_wide", "chmod 600 "+filepath.Join(dir, "config.yaml"), "0666")
	if got := stderr.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if got, want := stdout.String(), summary(t, ru, "config.yaml", "--config", 0, 1); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// Only root can give a file to another user, so the report is built by hand
// as check builds it.
func TestConfigWarningForeignOwner(t *testing.T) {
	t.Parallel()

	ru := i18n.New("ru")
	const file = "/a/c.yaml"
	warning := func(code, value string) finding {
		return finding{
			Code:       "config." + code,
			Params:     params{Value: value},
			Message:    msg(t, ru, "err.config."+code),
			Fix:        msg(t, ru, "err.config."+code+".fix"),
			FixCommand: fixCommand("config."+code, file),
		}
	}
	r := report{
		c:    ru,
		File: file,
		Errors: []finding{{
			Code:    "config.unknown_key",
			Params:  params{Key: "bogus", Line: 1},
			Message: msg(t, ru, "err.config.unknown_key"),
			Fix:     msg(t, ru, "err.config.unknown_key.fix"),
		}},
		// The order of CheckFile.
		Warnings: []finding{warning("file_owner_foreign", ""), warning("file_mode_wide", "0666")},
	}
	label := msg(t, ru, "ui.msg.warning")
	var stderr bytes.Buffer
	r.print(&stderr, false)
	want := warningBlock(t, ru, label, "file_owner_foreign", "", "") +
		warningBlock(t, ru, label, "file_mode_wide", "chmod 600 "+file, "0666") +
		faultBlocks(t, ru, []fault{{place: "c.yaml:1, bogus", code: "unknown_key"}})
	if got := stderr.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	var text, doc bytes.Buffer
	if err := cliout.Write(&text, cliout.FormatText, r); err != nil {
		t.Fatal(err)
	}
	if got, want := text.String(), summary(t, ru, file, "", 1, 2); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if err := cliout.Write(&doc, cliout.FormatJSON, r); err != nil {
		t.Fatal(err)
	}
	if got := doc.String(); strings.Count(got, `"fix_command"`) != 1 || !strings.Contains(got, `"fix_command": "chmod 600 `+file+`"`) {
		t.Errorf("json = %q, want one fix_command, that of chmod", got)
	}
}

func TestFixCommand(t *testing.T) {
	t.Parallel()

	tests := []struct{ code, path, want string }{
		{"config.file_mode_wide", "/a/c.yaml", "chmod 600 /a/c.yaml"},
		{"config.file_owner_foreign", "/a/c.yaml", ""},
		{"config.file_owner_foreign", "/a/my config.yaml", ""},
		{"config.unknown_key", "/a/c.yaml", ""},
		{"config.syntax", "/a/c.yaml", ""},
		{"config.file_mode_wide", "/Ab/c-d_e.0/F9.yaml", "chmod 600 /Ab/c-d_e.0/F9.yaml"},
		{"config.file_mode_wide", "/a/my config.yaml", "chmod 600 '/a/my config.yaml'"},
		{"config.file_mode_wide", "/a/it's.yaml", `chmod 600 '/a/it'\''s.yaml'`},
		{"config.file_mode_wide", "/a/''.yaml", `chmod 600 '/a/'\'''\''.yaml'`},
		{"config.file_mode_wide", "/a/$HOME.yaml", `chmod 600 '/a/$HOME.yaml'`},
		{"config.file_mode_wide", "/a/`id`.yaml", "chmod 600 '/a/`id`.yaml'"},
		{"config.file_mode_wide", "/a/x;rm -rf ~.yaml", "chmod 600 '/a/x;rm -rf ~.yaml'"},
		{"config.file_mode_wide", "/a/*.yaml", "chmod 600 '/a/*.yaml'"},
		{"config.file_mode_wide", "/a/Фото.yaml", "chmod 600 '/a/Фото.yaml'"},
		{"config.file_mode_wide", "/a/x\ny.yaml", `chmod 600 '/a/x\u000ay.yaml'`},
		{"config.file_mode_wide", "/a/x" + evil + ".yaml", `chmod 600 '/a/x` + i18n.Escape(evil) + `.yaml'`},
	}
	for _, tt := range tests {
		got := fixCommand(tt.code, tt.path)
		assertClean(t, got)
		if got != tt.want {
			t.Errorf("fixCommand(%q, %q) = %q, want %q", tt.code, tt.path, got, tt.want)
		}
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

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/i18n"
	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

const (
	realWait  = 10 * time.Second
	verifyURL = "https://verify.example/device"
	// The emulator gives a token for a year, and the user confirms 5 s after
	// remoteStart, the first poll: 365 days later is 2028-12-07, as 2028 is a
	// leap year. Three hours before midnight UTC the local date east of UTC+3,
	// as in the time zone of CI, is already the next day: the text must show it.
	signedUntil = "2028-12-07T21:00:05Z"
)

var (
	remoteStart = time.Date(2027, 12, 8, 21, 0, 0, 0, time.UTC)
	signedAt    = time.Date(2028, 12, 7, 21, 0, 5, 0, time.UTC)
)

type remoteRun struct {
	t      *testing.T
	s      *yandextest.Server
	clk    *clock.Fake
	home   string
	target string // what a link in the token folder leads to
}

func newRemoteRun(t *testing.T) *remoteRun {
	t.Helper()
	return &remoteRun{t: t, s: yandextest.New(t), clk: clock.NewFake(remoteStart), home: t.TempDir()}
}

func (r *remoteRun) endpoints() yandexrest.Endpoints {
	return yandexrest.Endpoints{API: r.s.API.URL, OAuth: r.s.API.URL, Verify: verifyURL}
}

func (r *remoteRun) status() (time.Time, error) {
	a := yandexrest.NewAuth(r.endpoints(), r.clk.Clock, r.s.ClientID, domain.Secret(r.s.ClientSecret), r.tokens())
	return a.Status("yandex")
}

func (r *remoteRun) tokens() string { return filepath.Join(r.home, ".config", "photosync", "tokens") }

func (r *remoteRun) file() string { return filepath.Join(r.tokens(), "yandex.json") }

func (r *remoteRun) run(withClient bool, args ...string) (code int, stdout, stderr string) {
	e, out, errOut := testEnv(args, colorTerm, false)
	e.home = r.home
	e.clock = r.clk.Clock
	e.yandex = r.endpoints()
	if withClient {
		e.clientID, e.clientSecret = r.s.ClientID, r.s.ClientSecret
	}
	code = run(e)
	return code, out.String(), errOut.String()
}

// runAuth plays the user: once the command waits for the confirmation, the
// clock moves by wait; wait 0 is for a command that must not wait. A command
// that hangs fails the test.
func (r *remoteRun) runAuth(withClient bool, wait time.Duration, args ...string) (code int, stdout, stderr string) {
	t := r.t
	t.Helper()
	type result struct {
		code           int
		stdout, stderr string
	}
	done := make(chan result, 1)
	// After a failure the command may still sleep on the fake clock; the code
	// then expires and the goroutine ends.
	t.Cleanup(func() { r.clk.Advance(time.Hour) })
	go func() {
		code, stdout, stderr := r.run(withClient, args...)
		done <- result{code, stdout, stderr}
	}()
	timeout := time.After(realWait)
	if wait > 0 {
		asleep := make(chan struct{})
		go func() {
			r.clk.BlockUntil(1)
			close(asleep)
		}()
		select {
		case <-asleep:
			r.clk.Advance(wait)
		case res := <-done:
			return res.code, res.stdout, res.stderr
		case <-timeout:
			t.Fatal("remote auth neither waited for the user nor finished")
		}
	}
	select {
	case res := <-done:
		return res.code, res.stdout, res.stderr
	case <-timeout:
		t.Fatal("remote auth did not finish")
		return 0, "", ""
	}
}

// signIn makes the token file through Login: the format of the file is the
// business of the adapter.
func (r *remoteRun) signIn() {
	t := r.t
	t.Helper()
	clk := clock.NewFake(remoteStart)
	a := yandexrest.NewAuth(r.endpoints(), clk.Clock, r.s.ClientID, domain.Secret(r.s.ClientSecret), r.tokens())
	ctx, cancel := context.WithTimeout(t.Context(), realWait)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Login(ctx, "yandex", func(string, string, time.Time) {}) }()
	asleep := make(chan struct{})
	go func() {
		clk.BlockUntil(1)
		close(asleep)
	}()
	select {
	case <-asleep:
	case err := <-done:
		t.Fatalf("Login returned %v, want it waiting for the user", err)
	case <-ctx.Done():
		t.Fatal("Login neither slept nor returned")
	}
	clk.Advance(5 * time.Second)
	if err := <-done; err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	file, err := os.ReadFile(r.file())
	if err != nil {
		t.Fatal(err)
	}
	if canary.Leaks(r.s.Issued()[0], map[string][]byte{"file": file}) == nil {
		t.Fatal("the token file lacks the issued token: the test would see no leak from it")
	}
}

func (r *remoteRun) revokes() int {
	n := 0
	for _, q := range r.s.Requests() {
		if q.Path == "/revoke_token" {
			n++
		}
	}
	return n
}

// The credentials, the issued tokens and the device codes belong only to the
// requests to the emulator; the token file holds the tokens by design.
func (r *remoteRun) assertNoSecrets(stdout, stderr string) {
	t := r.t
	t.Helper()
	places := map[string][]byte{"stdout": []byte(stdout), "stderr": []byte(stderr)}
	home := os.DirFS(r.home)
	err := fs.WalkDir(home, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || p == ".config/photosync/tokens/yandex.json" {
			return err
		}
		b, err := fs.ReadFile(home, p)
		places[p] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	markers := append([]string{r.s.ClientID, r.s.ClientSecret}, r.s.Issued()...)
	codes := 0
	filesHost := strings.TrimPrefix(r.s.Files.URL, "http://")
	for _, q := range r.s.Requests() {
		if q.Path == "/token" && q.Form.Get("code") != "" {
			markers = append(markers, q.Form.Get("code"))
			codes++
		}
		if q.Host == filesHost {
			t.Errorf("request %s %s went to the host of the files", q.Method, q.Path)
		}
	}
	asked := slices.ContainsFunc(r.s.Requests(), func(q yandextest.Request) bool { return q.Path == "/device/code" })
	if (asked || len(r.s.Issued()) > 0) && codes == 0 {
		t.Fatal("a device code was asked for, but none is among the markers: the journal of /token changed")
	}
	for _, m := range markers {
		if got := canary.Leaks(m, places); got != nil {
			t.Errorf("a credential, token or device code is in %v", got)
		}
	}
}

func TestRemoteUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		args   []string
		lang   string
		key    string
		kargs  []any
		detail string // the faulty name, escaped by the code
	}{
		{name: "no name", args: []string{"remote", "logout"}, key: "err.cli.remote_missing", kargs: []any{"remote logout"}},
		{name: "no name, en", args: []string{"--lang", "en", "remote", "logout"}, lang: "en", key: "err.cli.remote_missing", kargs: []any{"remote logout"}},
		{name: "two names", args: []string{"remote", "logout", "yandex", "extra"}, key: "err.cli.extra_args", kargs: []any{"remote logout", "extra"}},
		{name: "extra after a wrong name", args: []string{"remote", "logout", "Bad/Name", "extra"}, key: "err.cli.extra_args", kargs: []any{"remote logout", "extra"}},
		{name: "control characters in the extra argument", args: []string{"remote", "logout", "yandex", "x" + evil}, key: "err.cli.extra_args", kargs: []any{"remote logout", i18n.Escape("x" + evil)}},
		{name: "slash", args: []string{"remote", "logout", "Bad/Name"}, key: "err.cli.remote_name_invalid", detail: "Bad/Name"},
		{name: "empty", args: []string{"remote", "logout", ""}, key: "err.cli.remote_name_invalid"},
		{name: "dot dot", args: []string{"remote", "logout", ".."}, key: "err.cli.remote_name_invalid", detail: ".."},
		{name: "upper case", args: []string{"remote", "logout", "Yandex"}, key: "err.cli.remote_name_invalid", detail: "Yandex"},
		{name: "too long", args: []string{"remote", "logout", strings.Repeat("a", 65)}, key: "err.cli.remote_name_invalid", detail: strings.Repeat("a", 65)},
		{name: "control characters", args: []string{"remote", "logout", "x" + evil}, key: "err.cli.remote_name_invalid", detail: "x" + evil},
		{name: "wrong name, en", args: []string{"--lang", "en", "remote", "logout", "Bad/Name"}, lang: "en", key: "err.cli.remote_name_invalid", detail: "Bad/Name"},
		{name: "unknown command", args: []string{"remote", "bogus"}, key: "err.cli.unknown_command", kargs: []any{"bogus", "photosync remote"}},
		{name: "typo", args: []string{"remote", "logot"}, key: "err.cli.unknown_command_typo", kargs: []any{"logot", "remote logout"}},
		{name: "auth: typo", args: []string{"remote", "aut"}, key: "err.cli.unknown_command_typo", kargs: []any{"aut", "remote auth"}},
		{name: "auth: no name", args: []string{"remote", "auth"}, key: "err.cli.remote_missing", kargs: []any{"remote auth"}},
		{name: "auth: no name, en", args: []string{"--lang", "en", "remote", "auth"}, lang: "en", key: "err.cli.remote_missing", kargs: []any{"remote auth"}},
		{name: "auth: two names", args: []string{"remote", "auth", "yandex", "extra"}, key: "err.cli.extra_args", kargs: []any{"remote auth", "extra"}},
		{name: "auth: control characters in the extra argument", args: []string{"remote", "auth", "yandex", "x" + evil}, key: "err.cli.extra_args", kargs: []any{"remote auth", i18n.Escape("x" + evil)}},
		{name: "auth: slash", args: []string{"remote", "auth", "Bad/Name"}, key: "err.cli.remote_name_invalid", detail: "Bad/Name"},
		{name: "auth: control characters", args: []string{"remote", "auth", "x" + evil}, key: "err.cli.remote_name_invalid", detail: "x" + evil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, stdout, stderr := testEnv(tt.args, nil, false)
			if code := run(e); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			c := i18n.New(tt.lang)
			want := errorBlock(t, c, tt.key, tt.kargs, tt.kargs)
			if tt.key == "err.cli.remote_name_invalid" {
				want += details(t, c, msg(t, c, "ui.config.value", i18n.Escape(tt.detail)))
			}
			assertClean(t, stderr.String())
			if got := stderr.String(); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

func details(t *testing.T, c i18n.Catalog, detail string) string {
	t.Helper()
	return "  " + msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.details"), detail) + "\n"
}

func TestRemoteHelp(t *testing.T) {
	t.Parallel()

	flags := map[string]string{}
	for lang, text := range versionHelp {
		flags[lang] = strings.Split(text, "\n\n")[2]
	}
	const ruGroupLong = "Команды входа в облако. Вход даёт photosync доступ к Яндекс Диску;\n" +
		"выход удаляет файл токенов и отзывает этот доступ."
	ruGroup := ruGroupLong + "\n\nИспользование:\n  photosync remote <команда> [флаги]\n\n" +
		"Команды:\n  auth        войти в Яндекс Диск по коду\n  logout      выйти: удалить файл токенов и отозвать доступ\n\n" +
		flags["ru"] + "\nСправка о команде: photosync help remote <команда>\n"
	ruAuth := "Входит в Яндекс Диск без пароля: печатает адрес и код, вы открываете\n" +
		"адрес в браузере, вводите код и разрешаете доступ. Токен сохраняется\n" +
		"в ~/.config/photosync/tokens/<имя>.json, читать его можете только вы.\n" +
		"Данные в «Фото» и в облаке команда не меняет.\n" +
		"<имя> — имя облака, как в remotes[].name файла конфигурации.\n" +
		"Код возврата 0 — вход выполнен; 1 — вход не выполнен.\n" +
		"Выйти: photosync remote logout <имя>.\n\n" +
		"Использование:\n  photosync remote auth <имя> [флаги]\n\n" + flags["ru"]
	enAuth := "Signs in to Yandex Disk without a password: it prints an address and a\n" +
		"code; you open the address in a browser, enter the code and allow\n" +
		"access. The token is saved to ~/.config/photosync/tokens/<name>.json,\n" +
		"readable by you only. The command changes nothing in Photos or in the\n" +
		"cloud. <name> is the name of the cloud, as in remotes[].name of the\n" +
		"configuration file.\n" +
		"Exit code 0: signed in; 1: not signed in.\n" +
		"To sign out: photosync remote logout <name>.\n\n" +
		"Usage:\n  photosync remote auth <name> [flags]\n\n" + flags["en"]
	ruLogout := "Удаляет файл токенов облака и отзывает доступ photosync у Яндекса.\n" +
		"Файл удаляется, даже если отозвать доступ не удалось; тогда команда\n" +
		"подсказывает, как отозвать его вручную. Данные в «Фото» и в облаке\n" +
		"команда не меняет.\n" +
		"Код возврата 0 — выход выполнен или входа не было; 1 — доступ\n" +
		"не отозван или файл не удалён.\n\n" +
		"Использование:\n  photosync remote logout <имя> [флаги]\n\n" + flags["ru"]
	enLogout := "Deletes the token file of a cloud and revokes the access of photosync\n" +
		"at Yandex. The file is deleted even if the access cannot be revoked;\n" +
		"the command then tells how to revoke it by hand. The command changes\n" +
		"nothing in Photos or in the cloud.\n" +
		"Exit code 0: signed out, or there was no sign-in; 1: the access is\n" +
		"not revoked or the file is not deleted.\n\n" +
		"Usage:\n  photosync remote logout <name> [flags]\n\n" + flags["en"]
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"remote"}, ruGroup},
		{[]string{"remote", "--help"}, ruGroup},
		{[]string{"help", "remote"}, ruGroup},
		{[]string{"help", "remote", "auth"}, ruAuth},
		{[]string{"remote", "auth", "--help"}, ruAuth},
		{[]string{"--lang", "en", "remote", "auth", "-h"}, enAuth},
		{[]string{"help", "remote", "logout"}, ruLogout},
		{[]string{"remote", "logout", "--help"}, ruLogout},
		{[]string{"--lang", "en", "remote", "logout", "-h"}, enLogout},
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
			if got := stdout.String(); got != tt.want {
				t.Errorf("stdout = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTokenDir(t *testing.T) {
	t.Parallel()

	tests := []struct{ home, want string }{
		{"/home/u", "/home/u/.config/photosync/tokens"},
		{"", ""},
		{"rel", ""},
		{".", ""},
	}
	for _, tt := range tests {
		if got := tokenDir(tt.home); got != tt.want {
			t.Errorf("tokenDir(%q) = %q, want %q", tt.home, got, tt.want)
		}
	}
}

// A relative home would put the tokens in the current directory; the test is
// not parallel because Chdir changes it for the whole process.
func TestHomeUnknown(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, verb := range []string{"logout", "auth"} {
		for _, home := range []string{"", "rel", "."} {
			t.Run(verb+" home "+home, func(t *testing.T) {
				e, stdout, stderr := testEnv([]string{"remote", verb, "yandex"}, colorTerm, false)
				e.home = home
				if code := run(e); code != 1 {
					t.Errorf("exit code = %d, want 1", code)
				}
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want empty", stdout.String())
				}
				if got, want := stderr.String(), errorBlock(t, i18n.New("ru"), "err.auth.home_unknown", nil, nil); got != want {
					t.Errorf("stderr = %q, want %q", got, want)
				}
				if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
					t.Errorf("the current directory holds %v (%v), want nothing", entries, err)
				}
			})
		}
	}
}

func intercept(status int, body string) func(*remoteRun) {
	return func(r *remoteRun) {
		r.signIn()
		r.s.Intercept(func(w http.ResponseWriter, q *http.Request, next http.Handler) {
			if q.URL.Path != "/revoke_token" {
				next.ServeHTTP(w, q)
				return
			}
			w.WriteHeader(status)
			_, _ = fmt.Fprint(w, body)
		})
	}
}

func chmodTokens(mode os.FileMode) func(*remoteRun) {
	return func(r *remoteRun) {
		r.signIn()
		if err := os.Chmod(r.tokens(), mode); err != nil {
			r.t.Fatal(err)
		}
		// TempDir cannot remove a folder without the write bit.
		r.t.Cleanup(func() { _ = os.Chmod(r.tokens(), 0o700) }) //nolint:gosec // G302: a folder needs the search bit; 0700 is what the adapter creates
	}
}

// The file behind the link holds a marker: logout must leave it as it was.
func linkTokens(folder bool) func(*remoteRun) {
	return func(r *remoteRun) {
		target := r.t.TempDir()
		if err := os.WriteFile(filepath.Join(target, "yandex.json"), []byte("canary "+canary.Marker()), 0o600); err != nil {
			r.t.Fatal(err)
		}
		link, to := r.file(), filepath.Join(target, "yandex.json")
		if folder {
			link, to = r.tokens(), target
		}
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.Symlink(to, link); err != nil {
			r.t.Fatal(err)
		}
		r.target = filepath.Join(target, "yandex.json")
	}
}

// The literals of json and yaml are the contract of the keys: a test that
// encoded the value would repeat the code under test.
func logoutStdout(t *testing.T, c i18n.Catalog, removed, revoked bool, format string) string {
	t.Helper()
	switch format {
	case "json":
		return fmt.Sprintf("{\n  \"remote\": \"yandex\",\n  \"removed\": %t,\n  \"revoked\": %t\n}\n", removed, revoked)
	case "yaml":
		return fmt.Sprintf("remote: yandex\nremoved: %t\nrevoked: %t\n", removed, revoked)
	}
	key := "ui.auth.logout_done"
	switch {
	case !removed:
		key = "ui.auth.no_file"
	case !revoked:
		key = "ui.auth.logout_not_revoked"
	}
	return msg(t, c, key, "yandex") + "\n"
}

func TestLogout(t *testing.T) {
	t.Parallel()

	signedIn := func(r *remoteRun) { r.signIn() }
	revokeFails := intercept(http.StatusInternalServerError, "")
	const (
		done       = "done"
		noFile     = "no file"
		notRevoked = "not revoked"
		unsafe     = "unsafe"
		unexpected = "unexpected"
	)
	tests := []struct {
		name          string
		lang, format  string
		setup         func(*remoteRun)
		noClient      bool
		outcome       string
		revokes       int
		removed, kept bool                                  // the token file afterwards; kept: with its bytes
		detail        func(*remoteRun, i18n.Catalog) string // "Подробности" of stderr
	}{
		{name: "signed in", setup: signedIn, outcome: done, revokes: 1, removed: true},
		{name: "signed in, json", format: "json", setup: signedIn, outcome: done, revokes: 1, removed: true},
		{name: "signed in, yaml", format: "yaml", setup: signedIn, outcome: done, revokes: 1, removed: true},
		{name: "signed in, en", lang: "en", setup: signedIn, outcome: done, revokes: 1, removed: true},
		{name: "no file", outcome: noFile},
		{name: "no file, json", format: "json", outcome: noFile},
		{name: "no file, yaml", format: "yaml", outcome: noFile},
		{name: "server error", setup: revokeFails, outcome: notRevoked, revokes: 1, removed: true, detail: answered(500)},
		{name: "server error, json", format: "json", setup: revokeFails, outcome: notRevoked, revokes: 1, removed: true, detail: answered(500)},
		{name: "server error, en", lang: "en", setup: revokeFails, outcome: notRevoked, revokes: 1, removed: true, detail: answered(500)},
		{name: "answer quotes the secrets", setup: func(r *remoteRun) {
			intercept(http.StatusBadRequest, fmt.Sprintf(`{"error": %q, "error_description": %q}`, r.s.ClientSecret, r.s.ClientID))(r)
		}, outcome: notRevoked, revokes: 1, removed: true, detail: answered(400)},
		{name: "no client", setup: signedIn, noClient: true, outcome: notRevoked, removed: true, detail: func(_ *remoteRun, c i18n.Catalog) string {
			return c.T("err.auth.no_client")
		}},
		{name: "linked file", setup: linkTokens(false), outcome: notRevoked, removed: true, detail: func(r *remoteRun, _ i18n.Catalog) string {
			return i18n.Escape((&fs.PathError{Op: "yandexrest", Path: r.file(), Err: domain.ErrUnsafePermissions}).Error())
		}},
		{name: "linked folder", setup: linkTokens(true), outcome: unsafe, detail: tokensPath},
		{name: "folder open to others", setup: chmodTokens(0o755), outcome: unsafe, kept: true, detail: tokensPath},
		{name: "folder open to others, en", lang: "en", setup: chmodTokens(0o755), outcome: unsafe, kept: true, detail: tokensPath},
		{name: "file cannot be removed", setup: chmodTokens(0o500), outcome: unexpected, revokes: 1, kept: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRemoteRun(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			var before []byte
			if tt.kept {
				before = readFile(t, r.file())
			}
			args := []string{"remote", "logout", "yandex"}
			if tt.lang != "" {
				args = append(args, "--lang", tt.lang)
			}
			if tt.format != "" {
				args = append(args, "--output", tt.format)
			}
			code, stdout, stderr := r.run(!tt.noClient, args...)
			c := i18n.New(tt.lang)

			wantCode, wantStdout, wantStderr := 1, "", ""
			switch tt.outcome {
			case done, noFile:
				wantCode, wantStdout = 0, logoutStdout(t, c, tt.removed, tt.outcome == done, tt.format)
			case notRevoked:
				wantStdout = logoutStdout(t, c, true, false, tt.format)
				wantStderr = msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.warning"), msg(t, c, "err.auth.not_revoked", "yandex")) + "\n  " +
					msg(t, c, "ui.msg.line", msg(t, c, "ui.msg.fix"), msg(t, c, "err.auth.not_revoked.fix", "yandex")) + "\n" +
					details(t, c, tt.detail(r, c))
			case unsafe:
				wantStderr = errorBlock(t, c, "err.auth.token_file_permissions", []any{"yandex"}, []any{"yandex"}) + details(t, c, tt.detail(r, c))
			}
			if code != wantCode {
				t.Errorf("exit code = %d, want %d", code, wantCode)
			}
			if stdout != wantStdout {
				t.Errorf("stdout = %q, want %q", stdout, wantStdout)
			}
			assertClean(t, stderr)
			if tt.outcome == unexpected {
				head := errorBlock(t, c, "err.unexpected", nil, nil) + "  " + msg(t, c, "ui.msg.details") + " "
				if !strings.HasPrefix(stderr, head) || strings.Count(stderr, "\n") != 3 {
					t.Errorf("stderr = %q, want err.unexpected with one line of details", stderr)
				}
			} else if stderr != wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, wantStderr)
			}
			if got := r.revokes(); got != tt.revokes {
				t.Errorf("%d requests to /revoke_token, want %d", got, tt.revokes)
			}
			if _, err := os.Lstat(r.file()); tt.removed && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the token file: %v, want it removed", err)
			}
			if tt.kept && string(readFile(t, r.file())) != string(before) {
				t.Error("the token file changed, want it kept as it was")
			}
			if r.target != "" && !strings.HasPrefix(string(readFile(t, r.target)), "canary ") {
				t.Error("the file behind the link changed, want it kept")
			}
			r.assertNoSecrets(stdout, stderr)
		})
	}
}

func answered(status int) func(*remoteRun, i18n.Catalog) string {
	return func(*remoteRun, i18n.Catalog) string {
		return fmt.Sprintf("yandexrest: OAuth answered %d malformed", status)
	}
}

func tokensPath(r *remoteRun, _ i18n.Catalog) string { return r.tokens() }

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLogoutResultTags(t *testing.T) {
	t.Parallel()

	if got, want := exportedFields(t, reflect.TypeFor[logoutResult]()), []string{"Remote", "Removed", "Revoked"}; !reflect.DeepEqual(got, want) {
		t.Errorf("exported fields = %v, want %v", got, want)
	}
}

func TestAuthResultTags(t *testing.T) {
	t.Parallel()

	if got, want := exportedFields(t, reflect.TypeFor[authResult]()), []string{"Remote", "Expires"}; !reflect.DeepEqual(got, want) {
		t.Errorf("exported fields = %v, want %v", got, want)
	}
}

// The user reads the time on a local clock.
func authScreen(t *testing.T, c i18n.Catalog, code string) string {
	t.Helper()
	until := remoteStart.Add(5 * time.Minute)
	return msg(t, c, "ui.auth.title", "yandex") + "\n" +
		"  " + msg(t, c, "ui.auth.open", verifyURL) + "\n" +
		"  " + msg(t, c, "ui.auth.code", i18n.Escape(code)) + "\n" +
		"  " + msg(t, c, "ui.auth.allow") + "\n" +
		"  " + msg(t, c, "ui.auth.wait", until.Local().Format("15:04"), c.Duration(5*time.Minute)) + "\n"
}

// The literals of json and yaml are the contract of the keys.
func authStdout(t *testing.T, c i18n.Catalog, format string) string {
	t.Helper()
	switch format {
	case "json":
		return "{\n  \"remote\": \"yandex\",\n  \"expires\": \"" + signedUntil + "\"\n}\n"
	case "yaml":
		return "remote: yandex\nexpires: \"" + signedUntil + "\"\n"
	}
	return msg(t, c, "ui.auth.done", "yandex", signedAt.Local().Format(time.DateOnly)) + "\n"
}

// The user code comes from the network, so it can carry control characters.
func userCode(code string) func(*remoteRun) {
	return func(r *remoteRun) {
		r.s.Intercept(func(w http.ResponseWriter, q *http.Request, next http.Handler) {
			if q.URL.Path != "/device/code" {
				next.ServeHTTP(w, q)
				return
			}
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, q)
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				r.t.Error(err)
				return
			}
			body["user_code"] = code
			_ = json.NewEncoder(w).Encode(body)
		})
	}
}

// A file for another API is not a sign-in: auth must replace it, not refuse.
func otherOrigin(r *remoteRun) {
	other := &remoteRun{t: r.t, s: yandextest.New(r.t), home: r.home}
	other.signIn()
}

// Without a token file only the folder can stop the sign-in before Yandex
// issues a pair that could not be saved.
func emptyTokens(linked bool) func(*remoteRun) {
	return func(r *remoteRun) {
		if err := os.MkdirAll(filepath.Dir(r.tokens()), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if linked {
			if err := os.Symlink(r.t.TempDir(), r.tokens()); err != nil {
				r.t.Fatal(err)
			}
			return
		}
		if err := os.Mkdir(r.tokens(), 0o755); err != nil { //nolint:gosec // G301: the wide mode is the input under test
			r.t.Fatal(err)
		}
		if err := os.Chmod(r.tokens(), 0o755); err != nil { //nolint:gosec // G302: umask must not narrow the mode under test
			r.t.Fatal(err)
		}
	}
}

func chmodFile(mode os.FileMode) func(*remoteRun) {
	return func(r *remoteRun) {
		r.signIn()
		if err := os.Chmod(r.file(), mode); err != nil { //nolint:gosec // G302: the unsafe mode is the input under test
			r.t.Fatal(err)
		}
	}
}

func TestAuth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, lang, format string
		code               string // the user code on the screen; "" for the one of the emulator
		setup              func(*remoteRun)
	}{
		{name: "text"},
		{name: "json", format: "json"},
		{name: "yaml", format: "yaml"},
		{name: "en", lang: "en"},
		{name: "en, json", lang: "en", format: "json"},
		{name: "control characters in the user code", code: "1234" + evil, setup: userCode("1234" + evil)},
		{name: "file of another origin", setup: otherOrigin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRemoteRun(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			args := []string{"remote", "auth", "yandex"}
			if tt.lang != "" {
				args = append(args, "--lang", tt.lang)
			}
			if tt.format != "" {
				args = append(args, "--output", tt.format)
			}
			code, stdout, stderr := r.runAuth(true, 5*time.Second, args...)
			c := i18n.New(tt.lang)
			shown := cmp.Or(tt.code, "1234567")

			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if want := authStdout(t, c, tt.format); stdout != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
			assertClean(t, stderr)
			if want := authScreen(t, c, shown); stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if fi, err := os.Stat(r.file()); err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("the token file: %v, %v; want mode 0600", fi, err)
			}
			if expires, err := r.status(); err != nil || !expires.Equal(signedAt) {
				t.Errorf("Status() = %v, %v; want the file of this server, good until %v", expires, err, signedAt)
			}
			issued := r.s.Issued()
			if len(issued) == 0 {
				t.Fatal("no token was issued")
			}
			if canary.Leaks(issued[0], map[string][]byte{"file": readFile(t, r.file())}) == nil {
				t.Fatal("the token file lacks the issued token: the test would see no leak from it")
			}
			r.assertNoSecrets(stdout, stderr)
		})
	}
}

func TestAuthRefused(t *testing.T) {
	t.Parallel()

	signedIn := func(r *remoteRun) { r.signIn() }
	poll := func(answer string) func(*remoteRun) { return func(r *remoteRun) { r.s.Poll(answer) } }
	yandex := []any{"yandex"}
	tests := []struct {
		name, lang string
		setup      func(*remoteRun)
		noClient   bool
		key        string
		kargs      []any
		screen     bool                    // the code was shown before the failure
		detail     func(*remoteRun) string // "Подробности" of stderr; nil for none
		kept       bool                    // the token file is as it was
		absent     bool                    // there is no token file
	}{
		{name: "no client", noClient: true, key: "err.auth.no_client", absent: true},
		{name: "no client, en", lang: "en", noClient: true, key: "err.auth.no_client", absent: true},
		{name: "signed in", setup: signedIn, key: "err.auth.already", kargs: yandex, kept: true},
		{name: "signed in, en", lang: "en", setup: signedIn, key: "err.auth.already", kargs: yandex, kept: true},
		{name: "file open to others", setup: chmodFile(0o644), key: "err.auth.token_file_permissions", kargs: yandex, kept: true,
			detail: func(r *remoteRun) string { return r.file() }},
		{name: "linked file", setup: linkTokens(false), key: "err.auth.token_file_permissions", kargs: yandex,
			detail: func(r *remoteRun) string { return r.file() }},
		{name: "folder open to others", setup: chmodTokens(0o755), key: "err.auth.token_file_permissions", kargs: yandex, kept: true,
			detail: func(r *remoteRun) string { return r.tokens() }},
		{name: "folder open to others, en", lang: "en", setup: chmodTokens(0o755), key: "err.auth.token_file_permissions", kargs: yandex, kept: true,
			detail: func(r *remoteRun) string { return r.tokens() }},
		{name: "linked folder", setup: linkTokens(true), key: "err.auth.token_file_permissions", kargs: yandex,
			detail: func(r *remoteRun) string { return r.tokens() }},
		{name: "code expired", setup: poll("expired_token"), key: "err.auth.code_expired", kargs: yandex, screen: true, absent: true},
		{name: "code expired, en", lang: "en", setup: poll("expired_token"), key: "err.auth.code_expired", kargs: yandex, screen: true, absent: true},
		{name: "denied", setup: poll("access_denied"), key: "err.auth.denied", kargs: yandex, screen: true, absent: true},
		{name: "denied, en", lang: "en", setup: poll("access_denied"), key: "err.auth.denied", kargs: yandex, screen: true, absent: true},
		{name: "unknown answer to the poll", setup: poll("bad_verification_code"), key: "err.unexpected", screen: true, absent: true,
			detail: func(*remoteRun) string { return "yandexrest: OAuth answered 400 bad_verification_code" }},
		{name: "empty folder open to others", setup: emptyTokens(false), key: "err.auth.token_file_permissions", kargs: yandex, absent: true,
			detail: func(r *remoteRun) string { return r.tokens() }},
		{name: "empty linked folder", setup: emptyTokens(true), key: "err.auth.token_file_permissions", kargs: yandex, absent: true,
			detail: func(r *remoteRun) string { return r.tokens() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRemoteRun(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			var before []byte
			if tt.kept {
				before = readFile(t, r.file())
			}
			requests := len(r.s.Requests())
			args := []string{"remote", "auth", "yandex"}
			if tt.lang != "" {
				args = append(args, "--lang", tt.lang)
			}
			wait := time.Duration(0)
			if tt.screen {
				wait = 5 * time.Second
			}
			code, stdout, stderr := r.runAuth(!tt.noClient, wait, args...)
			c := i18n.New(tt.lang)

			want := errorBlock(t, c, tt.key, tt.kargs, tt.kargs)
			if tt.screen {
				want = authScreen(t, c, "1234567") + want
			}
			if tt.detail != nil {
				want += details(t, c, tt.detail(r))
			}
			if code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			assertClean(t, stderr)
			if stderr != want {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
			if got := len(r.s.Requests()); !tt.screen && got != requests {
				t.Errorf("%d requests to the server, want none", got-requests)
			}
			if tt.noClient || tt.screen {
				if entries, err := os.ReadDir(r.home); err != nil || len(entries) != 0 {
					t.Errorf("the home folder holds %v (%v), want nothing", entries, err)
				}
			}
			if _, err := os.Lstat(r.file()); tt.absent && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the token file: %v, want none", err)
			}
			if tt.kept && string(readFile(t, r.file())) != string(before) {
				t.Error("the token file changed, want it kept as it was")
			}
			if r.target != "" && !strings.HasPrefix(string(readFile(t, r.target)), "canary ") {
				t.Error("the file behind the link changed, want it kept")
			}
			r.assertNoSecrets(stdout, stderr)
		})
	}
}

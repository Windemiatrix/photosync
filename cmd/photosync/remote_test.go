package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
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

const realWait = 10 * time.Second

var remoteStart = time.Date(2027, 12, 8, 12, 0, 0, 0, time.UTC)

type remoteRun struct {
	t      *testing.T
	s      *yandextest.Server
	home   string
	target string // what a link in the token folder leads to
}

func newRemoteRun(t *testing.T) *remoteRun {
	t.Helper()
	return &remoteRun{t: t, s: yandextest.New(t), home: t.TempDir()}
}

func (r *remoteRun) tokens() string { return filepath.Join(r.home, ".config", "photosync", "tokens") }

func (r *remoteRun) file() string { return filepath.Join(r.tokens(), "yandex.json") }

func (r *remoteRun) run(withClient bool, args ...string) (code int, stdout, stderr string) {
	e, out, errOut := testEnv(args, colorTerm, false)
	e.home = r.home
	e.clock = clock.NewFake(remoteStart).Clock
	e.yandex = yandexrest.Endpoints{API: r.s.API.URL, OAuth: r.s.API.URL, Verify: "https://verify.example/device"}
	if withClient {
		e.clientID, e.clientSecret = r.s.ClientID, r.s.ClientSecret
	}
	code = run(e)
	return code, out.String(), errOut.String()
}

// signIn makes the token file through Login: the format of the file is the
// business of the adapter.
func (r *remoteRun) signIn() {
	t := r.t
	t.Helper()
	clk := clock.NewFake(remoteStart)
	e := yandexrest.Endpoints{API: r.s.API.URL, OAuth: r.s.API.URL, Verify: "https://verify.example/device"}
	a := yandexrest.NewAuth(e, clk.Clock, r.s.ClientID, domain.Secret(r.s.ClientSecret), r.tokens())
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
	if len(r.s.Issued()) > 0 && codes == 0 {
		t.Fatal("tokens were issued, but no device code is among the markers: the journal of /token changed")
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
		"Команды:\n  logout      выйти: удалить файл токенов и отозвать доступ\n\n" +
		flags["ru"] + "\nСправка о команде: photosync help remote <команда>\n"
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
func TestLogoutHomeUnknown(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, home := range []string{"", "rel", "."} {
		t.Run("home "+home, func(t *testing.T) {
			e, stdout, stderr := testEnv([]string{"remote", "logout", "yandex"}, colorTerm, false)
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

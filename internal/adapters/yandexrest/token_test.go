package yandexrest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

// The term that the emulator gives a token.
const year = 365 * 24 * time.Hour

func (r *loginRun) build(clientID, clientSecret string) *yandexrest.Auth {
	e := yandexrest.Endpoints{API: r.s.API.URL, OAuth: r.s.API.URL, Verify: verifyURL}
	return yandexrest.NewAuth(e, r.clk.Clock, clientID, domain.Secret(clientSecret), r.dir)
}

func (r *loginRun) fresh() *yandexrest.Auth { return r.build(r.clientID, r.clientSecret) }

func (r *loginRun) token(a *yandexrest.Auth) (string, error) {
	ctx, cancel := context.WithTimeout(r.t.Context(), realWait)
	defer cancel()
	tok, err := a.Token(ctx, "yandex")
	return string(tok), err
}

func (r *loginRun) path() string { return filepath.Join(r.dir, "yandex.json") }

func (r *loginRun) put(body string, mode os.FileMode) {
	r.t.Helper()
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(r.path(), []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chmod(r.path(), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *loginRun) file() []byte {
	r.t.Helper()
	data, err := os.ReadFile(r.path())
	if err != nil {
		r.t.Fatal(err)
	}
	return data
}

func (r *loginRun) fields() map[string]any {
	r.t.Helper()
	var f map[string]any
	if err := json.Unmarshal(r.file(), &f); err != nil {
		r.t.Fatal(err)
	}
	return f
}

func (r *loginRun) refreshes() int {
	n := 0
	for _, q := range r.requests("/token") {
		if q.Form.Get("grant_type") == "refresh_token" {
			n++
		}
	}
	return n
}

func (r *loginRun) quiet(n int) {
	r.t.Helper()
	if got := len(r.s.Requests()); got != n {
		r.t.Errorf("requests = %d, want %d", got, n)
	}
}

// loginAgain signs in on the Auth of the first sign-in, whose cache holds the
// old pair.
func (r *loginRun) loginAgain() {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.t.Context(), realWait)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.auth.Login(ctx, "yandex", func(string, string, time.Time) {}) }()
	asleep := make(chan struct{})
	go func() {
		r.clk.BlockUntil(1)
		close(asleep)
	}()
	select {
	case err := <-done:
		r.t.Fatalf("Login() returned %v, want it waiting for the user", err)
	case <-asleep:
	case <-time.After(realWait):
		r.t.Fatal("Login neither slept nor returned")
	}
	r.clk.Advance(5 * time.Second)
	select {
	case err := <-done:
		if err != nil {
			r.t.Fatalf("Login() error = %v", err)
		}
	case <-time.After(realWait):
		r.t.Fatal("Login did not return")
	}
}

func tokenFile(origin, access, rest string) string {
	return fmt.Sprintf(`{"origin":%q,"access_token":%q%s}`, origin, access, rest)
}

// A hostile server puts the form, the client secret and the tokens included,
// into its error.
func echoForm(path, code string) yandextest.Interceptor {
	return func(w http.ResponseWriter, req *http.Request, next http.Handler) {
		if req.URL.Path != path {
			next.ServeHTTP(w, req)
			return
		}
		body, _ := json.Marshal(map[string]string{"error": code, "error_description": req.PostForm.Encode()})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(body)
	}
}

func wantErr(t *testing.T, err error, want ...error) {
	t.Helper()
	for _, w := range want {
		if err == nil || !errors.Is(err, w) {
			t.Errorf("error = %v, want %v", err, w)
		}
	}
}

func TestTokenFresh(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	n := len(r.s.Requests())
	r.clk.Advance(year - time.Second)
	for range 2 {
		got, err := r.token(r.auth)
		if err != nil || got != r.s.Issued()[0] {
			t.Errorf("Token() error = %v, or not the access token of the sign-in", err)
		}
	}
	r.quiet(n)
}

func TestTokenRefresh(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	old := r.fields()
	r.clk.Advance(year)
	got, err := r.token(r.auth)
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	issued := r.s.Issued()
	if len(issued) != 4 {
		t.Fatalf("issued %d tokens, want 4", len(issued))
	}
	if got != issued[2] {
		t.Error("Token() is not the refreshed access token")
	}
	reqs := r.requests("/token")
	want := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {issued[1]},
		"client_id":     {r.s.ClientID},
		"client_secret": {r.s.ClientSecret},
	}
	if len(reqs) != 2 || !reflect.DeepEqual(reqs[1].Form, want) {
		t.Error("the refresh is not one request with grant_type=refresh_token, the refresh token and the client")
	}
	wantFile := map[string]any{
		"origin":        old["origin"],
		"access_token":  issued[2],
		"refresh_token": issued[3],
		"expires":       loginStart.Add(5 * time.Second).Add(2 * year).Format(time.RFC3339),
		"device_id":     old["device_id"],
	}
	file := r.fields()
	for k, v := range wantFile {
		if file[k] != v {
			t.Errorf("token file field %q differs", k)
		}
	}
	if len(file) != len(wantFile) {
		t.Errorf("token file has %d fields, want %d", len(file), len(wantFile))
	}
}

func TestTokenSingleFlight(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.clk.Advance(year)
	const calls = 256
	got := make([]string, calls)
	errs := make([]error, calls)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range calls {
		wg.Go(func() {
			<-start
			got[i], errs[i] = r.token(r.auth)
		})
	}
	close(start)
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(realWait):
		t.Fatal("the calls of Token did not return")
	}
	if n := r.refreshes(); n != 1 {
		t.Errorf("refreshes = %d, want 1", n)
	}
	issued := r.s.Issued()
	bad := 0
	for i := range calls {
		if errs[i] != nil || got[i] != issued[len(issued)-2] {
			bad++
		}
	}
	if bad != 0 {
		t.Errorf("%d of %d calls did not get the refreshed access token", bad, calls)
	}
}

func TestTokenOldRefresh(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	old := r.file()
	r.clk.Advance(year)
	if _, err := r.token(r.auth); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	r.put(string(old), 0o600)
	a := r.fresh()
	_, err := r.token(a)
	wantErr(t, err, domain.ErrAuthRequired)
	if !bytes.Equal(r.file(), old) {
		t.Error("the token file changed after a refused refresh")
	}
	// The refused refresh token is spent: a later call must not send it again.
	_, again := r.token(a)
	wantErr(t, again, domain.ErrAuthRequired)
	if n := r.refreshes(); n != 2 {
		t.Errorf("refreshes = %d, want 2", n)
	}
	r.noLeak(err)
}

func TestTokenKeepsRefresh(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	old := r.fields()
	r.clk.Advance(year)
	r.s.Intercept(answer("/token", http.StatusOK, `{"access_token":"a2","expires_in":3600}`))
	if _, err := r.token(r.auth); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if got := r.fields()["refresh_token"]; got != old["refresh_token"] {
		t.Error("an answer with no refresh token dropped the one that was not spent")
	}
}

func TestTokenNoClient(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.clk.Advance(year)
	n := len(r.s.Requests())
	for _, a := range []*yandexrest.Auth{r.build("", r.clientSecret), r.build(r.clientID, "")} {
		_, err := r.token(a)
		wantErr(t, err, yandexrest.ErrNoClient)
	}
	r.quiet(n)
}

func TestTokenAsItIs(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	access := canary.Marker()
	r.put(tokenFile(r.s.API.URL, access, ""), 0o600)
	a := r.fresh()
	for _, d := range []time.Duration{0, 10 * year} {
		r.clk.Advance(d)
		if got, err := r.token(a); err != nil || got != access {
			t.Errorf("Token() error = %v, or not the token of the file", err)
		}
	}
	r.quiet(0)
}

func TestTokenAuthRequired(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body string }{
		{"no file", ""},
		{"another origin", tokenFile("https://example.com", "a1", `,"refresh_token":"r1"`)},
		{"expired, no refresh token", tokenFile("", "a1", `,"expires":"2027-12-01T00:00:00Z"`)},
		{"broken JSON", `{"origin":`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			if tt.body != "" {
				r.put(strings.Replace(tt.body, `"origin":""`, `"origin":"`+r.s.API.URL+`"`, 1), 0o600)
			}
			_, err := r.token(r.fresh())
			wantErr(t, err, domain.ErrAuthRequired)
			r.quiet(0)
		})
	}
}

func TestTokenExpiresInCache(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.put(tokenFile(r.s.API.URL, "a1", `,"expires":"`+loginStart.Add(time.Minute).Format(time.RFC3339)+`"`), 0o600)
	a := r.fresh()
	if _, err := r.token(a); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	r.clk.Advance(time.Minute)
	_, err := r.token(a)
	wantErr(t, err, domain.ErrAuthRequired)
	r.quiet(0)
}

func TestTokenUnsafeFile(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.put(tokenFile(r.s.API.URL, "a1", `,"refresh_token":"r1"`), 0o644)
	_, err := r.token(r.fresh())
	wantErr(t, err, domain.ErrUnsafePermissions)
	r.quiet(0)
}

func TestTokenTermFloor(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.s.Intercept(rewrite("/token", map[string]any{"expires_in": -5}))
	r.clk.Advance(year)
	for _, step := range []struct {
		advance   time.Duration
		refreshes int
	}{{0, 1}, {59 * time.Second, 1}, {time.Second, 2}} {
		r.clk.Advance(step.advance)
		if _, err := r.token(r.auth); err != nil {
			t.Fatalf("Token() error = %v", err)
		}
		if n := r.refreshes(); n != step.refreshes {
			t.Errorf("refreshes after %v more = %d, want %d", step.advance, n, step.refreshes)
		}
	}
}

func TestTokenBadAnswer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"no access token", http.StatusOK, `{"token_type":"bearer"}`},
		{"JSON over 64 KiB", http.StatusOK, `{"access_token":"a","refresh_token":"r","expires_in":100,"pad":"` + strings.Repeat("a", 64<<10) + `"}`},
		{"error with a tail over 64 KiB", http.StatusBadRequest, `{"error":"invalid_grant"}` + strings.Repeat(" ", 64<<10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := signIn(t)
			old := r.file()
			r.s.Intercept(answer("/token", tt.status, tt.body))
			r.clk.Advance(year)
			_, err := r.token(r.auth)
			if err == nil || errors.Is(err, domain.ErrAuthRequired) {
				t.Errorf("Token() error = %v, want one that is not ErrAuthRequired", err)
			}
			if !bytes.Equal(r.file(), old) {
				t.Error("the token file changed")
			}
		})
	}
}

func TestTokenErrorCodeNotEchoed(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.s.Intercept(echoForm("/token", r.s.ClientSecret))
	r.clk.Advance(year)
	_, err := r.token(r.auth)
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Error("Token() error does not replace the code of the answer with malformed")
	}
	r.noLeak(err)
}

func TestTokenAfterLogin(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	if _, err := r.token(r.auth); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	r.loginAgain()
	got, err := r.token(r.auth)
	issued := r.s.Issued()
	if err != nil || len(issued) != 4 || got != issued[2] {
		t.Errorf("Token() error = %v, or not the access token of the second sign-in", err)
	}
	if n := r.refreshes(); n != 0 {
		t.Errorf("refreshes = %d, want 0", n)
	}
}

func TestTokenWriteFails(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.clk.Advance(year)
	r.s.Intercept(func(w http.ResponseWriter, req *http.Request, next http.Handler) {
		// The refresh token is spent at Yandex, and the new pair cannot be
		// written.
		if err := os.Chmod(r.dir, 0o755); err != nil { //nolint:gosec // G302: the wide mode is the input under test
			t.Error(err)
		}
		next.ServeHTTP(w, req)
	})
	_, err := r.token(r.auth)
	wantErr(t, err, domain.ErrUnsafePermissions)
	r.s.Intercept(nil)
	got, err := r.token(r.auth)
	issued := r.s.Issued()
	if err != nil || len(issued) != 4 || got != issued[2] {
		t.Errorf("Token() error = %v, or not the access token that the refresh gave", err)
	}
	if n := r.refreshes(); n != 1 {
		t.Errorf("refreshes = %d, want 1", n)
	}
}

func TestTokenSecretsInForms(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.clk.Advance(year)
	if _, err := r.token(r.auth); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	files := r.filesHost()
	places := map[string][]byte{}
	var polls, refreshes []string
	for i, q := range r.s.Requests() {
		name := fmt.Sprintf("%02d %s %s", i, q.Path, q.Form.Get("grant_type"))
		places[name] = fmt.Appendf(nil, "%+v", q)
		switch {
		case q.Path == "/token" && q.Form.Get("grant_type") == "refresh_token":
			refreshes = append(refreshes, name)
		case q.Path == "/token":
			polls = append(polls, name)
		}
		if q.RawQuery != "" {
			t.Errorf("%s has a query, want the form only", name)
		}
		if q.Host == files {
			t.Errorf("%s went to the host of Files", name)
		}
	}
	issued := r.s.Issued()
	if len(issued) != 4 || len(refreshes) != 1 {
		t.Fatalf("issued %d tokens, %d refreshes, want 4 and 1", len(issued), len(refreshes))
	}
	secrets := []string{r.s.ClientSecret, issued[0], issued[1], issued[2], issued[3]}
	want := [][]string{slices.Sorted(slices.Values(slices.Concat(polls, refreshes))), nil, refreshes, nil, nil}
	for i, m := range secrets {
		if got := canary.Leaks(m, places); !slices.Equal(got, want[i]) {
			t.Errorf("secret %d of the test is in %v, want only in %v", i, got, want[i])
		}
	}
}

func TestLoginErrorAnswerLimit(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Intercept(answer("/token", http.StatusBadRequest, `{"error":"authorization_pending"}`+strings.Repeat(" ", 64<<10)))
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	if !r.settle() {
		t.Fatal("Login polls again after an answer over 64 KiB")
	}
	if err := r.wait(); err == nil {
		t.Error("Login() error = nil, want one")
	}
	if n := r.polls(); n != 1 {
		t.Errorf("polls = %d, want 1", n)
	}
	r.noFile()
}

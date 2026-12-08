package yandexrest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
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
	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

const (
	// Not the verification_url of the emulator: the page must come from the
	// Endpoints.
	verifyURL = "https://verify.example/device"
	realWait  = 10 * time.Second
)

var loginStart = time.Date(2027, 12, 8, 12, 0, 0, 0, time.UTC)

type shown struct {
	url, code string
	expires   time.Time
}

// Every wait is bounded by real time: a wrong Login must fail the test, not
// hang it.
type loginRun struct {
	t                      *testing.T
	s                      *yandextest.Server
	clk                    *clock.Fake
	dir                    string
	clientID, clientSecret string
	auth                   *yandexrest.Auth
	cancel                 context.CancelFunc
	finished               chan struct{}
	err                    error

	mu    sync.Mutex
	shows []shown
}

func newLoginRun(t *testing.T) *loginRun {
	t.Helper()
	s := yandextest.New(t)
	return &loginRun{
		t:            t,
		s:            s,
		clk:          clock.NewFake(loginStart),
		dir:          filepath.Join(t.TempDir(), "tokens"),
		clientID:     s.ClientID,
		clientSecret: s.ClientSecret,
		finished:     make(chan struct{}),
	}
}

func (r *loginRun) start() {
	r.t.Helper()
	e := yandexrest.Endpoints{API: r.s.API.URL, OAuth: r.s.API.URL, Verify: verifyURL}
	r.auth = yandexrest.NewAuth(e, r.clk.Clock, r.clientID, domain.Secret(r.clientSecret), r.dir)
	ctx, cancel := context.WithTimeout(r.t.Context(), realWait)
	r.cancel = cancel
	go func() {
		defer close(r.finished)
		r.err = r.auth.Login(ctx, "yandex", r.show)
	}()
	// Before the temporary directory goes: Login may still be writing to it.
	r.t.Cleanup(func() {
		cancel()
		select {
		case <-r.finished:
		case <-time.After(realWait):
		}
	})
}

func (r *loginRun) show(u, code string, expires time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.shows = append(r.shows, shown{u, code, expires})
}

func (r *loginRun) calls() []shown {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.shows)
}

func (r *loginRun) settle() bool {
	r.t.Helper()
	asleep := make(chan struct{})
	go func() {
		r.clk.BlockUntil(1)
		close(asleep)
	}()
	select {
	case <-r.finished:
		return true
	case <-asleep:
		return false
	case <-time.After(realWait):
		r.t.Fatal("Login neither slept nor returned")
		return false
	}
}

func (r *loginRun) sleeping() {
	r.t.Helper()
	if r.settle() {
		r.t.Fatalf("Login returned %v, want it waiting for the user", r.err)
	}
}

func (r *loginRun) wait() error {
	r.t.Helper()
	select {
	case <-r.finished:
		return r.err
	case <-time.After(realWait):
		r.t.Fatal("Login did not return")
		return nil
	}
}

func (r *loginRun) requests(path string) []yandextest.Request {
	var out []yandextest.Request
	for _, q := range r.s.Requests() {
		if q.Path == path {
			out = append(out, q)
		}
	}
	return out
}

func (r *loginRun) polls() int { return len(r.requests("/token")) }

func (r *loginRun) noFile() {
	r.t.Helper()
	entries, err := os.ReadDir(r.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.t.Fatal(err)
	}
	if len(entries) != 0 {
		r.t.Errorf("the token directory holds %d entries, want none", len(entries))
	}
}

func (r *loginRun) noLeak(err error) {
	r.t.Helper()
	if err == nil {
		return
	}
	secrets := append([]string{r.s.ClientSecret}, r.s.Issued()...)
	for _, q := range r.requests("/token") {
		secrets = append(secrets, q.Form.Get("code"))
	}
	for _, m := range secrets {
		if canary.Leaks(m, map[string][]byte{"error": []byte(err.Error())}) != nil {
			r.t.Error("the error holds a secret of the test")
		}
	}
}

func (r *loginRun) filesHost() string {
	r.t.Helper()
	u, err := url.Parse(r.s.Files.URL)
	if err != nil {
		r.t.Fatal(err)
	}
	return u.Host
}

func answer(path string, status int, body string) yandextest.Interceptor {
	return func(w http.ResponseWriter, req *http.Request, next http.Handler) {
		if req.URL.Path != path {
			next.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// The answer of the emulator is changed rather than replaced: a made-up device
// code would end the first poll with invalid_grant, and Poll would not drive it.
func rewrite(path string, fields map[string]any) yandextest.Interceptor {
	return func(w http.ResponseWriter, req *http.Request, next http.Handler) {
		if req.URL.Path != path {
			next.ServeHTTP(w, req)
			return
		}
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, req)
		data := rec.Body.Bytes()
		if rec.Code == http.StatusOK {
			body := map[string]any{}
			_ = json.Unmarshal(data, &body)
			for k, v := range fields {
				if v == nil {
					delete(body, k)
				} else {
					body[k] = v
				}
			}
			data, _ = json.Marshal(body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rec.Code)
		_, _ = w.Write(data)
	}
}

func signIn(t *testing.T) *loginRun {
	t.Helper()
	r := newLoginRun(t)
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	if err := r.wait(); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	return r
}

func TestLogin(t *testing.T) {
	t.Parallel()
	r := signIn(t)

	want := []shown{{verifyURL, "1234567", loginStart.Add(300 * time.Second)}}
	got := r.calls()
	if !slices.EqualFunc(got, want, func(a, b shown) bool {
		return a.url == b.url && a.code == b.code && a.expires.Equal(b.expires)
	}) {
		t.Errorf("show calls = %+v, want %+v", got, want)
	}

	path := filepath.Join(r.dir, "yandex.json")
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode() != 0o600 {
		t.Errorf("file mode = %v, want 0600", fi.Mode())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	issued := r.s.Issued()
	if len(issued) != 2 {
		t.Fatalf("issued %d tokens, want 2", len(issued))
	}
	expires := loginStart.Add(5 * time.Second).Add(365 * 24 * time.Hour)
	wantFile := map[string]any{
		"origin":        r.s.API.URL,
		"access_token":  issued[0],
		"refresh_token": issued[1],
		"expires":       expires.Format(time.RFC3339),
		"device_id":     r.requests("/device/code")[0].Form.Get("device_id"),
	}
	if !reflect.DeepEqual(file, wantFile) {
		t.Errorf("token file fields = %v, want %v", slices.Sorted(maps.Keys(file)), slices.Sorted(maps.Keys(wantFile)))
		for k, v := range wantFile {
			if file[k] != v {
				t.Errorf("token file field %q differs", k)
			}
		}
	}
	code := r.requests("/token")[0].Form.Get("code")
	if canary.Leaks(code, map[string][]byte{"file": data}) != nil {
		t.Error("the token file holds the device code")
	}

	status, err := r.auth.Status("yandex")
	if err != nil || !status.Equal(expires) {
		t.Errorf("Status() = %v, %v, want %v", status, err, expires)
	}
}

func TestLoginDeviceCodeForm(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	reqs := r.requests("/device/code")
	if len(reqs) != 1 {
		t.Fatalf("device/code requests = %d, want 1", len(reqs))
	}
	f := reqs[0].Form
	if f.Get("client_id") != r.s.ClientID {
		t.Error("client_id is not the client of the app")
	}
	if n := len(f.Get("device_id")); n < 6 || n > 50 {
		t.Errorf("device_id has %d characters, want 6 to 50", n)
	}
	if got := f.Get("device_name"); got != "photosync" {
		t.Errorf("device_name = %q, want photosync", got)
	}
	scopes := strings.Fields(f.Get("scope"))
	for _, s := range []string{"cloud_api:disk.read", "cloud_api:disk.write"} {
		if !slices.Contains(scopes, s) {
			t.Errorf("scope %v lacks %s", scopes, s)
		}
	}
}

func TestLoginTokenForm(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	reqs := r.requests("/token")
	if len(reqs) != 1 {
		t.Fatalf("token requests = %d, want 1", len(reqs))
	}
	f := reqs[0].Form
	if f.Get("code") == "" {
		t.Error("the poll sent no device code")
	}
	want := url.Values{
		"grant_type":    {"device_code"},
		"code":          {f.Get("code")},
		"client_id":     {r.s.ClientID},
		"client_secret": {r.s.ClientSecret},
	}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("token form has fields %v, want grant_type=device_code, code and the client", slices.Sorted(maps.Keys(f)))
	}
}

func TestLoginWaitsInterval(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.start()
	r.sleeping()
	r.clk.Advance(4 * time.Second)
	r.settle()
	if n := r.polls(); n != 0 {
		t.Errorf("polls before the interval = %d, want 0", n)
	}
	r.clk.Advance(time.Second)
	if err := r.wait(); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if n := r.polls(); n != 1 {
		t.Errorf("polls = %d, want 1", n)
	}
}

func TestLoginPending(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Poll("authorization_pending")
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	r.sleeping()
	r.clk.Advance(4 * time.Second)
	r.settle()
	if n := r.polls(); n != 1 {
		t.Errorf("polls 4 s after authorization_pending = %d, want 1", n)
	}
	r.clk.Advance(time.Second)
	if err := r.wait(); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if n := r.polls(); n != 2 {
		t.Errorf("polls = %d, want 2", n)
	}
}

func TestLoginSlowDown(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Poll("slow_down")
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	r.sleeping()
	r.clk.Advance(9 * time.Second)
	r.settle()
	if n := r.polls(); n != 1 {
		t.Errorf("polls 9 s after slow_down = %d, want 1", n)
	}
	r.clk.Advance(time.Second)
	if err := r.wait(); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if n := r.polls(); n != 2 {
		t.Errorf("polls = %d, want 2", n)
	}
}

func TestLoginSlowDownStays(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Poll("slow_down", "authorization_pending")
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	r.sleeping()
	r.clk.Advance(10 * time.Second)
	r.sleeping()
	r.clk.Advance(9 * time.Second)
	r.settle()
	if n := r.polls(); n != 2 {
		t.Errorf("polls 9 s after the second poll = %d, want 2", n)
	}
	r.clk.Advance(time.Second)
	if err := r.wait(); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if n := r.polls(); n != 3 {
		t.Errorf("polls = %d, want 3", n)
	}
}

func TestLoginSlowDownCeiling(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Intercept(rewrite("/device/code", map[string]any{"interval": 58}))
	r.s.Poll("slow_down", "authorization_pending")
	r.start()
	r.sleeping()
	r.clk.Advance(58 * time.Second)
	r.sleeping()
	r.clk.Advance(59 * time.Second)
	r.sleeping()
	if n := r.polls(); n != 1 {
		t.Errorf("polls 59 s after slow_down = %d, want 1", n)
	}
	r.clk.Advance(time.Second)
	r.sleeping()
	if n := r.polls(); n != 2 {
		t.Errorf("polls 60 s after slow_down = %d, want 2", n)
	}
}

func TestLoginCodeTerm(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Poll(slices.Repeat([]string{"authorization_pending"}, 61)...)
	r.start()
	for range 60 {
		r.sleeping()
		r.clk.Advance(5 * time.Second)
	}
	if !r.settle() {
		t.Fatal("Login polls past the term of the code")
	}
	if err := r.wait(); !errors.Is(err, yandexrest.ErrCodeExpired) {
		t.Errorf("Login() error = %v, want ErrCodeExpired", err)
	}
	if n := r.polls(); n != 59 {
		t.Errorf("polls = %d, want 59: none at the end of the term", n)
	}
	r.noFile()
}

func TestLoginCodeTermLongInterval(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Intercept(rewrite("/device/code", map[string]any{"interval": 58}))
	r.s.Poll(slices.Repeat([]string{"authorization_pending"}, 6)...)
	r.start()
	for range 5 {
		r.sleeping()
		r.clk.Advance(58 * time.Second)
	}
	r.sleeping()
	r.clk.Advance(10 * time.Second)
	if !r.settle() {
		t.Fatal("Login waits past the term of the code")
	}
	if err := r.wait(); !errors.Is(err, yandexrest.ErrCodeExpired) {
		t.Errorf("Login() error = %v, want ErrCodeExpired", err)
	}
	if n := r.polls(); n != 5 {
		t.Errorf("polls = %d, want 5", n)
	}
}

func TestLoginIntervalFloor(t *testing.T) {
	t.Parallel()
	for _, interval := range []any{0, -5, nil} {
		t.Run(fmt.Sprint(interval), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(rewrite("/device/code", map[string]any{"interval": interval}))
			r.s.Poll("authorization_pending", "authorization_pending")
			r.start()
			r.sleeping()
			r.clk.Advance(999 * time.Millisecond)
			r.sleeping()
			if n := r.polls(); n != 0 {
				t.Errorf("polls before 1 s = %d, want 0", n)
			}
			r.clk.Advance(time.Millisecond)
			r.sleeping()
			if n := r.polls(); n != 1 {
				t.Errorf("polls at 1 s = %d, want 1", n)
			}
		})
	}
}

func TestLoginIntervalCeiling(t *testing.T) {
	t.Parallel()
	// 10^10 s in nanoseconds overflows int64 into a negative wait, 10^12 s
	// into a positive one of about 123 years.
	for _, interval := range []int64{10_000_000_000, 1_000_000_000_000} {
		t.Run(fmt.Sprint(interval), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(rewrite("/device/code", map[string]any{"interval": interval}))
			r.s.Poll(slices.Repeat([]string{"authorization_pending"}, 6)...)
			r.start()
			r.sleeping()
			r.clk.Advance(59 * time.Second)
			r.sleeping()
			if n := r.polls(); n != 0 {
				t.Errorf("polls before 60 s = %d, want 0", n)
			}
			r.clk.Advance(time.Second)
			r.sleeping()
			if n := r.polls(); n != 1 {
				t.Fatalf("polls at 60 s = %d, want 1", n)
			}
			for range 4 {
				r.clk.Advance(60 * time.Second)
				r.settle()
			}
			if !r.settle() {
				t.Fatal("Login polls past the term of the code")
			}
			if err := r.wait(); !errors.Is(err, yandexrest.ErrCodeExpired) {
				t.Errorf("Login() error = %v, want ErrCodeExpired", err)
			}
			if n := r.polls(); n > 6 {
				t.Errorf("polls in 300 s = %d, want at most 6", n)
			}
		})
	}
}

func TestLoginCodeTermBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		expiresIn any
		term      time.Duration
	}{
		{-1, time.Second},
		{0, time.Second},
		{nil, time.Second},
		{10_000_000_000, 30 * time.Minute},
		{1_000_000_000_000, 30 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.expiresIn), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(rewrite("/device/code", map[string]any{"interval": 1, "expires_in": tt.expiresIn}))
			r.start()
			r.sleeping()
			if got := r.calls(); len(got) != 1 || !got[0].expires.Equal(loginStart.Add(tt.term)) {
				t.Errorf("show calls = %+v, want one with the code expiring at %v", got, loginStart.Add(tt.term))
			}
			r.clk.Advance(tt.term)
			if !r.settle() {
				t.Fatal("Login polls past the term of the code")
			}
			if err := r.wait(); !errors.Is(err, yandexrest.ErrCodeExpired) {
				t.Errorf("Login() error = %v, want ErrCodeExpired", err)
			}
			if n := r.polls(); n != 0 {
				t.Errorf("polls = %d, want 0", n)
			}
			r.noFile()
		})
	}
}

func TestLoginTokenTermBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		expiresIn any
		term      time.Duration
	}{
		{-5, time.Minute},
		{0, time.Minute},
		{nil, time.Minute},
		{10_000_000_000, 2 * 365 * 24 * time.Hour},
		{1_000_000_000_000, 2 * 365 * 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.expiresIn), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(rewrite("/token", map[string]any{"expires_in": tt.expiresIn}))
			r.start()
			r.sleeping()
			r.clk.Advance(5 * time.Second)
			if err := r.wait(); err != nil {
				t.Fatalf("Login() error = %v", err)
			}
			want := loginStart.Add(5 * time.Second).Add(tt.term)
			if got, err := r.auth.Status("yandex"); err != nil || !got.Equal(want) {
				t.Errorf("Status() = %v, %v, want %v", got, err, want)
			}
		})
	}
}

func TestLoginEnds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		answer string
		want   error
	}{
		{"expired_token", yandexrest.ErrCodeExpired},
		{"access_denied", yandexrest.ErrDenied},
	}
	for _, tt := range tests {
		t.Run(tt.answer, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Poll(tt.answer)
			r.start()
			r.sleeping()
			r.clk.Advance(5 * time.Second)
			err := r.wait()
			if !errors.Is(err, tt.want) {
				t.Errorf("Login() error = %v, want %v", err, tt.want)
			}
			r.noFile()
			r.noLeak(err)
		})
	}
}

func TestLoginNoTokenInAnswer(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.s.Intercept(answer("/token", http.StatusOK, `{"token_type":"bearer"}`))
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	if !r.settle() {
		t.Fatal("Login polls again after an answer with no token")
	}
	if err := r.wait(); err == nil {
		t.Error("Login() error = nil, want one")
	}
	if n := r.polls(); n != 1 {
		t.Errorf("polls = %d, want 1", n)
	}
	r.noFile()
}

func TestLoginOtherError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status int
		code   string
	}{
		{"bad code", http.StatusBadRequest, "bad_verification_code"},
		{"bad client", http.StatusUnauthorized, "invalid_client"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(answer("/token", tt.status, `{"error":"`+tt.code+`"}`))
			r.start()
			r.sleeping()
			r.clk.Advance(5 * time.Second)
			if !r.settle() {
				t.Fatalf("Login polls again after %s", tt.code)
			}
			err := r.wait()
			if err == nil || errors.Is(err, yandexrest.ErrCodeExpired) || errors.Is(err, yandexrest.ErrDenied) {
				t.Errorf("Login() error = %v, want another error", err)
			} else if !strings.Contains(err.Error(), tt.code) {
				t.Errorf("Login() error = %v, want the code %s in it", err, tt.code)
			}
			if n := r.polls(); n != 1 {
				t.Errorf("polls = %d, want 1", n)
			}
			r.noFile()
			r.noLeak(err)
		})
	}
}

func TestLoginCanceled(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	r.start()
	r.sleeping()
	n := len(r.s.Requests())
	r.cancel()
	err := r.wait()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Login() error = %v, want context.Canceled", err)
	}
	if got := len(r.s.Requests()); got != n {
		t.Errorf("requests after the cancel = %d, want %d", got, n)
	}
	r.noFile()
	r.noLeak(err)
}

func TestLoginNoClient(t *testing.T) {
	t.Parallel()
	for _, noID := range []bool{true, false} {
		t.Run(fmt.Sprintf("no id %t", noID), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			if noID {
				r.clientID = ""
			} else {
				r.clientSecret = ""
			}
			r.start()
			if !r.settle() {
				t.Fatal("Login waits with no client")
			}
			if err := r.wait(); !errors.Is(err, yandexrest.ErrNoClient) {
				t.Errorf("Login() error = %v, want ErrNoClient", err)
			}
			if n := len(r.s.Requests()); n != 0 {
				t.Errorf("requests = %d, want 0", n)
			}
			if _, err := os.Lstat(r.dir); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("token directory: %v, want it not made", err)
			}
		})
	}
}

func TestLoginBadDeviceAnswer(t *testing.T) {
	t.Parallel()
	head := `{"device_code":"c","user_code":"1234567","interval":5,"expires_in":300`
	tests := []struct{ name, body string }{
		{"not JSON, 1 MiB", strings.Repeat("x", 1<<20)},
		{"JSON over 64 KiB", head + `,"pad":"` + strings.Repeat("a", 64<<10) + `"}`},
		{"JSON with a tail over 64 KiB", head + "}" + strings.Repeat(" ", 64<<10)},
		{"no device code", `{"user_code":"1234567","interval":5,"expires_in":300}`},
		{"no user code", `{"device_code":"c","interval":5,"expires_in":300}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.s.Intercept(answer("/device/code", http.StatusOK, tt.body))
			r.start()
			if !r.settle() {
				t.Fatal("Login took the answer and waits for the user")
			}
			if err := r.wait(); err == nil {
				t.Error("Login() error = nil, want one")
			}
			if n := len(r.calls()); n != 0 {
				t.Errorf("show calls = %d, want 0", n)
			}
			r.noFile()
		})
	}
}

func TestLoginSecretsInForms(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	files := r.filesHost()
	places := map[string][]byte{}
	var polls []string
	for i, q := range r.s.Requests() {
		name := fmt.Sprintf("%02d %s", i, q.Path)
		places[name] = fmt.Appendf(nil, "%+v", q)
		if q.Path == "/token" {
			polls = append(polls, name)
		}
		if q.RawQuery != "" {
			t.Errorf("%s has a query, want the form only", name)
		}
		if q.Host == files {
			t.Errorf("%s went to the host of Files", name)
		}
	}
	if got := canary.Leaks(r.s.ClientSecret, places); !slices.Equal(got, polls) {
		t.Errorf("the client secret is in %v, want only in %v", got, polls)
	}
	code := r.requests("/token")[0].Form.Get("code")
	if got := canary.Leaks(code, places); !slices.Equal(got, polls) {
		t.Errorf("the device code is in %v, want only in %v", got, polls)
	}
	for _, tok := range r.s.Issued() {
		if got := canary.Leaks(tok, places); got != nil {
			t.Errorf("an issued token is in %v, want in no request", got)
		}
	}
}

func TestLoginRefusesRedirect(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	files := r.filesHost()
	r.s.Intercept(func(w http.ResponseWriter, req *http.Request, next http.Handler) {
		if req.URL.Path == "/token" && req.Host != files {
			// A hostile server echoes the form into Location; the error must
			// not carry it.
			loc := r.s.Files.URL + "/token?s=" + req.PostForm.Get("client_secret") + "&c=" + req.PostForm.Get("code")
			http.Redirect(w, req, loc, http.StatusTemporaryRedirect) //nolint:gosec // G710: the hostile server under test
			return
		}
		next.ServeHTTP(w, req)
	})
	r.start()
	r.sleeping()
	r.clk.Advance(5 * time.Second)
	if !r.settle() {
		t.Fatal("Login polls again after a redirect")
	}
	err := r.wait()
	if err == nil {
		t.Error("Login() error = nil, want one")
	}
	for _, q := range r.s.Requests() {
		if q.Host == files {
			t.Errorf("a request to %s went to the host of Files", q.Path)
		}
	}
	r.noFile()
	r.noLeak(err)
}

func TestLoginErrorCodeNotEchoed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		code func(s *yandextest.Server) string
	}{
		{"client secret", func(s *yandextest.Server) string { return s.ClientSecret }},
		{"over 64 letters", func(*yandextest.Server) string { return strings.Repeat("a", 65) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			code := tt.code(r.s)
			r.s.Intercept(func(w http.ResponseWriter, req *http.Request, next http.Handler) {
				if req.URL.Path != "/token" {
					next.ServeHTTP(w, req)
					return
				}
				body, _ := json.Marshal(map[string]string{
					"error":             code,
					"error_description": req.PostForm.Get("code"),
				})
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write(body)
			})
			r.start()
			r.sleeping()
			r.clk.Advance(5 * time.Second)
			if !r.settle() {
				t.Fatal("Login polls again after an unknown code")
			}
			err := r.wait()
			if err == nil {
				t.Fatal("Login() error = nil, want one")
			}
			if strings.Contains(err.Error(), code) || !strings.Contains(err.Error(), "malformed") {
				t.Error("the error does not replace the code of the answer with malformed")
			}
			r.noLeak(err)
			r.noFile()
		})
	}
}

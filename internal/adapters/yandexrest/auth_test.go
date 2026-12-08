package yandexrest

import (
	"crypto/tls"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
)

const testAPI = "https://cloud-api.yandex.net"

var statusNow = time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC)

func newTestAuth(dir string) *Auth {
	return NewAuth(Yandex(), clock.NewFake(statusNow).Clock, "id", domain.Secret("secret"), dir)
}

func tokenBody(origin, refresh, expires string) string {
	body := `{"origin":"` + origin + `","access_token":"a1"`
	if refresh != "" {
		body += `,"refresh_token":"` + refresh + `"`
	}
	if expires != "" {
		body += `,"expires":"` + expires + `"`
	}
	return body + "}"
}

func wantAuthRequired(t *testing.T, err error) {
	t.Helper()
	// errors.Is(nil, nil) is true, so a nil error is refused first.
	if err == nil || !errors.Is(err, domain.ErrAuthRequired) {
		t.Errorf("error = %v, want domain.ErrAuthRequired", err)
		return
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errBadFile) {
		t.Errorf("error = %v, want the cause of the file hidden", err)
	}
}

func TestYandex(t *testing.T) {
	t.Parallel()
	want := Endpoints{
		API:    "https://cloud-api.yandex.net",
		OAuth:  "https://oauth.yandex.ru",
		Verify: "https://ya.ru/device",
	}
	if got := Yandex(); got != want {
		t.Errorf("Yandex() = %+v, want %+v", got, want)
	}
}

func TestStatusAuthRequired(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body string }{
		{"no file", ""},
		{"another origin", tokenBody("https://example.com", "r1", "2027-12-08T12:10:00Z")},
		{"expired, no refresh token", tokenBody(testAPI, "", "2027-11-30T00:00:00Z")},
		{"expires now, no refresh token", tokenBody(testAPI, "", statusNow.Format(time.RFC3339))},
		{"broken JSON", `{"origin":`},
		{"no access token", `{"origin":"` + testAPI + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := privateDir(t)
			if tt.body != "" {
				writeFile(t, dir, tt.body, 0o600)
			}
			_, err := newTestAuth(dir).Status("yandex")
			wantAuthRequired(t, err)
		})
	}
}

func TestStatusExpires(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body string
		want       time.Time
	}{
		{"expired, with a refresh token", tokenBody(testAPI, "r1", "2027-11-30T00:00:00Z"), time.Date(2027, 11, 30, 0, 0, 0, 0, time.UTC)},
		{"not expired, no refresh token", tokenBody(testAPI, "", "2027-12-08T12:10:00Z"), time.Date(2027, 12, 8, 12, 10, 0, 0, time.UTC)},
		{"no term", tokenBody(testAPI, "", ""), time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := privateDir(t)
			writeFile(t, dir, tt.body, 0o600)
			got, err := newTestAuth(dir).Status("yandex")
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("Status() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStatusUnsafeFile(t *testing.T) {
	t.Parallel()
	dir := privateDir(t)
	path := writeFile(t, dir, tokenBody(testAPI, "r1", ""), 0o644)
	_, err := newTestAuth(dir).Status("yandex")
	wantUnsafe(t, err, path)
}

func TestStatusUnsafeDir(t *testing.T) {
	t.Parallel()
	dir := privateDir(t)
	writeFile(t, dir, tokenBody(testAPI, "r1", ""), 0o600)
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // G302: the wide mode is the input under test
		t.Fatal(err)
	}
	_, err := newTestAuth(dir).Status("yandex")
	wantUnsafe(t, err, dir)
}

func TestStatusBadName(t *testing.T) {
	t.Parallel()
	_, err := newTestAuth(privateDir(t)).Status("../x")
	if err == nil || errors.Is(err, domain.ErrAuthRequired) {
		t.Errorf("Status() error = %v, want an error that is not ErrAuthRequired", err)
	}
}

func testClient(t *testing.T) *http.Client {
	t.Helper()
	c := newTestAuth(t.TempDir()).http
	if c == nil {
		t.Fatal("Auth has no HTTP client")
	}
	return c
}

func TestClientSettings(t *testing.T) {
	t.Parallel()
	c := testClient(t)
	if c.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want 30s", c.Timeout)
	}
	if c.CheckRedirect == nil {
		t.Error("CheckRedirect is nil")
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", c.Transport)
	}
	if tr.Proxy == nil {
		t.Error("Proxy is nil")
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Errorf("TLSClientConfig = %+v, want MinVersion TLS 1.2", tr.TLSClientConfig)
	}
	if tr.DialContext == nil || tr.TLSHandshakeTimeout <= 0 || tr.ResponseHeaderTimeout <= 0 {
		t.Errorf("the transport lacks a timeout: dial %t, handshake %v, headers %v",
			tr.DialContext != nil, tr.TLSHandshakeTimeout, tr.ResponseHeaderTimeout)
	}
}

// A followed redirect would send the form, which holds the client secret and
// the tokens, to the address that the server names.
func TestClientRefusesRedirect(t *testing.T) {
	t.Parallel()
	c := testClient(t)
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(target.Close)
	for _, code := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL+"/token", code)
		}))
		t.Cleanup(redirect.Close)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, redirect.URL+"/token", strings.NewReader("client_secret=x"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := c.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, errRedirect) {
			t.Errorf("status %d: error = %v, want errRedirect", code, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the redirect target got %d requests, want 0", n)
	}
}

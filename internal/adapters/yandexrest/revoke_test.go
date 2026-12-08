package yandexrest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

func (r *loginRun) revoke(a *yandexrest.Auth) error {
	ctx, cancel := context.WithTimeout(r.t.Context(), realWait)
	defer cancel()
	return a.Revoke(ctx, "yandex")
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	old := r.file()
	if _, err := r.token(r.auth); err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	if err := r.revoke(r.auth); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	r.noFile()
	reqs := r.requests("/revoke_token")
	want := url.Values{
		"access_token":  {r.s.Issued()[0]},
		"device_id":     {r.requests("/device/code")[0].Form.Get("device_id")},
		"client_id":     {r.s.ClientID},
		"client_secret": {r.s.ClientSecret},
	}
	if len(reqs) != 1 || reqs[0].RawQuery != "" || !reflect.DeepEqual(reqs[0].Form, want) {
		t.Error("the revoke is not one form with the access token, the device and the client")
	}
	var holders []string
	for _, q := range r.s.Requests() {
		if q.RawQuery != "" {
			t.Errorf("%s has a query, want the form only", q.Path)
		}
		if canary.Leaks(r.s.Issued()[0], map[string][]byte{"form": []byte(q.Form.Encode())}) != nil {
			holders = append(holders, q.Path)
		}
	}
	if !reflect.DeepEqual(holders, []string{"/revoke_token"}) {
		t.Errorf("the access token went in %v, want only the revoke", holders)
	}
	_, err := r.token(r.auth)
	wantErr(t, err, domain.ErrAuthRequired)

	r.put(string(old), 0o600)
	r.clk.Advance(year)
	_, err = r.token(r.fresh())
	wantErr(t, err, domain.ErrAuthRequired)
}

func TestRevokeEmptyAnswer(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	r.s.Intercept(answer("/revoke_token", http.StatusOK, ""))
	if err := r.revoke(r.auth); err != nil {
		t.Errorf("Revoke() error = %v", err)
	}
	r.noFile()
}

func TestRevokeFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		intercept func(s *yandextest.Server) yandextest.Interceptor
		malformed bool
	}{
		{"server error", func(*yandextest.Server) yandextest.Interceptor {
			return answer("/revoke_token", http.StatusInternalServerError, `{}`)
		}, false},
		{"code echoes the form", func(s *yandextest.Server) yandextest.Interceptor {
			return echoForm("/revoke_token", s.ClientSecret)
		}, true},
		{"answer over 64 KiB", func(*yandextest.Server) yandextest.Interceptor {
			return answer("/revoke_token", http.StatusOK, strings.Repeat(" ", 64<<10+1))
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := signIn(t)
			r.s.Intercept(tt.intercept(r.s))
			err := r.revoke(r.auth)
			wantErr(t, err, yandexrest.ErrNotRevoked)
			if tt.malformed && (err == nil || !strings.Contains(err.Error(), "malformed")) {
				t.Error("the error does not replace the code of the answer with malformed")
			}
			r.noFile()
			r.noLeak(err)
		})
	}
}

func TestRevokeRemoveFails(t *testing.T) {
	t.Parallel()
	r := signIn(t)
	body := r.file()
	r.s.Intercept(answer("/revoke_token", http.StatusInternalServerError, `{}`))
	// Private but without the write bit: the unlink fails.
	if err := os.Chmod(r.dir, 0o500); err != nil { //nolint:gosec // G302: a private directory without the write bit is the input under test
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(r.dir, 0o700) }) //nolint:gosec // G302: the directory needs the bits back to be removed
	err := r.revoke(r.auth)
	if err == nil || errors.Is(err, yandexrest.ErrNotRevoked) {
		t.Errorf("Revoke() error = %v, want an error without ErrNotRevoked: the file stays", err)
	}
	if !bytes.Equal(r.file(), body) {
		t.Error("the token file changed")
	}
	r.noLeak(err)
}

func TestRevokeNoClient(t *testing.T) {
	t.Parallel()
	for _, noID := range []bool{true, false} {
		t.Run(fmt.Sprintf("no id %t", noID), func(t *testing.T) {
			t.Parallel()
			r := signIn(t)
			n := len(r.s.Requests())
			a := r.build(r.clientID, "")
			if noID {
				a = r.build("", r.clientSecret)
			}
			wantErr(t, r.revoke(a), yandexrest.ErrNotRevoked, yandexrest.ErrNoClient)
			r.noFile()
			r.quiet(n)
		})
	}
}

func TestRevokeWithoutSending(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body string
		mode       os.FileMode
		want       []error
	}{
		{"another origin", tokenFile("https://example.com", canary.Marker(), ""), 0o600, []error{yandexrest.ErrNotRevoked}},
		{"broken JSON", `{"origin":`, 0o600, []error{yandexrest.ErrNotRevoked}},
		{"open to others", tokenFile("", canary.Marker(), ""), 0o644, []error{yandexrest.ErrNotRevoked, domain.ErrUnsafePermissions}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			r.put(strings.Replace(tt.body, `"origin":""`, `"origin":"`+r.s.API.URL+`"`, 1), tt.mode)
			wantErr(t, r.revoke(r.fresh()), tt.want...)
			r.noFile()
			r.quiet(0)
		})
	}
}

func TestRevokeLink(t *testing.T) {
	t.Parallel()
	r := newLoginRun(t)
	target := filepath.Join(t.TempDir(), "target.json")
	body := []byte(tokenFile(r.s.API.URL, canary.Marker(), ""))
	if err := os.WriteFile(target, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, r.path()); err != nil {
		t.Fatal(err)
	}
	wantErr(t, r.revoke(r.fresh()), yandexrest.ErrNotRevoked, domain.ErrUnsafePermissions)
	r.noFile()
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, body) {
		t.Errorf("the target of the link: %v, or changed", err)
	}
	r.quiet(0)
}

func TestRevokeUnsafeDir(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(r *loginRun, body []byte) string
	}{
		{"linked directory", func(r *loginRun, body []byte) string {
			target := filepath.Join(r.t.TempDir(), "elsewhere")
			if err := os.Mkdir(target, 0o700); err != nil {
				r.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(target, "yandex.json"), body, 0o600); err != nil {
				r.t.Fatal(err)
			}
			if err := os.Symlink(target, r.dir); err != nil {
				r.t.Fatal(err)
			}
			return filepath.Join(target, "yandex.json")
		}},
		{"directory 0755", func(r *loginRun, body []byte) string {
			r.put(string(body), 0o600)
			if err := os.Chmod(r.dir, 0o755); err != nil { //nolint:gosec // G302: the wide mode is the input under test
				r.t.Fatal(err)
			}
			return r.path()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			body := []byte(tokenFile(r.s.API.URL, canary.Marker(), ""))
			kept := tt.setup(r, body)
			err := r.revoke(r.fresh())
			wantErr(t, err, domain.ErrUnsafePermissions)
			if errors.Is(err, yandexrest.ErrNotRevoked) {
				t.Errorf("Revoke() error = %v, want no ErrNotRevoked: nothing was removed", err)
			}
			if got, err := os.ReadFile(kept); err != nil || !bytes.Equal(got, body) {
				t.Errorf("the token file: %v, or changed", err)
			}
			r.quiet(0)
		})
	}
}

func TestRevokeNoFile(t *testing.T) {
	t.Parallel()
	for _, dir := range []bool{false, true} {
		t.Run(fmt.Sprintf("directory %t", dir), func(t *testing.T) {
			t.Parallel()
			r := newLoginRun(t)
			if dir {
				if err := os.MkdirAll(r.dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			err := r.revoke(r.fresh())
			wantErr(t, err, domain.ErrNotFound)
			if errors.Is(err, yandexrest.ErrNotRevoked) {
				t.Errorf("Revoke() error = %v, want no ErrNotRevoked", err)
			}
			r.quiet(0)
		})
	}
}

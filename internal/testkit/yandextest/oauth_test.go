package yandextest_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

const year = 365 * 24 * 60 * 60

var formHeader = http.Header{"Content-Type": {formType}}

type deviceReply struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

func decode[T any](t *testing.T, r reply) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return v
}

func deviceCode(t *testing.T, s *yandextest.Server) string {
	t.Helper()
	r := do(t, s.API, http.MethodPost, "/device/code", formHeader, url.Values{"client_id": {s.ClientID}}.Encode())
	if r.code != http.StatusOK {
		t.Fatalf("device/code: status %d, want %d", r.code, http.StatusOK)
	}
	return decode[deviceReply](t, r).DeviceCode
}

func pollToken(t *testing.T, s *yandextest.Server, code string) reply {
	t.Helper()
	form := url.Values{"grant_type": {"device_code"}, "code": {code}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret}}
	return do(t, s.API, http.MethodPost, "/token", formHeader, form.Encode())
}

func wantError(t *testing.T, r reply, want string) {
	t.Helper()
	if r.code != http.StatusBadRequest {
		t.Fatalf("status %d, want %d, error %q", r.code, http.StatusBadRequest, want)
	}
	if got := decode[struct {
		Error string `json:"error"`
	}](t, r).Error; got != want {
		t.Fatalf("error %q, want %q", got, want)
	}
}

func wantTokens(t *testing.T, r reply) tokenReply {
	t.Helper()
	if r.code != http.StatusOK {
		t.Fatalf("status %d, want %d, tokens", r.code, http.StatusOK)
	}
	tk := decode[tokenReply](t, r)
	if tk.AccessToken == "" || tk.RefreshToken == "" {
		t.Fatalf("tokens %+v: want both set", tk)
	}
	return tk
}

func TestDeviceCode(t *testing.T) {
	t.Parallel()
	s := start(t)
	form := url.Values{"client_id": {s.ClientID}, "device_id": {"0123456789abcdef"}, "device_name": {"test host"}}
	r := do(t, s.API, http.MethodPost, "/device/code", formHeader, form.Encode())
	if r.code != http.StatusOK {
		t.Fatalf("status %d, want %d", r.code, http.StatusOK)
	}
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	got := decode[deviceReply](t, r)
	if got.DeviceCode == "" || got.UserCode == "" || got.VerificationURL == "" {
		t.Errorf("reply %+v: want device_code, user_code and verification_url set", got)
	}
	if got.Interval != 5 || got.ExpiresIn != 300 {
		t.Errorf("interval %d, expires_in %d, want 5, 300", got.Interval, got.ExpiresIn)
	}
	if other := deviceCode(t, s); other == got.DeviceCode {
		t.Error("two device codes are equal")
	}
}

func TestDeviceCodeWrongClient(t *testing.T) {
	t.Parallel()
	s := start(t)
	m := canary.Marker()
	for name, form := range map[string]url.Values{"other": {"client_id": {m}}, "none": {}} {
		r := do(t, s.API, http.MethodPost, "/device/code", formHeader, form.Encode())
		wantError(t, r, "invalid_client")
		if leaks := canary.Leaks(m, map[string][]byte{"body": r.body}); leaks != nil {
			t.Errorf("%s: the reply holds the client_id of the request in %v", name, leaks)
		}
	}
}

func TestPollOrder(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Poll("authorization_pending", "authorization_pending", "slow_down")
	code := deviceCode(t, s)
	for _, want := range []string{"authorization_pending", "authorization_pending", "slow_down"} {
		wantError(t, pollToken(t, s, code), want)
	}
	wantTokens(t, pollToken(t, s, code))
}

func TestPollEndsCode(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"access_denied", "expired_token"} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			s.Poll(answer)
			code := deviceCode(t, s)
			wantError(t, pollToken(t, s, code), answer)
			wantError(t, pollToken(t, s, code), "invalid_grant")
		})
	}
}

func TestPollForNextCodeOnly(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Poll("authorization_pending")
	first := deviceCode(t, s)
	s.Poll("slow_down")
	second := deviceCode(t, s)
	third := deviceCode(t, s)
	wantError(t, pollToken(t, s, first), "authorization_pending")
	wantTokens(t, pollToken(t, s, first))
	wantError(t, pollToken(t, s, second), "slow_down")
	wantTokens(t, pollToken(t, s, second))
	wantTokens(t, pollToken(t, s, third))
}

func TestCodesHaveOwnQueues(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Poll("slow_down")
	one := deviceCode(t, s)
	s.Poll()
	two := deviceCode(t, s)
	wantTokens(t, pollToken(t, s, two))
	wantError(t, pollToken(t, s, one), "slow_down")
	wantTokens(t, pollToken(t, s, one))
}

func TestTokens(t *testing.T) {
	t.Parallel()
	s := start(t)
	code := deviceCode(t, s)
	r := pollToken(t, s, code)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	tk := wantTokens(t, r)
	if tk.TokenType != "bearer" || tk.ExpiresIn != year {
		t.Errorf("token_type %q, expires_in %d, want %q, %d", tk.TokenType, tk.ExpiresIn, "bearer", year)
	}
	if tk.AccessToken == tk.RefreshToken || tk.AccessToken == code || tk.RefreshToken == code {
		t.Error("the access token, the refresh token and the device code are not three different markers")
	}
	wantError(t, pollToken(t, s, code), "invalid_grant")
}

func TestUnknownCode(t *testing.T) {
	t.Parallel()
	s := start(t)
	for _, code := range []string{canary.Marker(), ""} {
		wantError(t, pollToken(t, s, code), "invalid_grant")
	}
}

func TestUnsupportedGrantType(t *testing.T) {
	t.Parallel()
	s := start(t)
	code := deviceCode(t, s)
	form := url.Values{"grant_type": {"password"}, "code": {code}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret}}
	wantError(t, do(t, s.API, http.MethodPost, "/token", formHeader, form.Encode()), "unsupported_grant_type")
}

func TestClientCredentials(t *testing.T) {
	t.Parallel()
	// A slot is "good", "bad" or empty for absent.
	cases := []struct {
		name         string
		form, basic  [2]string
		wantAccepted bool
	}{
		{name: "form", form: [2]string{"good", "good"}, wantAccepted: true},
		{name: "form wrong secret", form: [2]string{"good", "bad"}},
		{name: "form wrong id", form: [2]string{"bad", "good"}},
		{name: "none"},
		{name: "basic", basic: [2]string{"good", "good"}, wantAccepted: true},
		{name: "basic wrong secret", basic: [2]string{"good", "bad"}},
		{name: "basic wins over a wrong form", form: [2]string{"good", "bad"}, basic: [2]string{"good", "good"}, wantAccepted: true},
		{name: "basic wrong over a right form", form: [2]string{"good", "good"}, basic: [2]string{"good", "bad"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			badID, badSecret := canary.Marker(), canary.Marker()
			resolve := func(slot, good, bad string) string {
				switch slot {
				case "good":
					return good
				case "bad":
					return bad
				}
				return ""
			}
			form := url.Values{"grant_type": {"device_code"}, "code": {deviceCode(t, s)}}
			if id := resolve(c.form[0], s.ClientID, badID); id != "" {
				form.Set("client_id", id)
			}
			if secret := resolve(c.form[1], s.ClientSecret, badSecret); secret != "" {
				form.Set("client_secret", secret)
			}
			req := &http.Request{Header: formHeader.Clone()}
			if c.basic != [2]string{} {
				req.SetBasicAuth(resolve(c.basic[0], s.ClientID, badID), resolve(c.basic[1], s.ClientSecret, badSecret))
			}
			r := do(t, s.API, http.MethodPost, "/token", req.Header, form.Encode())
			if c.wantAccepted {
				wantTokens(t, r)
				return
			}
			wantError(t, r, "invalid_client")
			for _, m := range []string{badID, badSecret, s.ClientID, s.ClientSecret} {
				if leaks := canary.Leaks(m, map[string][]byte{"body": r.body}); leaks != nil {
					t.Errorf("the reply holds the credentials of the request in %v", leaks)
				}
			}
		})
	}
}

func TestConcurrentDeviceFlow(t *testing.T) {
	t.Parallel()
	s := start(t)
	const n = 20
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			s.Poll("authorization_pending")
			code, err := sendDeviceCode(t, s)
			if err != nil {
				t.Error(err)
				return
			}
			// At most one pending answer comes before the tokens.
			for range 2 {
				form := url.Values{"grant_type": {"device_code"}, "code": {code}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret}}
				r, err := send(t.Context(), s.API, http.MethodPost, "/token", formHeader, form.Encode())
				if err != nil {
					t.Error(err)
					return
				}
				if r.code == http.StatusOK {
					_ = s.Issued()
					return
				}
			}
			t.Error("no tokens after two polls")
		})
	}
	wg.Wait()
	if got := len(s.Issued()); got != 2*n {
		t.Errorf("Issued() has %d tokens, want %d", got, 2*n)
	}
}

func sendDeviceCode(t *testing.T, s *yandextest.Server) (string, error) {
	r, err := send(t.Context(), s.API, http.MethodPost, "/device/code", formHeader, url.Values{"client_id": {s.ClientID}}.Encode())
	if err != nil {
		return "", err
	}
	var v deviceReply
	return v.DeviceCode, json.Unmarshal(r.body, &v)
}

func TestIssued(t *testing.T) {
	t.Parallel()
	s := start(t)
	if got := s.Issued(); got != nil {
		t.Fatalf("Issued() before any token = %v, want none", got)
	}
	a := wantTokens(t, pollToken(t, s, deviceCode(t, s)))
	b := wantTokens(t, pollToken(t, s, deviceCode(t, s)))
	want := []string{a.AccessToken, a.RefreshToken, b.AccessToken, b.RefreshToken}
	for i, x := range want {
		if slices.Index(want, x) != i {
			t.Fatal("the four issued tokens are not four different markers")
		}
	}
	got := s.Issued()
	if len(got) != len(want) {
		t.Fatalf("Issued() has %d tokens, want %d", len(got), len(want))
	}
	for _, x := range want {
		if !slices.Contains(got, x) {
			t.Error("Issued() lacks a token that OAuth gave")
		}
	}
	got[0] = "edited"
	if slices.Contains(s.Issued(), "edited") {
		t.Error("an edit of the result of Issued() reached the server")
	}
}

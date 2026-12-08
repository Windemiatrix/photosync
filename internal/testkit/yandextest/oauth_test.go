package yandextest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	return deviceCodeFor(t, s, "")
}

// deviceCodeFor asks for a device code of the device deviceID; "" sends none.
func deviceCodeFor(t *testing.T, s *yandextest.Server, deviceID string) string {
	t.Helper()
	form := url.Values{"client_id": {s.ClientID}}
	if deviceID != "" {
		form.Set("device_id", deviceID)
	}
	r := do(t, s.API, http.MethodPost, "/device/code", formHeader, form.Encode())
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

func refreshForm(s *yandextest.Server, refresh string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret}}
}

func refreshToken(t *testing.T, s *yandextest.Server, refresh string) reply {
	t.Helper()
	return do(t, s.API, http.MethodPost, "/token", formHeader, refreshForm(s, refresh).Encode())
}

func revoke(t *testing.T, s *yandextest.Server, access, deviceID string) reply {
	t.Helper()
	form := url.Values{"access_token": {access}, "client_id": {s.ClientID}, "client_secret": {s.ClientSecret}}
	if deviceID != "" {
		form.Set("device_id", deviceID)
	}
	return do(t, s.API, http.MethodPost, "/revoke_token", formHeader, form.Encode())
}

func wantRevoked(t *testing.T, r reply) {
	t.Helper()
	if r.code != http.StatusOK {
		t.Fatalf("revoke_token: status %d, want %d, body %q", r.code, http.StatusOK, r.body)
	}
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	if got := decode[map[string]string](t, r); len(got) != 1 || got["status"] != "ok" {
		t.Errorf("body %q, want {\"status\": \"ok\"}", r.body)
	}
}

func newPair(t *testing.T, s *yandextest.Server) tokenReply {
	t.Helper()
	return wantTokens(t, pollToken(t, s, deviceCode(t, s)))
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := newPair(t, s)
	r := refreshToken(t, s, first.RefreshToken)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type %q, want application/json", ct)
	}
	next := wantTokens(t, r)
	if next.TokenType != "bearer" || next.ExpiresIn != year {
		t.Errorf("token_type %q, expires_in %d, want %q, %d", next.TokenType, next.ExpiresIn, "bearer", year)
	}
	all := []string{first.AccessToken, first.RefreshToken, next.AccessToken, next.RefreshToken}
	for i, x := range all {
		if slices.Index(all, x) != i {
			t.Fatal("the two pairs are not four different markers")
		}
	}
}

func TestRefreshRotates(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := newPair(t, s)
	second := wantTokens(t, refreshToken(t, s, first.RefreshToken))
	wantError(t, refreshToken(t, s, first.RefreshToken), "invalid_grant")
	third := wantTokens(t, refreshToken(t, s, second.RefreshToken))
	wantError(t, refreshToken(t, s, second.RefreshToken), "invalid_grant")
	wantError(t, refreshToken(t, s, first.RefreshToken), "invalid_grant")
	wantTokens(t, refreshToken(t, s, third.RefreshToken))
}

func TestRefreshUnknown(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	for _, token := range []string{canary.Marker(), "", pair.AccessToken} {
		wantError(t, refreshToken(t, s, token), "invalid_grant")
	}
	wantTokens(t, refreshToken(t, s, pair.RefreshToken))
}

func TestRefreshWrongClient(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	bad := canary.Marker()
	form := refreshForm(s, pair.RefreshToken)
	form.Set("client_secret", bad)
	r := do(t, s.API, http.MethodPost, "/token", formHeader, form.Encode())
	wantError(t, r, "invalid_client")
	for _, m := range []string{bad, s.ClientSecret, pair.RefreshToken} {
		if leaks := canary.Leaks(m, map[string][]byte{"body": r.body}); leaks != nil {
			t.Errorf("the reply holds a secret of the request in %v", leaks)
		}
	}
	wantTokens(t, refreshToken(t, s, pair.RefreshToken))
}

func TestRefreshIssued(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := newPair(t, s)
	next := wantTokens(t, refreshToken(t, s, first.RefreshToken))
	wantError(t, refreshToken(t, s, first.RefreshToken), "invalid_grant")
	got := s.Issued()
	if len(got) != 4 {
		t.Fatalf("Issued() has %d tokens, want 4", len(got))
	}
	for _, x := range []string{first.AccessToken, first.RefreshToken, next.AccessToken, next.RefreshToken} {
		if !slices.Contains(got, x) {
			t.Error("Issued() lacks a token that OAuth gave")
		}
	}
}

func TestRefreshConcurrent(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	const n = 50
	gate := make(chan struct{})
	// Requests are held at the server until all have come, so that they reach
	// the token endpoint together and not one HTTP round trip apart.
	var arrived atomic.Int32
	all := make(chan struct{})
	s.Intercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		if arrived.Add(1) == n {
			close(all)
		}
		select {
		case <-all:
		case <-r.Context().Done():
		}
		next.ServeHTTP(w, r)
	})
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			<-gate
			r, err := send(t.Context(), s.API, http.MethodPost, "/token", formHeader, refreshForm(s, pair.RefreshToken).Encode())
			if err != nil {
				t.Error(err)
				return
			}
			var e struct {
				Error string `json:"error"`
			}
			switch {
			case r.code == http.StatusOK:
				wins.Add(1)
			case json.Unmarshal(r.body, &e) != nil || e.Error != "invalid_grant" || r.code != http.StatusBadRequest:
				t.Errorf("status %d, body %q, want tokens or invalid_grant", r.code, r.body)
			}
		})
	}
	close(gate)
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Errorf("%d of %d refreshes of one token succeeded, want 1", got, n)
	}
	if got := len(s.Issued()); got != 4 {
		t.Errorf("Issued() has %d tokens, want 4", got)
	}
}

// probeWriter reads the Server from inside Write, as an interceptor that wraps
// the writer may; a Server that writes under its lock holds it forever.
type probeWriter struct {
	http.ResponseWriter
	t *testing.T
	s *yandextest.Server
}

func (p probeWriter) Write(b []byte) (int, error) {
	ctx, cancel := context.WithTimeout(p.t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		_ = p.s.Issued()
		_ = p.s.Requests()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		p.t.Error("the Server is locked while it writes an answer")
	}
	return p.ResponseWriter.Write(b)
}

func TestRefreshReplyAfterUnlock(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := newPair(t, s)
	s.Intercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		next.ServeHTTP(probeWriter{w, t, s}, r)
	})
	second := wantTokens(t, refreshToken(t, s, first.RefreshToken))
	wantTokens(t, pollToken(t, s, deviceCode(t, s)))
	wantError(t, refreshToken(t, s, first.RefreshToken), "invalid_grant")
	wantRevoked(t, revoke(t, s, second.AccessToken, ""))
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	other := newPair(t, s)
	wantRevoked(t, revoke(t, s, pair.AccessToken, ""))
	wantError(t, refreshToken(t, s, pair.RefreshToken), "invalid_grant")
	wantError(t, revoke(t, s, pair.AccessToken, ""), "invalid_grant")
	wantTokens(t, refreshToken(t, s, other.RefreshToken))
}

func TestRevokeAfterRotation(t *testing.T) {
	t.Parallel()
	s := start(t)
	first := newPair(t, s)
	next := wantTokens(t, refreshToken(t, s, first.RefreshToken))
	wantRevoked(t, revoke(t, s, first.AccessToken, ""))
	wantTokens(t, refreshToken(t, s, next.RefreshToken))
}

func TestRevokeUnknown(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	m := canary.Marker()
	for _, token := range []string{m, "", pair.RefreshToken} {
		r := revoke(t, s, token, "")
		wantError(t, r, "invalid_grant")
		if leaks := canary.Leaks(m, map[string][]byte{"body": r.body}); leaks != nil {
			t.Errorf("the reply holds the token of the request in %v", leaks)
		}
	}
	wantTokens(t, refreshToken(t, s, pair.RefreshToken))
}

func TestRevokeWrongClient(t *testing.T) {
	t.Parallel()
	s := start(t)
	pair := newPair(t, s)
	bad := canary.Marker()
	form := url.Values{"access_token": {pair.AccessToken}, "client_id": {s.ClientID}, "client_secret": {bad}}
	r := do(t, s.API, http.MethodPost, "/revoke_token", formHeader, form.Encode())
	wantError(t, r, "invalid_client")
	for _, m := range []string{bad, pair.AccessToken} {
		if leaks := canary.Leaks(m, map[string][]byte{"body": r.body}); leaks != nil {
			t.Errorf("the reply holds a secret of the request in %v", leaks)
		}
	}
	wantTokens(t, refreshToken(t, s, pair.RefreshToken))
	wantRevoked(t, revoke(t, s, pair.AccessToken, ""))
}

func TestRevokeDeviceID(t *testing.T) {
	t.Parallel()
	const id = "0123456789abcdef"
	cases := []struct {
		name, issuedWith, sent string
		accepted               bool
	}{
		{name: "same", issuedWith: id, sent: id, accepted: true},
		{name: "missing", issuedWith: id},
		{name: "other", issuedWith: id, sent: "fedcba9876543210"},
		{name: "none issued, none sent", accepted: true},
		{name: "none issued, one sent", sent: id, accepted: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := start(t)
			pair := wantTokens(t, pollToken(t, s, deviceCodeFor(t, s, c.issuedWith)))
			if c.accepted {
				wantRevoked(t, revoke(t, s, pair.AccessToken, c.sent))
				return
			}
			wantError(t, revoke(t, s, pair.AccessToken, c.sent), "invalid_grant")
			wantTokens(t, refreshToken(t, s, pair.RefreshToken))
			wantRevoked(t, revoke(t, s, pair.AccessToken, c.issuedWith))
		})
	}
}

func TestRevokeDeviceIDInherited(t *testing.T) {
	t.Parallel()
	const id = "0123456789abcdef"
	s := start(t)
	first := wantTokens(t, pollToken(t, s, deviceCodeFor(t, s, id)))
	next := wantTokens(t, refreshToken(t, s, first.RefreshToken))
	wantError(t, revoke(t, s, next.AccessToken, ""), "invalid_grant")
	wantRevoked(t, revoke(t, s, next.AccessToken, id))
}

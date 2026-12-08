package yandextest

import (
	"net/http"
	"slices"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
)

// A year: whether a token is still good is for the clock of the code under
// test to decide, never for the emulator.
const tokenLifetime = 365 * 24 * 60 * 60

// pending is a device code that has not given tokens yet.
type pending struct {
	answers  []string
	deviceID string
}

// grant is a pair of tokens with the device it was issued to, "" for none.
type grant struct {
	access, refresh, deviceID string
}

// Poll sets the answers of the token endpoint to the polls of the next device
// code, one OAuth error code per poll, such as "authorization_pending" or
// "slow_down"; after them the user has confirmed and the poll gets tokens.
// "access_denied" and "expired_token" end the device code. Device codes that
// were issued before the call keep their answers; without a call before it, a
// device code gets tokens at the first poll.
func (s *Server) Poll(answers ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers = slices.Clone(answers)
}

// Issued gives every access and refresh token that OAuth has given so far,
// refreshed pairs included, so that a test can look for each of them where none
// should be. Revoked and used tokens stay in it. The slice is a copy; it is nil
// before the first token.
func (s *Server) Issued() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.issued)
}

func (s *Server) deviceCode(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("client_id") != s.ClientID {
		oauthError(w, "invalid_client")
		return
	}
	code := canary.Marker()
	s.mu.Lock()
	s.codes[code] = pending{answers: s.answers, deviceID: r.PostForm.Get("device_id")}
	s.answers = nil
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code":      code,
		"user_code":        "1234567",
		"verification_url": "https://example.com/device",
		"interval":         5,
		"expires_in":       300,
	})
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if !s.clientOK(r) {
		oauthError(w, "invalid_client")
		return
	}
	// The answer is written after Unlock: an interceptor that wraps the
	// writer may call back into the Server.
	var g grant
	var fail string
	s.mu.Lock()
	switch r.PostForm.Get("grant_type") {
	case "device_code":
		g, fail = s.pollLocked(r.PostForm.Get("code"))
	case "refresh_token":
		g, fail = s.rotateLocked(r.PostForm.Get("refresh_token"))
	default:
		fail = "unsupported_grant_type"
	}
	s.mu.Unlock()
	if fail != "" {
		oauthError(w, fail)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  g.access,
		"refresh_token": g.refresh,
		"token_type":    "bearer",
		"expires_in":    tokenLifetime,
	})
}

func (s *Server) pollLocked(code string) (grant, string) {
	p, ok := s.codes[code]
	switch {
	case !ok:
		return grant{}, "invalid_grant"
	case len(p.answers) > 0:
		fail := p.answers[0]
		if fail == "access_denied" || fail == "expired_token" {
			delete(s.codes, code)
		} else {
			p.answers = p.answers[1:]
			s.codes[code] = p
		}
		return grant{}, fail
	}
	delete(s.codes, code)
	return s.issueLocked(p.deviceID), ""
}

func (s *Server) rotateLocked(old string) (grant, string) {
	prev, ok := s.refresh[old]
	if !ok {
		return grant{}, "invalid_grant"
	}
	delete(s.refresh, old)
	return s.issueLocked(prev.deviceID), ""
}

func (s *Server) issueLocked(deviceID string) grant {
	g := grant{access: canary.Marker(), refresh: canary.Marker(), deviceID: deviceID}
	s.access[g.access], s.refresh[g.refresh] = g, g
	s.issued = append(s.issued, g.access, g.refresh)
	return g
}

// A pair issued to a device is revoked only with the same device_id, the
// stricter of the rules the service may have: a client that always sends it
// works under both. A pair issued without one needs no device_id.
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	if !s.clientOK(r) {
		oauthError(w, "invalid_client")
		return
	}
	var ok bool
	s.mu.Lock()
	g, found := s.access[r.PostForm.Get("access_token")]
	if found && (g.deviceID == "" || g.deviceID == r.PostForm.Get("device_id")) {
		delete(s.access, g.access)
		delete(s.refresh, g.refresh)
		ok = true
	}
	s.mu.Unlock()
	if !ok {
		oauthError(w, "invalid_grant")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) clientOK(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	return id == s.ClientID && secret == s.ClientSecret
}

// The text is fixed, like that of restError: an answer never echoes the request.
func oauthError(w http.ResponseWriter, name string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": name, "error_description": name})
}

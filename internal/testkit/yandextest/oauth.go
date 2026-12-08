package yandextest

import (
	"net/http"
	"slices"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
)

// A year: whether a token is still good is for the clock of the code under
// test to decide, never for the emulator.
const tokenLifetime = 365 * 24 * 60 * 60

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

// Issued gives every access and refresh token that OAuth has given so far, so
// that a test can look for each of them where none should be. The slice is a
// copy; it is nil before the first token.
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
	s.codes[code] = s.answers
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
	if r.PostForm.Get("grant_type") != "device_code" {
		oauthError(w, "unsupported_grant_type")
		return
	}
	code := r.PostForm.Get("code")
	// The answer is written after Unlock: an interceptor that wraps the
	// writer may call back into the Server.
	var fail, access, refresh string
	s.mu.Lock()
	switch q, ok := s.codes[code]; {
	case !ok:
		fail = "invalid_grant"
	case len(q) > 0:
		fail = q[0]
		s.codes[code] = q[1:]
		if fail == "access_denied" || fail == "expired_token" {
			delete(s.codes, code)
		}
	default:
		delete(s.codes, code)
		access, refresh = canary.Marker(), canary.Marker()
		s.issued = append(s.issued, access, refresh)
	}
	s.mu.Unlock()
	if fail != "" {
		oauthError(w, fail)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "bearer",
		"expires_in":    tokenLifetime,
	})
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

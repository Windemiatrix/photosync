package yandexrest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"time"
)

var (
	// ErrNoClient is returned when the build has no OAuth client of the app;
	// nothing was sent and no file or directory was made.
	ErrNoClient = errors.New("yandexrest: this build has no OAuth client")
	// ErrCodeExpired is returned when the device code expired before the user
	// confirmed it.
	ErrCodeExpired = errors.New("yandexrest: the device code expired")
	// ErrDenied is returned when the user refused the access.
	ErrDenied = errors.New("yandexrest: the sign-in was denied")
)

// The numbers of an answer are bounded in whole seconds, before they become a
// time.Duration: a huge one would overflow into a negative wait and spin the
// polling, and a token with no term left would be refreshed at every call.
const (
	maxInterval  = 60
	maxCodeTerm  = 30 * 60
	minTokenTerm = 60
	maxTokenTerm = 2 * 365 * 24 * 60 * 60
)

func clamp(sec, lo, hi int64) time.Duration {
	return time.Duration(min(max(sec, lo), hi)) * time.Second
}

type deviceCode struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	Interval   int64  `json:"interval"`
	ExpiresIn  int64  `json:"expires_in"`
}

type tokenAnswer struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	ExpiresIn int64  `json:"expires_in"`
}

// Login signs remote in with a device code. It calls show once, with Verify of
// the Endpoints, the code as the server gave it and when the code expires; then
// it waits for the user by the clock and writes the token file. The code is
// untrusted text of the server. Errors: ErrNoClient and an error for a remote
// that is not a file name, both before any request; ErrCodeExpired, also when
// the code has expired by the clock, with no request after that; ErrDenied;
// an error that wraps the error of ctx; domain.ErrUnsafePermissions when the
// token directory is open to others, found only when writing, after the user
// confirmed; any other answer of OAuth with its code. On any error the token
// file is left as it was.
func (a *Auth) Login(ctx context.Context, remote string, show func(url, code string, expires time.Time)) error {
	if a.clientID == "" || a.clientSecret == "" {
		return ErrNoClient
	}
	path, err := tokenPath(a.dir, remote)
	if err != nil {
		return err
	}
	deviceID := rand.Text()
	var dc deviceCode
	err = a.post(ctx, "/device/code", url.Values{
		"client_id":   {a.clientID},
		"device_id":   {deviceID},
		"device_name": {"photosync"},
		"scope":       {"cloud_api:disk.read cloud_api:disk.write"},
	}, &dc)
	if err != nil {
		return err
	}
	if dc.DeviceCode == "" || dc.UserCode == "" {
		return errBadAnswer
	}
	expires := a.clock.Now().Add(clamp(dc.ExpiresIn, 1, maxCodeTerm))
	// The page is Verify, never one named by the answer: the server could send
	// the user anywhere.
	show(a.endpoints.Verify, dc.UserCode, expires)
	interval := clamp(dc.Interval, 1, maxInterval)
	for {
		if err := a.clock.Sleep(ctx, min(interval, expires.Sub(a.clock.Now()))); err != nil {
			return fmt.Errorf("yandexrest: %w", err)
		}
		// A server that never answers expired_token must not keep the user
		// waiting past the term that it gave.
		if !a.clock.Now().Before(expires) {
			return ErrCodeExpired
		}
		var t tokenAnswer
		err = a.post(ctx, "/token", url.Values{
			"grant_type":    {"device_code"},
			"code":          {dc.DeviceCode},
			"client_id":     {a.clientID},
			"client_secret": {a.clientSecret},
		}, &t)
		if err == nil && t.Access == "" {
			return errBadAnswer
		}
		if err == nil {
			// Token would give the pair of the old sign-in from its cache.
			a.mu.Lock()
			delete(a.cache, remote)
			err = writeTokens(path, tokens{
				Origin:   a.endpoints.API,
				Access:   t.Access,
				Refresh:  t.Refresh,
				Expires:  a.clock.Now().Add(clamp(t.ExpiresIn, minTokenTerm, maxTokenTerm)),
				DeviceID: deviceID,
			})
			a.mu.Unlock()
			return err
		}
		switch oauthCode(err) {
		case "authorization_pending":
		case "slow_down":
			// RFC 8628, section 3.5: the slower interval holds for the rest of
			// the polling.
			interval = min(interval+5*time.Second, maxInterval*time.Second)
		case "expired_token":
			return ErrCodeExpired
		case "access_denied":
			return ErrDenied
		default:
			return err
		}
	}
}

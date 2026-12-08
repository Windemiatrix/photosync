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
// that is not a file name, both before any request; ErrCodeExpired; ErrDenied;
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
	// The page is Verify, never one named by the answer: the server could send
	// the user anywhere.
	show(a.endpoints.Verify, dc.UserCode, a.clock.Now().Add(time.Duration(dc.ExpiresIn)*time.Second))
	interval := time.Duration(dc.Interval) * time.Second
	for {
		if err := a.clock.Sleep(ctx, interval); err != nil {
			return fmt.Errorf("yandexrest: %w", err)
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
			return writeTokens(path, tokens{
				Origin:   a.endpoints.API,
				Access:   t.Access,
				Refresh:  t.Refresh,
				Expires:  a.clock.Now().Add(time.Duration(t.ExpiresIn) * time.Second),
				DeviceID: deviceID,
			})
		}
		switch oauthCode(err) {
		case "authorization_pending":
		case "slow_down":
			// RFC 8628, section 3.5: the slower interval holds for the rest of
			// the polling.
			interval += 5 * time.Second
		case "expired_token":
			return ErrCodeExpired
		case "access_denied":
			return ErrDenied
		default:
			return err
		}
	}
}

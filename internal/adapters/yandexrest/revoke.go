package yandexrest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// ErrNotRevoked wraps the cause only when Revoke has removed the token file but
// could not revoke the access at Yandex.
var ErrNotRevoked = errors.New("yandexrest: the access at Yandex is not revoked")

// A token must never reach an API that did not issue it.
var errOtherAPI = errors.New("yandexrest: the token file is for another API")

// Revoke removes the token file of remote and revokes its access at Yandex.
// domain.ErrNotFound when there is no file. When the directory is open to
// others, a link or not the user's own, Revoke removes and sends nothing and
// returns domain.ErrUnsafePermissions in an *fs.PathError with the directory.
// An unsafe file is removed without being read, as a link is: its target
// stays. When the access is not revoked (no client, a file of another API, a
// damaged or unsafe file, a failed request) the file is removed all the same
// and the error wraps ErrNotRevoked and then the cause, in this order. When
// the file cannot be removed, the error has no ErrNotRevoked.
func (a *Auth) Revoke(ctx context.Context, remote string) error {
	path, err := tokenPath(a.dir, remote)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.cache, remote)
	// An unlink through a linked directory would remove a file of its target.
	if err := checkDir(filepath.Dir(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	t, err := readTokens(path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.ErrNotFound
	}
	if err == nil {
		err = a.revoke(ctx, t)
	}
	// ErrNotRevoked tells the caller that the file is gone: a file that stays
	// must not be reported as removed.
	if removeErr := removeTokens(path); removeErr != nil {
		return errors.Join(err, removeErr)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotRevoked, err)
	}
	return nil
}

func (a *Auth) revoke(ctx context.Context, t tokens) error {
	switch {
	case t.Origin != a.endpoints.API:
		return errOtherAPI
	case a.clientID == "" || a.clientSecret == "":
		return ErrNoClient
	}
	// A pair issued to a device is revoked only together with its device_id.
	return a.post(ctx, "/revoke_token", url.Values{
		"access_token":  {t.Access},
		"device_id":     {t.DeviceID},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
	}, nil)
}

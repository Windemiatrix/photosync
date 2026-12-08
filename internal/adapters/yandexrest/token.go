package yandexrest

import (
	"context"
	"net/url"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// Token gives the access token of remote, refreshing it once it has expired by
// the clock; the new tokens are in the file before Token returns. Concurrent
// calls make at most one refresh, and later calls take the token from memory.
// A token with no term is given as it is. Errors: domain.ErrAuthRequired when
// there is no usable file, it is for another API, it expired with no refresh
// token or Yandex refused the refresh; domain.ErrUnsafePermissions, wrapped
// with the path; ErrNoClient for a refresh in a build without the client; an
// error of OAuth or of the network. When the new tokens cannot be written,
// Token returns the error and gives them at the next call: the old refresh
// token is spent. Once a refresh is sent, a cancel of ctx no longer stops it:
// the wait is bounded by the timeout of the client.
func (a *Auth) Token(ctx context.Context, remote string) (domain.Secret, error) {
	path, err := tokenPath(a.dir, remote)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.cache[remote]
	if !ok {
		if t, err = a.usable(path); err != nil {
			return "", err
		}
		a.cache[remote] = t
	}
	if !a.expired(t) {
		return domain.Secret(t.Access), nil
	}
	if t.Refresh == "" {
		return "", domain.ErrAuthRequired
	}
	if a.clientID == "" || a.clientSecret == "" {
		return "", ErrNoClient
	}
	var ans tokenAnswer
	// Once Yandex has the request, the old refresh token is spent: a cancel
	// then would lose the new pair. The client's timeout bounds the wait.
	err = a.post(context.WithoutCancel(ctx), "/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {t.Refresh},
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
	}, &ans)
	switch {
	case oauthCode(err) == "invalid_grant":
		// The waiting calls must not send the refused token again.
		t.Refresh = ""
		a.cache[remote] = t
		return "", domain.ErrAuthRequired
	case err != nil:
		return "", err
	case ans.Access == "":
		return "", errBadAnswer
	}
	t.Access = ans.Access
	// A server that does not rotate keeps the old refresh token valid
	// (RFC 6749, section 6).
	if ans.Refresh != "" {
		t.Refresh = ans.Refresh
	}
	t.Expires = a.clock.Now().Add(clamp(ans.ExpiresIn, minTokenTerm, maxTokenTerm))
	// The old refresh token is spent: if the write fails, the next call must
	// not send it again.
	a.cache[remote] = t
	if err := writeTokens(path, t); err != nil {
		return "", err
	}
	return domain.Secret(t.Access), nil
}

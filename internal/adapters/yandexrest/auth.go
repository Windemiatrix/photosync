package yandexrest

import (
	"crypto/tls"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
)

var errRedirect = errors.New("yandexrest: the server answered with a redirect")

// Endpoints are the addresses that the adapter talks to: origins with a scheme
// and no path. Verify is the page where the user enters the code; it is shown
// as it is and never taken from an answer of the server.
type Endpoints struct {
	API, OAuth, Verify string
}

// Yandex gives the Endpoints of the service.
func Yandex() Endpoints {
	return Endpoints{
		API:    "https://cloud-api.yandex.net",
		OAuth:  "https://oauth.yandex.ru",
		Verify: "https://ya.ru/device",
	}
}

// Auth signs in to Yandex and keeps the tokens of each remote in dir, one file
// per remote. One Auth serves a process: its methods are safe for concurrent
// use.
type Auth struct {
	endpoints Endpoints
	clock     clock.Clock
	clientID  string
	// A string rather than domain.Secret: the scanner of secrets forbids an
	// unexported field of that type.
	clientSecret string
	dir          string
	http         *http.Client

	// Calls of Token wait for the one that refreshes and find its tokens in
	// cache; the cache also spares a read of the file on every request.
	mu    sync.Mutex
	cache map[string]tokens
}

// NewAuth returns an Auth that keeps the token files in dir. An empty clientID
// or clientSecret is allowed: what needs the client fails later.
func NewAuth(e Endpoints, c clock.Clock, clientID string, clientSecret domain.Secret, dir string) *Auth {
	return &Auth{
		endpoints:    e,
		clock:        c,
		clientID:     clientID,
		clientSecret: string(clientSecret),
		dir:          dir,
		http:         newHTTPClient(),
		cache:        map[string]tokens{},
	}
}

// A followed redirect would send the form, which holds the client secret and
// the tokens, to the address that the server names. The timeouts keep a silent
// server from holding a command for good.
func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			// CI blocks the network through HTTP(S)_PROXY, and users sit behind one.
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}
}

// Status reports until when the token of remote is good, zero for a token with
// no term. It reads only the file: domain.ErrAuthRequired when there is none,
// it was issued for another API, it is damaged, or it has expired with no
// refresh token; domain.ErrUnsafePermissions, wrapped with the path, when the
// file or its directory is open to others.
func (a *Auth) Status(remote string) (expires time.Time, err error) {
	path, err := tokenPath(a.dir, remote)
	if err != nil {
		return time.Time{}, err
	}
	t, err := a.usable(path)
	return t.Expires, err
}

func (a *Auth) usable(path string) (tokens, error) {
	t, err := readTokens(path)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, errBadFile):
		return tokens{}, domain.ErrAuthRequired
	case err != nil:
		return tokens{}, err
	case t.Origin != a.endpoints.API, a.expired(t) && t.Refresh == "":
		return tokens{}, domain.ErrAuthRequired
	}
	return t, nil
}

func (a *Auth) expired(t tokens) bool {
	return !t.Expires.IsZero() && !a.clock.Now().Before(t.Expires)
}

package yandextest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
)

// Server is the emulated Yandex. API serves the REST API and OAuth, Files the
// upload and download links that the API gives: a test tells them apart by
// host. ClientID and ClientSecret are the credentials of the app that OAuth
// accepts, new markers of package canary by default; set them before the first
// request. Its methods may be called from several goroutines.
type Server struct {
	API, Files             *httptest.Server
	ClientID, ClientSecret string

	mu        sync.Mutex
	log       []Request
	intercept Interceptor
	answers   []string
	codes     map[string]pending
	issued    []string
	access    map[string]grant
	refresh   map[string]grant
}

// Request is a request as it reached either listener; Header is as it was
// before any [Interceptor]. Form holds the fields of a form body of a POST and
// is nil for other methods; no body is kept.
type Request struct {
	Method, Host, Path, RawQuery string
	Header                       http.Header
	Form                         url.Values
}

// Interceptor stands before the emulator: it answers r itself, calls next, or
// both, as a failing or hostile server would. The form body of a POST is
// already read into r.PostForm; other bodies are unread.
type Interceptor func(w http.ResponseWriter, r *http.Request, next http.Handler)

// New starts a Server whose listeners close when t ends.
func New(t testing.TB) *Server {
	s := &Server{
		ClientID:     canary.Marker(),
		ClientSecret: canary.Marker(),
		codes:        map[string]pending{},
		access:       map[string]grant{},
		refresh:      map[string]grant{},
	}
	h := http.HandlerFunc(s.serve)
	s.API = httptest.NewServer(h)
	t.Cleanup(s.API.Close)
	s.Files = httptest.NewServer(h)
	t.Cleanup(s.Files.Close)
	return s
}

// Requests gives a copy of the requests so far, in the order they came,
// intercepted ones included; nil before the first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.log)
	for i := range out {
		out[i].Header = out[i].Header.Clone()
		out[i].Form = values(out[i].Form)
	}
	return out
}

// values copies v deeply, nil as nil: url.Values has no copy of its own.
func values(v url.Values) url.Values {
	return url.Values(http.Header(v).Clone())
}

// Intercept puts f before every later request; nil takes it away.
func (s *Server) Intercept(f Interceptor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.intercept = f
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	// A form parsed on PUT would consume the body of the file. A malformed
	// form is logged as far as it parsed.
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
	}
	rec := Request{
		Method:   r.Method,
		Host:     r.Host,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
		Header:   r.Header.Clone(),
		Form:     values(r.PostForm),
	}
	s.mu.Lock()
	s.log = append(s.log, rec)
	f := s.intercept
	s.mu.Unlock()
	if f == nil {
		s.route(w, r)
		return
	}
	f(w, r, http.HandlerFunc(s.route))
}

func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/device/code":
		s.deviceCode(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		s.token(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/revoke_token":
		s.revoke(w, r)
	default:
		restError(w, http.StatusNotFound, "NotFoundError")
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// The text is fixed: an answer never echoes what the request sent.
func restError(w http.ResponseWriter, code int, name string) {
	text := http.StatusText(code)
	writeJSON(w, code, map[string]string{"message": text, "description": text, "error": name})
}

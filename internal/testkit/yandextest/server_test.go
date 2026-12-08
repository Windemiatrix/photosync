package yandextest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Windemiatrix/photosync/internal/testkit/canary"
	"github.com/Windemiatrix/photosync/internal/testkit/yandextest"
)

const formType = "application/x-www-form-urlencoded"

type reply struct {
	code   int
	header http.Header
	body   []byte
}

func send(ctx context.Context, srv *httptest.Server, method, target string, header http.Header, body string) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, method, srv.URL+target, strings.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	maps.Copy(req.Header, header)
	resp, err := srv.Client().Do(req)
	if err != nil {
		return reply{}, err
	}
	b, err := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header, b}, errors.Join(err, resp.Body.Close())
}

func do(t *testing.T, srv *httptest.Server, method, target string, header http.Header, body string) reply {
	t.Helper()
	r, err := send(t.Context(), srv, method, target, header, body)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func start(t *testing.T) *yandextest.Server {
	t.Helper()
	s := yandextest.New(t)
	if s == nil || s.API == nil || s.Files == nil {
		t.Fatal("New() did not start both listeners")
	}
	return s
}

func TestRequestsLog(t *testing.T) {
	t.Parallel()
	s := start(t)
	if got := s.Requests(); got != nil {
		t.Fatalf("Requests() before any request = %v, want nil", got)
	}
	do(t, s.API, http.MethodGet, "/v1/disk/resources?path=disk%3A%2FPhotos%2FIMG_0001.HEIC", http.Header{"X-Test": {"api"}}, "")
	do(t, s.Files, http.MethodPut, "/upload/IMG_0001", nil, "abc")
	apiHost, filesHost := s.API.Listener.Addr().String(), s.Files.Listener.Addr().String()
	if apiHost == filesHost {
		t.Fatalf("API and Files share the host %s", apiHost)
	}
	got := s.Requests()
	if len(got) != 2 {
		t.Fatalf("Requests() has %d, want 2", len(got))
	}
	want := []yandextest.Request{
		{Method: http.MethodGet, Host: apiHost, Path: "/v1/disk/resources", RawQuery: "path=disk%3A%2FPhotos%2FIMG_0001.HEIC"},
		{Method: http.MethodPut, Host: filesHost, Path: "/upload/IMG_0001"},
	}
	for i, w := range want {
		g := got[i]
		if g.Method != w.Method || g.Host != w.Host || g.Path != w.Path || g.RawQuery != w.RawQuery {
			t.Errorf("Requests()[%d] = %s %s%s?%s, want %s %s%s?%s", i,
				g.Method, g.Host, g.Path, g.RawQuery, w.Method, w.Host, w.Path, w.RawQuery)
		}
	}
	if v := got[0].Header.Get("X-Test"); v != "api" {
		t.Errorf("Requests()[0] header X-Test = %q, want %q", v, "api")
	}
}

func TestRequestsForm(t *testing.T) {
	t.Parallel()
	s := start(t)
	do(t, s.API, http.MethodPost, "/token?q=1", http.Header{"Content-Type": {formType}}, "a=1&b=2")
	got := s.Requests()
	if len(got) != 1 {
		t.Fatalf("Requests() has %d, want 1", len(got))
	}
	if want := (url.Values{"a": {"1"}, "b": {"2"}}); !reflect.DeepEqual(got[0].Form, want) {
		t.Errorf("Form = %v, want %v", got[0].Form, want)
	}
	if got[0].RawQuery != "q=1" {
		t.Errorf("RawQuery = %q, want %q", got[0].RawQuery, "q=1")
	}
}

func TestRequestsKeepHeaderAsSent(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Intercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		r.Header.Set("X-Test", "changed")
		next.ServeHTTP(w, r)
	})
	do(t, s.API, http.MethodGet, "/v1/disk", http.Header{"X-Test": {"sent"}}, "")
	got := s.Requests()
	if len(got) != 1 {
		t.Fatalf("Requests() has %d, want 1", len(got))
	}
	if v := got[0].Header.Get("X-Test"); v != "sent" {
		t.Errorf("header X-Test = %q, want %q", v, "sent")
	}
}

func TestRequestsKeepFormAsSent(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Intercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		r.PostForm.Set("a", "changed")
		next.ServeHTTP(w, r)
	})
	do(t, s.API, http.MethodPost, "/token", http.Header{"Content-Type": {formType}}, "a=1")
	got := s.Requests()
	if len(got) != 1 {
		t.Fatalf("Requests() has %d, want 1", len(got))
	}
	if v := got[0].Form.Get("a"); v != "1" {
		t.Errorf("form a = %q, want %q", v, "1")
	}
}

func TestRequestsReturnsCopy(t *testing.T) {
	t.Parallel()
	s := start(t)
	do(t, s.API, http.MethodPost, "/token", http.Header{"Content-Type": {formType}, "X-Test": {"sent"}}, "a=1")
	first := s.Requests()
	if len(first) != 1 || first[0].Form == nil {
		t.Fatalf("Requests() = %+v, want one request with a form", first)
	}
	first[0].Method = http.MethodDelete
	first[0].Header.Set("X-Test", "edited")
	first[0].Form.Set("a", "edited")
	again := s.Requests()
	if len(again) != 1 {
		t.Fatalf("Requests() has %d, want 1", len(again))
	}
	if g := again[0]; g.Method != http.MethodPost || g.Header.Get("X-Test") != "sent" || g.Form.Get("a") != "1" {
		t.Errorf("Requests() after an edit of its result = %s X-Test=%q a=%q, want POST X-Test=%q a=%q",
			g.Method, g.Header.Get("X-Test"), g.Form.Get("a"), "sent", "1")
	}
}

func TestPutBodyReachesInterceptor(t *testing.T) {
	t.Parallel()
	s := start(t)
	bodies := make(chan string, 1)
	s.Intercept(func(w http.ResponseWriter, r *http.Request, _ http.Handler) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		bodies <- string(b)
		w.WriteHeader(http.StatusCreated)
	})
	do(t, s.Files, http.MethodPut, "/upload/IMG_0001", http.Header{"Content-Type": {formType}}, "a=1&b=2")
	select {
	case got := <-bodies:
		if got != "a=1&b=2" {
			t.Errorf("the interceptor read %q, want %q", got, "a=1&b=2")
		}
	default:
		t.Fatal("the interceptor did not run")
	}
	if got := s.Requests(); len(got) != 1 || got[0].Form != nil {
		t.Errorf("Requests() = %+v, want one request with a nil Form", got)
	}
}

func TestIntercept(t *testing.T) {
	t.Parallel()
	s := start(t)
	s.Intercept(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
		w.WriteHeader(http.StatusTeapot)
	})
	if r := do(t, s.API, http.MethodGet, "/v1/disk", nil, ""); r.code != http.StatusTeapot {
		t.Errorf("an interceptor that answers: status %d, want %d", r.code, http.StatusTeapot)
	}
	s.Intercept(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		w.Header().Set("X-Intercepted", "yes")
		next.ServeHTTP(w, r)
	})
	if r := do(t, s.API, http.MethodGet, "/v1/disk", nil, ""); r.code != http.StatusNotFound || r.header.Get("X-Intercepted") != "yes" {
		t.Errorf("an interceptor that calls next: status %d, X-Intercepted %q, want %d, %q",
			r.code, r.header.Get("X-Intercepted"), http.StatusNotFound, "yes")
	}
	s.Intercept(nil)
	if r := do(t, s.API, http.MethodGet, "/v1/disk", nil, ""); r.code != http.StatusNotFound || r.header.Get("X-Intercepted") != "" {
		t.Errorf("no interceptor: status %d, X-Intercepted %q, want %d, none",
			r.code, r.header.Get("X-Intercepted"), http.StatusNotFound)
	}
	if n := len(s.Requests()); n != 3 {
		t.Errorf("Requests() has %d, want 3", n)
	}
}

func TestUnknownPath(t *testing.T) {
	t.Parallel()
	s := start(t)
	for name, srv := range map[string]*httptest.Server{"API": s.API, "Files": s.Files} {
		r := do(t, srv, http.MethodGet, "/v1/disk/unknown", nil, "")
		if r.code != http.StatusNotFound {
			t.Errorf("%s: status %d, want %d", name, r.code, http.StatusNotFound)
		}
		if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: Content-Type %q, want application/json", name, ct)
		}
		var body map[string]string
		if err := json.Unmarshal(r.body, &body); err != nil {
			t.Fatalf("%s: body %q: %v", name, r.body, err)
		}
		for _, k := range []string{"message", "description", "error"} {
			if body[k] == "" {
				t.Errorf("%s: body %q lacks %q", name, r.body, k)
			}
		}
	}
}

func TestErrorDoesNotEchoRequest(t *testing.T) {
	t.Parallel()
	s := start(t)
	m := canary.Marker()
	r := do(t, s.API, http.MethodPost, "/v1/disk/resources?path="+m,
		http.Header{"Authorization": {"OAuth " + m}, "Content-Type": {formType}}, "client_secret="+m)
	if r.code != http.StatusNotFound {
		t.Fatalf("status %d, want %d", r.code, http.StatusNotFound)
	}
	if leaks := canary.Leaks(m, map[string][]byte{"body": r.body, "header": fmt.Appendf(nil, "%v", r.header)}); leaks != nil {
		t.Errorf("the reply holds the secret of the request in %v", leaks)
	}
}

func TestConcurrentRequestsAndIntercept(t *testing.T) {
	t.Parallel()
	s := start(t)
	pass := func(w http.ResponseWriter, r *http.Request, next http.Handler) { next.ServeHTTP(w, r) }
	done := make(chan struct{})
	var toggler, requests sync.WaitGroup
	toggler.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			default:
			}
			if i%2 == 0 {
				s.Intercept(pass)
			} else {
				s.Intercept(nil)
			}
		}
	})
	for range 50 {
		requests.Go(func() {
			r, err := send(t.Context(), s.API, http.MethodGet, "/v1/disk", nil, "")
			if err != nil {
				t.Error(err)
				return
			}
			if r.code != http.StatusNotFound {
				t.Errorf("status %d, want %d", r.code, http.StatusNotFound)
			}
		})
	}
	requests.Wait()
	close(done)
	toggler.Wait()
	if n := len(s.Requests()); n != 50 {
		t.Errorf("Requests() has %d, want 50", n)
	}
}

func TestCredentials(t *testing.T) {
	t.Parallel()
	a, b := yandextest.New(t), yandextest.New(t)
	seen := map[string]bool{}
	for _, c := range []string{a.ClientID, a.ClientSecret, b.ClientID, b.ClientSecret} {
		if c == "" || seen[c] {
			t.Fatal("ClientID and ClientSecret of two servers: want four distinct values, none empty")
		}
		seen[c] = true
	}
}

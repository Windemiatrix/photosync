package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/app"
	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

var _ app.UI = (*UI)(nil)

const (
	sp      = string(rune(0x00a0))
	ansiESC = string(rune(0x1b))
	erase   = "\r" + ansiESC + "[K"
)

var t0 = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

func spaced(s string) string { return strings.ReplaceAll(s, "_", sp) }

func options(lang string, in io.Reader, out io.Writer) (Options, *clock.Fake) {
	f := clock.NewFake(t0)
	return Options{In: in, Out: out, Ask: true, Live: true, Width: 200, Cat: i18n.New(lang), Clock: f.Clock}, f
}

// syncBuf lets a test read the output while a question writes it from another
// goroutine.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type answer struct {
	ok  bool
	err error
}

func confirmAsync(ctx context.Context, u *UI, prompt string) <-chan answer {
	res := make(chan answer, 1)
	go func() {
		ok, err := u.Confirm(ctx, prompt)
		res <- answer{ok, err}
	}()
	return res
}

func waitOutput(t *testing.T, out *syncBuf, want string, res <-chan answer) {
	t.Helper()
	for range 200 {
		if strings.Contains(out.String(), want) {
			return
		}
		select {
		case a := <-res:
			t.Fatalf("Confirm() = %v, %v before the answer; output %q", a.ok, a.err, out.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("output %q, want %q in it", out.String(), want)
}

func receive(t *testing.T, res <-chan answer) answer {
	t.Helper()
	select {
	case a := <-res:
		return a
	case <-time.After(2 * time.Second):
		t.Fatal("Confirm() did not return")
		return answer{}
	}
}

type failReader struct{ t *testing.T }

func (r failReader) Read([]byte) (int, error) {
	r.t.Error("In was read")
	return 0, io.EOF
}

var errMarker = errors.New("marker")

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errMarker }

type partReader struct{}

func (partReader) Read(p []byte) (int, error) { return copy(p, "y"), errMarker }

func TestAskNoTTY(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	o, _ := options("ru", failReader{t}, &out)
	o.Ask = false
	u := New(o)
	if ok, err := u.Confirm(t.Context(), "Q?"); ok || !errors.Is(err, domain.ErrNoTTY) {
		t.Errorf("Confirm() = %v, %v, want false, ErrNoTTY", ok, err)
	}
	if s, err := u.Input(t.Context(), "Q?"); s != "" || !errors.Is(err, domain.ErrNoTTY) {
		t.Errorf("Input() = %q, %v, want \"\", ErrNoTTY", s, err)
	}
	if out.Len() != 0 {
		t.Errorf("output %q, want none", out.String())
	}
}

func TestConfirm(t *testing.T) {
	t.Parallel()
	tests := []struct {
		lang string
		in   io.Reader
		want bool
		err  error
	}{
		{"ru", strings.NewReader("y\n"), true, nil},
		{"ru", strings.NewReader("YES\n"), true, nil},
		{"ru", strings.NewReader("Д\n"), true, nil},
		{"ru", strings.NewReader(" да \n"), true, nil},
		{"en", strings.NewReader("yes\n"), true, nil},
		{"ru", strings.NewReader("n\n"), false, nil},
		{"ru", strings.NewReader("\n"), false, nil},
		{"ru", strings.NewReader("yes please\n"), false, nil},
		{"ru", strings.NewReader("ja\n"), false, nil},
		{"ru", strings.NewReader(""), false, nil},
		{"ru", errReader{}, false, errMarker},
		{"ru", partReader{}, false, errMarker},
	}
	prompts := map[string]struct{ prompt, want string }{
		"ru": {"Применить план?", "Применить план? [д/Н] "},
		"en": {"Apply the plan?", "Apply the plan? [y/N] "},
	}
	for i, tt := range tests {
		var out bytes.Buffer
		o, _ := options(tt.lang, tt.in, &out)
		p := prompts[tt.lang]
		ok, err := New(o).Confirm(t.Context(), p.prompt)
		if ok != tt.want || !errors.Is(err, tt.err) {
			t.Errorf("%d: Confirm() = %v, %v, want %v, %v", i, ok, err, tt.want, tt.err)
		}
		if out.String() != p.want {
			t.Errorf("%d: output %q, want %q", i, out.String(), p.want)
		}
	}
}

func TestInput(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"abc\n", "abc\r\n"} {
		var out bytes.Buffer
		o, _ := options("en", strings.NewReader(in), &out)
		if s, err := New(o).Input(t.Context(), "Name?"); s != "abc" || err != nil {
			t.Errorf("Input(%q) = %q, %v, want \"abc\", nil", in, s, err)
		}
		if out.String() != "Name? " {
			t.Errorf("output %q, want %q", out.String(), "Name? ")
		}
	}

	o, _ := options("en", strings.NewReader("abc"), io.Discard)
	u := New(o)
	if s, err := u.Input(t.Context(), "Name?"); s != "abc" || err != nil {
		t.Errorf("Input(no line break) = %q, %v, want \"abc\", nil", s, err)
	}
	if s, err := u.Input(t.Context(), "Name?"); s != "" || !errors.Is(err, io.EOF) {
		t.Errorf("Input(after the last line) = %q, %v, want \"\", io.EOF", s, err)
	}

	o, _ = options("en", strings.NewReader(""), io.Discard)
	if s, err := New(o).Input(t.Context(), "Name?"); s != "" || !errors.Is(err, io.EOF) {
		t.Errorf("Input(empty) = %q, %v, want \"\", io.EOF", s, err)
	}
}

func TestSharedReader(t *testing.T) {
	t.Parallel()
	o, _ := options("en", strings.NewReader("y\nname\n"), io.Discard)
	u := New(o)
	if ok, err := u.Confirm(t.Context(), "Go?"); !ok || err != nil {
		t.Errorf("Confirm() = %v, %v, want true, nil", ok, err)
	}
	if s, err := u.Input(t.Context(), "Name?"); s != "name" || err != nil {
		t.Errorf("Input() = %q, %v, want \"name\", nil", s, err)
	}
}

func TestQuestionCtx(t *testing.T) {
	t.Parallel()
	t.Run("canceled before", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var out bytes.Buffer
		o, _ := options("en", strings.NewReader("y\nname\n"), &out)
		u := New(o)
		if ok, err := u.Confirm(ctx, "Go?"); ok || !errors.Is(err, context.Canceled) {
			t.Errorf("Confirm() = %v, %v, want false, context.Canceled", ok, err)
		}
		if s, err := u.Input(ctx, "Name?"); s != "" || !errors.Is(err, context.Canceled) {
			t.Errorf("Input() = %q, %v, want \"\", context.Canceled", s, err)
		}
		if out.Len() != 0 {
			t.Errorf("output %q, want none", out.String())
		}
	})
	t.Run("canceled while waiting", func(t *testing.T) {
		t.Parallel()
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		out := &syncBuf{}
		o, _ := options("en", pr, out)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		res := confirmAsync(ctx, New(o), "Go?")
		waitOutput(t, out, "Go? [y/N] ", res)
		cancel()
		if a := receive(t, res); a.ok || !errors.Is(a.err, context.Canceled) {
			t.Errorf("Confirm() = %v, %v, want false, context.Canceled", a.ok, a.err)
		}
	})
	t.Run("canceled while another question waits", func(t *testing.T) {
		t.Parallel()
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		out := &syncBuf{}
		o, _ := options("en", pr, out)
		u := New(o)
		res := confirmAsync(t.Context(), u, "Go?")
		waitOutput(t, out, "Go? [y/N] ", res)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		errs := make(chan error, 1)
		go func() {
			_, err := u.Input(ctx, "Name?")
			errs <- err
		}()
		select {
		case err := <-errs:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Input() error %v, want context.Canceled", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Input() waited for the other question")
		}
	})
}

func TestPrint(t *testing.T) {
	t.Parallel()
	t.Run("no progress", func(t *testing.T) {
		t.Parallel()
		for _, live := range []bool{true, false} {
			var out bytes.Buffer
			o, _ := options("ru", strings.NewReader(""), &out)
			o.Live = live
			New(o).Print("msg")
			if out.String() != "msg\n" {
				t.Errorf("Live %v: output %q, want %q", live, out.String(), "msg\n")
			}
		}
	})
	t.Run("live line", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		o, _ := options("ru", strings.NewReader(""), &out)
		u := New(o)
		u.ProgressStart("s", 10, 0)
		u.Print("msg")
		line := spaced("s: 0_% · 0 из 10_шт")
		if want := erase + line + erase + "msg\n" + erase + line; out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
	})
	t.Run("plain line", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		o, _ := options("ru", strings.NewReader(""), &out)
		o.Live = false
		u := New(o)
		u.ProgressStart("s", 10, 0)
		u.Print("msg")
		if want := spaced("2026-10-18 12:00:00 s: 0_% · 0 из 10_шт\nmsg\n"); out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
		if s := out.String(); strings.Contains(s, ansiESC) || strings.Contains(s, "\r") {
			t.Errorf("output %q has ESC or CR without Live", s)
		}
	})
	t.Run("during a question", func(t *testing.T) {
		t.Parallel()
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		out := &syncBuf{}
		o, _ := options("ru", pr, out)
		u := New(o)
		res := confirmAsync(t.Context(), u, "Q?")
		prompt := "Q? [д/Н] "
		waitOutput(t, out, prompt, res)
		u.ProgressStart("s", 10, 0)
		u.ProgressAdd(1, 0)
		u.Print("msg")
		go func() { _, _ = pw.Write([]byte("y\n")) }()
		if a := receive(t, res); !a.ok || a.err != nil {
			t.Errorf("Confirm() = %v, %v, want true, nil", a.ok, a.err)
		}
		if want := prompt + "\nmsg\n" + prompt; out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
	})
	t.Run("progress during a question", func(t *testing.T) {
		t.Parallel()
		pr, pw := io.Pipe()
		t.Cleanup(func() { _ = pw.Close() })
		out := &syncBuf{}
		o, _ := options("ru", pr, out)
		u := New(o)
		u.ProgressStart("s", 10, 0)
		res := confirmAsync(t.Context(), u, "Q?")
		prompt := "Q? [д/Н] "
		waitOutput(t, out, prompt, res)
		line := spaced("s: 0_% · 0 из 10_шт")
		if want := erase + line + erase + prompt; out.String() != want {
			t.Errorf("output %q while asking, want %q", out.String(), want)
		}
		u.ProgressDone()
		go func() { _, _ = pw.Write([]byte("n\n")) }()
		if a := receive(t, res); a.ok || a.err != nil {
			t.Errorf("Confirm() = %v, %v, want false, nil", a.ok, a.err)
		}
		if want := erase + line + erase + prompt + spaced("\ns: 0_шт, 0_с\n") + prompt; out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
	})
	t.Run("after a question", func(t *testing.T) {
		t.Parallel()
		var out bytes.Buffer
		o, _ := options("ru", strings.NewReader("y\n"), &out)
		u := New(o)
		if ok, err := u.Confirm(t.Context(), "Q?"); !ok || err != nil {
			t.Errorf("Confirm() = %v, %v, want true, nil", ok, err)
		}
		u.Print("msg")
		if want := "Q? [д/Н] msg\n"; out.String() != want {
			t.Errorf("output %q, want %q", out.String(), want)
		}
	})
}

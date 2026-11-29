// Package ui shows questions and the progress of a run on the standard error.
package ui

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/Windemiatrix/photosync/internal/clock"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

// Options is what New needs; cmd fills it from the real streams.
type Options struct {
	In    io.Reader // the answers
	Out   io.Writer // the standard error
	Ask   bool      // stdin and Out are terminals
	Live  bool      // Out is a terminal and TERM is not dumb
	Width int       // columns of Out; 0 and less is 80
	Cat   i18n.Catalog
	Clock clock.Clock
}

// UI is app.UI on the standard error. Its methods may be called from several
// goroutines at once.
type UI struct {
	o Options

	// A question waits for its answer holding question, not mu, so that Print
	// and the progress go on meanwhile.
	question sync.Mutex
	reading  sync.Once
	lines    chan string
	inErr    error

	mu     sync.Mutex
	prompt string
	p      progress
}

// New returns the UI of o; o.Clock must not be the zero Clock.
func New(o Options) *UI {
	return &UI{o: o, lines: make(chan string)}
}

// Confirm reports whether the line typed after prompt and the hint of the
// answers is y, yes, д or да, in any case. Any other line, the end of input,
// an error of In and a done ctx are no; the error of In, other than io.EOF,
// and ctx.Err() are returned with it. Without Ask it fails at once with
// domain.ErrNoTTY. prompt is shown as is: values from a file, Photos or the
// cloud pass i18n.Escape first.
func (u *UI) Confirm(ctx context.Context, prompt string) (bool, error) {
	line, err := u.ask(ctx, prompt+" "+u.o.Cat.T("ui.confirm.hint")+" ")
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "д", "да":
		return true, nil
	}
	return false, nil
}

// Input returns the line typed after prompt without its line break. A last
// line without one comes with nil and the next call gets io.EOF. An error of
// In comes with "", and a line it cuts short is dropped. A done ctx gives
// ctx.Err(); without Ask it fails at once with domain.ErrNoTTY. prompt
// is shown as is: values from a file, Photos or the cloud pass i18n.Escape
// first.
func (u *UI) Input(ctx context.Context, prompt string) (string, error) {
	line, err := u.ask(ctx, prompt+" ")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (u *UI) ask(ctx context.Context, prompt string) (string, error) {
	if !u.o.Ask {
		return "", domain.ErrNoTTY
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	u.question.Lock()
	defer u.question.Unlock()
	// ctx may end while another question holds the lock.
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// A blocking Read cannot be interrupted, so one goroutine reads for all
	// questions and a done ctx stops only the waiting.
	u.reading.Do(func() { go u.read() })

	u.mu.Lock()
	if u.o.Live && u.p.active {
		u.write(clearLine)
	}
	u.prompt = prompt
	u.write(prompt)
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.prompt = ""
		u.mu.Unlock()
	}()

	select {
	case line, ok := <-u.lines:
		if !ok {
			return "", u.inErr
		}
		return line, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (u *UI) read() {
	r := bufio.NewReader(u.o.In)
	for {
		line, err := r.ReadString('\n')
		// A line cut short by a failing In is not an answer: a part of it
		// could read as yes.
		if line != "" && (err == nil || errors.Is(err, io.EOF)) {
			u.lines <- line
		}
		if err != nil {
			u.inErr = err
			close(u.lines)
			return
		}
	}
}

// Print shows msg as is: values from a file, Photos or the cloud pass
// i18n.Escape first.
func (u *UI) Print(msg string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.prompt != "":
		u.write("\n" + msg + "\n" + u.prompt)
	case u.o.Live && u.p.active:
		u.write(clearLine + msg + "\n")
		u.draw(u.o.Clock.Now())
	default:
		u.write(msg + "\n")
	}
}

// Out is the standard error: a failure to write there has nowhere to go.
func (u *UI) write(s string) {
	_, _ = io.WriteString(u.o.Out, s)
}

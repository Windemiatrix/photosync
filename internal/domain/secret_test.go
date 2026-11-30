package domain_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/Windemiatrix/photosync/internal/domain"
)

const maskCanary = "canary-value"

type secretHolder struct{ Value domain.Secret }

// A secret must not reach a log, a report or the text of an error in any form
// of printing.
func TestBoundarySecret(t *testing.T) {
	t.Parallel()
	s := domain.Secret(maskCanary)
	// The verbs are data: with a constant format vet, not this test, would
	// reject %d on a Secret without Format.
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
		checkMasked(t, verb, fmt.Sprintf(verb, s), "***")
	}
	checkMasked(t, "Sprint", fmt.Sprint(s), "***")
	checkMasked(t, "pointer", fmt.Sprint(&s), "***")
	checkMasked(t, "slice", fmt.Sprint([]domain.Secret{s}), "[***]")
	checkMasked(t, "field %v", fmt.Sprintf("%v", secretHolder{s}), "{***}")
	checkMasked(t, "field %+v", fmt.Sprintf("%+v", secretHolder{s}), "{Value:***}")
	checkMasked(t, "field %#v", fmt.Sprintf("%#v", secretHolder{s}), "domain_test.secretHolder{Value:***}")
	checkMasked(t, "JSON", secretJSON(t, s), `"***"`)
	checkMasked(t, "JSON pointer", secretJSON(t, &s), `"***"`)
	checkMasked(t, "JSON field", secretJSON(t, secretHolder{s}), `{"Value":"***"}`)
}

func TestBoundarySecretSlog(t *testing.T) {
	t.Parallel()
	s := domain.Secret(maskCanary)
	forms := map[string]func(*slog.Logger){
		"Any value":   func(l *slog.Logger) { l.Debug("m", slog.Any("k", s)) },
		"Any pointer": func(l *slog.Logger) { l.Debug("m", slog.Any("k", &s)) },
		"key value":   func(l *slog.Logger) { l.Debug("m", "k", s) },
		"With":        func(l *slog.Logger) { l.With("k", s).Debug("m") },
		"field":       func(l *slog.Logger) { l.Debug("m", "k", secretHolder{s}) },
		"Group":       func(l *slog.Logger) { l.Debug("m", slog.Group("g", "k", s)) },
	}
	handlers := map[string]func(io.Writer, *slog.HandlerOptions) slog.Handler{
		"text": func(w io.Writer, o *slog.HandlerOptions) slog.Handler { return slog.NewTextHandler(w, o) },
		"json": func(w io.Writer, o *slog.HandlerOptions) slog.Handler { return slog.NewJSONHandler(w, o) },
	}
	for hName, newHandler := range handlers {
		for fName, log := range forms {
			t.Run(hName+"/"+fName, func(t *testing.T) {
				t.Parallel()
				var buf bytes.Buffer
				log(slog.New(newHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
				out := buf.String()
				if strings.Contains(out, maskCanary) {
					t.Errorf("output %q contains the secret", out)
				}
				if !strings.Contains(out, "***") {
					t.Errorf("output %q has no mask", out)
				}
			})
		}
	}
}

func checkMasked(t *testing.T, form, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", form, got, want)
	}
}

func secretJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Errorf("JSON of %T: %v", v, err)
	}
	return string(b)
}

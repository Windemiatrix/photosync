package main

import (
	"errors"
	"io"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// usageError holds values that came from argv or the environment, so args
// and detail are passed through i18n.Escape before they get here.
type usageError struct {
	key    string
	args   []any
	detail string
}

func (e usageError) Error() string { return e.key }

func printError(w io.Writer, c i18n.Catalog, color bool, err error) {
	var ue usageError
	if !errors.As(err, &ue) {
		ue = usageError{key: "err.unexpected", detail: i18n.Escape(err.Error())}
	}
	label := c.T("ui.msg.error")
	if color {
		label = "\x1b[31m" + label + "\x1b[0m"
	}
	textArgs := ue.args
	if ue.key == "err.cli.flag" {
		// Only its fix names the command: Sprintf would append the argument
		// to the text, which has no verb for it.
		textArgs = nil
	}
	out := c.T("ui.msg.line", label, c.T(ue.key, textArgs...)) + "\n  " +
		c.T("ui.msg.line", c.T("ui.msg.fix"), c.T(ue.key+".fix", ue.args...)) + "\n"
	if ue.detail != "" {
		out += "  " + c.T("ui.msg.line", c.T("ui.msg.details"), ue.detail) + "\n"
	}
	_, _ = io.WriteString(w, out) // nothing more to do if stderr is broken
}

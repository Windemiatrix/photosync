package main

import (
	"errors"
	"io"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// usageError holds values from argv and the environment, escaped by the code
// that makes it; the fix shows fixArgs after args.
type usageError struct {
	key           string
	args, fixArgs []any
	detail        string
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
	out := c.T("ui.msg.line", label, c.T(ue.key, ue.args...)) + "\n  " +
		c.T("ui.msg.line", c.T("ui.msg.fix"), c.T(ue.key+".fix", append(ue.args, ue.fixArgs...)...)) + "\n"
	if ue.detail != "" {
		out += "  " + c.T("ui.msg.line", c.T("ui.msg.details"), ue.detail) + "\n"
	}
	_, _ = io.WriteString(w, out) // nothing more to do if stderr is broken
}

package main

import (
	"io"

	"github.com/spf13/pflag"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// langValue names its values in the help in place of the type "string".
type langValue string

func (v *langValue) String() string { return string(*v) }

func (v *langValue) Set(s string) error {
	*v = langValue(s)
	return nil
}

func (*langValue) Type() string { return "ru|en" }

// defineFlags serves cobra and the preview alike, so that both read argv the
// same way.
func defineFlags(persistent, local *pflag.FlagSet, c i18n.Catalog) {
	persistent.BoolP("help", "h", false, c.T("flag.help"))
	persistent.Var(new(langValue), "lang", c.T("flag.lang"))
	persistent.Bool("no-color", false, c.T("flag.no_color"))
	local.Bool("version", false, c.T("flag.version"))
}

// previewFlags reads argv before cobra does: the language and the color of
// the messages of cobra are needed before it runs.
func previewFlags(args []string) *pflag.FlagSet {
	flags := pflag.NewFlagSet("photosync", pflag.ContinueOnError)
	flags.ParseErrorsAllowlist.UnknownFlags = true
	flags.SetOutput(io.Discard)
	defineFlags(flags, flags, i18n.Catalog{})
	_ = flags.Parse(args) // cobra reports the same error with its command
	return flags
}

func language(flags *pflag.FlagSet, getenv func(string) string) (string, error) {
	lang, source := getenv("PHOTOSYNC_LANG"), "PHOTOSYNC_LANG"
	if f := flags.Lookup("lang"); f.Changed {
		lang, source = f.Value.String(), "--lang"
	} else if lang == "" {
		return "ru", nil
	}
	if lang != "ru" && lang != "en" {
		return "", usageError{key: "err.cli.lang_invalid", args: []any{i18n.Escape(lang), source}}
	}
	return lang, nil
}

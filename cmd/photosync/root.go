package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

func newRoot(c i18n.Catalog, e env, format cliout.Format, color bool, path, source string) *cobra.Command {
	versionCmd := command(c, "version", "version")
	versionCmd.Args = noArgs
	versionCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return cliout.Write(cmd.OutOrStdout(), format, newVersion(e.version, e.commit, e.info))
	}

	root := command(c, "root", "photosync")
	root.SilenceErrors, root.SilenceUsage = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	root.Args = noArgs
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if v, _ := cmd.Flags().GetBool("version"); v {
			return versionCmd.RunE(cmd, args)
		}
		return cmd.Help()
	}
	defineFlags(root.PersistentFlags(), root.Flags(), c)
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return usageError{key: "err.cli.flag", fixArgs: []any{cmd.CommandPath()}, detail: i18n.Escape(err.Error())}
	})
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		_, _ = io.WriteString(cmd.OutOrStdout(), helpText(c, cmd))
	})

	// cobra's own help command answers an unknown command in English, code 0.
	helpCmd := command(c, "help", "help")
	helpCmd.RunE = func(_ *cobra.Command, args []string) error {
		target, rest, _ := root.Find(args)
		if err := noArgs(target, rest); err != nil {
			return err
		}
		return target.Help()
	}
	root.SetHelpCommand(helpCmd)
	root.AddCommand(versionCmd, newConfig(c, format, color, path, source), newRemote(c, e, format, color))

	// With nil args cobra reads os.Args.
	root.SetArgs(append([]string{}, e.args...))
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	return root
}

func newConfig(c i18n.Catalog, format cliout.Format, color bool, path, source string) *cobra.Command {
	validate := command(c, "config.validate", "validate")
	validate.Args = noArgs
	validate.RunE = func(cmd *cobra.Command, _ []string) error {
		r, err := check(c, path, source)
		r.print(cmd.ErrOrStderr(), color)
		if err != nil {
			return err
		}
		err = cliout.Write(cmd.OutOrStdout(), format, r)
		if err == nil && len(r.Errors) > 0 {
			err = errShown
		}
		return err
	}

	group := command(c, "config", "config")
	group.Args = noArgs
	// Without RunE cobra answers any arguments with the help and code 0.
	group.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	group.AddCommand(validate)
	return group
}

func command(c i18n.Catalog, id, use string) *cobra.Command {
	key := "help." + id
	return &cobra.Command{
		Use:         use,
		Short:       c.T(key + ".short"),
		Long:        c.T(key + ".long"),
		Annotations: map[string]string{"usage": c.T(key + ".usage")},
		// cobra applies its default of 2 only on the way to its own English error.
		SuggestionsMinimumDistance: 2,
	}
}

// sub is the path of cmd after the root and a space, "" for the root itself:
// hints name a command as "photosync <sub>".
func sub(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath()+" ", cmd.Root().Name()+" ")
}

// noArgs replaces cobra's argument checks: their errors are English, untyped.
func noArgs(cmd *cobra.Command, args []string) error {
	switch {
	case len(args) == 0:
		return nil
	case !cmd.HasSubCommands():
		return usageError{key: "err.cli.extra_args", args: []any{strings.TrimSpace(sub(cmd)), i18n.Escape(args[0])}}
	}
	if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
		return usageError{key: "err.cli.unknown_command_typo", args: []any{i18n.Escape(args[0]), sub(cmd) + s[0]}}
	}
	return usageError{key: "err.cli.unknown_command", args: []any{i18n.Escape(args[0]), cmd.CommandPath()}}
}

// helpText replaces the templates of cobra, whose headings are English.
func helpText(c i18n.Catalog, cmd *cobra.Command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s\n  %s\n", cmd.Long, c.T("help.usage"), cmd.Annotations["usage"])
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(&b, "\n%s\n", c.T("help.commands"))
		for _, sub := range cmd.Commands() {
			if !sub.Hidden {
				fmt.Fprintf(&b, "  %-11s %s\n", sub.Name(), sub.Short)
			}
		}
	}
	if cmd.HasAvailableLocalFlags() {
		fmt.Fprintf(&b, "\n%s\n%s", c.T("help.flags"), cmd.LocalFlags().FlagUsages())
	}
	if cmd.HasAvailableInheritedFlags() {
		fmt.Fprintf(&b, "\n%s\n%s", c.T("help.global_flags"), cmd.InheritedFlags().FlagUsages())
	}
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(&b, "\n%s\n", c.T("help.more", sub(cmd)))
	}
	return b.String()
}

// choice names its values in the help in place of the type "string"; with no
// names the help shows no placeholder.
type choice struct{ value, names string }

func (v *choice) String() string     { return v.value }
func (v *choice) Set(s string) error { v.value = s; return nil }
func (v *choice) Type() string       { return v.names }

// defineFlags serves cobra and the preview alike: both read argv the same way.
func defineFlags(persistent, local *pflag.FlagSet, c i18n.Catalog) {
	persistent.BoolP("help", "h", false, c.T("flag.help"))
	persistent.Var(new(choice), "config", c.T("flag.config"))
	persistent.Var(&choice{names: "ru|en"}, "lang", c.T("flag.lang"))
	persistent.Bool("no-color", false, c.T("flag.no_color"))
	persistent.Var(new(choice), "output", c.T("flag.output"))
	local.Bool("version", false, c.T("flag.version"))
}

// previewFlags reads argv first: cobra's messages need the language and color.
func previewFlags(args []string) *pflag.FlagSet {
	flags := pflag.NewFlagSet("photosync", pflag.ContinueOnError)
	flags.ParseErrorsAllowlist.UnknownFlags = true
	flags.SetOutput(io.Discard)
	defineFlags(flags, flags, i18n.Catalog{})
	_ = flags.Parse(args) // cobra reports the same error with its command
	return flags
}

// outputFormat checks --output before cobra, as language checks --lang: a
// wrong value fails any command, help included.
func outputFormat(flags *pflag.FlagSet) (cliout.Format, error) {
	f := flags.Lookup("output")
	if !f.Changed {
		return cliout.FormatText, nil
	}
	format, err := cliout.ParseFormat(f.Value.String())
	if err != nil {
		return "", usageError{key: "err.cli.output_format", args: []any{i18n.Escape(f.Value.String()), "--output"}}
	}
	return format, nil
}

// configPath returns the file and what named it: source is "--config",
// "PHOTOSYNC_CONFIG" or "" for the default place. path is "" when neither
// --config nor PHOTOSYNC_CONFIG names the file and home is not absolute: a
// relative home would read a file of the current directory.
func configPath(flags *pflag.FlagSet, getenv func(string) string, home string) (path, source string) {
	flag, variable := flags.Lookup("config").Value.String(), getenv("PHOTOSYNC_CONFIG")
	if flag == "" && variable == "" && !filepath.IsAbs(home) {
		return "", ""
	}
	switch {
	case flag != "":
		source = "--config"
	case variable != "":
		source = "PHOTOSYNC_CONFIG"
	}
	return config.Path(flag, variable, home), source
}

func language(flags *pflag.FlagSet, getenv func(string) string, path string) (string, error) {
	lang, source := getenv("PHOTOSYNC_LANG"), "PHOTOSYNC_LANG"
	if f := flags.Lookup("lang"); f.Changed {
		lang, source = f.Value.String(), "--lang"
	} else if lang == "" {
		// The file is read for the language only: its faults must not fail any command.
		if cfg, _ := config.Load(path); cfg.Lang == "en" {
			return "en", nil
		}
		return "ru", nil
	}
	if lang != "ru" && lang != "en" {
		return "", usageError{key: "err.cli.lang_invalid", args: []any{i18n.Escape(lang), source}}
	}
	return lang, nil
}

package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

func newRoot(c i18n.Catalog, e env) *cobra.Command {
	ver, rev := resolve(e.version, e.commit, e.info)
	printVersion := func(cmd *cobra.Command, _ []string) error {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), versionLine(ver, rev, e.info))
		return err
	}

	root := command(c, "root", "photosync")
	root.SilenceErrors, root.SilenceUsage = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	// cobra sets its default of 2 only on the way to its own English error;
	// SuggestionsFor alone takes 0, and the typo in TestUsageErrors is 2 away
	// from "version".
	root.SuggestionsMinimumDistance = 2
	// cobra reports an unknown command in English and without a type.
	root.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return unknownCommand(cmd, args[0])
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if v, _ := cmd.Flags().GetBool("version"); v {
			return printVersion(cmd, args)
		}
		return cmd.Help()
	}
	defineFlags(root.PersistentFlags(), root.Flags(), c)
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return usageError{key: "err.cli.flag", args: []any{cmd.CommandPath()}, detail: i18n.Escape(err.Error())}
	})
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		_, _ = io.WriteString(cmd.OutOrStdout(), helpText(c, cmd))
	})

	versionCmd := command(c, "version", "version")
	versionCmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return usageError{key: "err.cli.extra_args", args: []any{cmd.Name(), i18n.Escape(args[0])}}
		}
		return nil
	}
	versionCmd.RunE = printVersion

	// The help command of cobra answers an unknown command with English text
	// and code 0.
	helpCmd := command(c, "help", "help")
	helpCmd.RunE = func(_ *cobra.Command, args []string) error {
		target, rest, _ := root.Find(args)
		switch {
		case len(rest) == 0:
			return target.Help()
		case target == root:
			return unknownCommand(root, rest[0])
		}
		return usageError{key: "err.cli.extra_args", args: []any{target.Name(), i18n.Escape(rest[0])}}
	}
	root.SetHelpCommand(helpCmd)
	root.AddCommand(versionCmd)

	// With nil args cobra reads os.Args.
	root.SetArgs(append([]string{}, e.args...))
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	return root
}

func command(c i18n.Catalog, id, use string) *cobra.Command {
	key := "help." + id
	return &cobra.Command{
		Use:         use,
		Short:       c.T(key + ".short"),
		Long:        c.T(key + ".long"),
		Annotations: map[string]string{"usage": c.T(key + ".usage")},
	}
}

func unknownCommand(root *cobra.Command, name string) error {
	if s := root.SuggestionsFor(name); len(s) > 0 {
		return usageError{key: "err.cli.unknown_command_typo", args: []any{i18n.Escape(name), s[0]}}
	}
	return usageError{key: "err.cli.unknown_command", args: []any{i18n.Escape(name)}}
}

// helpText replaces the templates of cobra, whose headings are English.
func helpText(c i18n.Catalog, cmd *cobra.Command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s\n  %s\n", cmd.Long, c.T("help.usage"), cmd.Annotations["usage"])
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintf(&b, "\n%s\n", c.T("help.commands"))
		for _, sub := range cmd.Commands() {
			// cobra does not count its help command as available.
			if sub.IsAvailableCommand() || sub.Name() == "help" {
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
		fmt.Fprintf(&b, "\n%s\n", c.T("help.more"))
	}
	return b.String()
}

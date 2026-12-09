package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

func newRemote(c i18n.Catalog, e env, format cliout.Format, color bool) *cobra.Command {
	logout := command(c, "remote.logout", "logout")
	logout.Args = remoteName(c)
	logout.RunE = func(cmd *cobra.Command, args []string) error {
		dir := tokenDir(e.home)
		if dir == "" {
			return usageError{key: "err.auth.home_unknown"}
		}
		name := args[0]
		r := logoutResult{c: c, Remote: name}
		err := newAuth(e, dir).Revoke(cmd.Context(), name)
		notRevoked := errors.Is(err, yandexrest.ErrNotRevoked)
		switch {
		case err == nil:
			r.Removed, r.Revoked = true, true
		case errors.Is(err, domain.ErrNotFound):
		case notRevoked:
			r.Removed = true
			printMessage(cmd.ErrOrStderr(), c, paint(color, "33", c.T("ui.msg.warning")),
				c.T("err.auth.not_revoked", name), c.T("err.auth.not_revoked.fix", name), "", revokeCause(c, err))
		default:
			return authError(err, name)
		}
		if err := cliout.Write(cmd.OutOrStdout(), format, r); err != nil {
			return err
		}
		if notRevoked {
			return errShown
		}
		return nil
	}

	group := command(c, "remote", "remote")
	group.Args = noArgs
	group.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	group.AddCommand(logout)
	return group
}

// The name is not looked up in the configuration: logout must work for a
// cloud that was removed from the file.
func remoteName(c i18n.Catalog) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		path := strings.TrimSpace(sub(cmd))
		switch {
		case len(args) == 0:
			return usageError{key: "err.cli.remote_missing", args: []any{path}}
		case len(args) > 1:
			return usageError{key: "err.cli.extra_args", args: []any{path, i18n.Escape(args[1])}}
		case !config.IsRemoteName(args[0]):
			return usageError{key: "err.cli.remote_name_invalid", detail: c.T("ui.config.value", i18n.Escape(args[0]))}
		}
		return nil
	}
}

// tokenDir is "" when home is not absolute: a relative one would be the
// current directory.
func tokenDir(home string) string {
	if !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".config", "photosync", "tokens")
}

func newAuth(e env, dir string) *yandexrest.Auth {
	return yandexrest.NewAuth(e.yandex, e.clock, e.clientID, domain.Secret(e.clientSecret), dir)
}

// Only an unsafe path has advice for the user; any other error becomes
// err.unexpected with its cause in the details.
func authError(err error, remote string) error {
	var unsafe *fs.PathError
	if errors.Is(err, domain.ErrUnsafePermissions) && errors.As(err, &unsafe) {
		return usageError{key: "err.auth.token_file_permissions", args: []any{remote}, detail: i18n.Escape(unsafe.Path)}
	}
	return err
}

// The warning already says that the access is not revoked, so the detail is
// only the cause that Revoke wraps after ErrNotRevoked.
func revokeCause(c i18n.Catalog, err error) string {
	if errors.Is(err, yandexrest.ErrNoClient) {
		return c.T("err.auth.no_client")
	}
	var wrapped interface{ Unwrap() []error }
	if errors.As(err, &wrapped) {
		causes := wrapped.Unwrap()
		err = causes[len(causes)-1]
	}
	return i18n.Escape(err.Error())
}

// json and yaml print every exported field, so a new field is a new key of the
// output.
type logoutResult struct {
	c       i18n.Catalog
	Remote  string `json:"remote" yaml:"remote"`
	Removed bool   `json:"removed" yaml:"removed"`
	Revoked bool   `json:"revoked" yaml:"revoked"`
}

func (r logoutResult) Document() cliout.Document {
	key := "ui.auth.logout_done"
	switch {
	case !r.Removed:
		key = "ui.auth.no_file"
	case !r.Revoked:
		key = "ui.auth.logout_not_revoked"
	}
	return cliout.Document{Title: r.c.T(key, r.Remote)}
}

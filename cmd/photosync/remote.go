package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/config"
	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/i18n"
)

func newRemote(c i18n.Catalog, e env, format cliout.Format, color bool) *cobra.Command {
	auth := command(c, "remote.auth", "auth")
	auth.Args = remoteName(c)
	auth.RunE = func(cmd *cobra.Command, args []string) error {
		a, err := tokenAuth(e)
		if err != nil {
			return err
		}
		name := args[0]
		_, err = a.Status(name)
		switch {
		case err == nil:
			return usageError{key: "err.auth.already", args: []any{name}}
		case !errors.Is(err, domain.ErrAuthRequired):
			return authError(err, name)
		}
		show := func(url, code string, expires time.Time) {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s\n  %s\n  %s\n  %s\n  %s\n",
				c.T("ui.auth.title", name), c.T("ui.auth.open", url), c.T("ui.auth.code", i18n.Escape(code)),
				c.T("ui.auth.allow"), c.T("ui.auth.wait", expires.Local().Format("15:04"), c.Duration(expires.Sub(e.clock.Now()))))
		}
		if err = a.Login(cmd.Context(), name, show); err != nil {
			return authError(err, name)
		}
		// Only another process that removes the file in between fails this.
		expires, err := a.Status(name)
		if err != nil {
			return authError(err, name)
		}
		return cliout.Write(cmd.OutOrStdout(), format, authResult{c: c, until: expires, Remote: name, Expires: expires.UTC().Format(time.RFC3339)})
	}

	logout := command(c, "remote.logout", "logout")
	logout.Args = remoteName(c)
	logout.RunE = func(cmd *cobra.Command, args []string) error {
		a, err := tokenAuth(e)
		if err != nil {
			return err
		}
		name := args[0]
		r := logoutResult{c: c, Remote: name}
		err = a.Revoke(cmd.Context(), name)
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
	group.AddCommand(auth, logout)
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

func tokenAuth(e env) (*yandexrest.Auth, error) {
	dir := tokenDir(e.home)
	if dir == "" {
		return nil, usageError{key: "err.auth.home_unknown"}
	}
	return newAuth(e, dir), nil
}

func newAuth(e env, dir string) *yandexrest.Auth {
	return yandexrest.NewAuth(e.yandex, e.clock, e.clientID, domain.Secret(e.clientSecret), dir)
}

// Only the errors below have advice for the user; any other error becomes
// err.unexpected with its cause in the details.
func authError(err error, remote string) error {
	var unsafe *fs.PathError
	switch {
	case errors.Is(err, domain.ErrUnsafePermissions) && errors.As(err, &unsafe):
		return usageError{key: "err.auth.token_file_permissions", args: []any{remote}, detail: i18n.Escape(unsafe.Path)}
	case errors.Is(err, yandexrest.ErrNoClient):
		return usageError{key: "err.auth.no_client"}
	case errors.Is(err, yandexrest.ErrCodeExpired):
		return usageError{key: "err.auth.code_expired", args: []any{remote}}
	case errors.Is(err, yandexrest.ErrDenied):
		return usageError{key: "err.auth.denied", args: []any{remote}}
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
// output. until is the same moment as Expires: the text shows it as a local
// date, the keys as UTC.
type authResult struct {
	c       i18n.Catalog
	until   time.Time
	Remote  string `json:"remote" yaml:"remote"`
	Expires string `json:"expires" yaml:"expires"`
}

func (r authResult) Document() cliout.Document {
	return cliout.Document{Title: r.c.T("ui.auth.done", r.Remote, r.until.Local().Format(time.DateOnly))}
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

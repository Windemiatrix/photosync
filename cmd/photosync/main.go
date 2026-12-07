// Command photosync keeps a macOS Photos library and Yandex Disk in sync as
// plain year/date folders.
//
// Work in progress: only "photosync version" exists so far. The planned
// commands and their safety rules are described in README.md.
package main

import (
	"errors"
	"io"
	"os"
	"runtime"
	"runtime/debug"

	"golang.org/x/term"

	"github.com/Windemiatrix/photosync/internal/i18n"
)

// version and commit are set at link time:
//
//	go build -ldflags "-X main.version=v1.2.3 -X main.commit=<sha>"
var (
	version string
	commit  string
)

type env struct {
	args            []string
	getenv          func(string) string
	stdout, stderr  io.Writer
	stderrTTY       bool
	version, commit string
	info            *debug.BuildInfo
}

func main() {
	info, _ := debug.ReadBuildInfo()
	os.Exit(run(env{
		args:      os.Args[1:],
		getenv:    os.Getenv,
		stdout:    os.Stdout,
		stderr:    os.Stderr,
		stderrTTY: term.IsTerminal(int(os.Stderr.Fd())),
		version:   version,
		commit:    commit,
		info:      info,
	}))
}

func run(e env) int {
	flags := previewFlags(e.args)
	noColor, _ := flags.GetBool("no-color")
	color := e.stderrTTY && !noColor && e.getenv("NO_COLOR") == "" && e.getenv("TERM") != "dumb"
	lang, err := language(flags, e.getenv)
	if err != nil {
		// The language is unknown, so the user may read either of the two.
		printError(e.stderr, i18n.New("ru"), color, err)
		printError(e.stderr, i18n.New("en"), color, err)
		return exitCode(err)
	}
	c := i18n.New(lang)
	if err = newRoot(c, e).Execute(); err != nil {
		printError(e.stderr, c, color, err)
	}
	return exitCode(err)
}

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

// exitCode gives 1 for any error: codes 2 and 3 come with the commands that end
// so; 130 on Ctrl+C comes from Go itself while no signal handler is set.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	return 1
}

func versionLine(ver, rev string, info *debug.BuildInfo) string {
	var when, cgo string
	if t := setting(info, "vcs.time"); t != "" {
		when = t + ", "
	}
	if c := setting(info, "CGO_ENABLED"); c != "" {
		cgo = ", CGO_ENABLED=" + c
	}
	return "photosync " + ver + " (commit " + rev + ", " + when +
		runtime.Version() + ", " + runtime.GOOS + "/" + runtime.GOARCH + cgo + ")"
}

// setting reads one named key: the other settings, -ldflags above all, can
// carry what the build was given, such as the OAuth client secret.
func setting(info *debug.BuildInfo, key string) string {
	if info == nil {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

func resolve(version, commit string, info *debug.BuildInfo) (ver, rev string) {
	ver, rev = version, commit
	if ver == "" {
		ver = "devel"
		if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
			ver = info.Main.Version
		}
	}
	if rev == "" {
		rev = setting(info, "vcs.revision")
		switch {
		case rev == "":
			rev = "unknown"
		case setting(info, "vcs.modified") == "true":
			rev += "+dirty"
		}
	}
	return ver, rev
}

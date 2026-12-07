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

	"github.com/Windemiatrix/go-libs/cliout"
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
	home            string // os.UserHomeDir; "" when it fails
}

func main() {
	info, _ := debug.ReadBuildInfo()
	home, _ := os.UserHomeDir()
	os.Exit(run(env{
		home:      home,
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
	lang, err := language(flags, e.getenv, configPath(flags, e.getenv, e.home))
	if err != nil {
		// The language is unknown, so the user may read either of the two.
		printError(e.stderr, i18n.New("ru"), color, err)
		printError(e.stderr, i18n.New("en"), color, err)
		return exitCode(err)
	}
	c := i18n.New(lang)
	format, err := outputFormat(flags)
	if err == nil {
		err = newRoot(c, e, format).Execute()
	}
	if err != nil {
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

// versionInfo is the whitelist of what version shows: json and yaml print
// every field, so a new field here is a new value on screen.
type versionInfo struct {
	Version    string `json:"version" yaml:"version"`
	Commit     string `json:"commit" yaml:"commit"`
	CommitTime string `json:"commit_time,omitempty" yaml:"commit_time,omitempty"`
	Go         string `json:"go" yaml:"go"`
	OS         string `json:"os" yaml:"os"`
	Arch       string `json:"arch" yaml:"arch"`
	CGOEnabled string `json:"cgo_enabled,omitempty" yaml:"cgo_enabled,omitempty"`
}

func newVersion(version, commit string, info *debug.BuildInfo) versionInfo {
	ver, rev := resolve(version, commit, info)
	return versionInfo{
		Version:    ver,
		Commit:     rev,
		CommitTime: setting(info, "vcs.time"),
		Go:         runtime.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		CGOEnabled: setting(info, "CGO_ENABLED"),
	}
}

func (v versionInfo) Document() cliout.Document {
	var when, cgo string
	if v.CommitTime != "" {
		when = v.CommitTime + ", "
	}
	if v.CGOEnabled != "" {
		cgo = ", CGO_ENABLED=" + v.CGOEnabled
	}
	return cliout.Document{Title: "photosync " + v.Version + " (commit " + v.Commit + ", " + when +
		v.Go + ", " + v.OS + "/" + v.Arch + cgo + ")"}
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

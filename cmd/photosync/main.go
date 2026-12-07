// Command photosync keeps a macOS Photos library and Yandex Disk in sync as
// plain year/date folders.
//
// Work in progress: only "photosync version" and "photosync config validate"
// exist so far. The planned commands and their safety rules are described in
// README.md.
package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"

	"golang.org/x/term"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/config"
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
	path := configPath(flags, e.getenv, e.home)
	lang, err := language(flags, e.getenv, path)
	if err != nil {
		// The language is unknown, so the user may read either of the two.
		printError(e.stderr, i18n.New("ru"), color, err)
		printError(e.stderr, i18n.New("en"), color, err)
		return exitCode(err)
	}
	c := i18n.New(lang)
	format, err := outputFormat(flags)
	if err == nil {
		err = newRoot(c, e, format, color, path).Execute()
	}
	if err != nil && !errors.Is(err, errShown) {
		printError(e.stderr, c, color, err)
	}
	return exitCode(err)
}

// errShown ends a command whose faults are already printed: exit code 1, no
// message from run.
var errShown = errors.New("shown")

// usageError is an error with a key of the catalog: a usage error, err.cli.*,
// or a fault of the configuration file as a whole, err.config_file.*. It holds
// values from argv and the environment, escaped by the code that makes it; the
// fix shows fixArgs after args.
type usageError struct {
	key           string
	args, fixArgs []any
	detail        string
}

func (e usageError) Error() string { return e.key }

// printError builds the texts from the catalog and leaves the layout to
// printMessage.
func printError(w io.Writer, c i18n.Catalog, color bool, err error) {
	var ue usageError
	if !errors.As(err, &ue) {
		ue = usageError{key: "err.unexpected", detail: i18n.Escape(err.Error())}
	}
	printMessage(w, c, color, c.T(ue.key, ue.args...), c.T(ue.key+".fix", append(ue.args, ue.fixArgs...)...), ue.detail)
}

// printMessage lays out a message: what happened, then what to do and the
// details, each after its label; the texts come ready.
func printMessage(w io.Writer, c i18n.Catalog, color bool, text, fix, detail string) {
	label := c.T("ui.msg.error")
	if color {
		label = "\x1b[31m" + label + "\x1b[0m"
	}
	out := c.T("ui.msg.line", label, text) + "\n  " + c.T("ui.msg.line", c.T("ui.msg.fix"), fix) + "\n"
	if detail != "" {
		out += "  " + c.T("ui.msg.line", c.T("ui.msg.details"), detail) + "\n"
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

// report is the result of config validate: json and yaml print every
// exported field, so a new field is a new key of the output.
type report struct {
	c      i18n.Catalog
	File   string    `json:"file" yaml:"file"`
	Errors []finding `json:"errors" yaml:"errors"`
}

type finding struct {
	Code    string `json:"code" yaml:"code"` // the catalog key without "err.", such as "config.unknown_key"
	Params  params `json:"params" yaml:"params"`
	Message string `json:"message" yaml:"message"`
	Fix     string `json:"fix" yaml:"fix"`
}

type params struct {
	Key   string `json:"key" yaml:"key"`
	Value string `json:"value" yaml:"value"`
	Line  int    `json:"line" yaml:"line"`
}

func check(c i18n.Catalog, path string) (report, error) {
	if path == "" {
		return report{}, usageError{key: "err.config_file.home_unknown"}
	}
	cfg, err := config.Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return report{}, usageError{key: "err.config_file.missing", args: []any{i18n.Escape(path)}}
	}
	if err == nil {
		err = cfg.Validate()
	}
	// [] rather than null: a script reads errors without a check for null.
	r := report{c: c, File: path, Errors: []finding{}}
	if err != nil {
		r.Errors, err = findings(c, err)
	}
	return r, err
}

// findings takes the *config.Error of err, one or an errors.Join of them; any
// other error comes back as it is.
func findings(c i18n.Catalog, err error) ([]finding, error) {
	list := []error{err}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		list = joined.Unwrap()
	}
	out := make([]finding, 0, len(list))
	for _, e := range list {
		var ce *config.Error
		if !errors.As(e, &ce) {
			return nil, err
		}
		key := "err.config." + ce.Code
		var args []any
		if ce.Code == "too_large" {
			size, _ := strconv.ParseInt(ce.Value, 10, 64) // config writes the limit as a number
			args = []any{c.Size(size)}
		}
		out = append(out, finding{
			Code:    "config." + ce.Code,
			Params:  params{Key: ce.Key, Value: ce.Value, Line: ce.Line},
			Message: c.T(key, args...),
			Fix:     c.T(key + ".fix"),
		})
	}
	return out, nil
}

// print gives the texts to printMessage as they are: printError would pass
// the arguments of the message to the fix as well.
func (r report) print(w io.Writer, color bool) {
	for _, f := range r.Errors {
		place := i18n.Escape(filepath.Base(r.File))
		if f.Params.Line > 0 {
			place += ":" + strconv.Itoa(f.Params.Line)
		}
		if f.Params.Key != "" {
			place += ", " + i18n.Escape(f.Params.Key)
		}
		var detail string
		// The size limit is already in the message.
		if f.Params.Value != "" && f.Code != "config.too_large" {
			detail = r.c.T("ui.config.value", i18n.Escape(f.Params.Value))
		}
		printMessage(w, r.c, color, place+": "+f.Message, f.Fix, detail)
	}
}

// Document leaves the path as it is: cliout escapes it in text and table.
func (r report) Document() cliout.Document {
	if len(r.Errors) == 0 {
		return cliout.Document{Title: r.c.T("ui.config.ok", r.File)}
	}
	return cliout.Document{Title: r.c.T("ui.config.failed", r.File, r.c.Num(int64(len(r.Errors))))}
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

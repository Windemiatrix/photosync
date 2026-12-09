// Command photosync keeps a macOS Photos library and Yandex Disk in sync as
// plain year/date folders.
//
// Work in progress: only "photosync version", "photosync config validate",
// "photosync remote auth" and "photosync remote logout" exist so far. The
// planned commands and their safety rules are described in README.md.
package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/Windemiatrix/go-libs/cliout"
	"github.com/Windemiatrix/photosync/internal/adapters/yandexrest"
	"github.com/Windemiatrix/photosync/internal/clock"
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

// yandexClientID and yandexClientSecret are the OAuth app, set at link time by
// GoReleaser from its environment; empty in a go build or go install.
var yandexClientID, yandexClientSecret string

type env struct {
	args            []string
	getenv          func(string) string
	stdout, stderr  io.Writer
	stderrTTY       bool
	version, commit string
	info            *debug.BuildInfo
	home            string // os.UserHomeDir; "" when it fails
	clock           clock.Clock
	yandex          yandexrest.Endpoints
	// The secret is a string: it is only passed on to newAuth, and nothing
	// prints env.
	clientID, clientSecret string
}

func main() {
	info, _ := debug.ReadBuildInfo()
	home, _ := os.UserHomeDir()
	os.Exit(run(env{
		home:         home,
		args:         os.Args[1:],
		getenv:       os.Getenv,
		stdout:       os.Stdout,
		stderr:       os.Stderr,
		stderrTTY:    term.IsTerminal(int(os.Stderr.Fd())),
		version:      version,
		commit:       commit,
		info:         info,
		clock:        clock.Real(),
		yandex:       yandexrest.Yandex(),
		clientID:     yandexClientID,
		clientSecret: yandexClientSecret,
	}))
}

func run(e env) int {
	flags := previewFlags(e.args)
	noColor, _ := flags.GetBool("no-color")
	color := e.stderrTTY && !noColor && e.getenv("NO_COLOR") == "" && e.getenv("TERM") != "dumb"
	path, source := configPath(flags, e.getenv, e.home)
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
		err = newRoot(c, e, format, color, path, source).Execute()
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
// a fault of the configuration file as a whole, err.config_file.*, or a fault
// of the sign-in, err.auth.*. It holds values from argv and the environment,
// escaped by the code that makes it; the fix shows fixArgs after args.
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
	printMessage(w, c, paint(color, "31", c.T("ui.msg.error")), c.T(ue.key, ue.args...),
		c.T(ue.key+".fix", append(ue.args, ue.fixArgs...)...), "", ue.detail)
}

func paint(color bool, sgr, label string) string {
	if !color {
		return label
	}
	return "\x1b[" + sgr + "m" + label + "\x1b[0m"
}

// printMessage lays out a message: what happened, then what to do, the command
// on its own line and the details; the texts come ready, command "" for none.
func printMessage(w io.Writer, c i18n.Catalog, label, text, fix, command, detail string) {
	out := c.T("ui.msg.line", label, text) + "\n  " + c.T("ui.msg.line", c.T("ui.msg.fix"), fix) + "\n"
	if command != "" {
		out += "    " + command + "\n"
	}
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
// exported field, so a new field is a new key of the output. cfg is not
// exported to keep it out of the output: it names the remotes in the text.
type report struct {
	c        i18n.Catalog
	source   string
	cfg      config.Config
	File     string    `json:"file" yaml:"file"`
	Errors   []finding `json:"errors" yaml:"errors"`
	Warnings []finding `json:"warnings" yaml:"warnings"`
}

type finding struct {
	Code       string `json:"code" yaml:"code"` // the catalog key without "err.", such as "config.unknown_key"
	Params     params `json:"params" yaml:"params"`
	Message    string `json:"message" yaml:"message"`
	Fix        string `json:"fix" yaml:"fix"`
	FixCommand string `json:"fix_command,omitempty" yaml:"fix_command,omitempty"`
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)

// fixCommand is the command that removes the fault of a warning with code, the
// Code of a finding, about the file at p, an absolute path with symbolic links
// resolved; "" for other codes.
func fixCommand(code, p string) string {
	// Another owner gets no command: one run as root would change whatever that
	// owner puts at the path by the time the user pastes it.
	if code != "config.file_mode_wide" {
		return ""
	}
	q := i18n.Escape(p)
	if !shellSafe.MatchString(q) {
		// Within single quotes the shell reads nothing but the closing quote.
		q = "'" + strings.ReplaceAll(q, "'", `'\''`) + "'"
	}
	return "chmod 600 " + q
}

// realPath names the file that chmod changes, so that the user sees which one
// it is when the path is a link, and the command works from any folder; path
// itself when it cannot be resolved, and then Stat has failed too.
func realPath(path string) string {
	p, err := filepath.EvalSymlinks(path)
	if err == nil {
		p, err = filepath.Abs(p)
	}
	if err != nil {
		return path
	}
	return p
}

// named keeps path as the user gave it, so the caller escapes it for stderr; the
// default place has no source to name.
func named(c i18n.Catalog, path, source string) string {
	if source == "" {
		return path
	}
	return c.T("ui.config.source", path, source)
}

type params struct {
	Key   string `json:"key" yaml:"key"`
	Value string `json:"value" yaml:"value"`
	Line  int    `json:"line" yaml:"line"`
}

// check gives the warnings in the report also with an error of Load that is
// not an *config.Error: they come before it.
func check(c i18n.Catalog, path, source string) (report, error) {
	if path == "" {
		return report{}, usageError{key: "err.config_file.home_unknown"}
	}
	// [] rather than null: a script reads errors without a check for null.
	r := report{c: c, source: source, File: path, Errors: []finding{}, Warnings: []finding{}}
	// The same path, before Load: the file Load reads is the file checked.
	err := config.CheckFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return report{}, usageError{key: "err.config_file.missing", args: []any{named(c, i18n.Escape(path), source)}}
	}
	if err != nil {
		if r.Warnings, err = findings(c, err); err != nil {
			return report{}, unreadable(c, path, source, err)
		}
	}
	p := realPath(path)
	for i := range r.Warnings {
		r.Warnings[i].FixCommand = fixCommand(r.Warnings[i].Code, p)
	}
	r.cfg, err = config.Load(path)
	if err == nil {
		err = r.cfg.Validate()
	}
	if err != nil {
		if r.Errors, err = findings(c, err); err != nil {
			err = unreadable(c, path, source, err)
		}
	}
	return r, err
}

// unreadable turns an error of the operating system on the file into a fault
// of the file: the user fixes the path or the right to read it, not a key. Any
// other error comes back as it is.
func unreadable(c i18n.Catalog, path, source string, err error) error {
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		return err
	}
	return usageError{key: "err.config_file.unreadable", args: []any{named(c, i18n.Escape(path), source)}, detail: i18n.Escape(err.Error())}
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

// The text shows 20 blocks, about 60 lines: that much is read on the screen,
// and the user fixes the file by the first faults and runs the command again.
// json holds all. 100 is the limit of config.Parse and config.Validate: with
// that many there may be more.
const (
	shownErrors = 20
	maxErrors   = 100
)

// print gives the texts to printMessage as they are: printError would pass
// the arguments of the message to the fix as well.
func (r report) print(w io.Writer, color bool) {
	for _, f := range r.Warnings {
		printMessage(w, r.c, paint(color, "33", r.c.T("ui.msg.warning")), f.Message, f.Fix, f.FixCommand, r.detail(f))
	}
	for _, f := range r.Errors[:min(len(r.Errors), shownErrors)] {
		printMessage(w, r.c, paint(color, "31", r.c.T("ui.msg.error")), r.place(f.Params)+": "+f.Message, f.Fix, "", r.detail(f))
	}
	if rest := len(r.Errors) - shownErrors; rest > 0 {
		key := "ui.config.more"
		if len(r.Errors) == maxErrors {
			key += "_cap"
		}
		_, _ = io.WriteString(w, r.c.T(key, r.c.Num(int64(rest)))+"\n")
	}
}

func (r report) place(p params) string {
	place := i18n.Escape(filepath.Base(r.File))
	if p.Line > 0 {
		place += ":" + strconv.Itoa(p.Line)
	}
	switch {
	case p.Key != "":
		place += ", " + i18n.Escape(p.Key) + r.cloud(p)
	case p.Line == 0:
		place += ", " + r.c.T("ui.config.whole_file")
	}
	return place
}

// cloud names the remote of a fault of Validate; Parse leaves only Lang in cfg,
// so a fault of Parse has none. A wrong name is the faulty value itself, and
// the place would show it twice; an empty name says nothing.
func (r report) cloud(p params) string {
	s, ok := strings.CutPrefix(p.Key, "remotes[")
	num, _, _ := strings.Cut(s, "]")
	i, err := strconv.Atoi(num)
	// i < 0: a key of the file, such as "remotes[-1]", is a fault of Parse with no remotes.
	if !ok || err != nil || i < 0 || i >= len(r.cfg.Remotes) {
		return ""
	}
	name := r.cfg.Remotes[i].Name
	if name == "" || name == p.Value {
		return ""
	}
	return " " + r.c.T("ui.config.remote_name", i18n.Escape(name))
}

func (r report) detail(f finding) string {
	// The size limit is already in the message.
	if f.Params.Value == "" || f.Code == "config.too_large" {
		return ""
	}
	return r.c.T("ui.config.value", i18n.Escape(f.Params.Value))
}

// Document leaves the path as it is: cliout escapes it in text and table.
func (r report) Document() cliout.Document {
	file := named(r.c, r.File, r.source)
	n, w := r.c.Num(int64(len(r.Errors))), r.c.Num(int64(len(r.Warnings)))
	switch {
	case len(r.Errors) == 0 && len(r.Warnings) == 0:
		return cliout.Document{Title: r.c.T("ui.config.ok", file)}
	case len(r.Warnings) == 0:
		return cliout.Document{Title: r.c.T("ui.config.failed", file, n)}
	case len(r.Errors) == 0:
		return cliout.Document{Title: r.c.T("ui.config.ok_warnings", file, w)}
	}
	return cliout.Document{Title: r.c.T("ui.config.failed_warnings", file, n, w)}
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

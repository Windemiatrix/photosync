// Command photosync keeps a macOS Photos library and Yandex Disk in sync as
// plain year/date folders.
//
// Work in progress: only "photosync version" exists so far. The planned
// commands and their safety rules are described in README.md.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
)

// version and commit are set at link time:
//
//	go build -ldflags "-X main.version=v1.2.3 -X main.commit=<sha>"
var (
	version string
	commit  string
)

const usage = "usage: photosync version\n"

func main() {
	info, _ := debug.ReadBuildInfo()
	ver, rev := resolve(version, commit, info)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, ver, rev, info))
}

func run(args []string, stdout, stderr io.Writer, ver, rev string, info *debug.BuildInfo) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, usage) // nothing more to do if stderr is broken
		return 2
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			_, _ = io.WriteString(stderr, usage) // nothing more to do if stderr is broken
			return 2
		}
		if _, err := fmt.Fprintln(stdout, versionLine(ver, rev, info)); err != nil {
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "photosync: unknown command %q\n%s", args[0], usage) // nothing more to do if stderr is broken
		return 2
	}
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

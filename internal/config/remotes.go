package config

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Windemiatrix/go-libs/osxphotos/template"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// A name is a part of the path of its token file and a value of --remote;
// lowercase keeps two names off one file on a disk that ignores case.
var remoteName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// IsRemoteName reports whether name fits remotes[].name. The commands that take
// a remote name check it with this same expression.
func IsRemoteName(name string) bool { return remoteName.MatchString(name) }

// A type with keys of its own adds them to Remote and checks them here.
var remoteTypes = []string{"yandex"}

var modes = []domain.Mode{domain.ModeTwoWay, domain.ModeUploadOnly, domain.ModeDownloadOnly}

// A transfer holds a connection and a buffer; four times the default keeps a
// typo from opening thousands of them.
const maxParallel = 1024

// Megabits and gigabytes become bytes in an int; the limits keep that far
// from an overflow.
const (
	maxMbps = 100000
	maxGB   = 1000000
)

// RemoteSpecs returns the remotes in the order of the file. Targets holds the
// roots that a remote sets, without the leading "/"; Capabilities stay zero,
// since the adapter of the remote reports them. It is meaningful only for a
// Config that Validate accepts.
func (c Config) RemoteSpecs() []domain.RemoteSpec {
	specs := make([]domain.RemoteSpec, len(c.Remotes))
	for i, r := range c.Remotes {
		targets := map[domain.LibraryKind]string{}
		if p, ok := root(r.Targets.Shared); ok {
			targets[domain.LibraryShared] = p
		}
		if p, ok := root(r.Targets.Personal); ok {
			targets[domain.LibraryPersonal] = p
		}
		specs[i] = domain.RemoteSpec{Name: r.Name, Mode: r.Mode, Targets: targets}
	}
	return specs
}

// Template returns sync.path_template parsed; the error is that of
// template.Parse and wraps template.ErrSyntax.
func (c Config) Template() (*template.Template, error) {
	return template.Parse(c.Sync.PathTemplate)
}

func (c Config) validateRemotes() []error {
	var errs []error
	seen := map[string]bool{}
	for i, r := range c.Remotes {
		fail := func(key, code, value string) {
			if len(errs) < maxErrors {
				errs = append(errs, &Error{Key: fmt.Sprintf("remotes[%d].%s", i, key), Code: code, Value: value})
			}
		}
		switch {
		case !IsRemoteName(r.Name):
			fail("name", "remote_name_invalid", r.Name)
		case seen[r.Name]:
			fail("name", "remote_name_duplicate", r.Name)
		}
		seen[r.Name] = true
		if !slices.Contains(remoteTypes, r.Type) {
			fail("type", "remote_type_invalid", r.Type)
		}
		if !slices.Contains(modes, r.Mode) {
			fail("mode", "remote_mode_invalid", string(r.Mode))
		}
		if r.Targets == (Targets{}) {
			fail("targets", "targets_missing", "")
		}
		shared, sharedOK := root(r.Targets.Shared)
		personal, personalOK := root(r.Targets.Personal)
		if r.Targets.Shared != "" && !sharedOK {
			fail("targets.shared", "target_invalid", r.Targets.Shared)
		}
		if r.Targets.Personal != "" && !personalOK {
			fail("targets.personal", "target_invalid", r.Targets.Personal)
		}
		if sharedOK && personalOK && (strings.HasPrefix(shared+"/", personal+"/") || strings.HasPrefix(personal+"/", shared+"/")) {
			fail("targets.personal", "targets_nested", r.Targets.Personal)
		}
		if r.Limits.Parallel < 1 || r.Limits.Parallel > maxParallel {
			fail("limits.parallel", "parallel_invalid", strconv.Itoa(r.Limits.Parallel))
		}
		if r.Limits.MaxMbps < 0 || r.Limits.MaxMbps > maxMbps {
			fail("limits.max_mbps", "max_mbps_invalid", strconv.Itoa(r.Limits.MaxMbps))
		}
	}
	return errs
}

// The adapter refuses a path with an empty, "." or ".." element or a NUL; a
// control character in a cloud name garbles the terminal and the reports, and
// "/" alone would make the whole cloud a root.
func root(target string) (string, bool) {
	p := strings.TrimPrefix(target, "/")
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsFunc(part, unicode.IsControl) {
			return p, false
		}
	}
	return p, true
}

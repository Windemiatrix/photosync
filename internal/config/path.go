package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Path returns the configuration file: flag, the value of --config, if set;
// else env, the value of PHOTOSYNC_CONFIG; else config.yaml in
// .config/photosync under home. A "~" in flag or env stays as it is: the shell
// expands it. home must be absolute.
func Path(flag, env, home string) string {
	return cmp.Or(flag, env, filepath.Join(home, ".config", "photosync", "config.yaml"))
}

// ExpandHome returns c with a leading "~/" of library and state_dir replaced
// by home and the result cleaned as by filepath.Join; other values, "~" alone and "~user/" stay as they are. home must be
// absolute.
func (c Config) ExpandHome(home string) Config {
	c.Library = expand(c.Library, home)
	c.StateDir = expand(c.StateDir, home)
	return c
}

func expand(p, home string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return p
}

// CheckFile returns nil, or an errors.Join of *Error with Key "" and Line 0
// for each way that another user of the Mac could change the file at path,
// which follows symbolic links: Code "file_owner_foreign" when the file
// belongs to another user, with Value ""; then "file_mode_wide" when its group
// or other users may write to it, with Value the permissions as four octal
// digits, such as "0664". Both are warnings: Load still reads the file. An
// error to stat the file is not an *Error but wraps that of package os, such
// as fs.ErrNotExist.
func CheckFile(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return checkFile(fi, os.Getuid())
}

func checkFile(fi fs.FileInfo, uid int) error {
	var errs []error
	if int(fi.Sys().(*syscall.Stat_t).Uid) != uid {
		errs = append(errs, &Error{Code: "file_owner_foreign"})
	}
	if perm := fi.Mode().Perm(); perm&0o022 != 0 {
		errs = append(errs, &Error{Code: "file_mode_wide", Value: fmt.Sprintf("%04o", perm)})
	}
	return errors.Join(errs...)
}

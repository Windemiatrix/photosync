package yandexrest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
)

// Two tokens and a few names take well under a kilobyte; the limit keeps a
// wrong file, such as a large one put in its place, from filling the memory.
const maxTokenFile = 64 << 10

// errBadFile wraps no cause: the errors of encoding/json and time quote the
// file, and the file holds the tokens.
var errBadFile = errors.New("yandexrest: the token file is damaged")

// The fields are strings rather than domain.Secret, whose MarshalJSON writes
// "***": the file would keep the stars instead of the tokens.
type tokens struct {
	Origin   string    `json:"origin"`
	Access   string    `json:"access_token"`
	Refresh  string    `json:"refresh_token,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	DeviceID string    `json:"device_id,omitempty"`
}

// The name comes from the command line; a path in it would reach a file
// outside dir.
func tokenPath(dir, remote string) (string, error) {
	if remote == "" || strings.HasPrefix(remote, ".") || strings.ContainsAny(remote, `/\`) || strings.IndexByte(remote, 0) >= 0 {
		return "", fmt.Errorf("yandexrest: the remote name %q is not a file name", remote)
	}
	return filepath.Join(dir, remote+".json"), nil
}

func readTokens(path string) (tokens, error) {
	dir := filepath.Dir(path)
	fi, err := os.Lstat(dir)
	if err != nil {
		return tokens{}, fmt.Errorf("yandexrest: %w", err)
	}
	if !private(fi, os.Getuid(), true) {
		return tokens{}, unsafePath(dir)
	}
	// O_NOFOLLOW refuses a link and O_NONBLOCK keeps a FIFO from blocking the
	// open; the checks below see the file that is open, which nobody can swap.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: tokenPath builds the path from a checked name
	switch {
	case errors.Is(err, syscall.ELOOP), errors.Is(err, fs.ErrPermission):
		return tokens{}, unsafePath(path)
	case err != nil:
		return tokens{}, fmt.Errorf("yandexrest: %w", err)
	}
	defer func() { _ = f.Close() }()
	fi, err = f.Stat()
	if err != nil {
		return tokens{}, fmt.Errorf("yandexrest: %w", err)
	}
	if !private(fi, os.Getuid(), false) {
		return tokens{}, unsafePath(path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTokenFile+1))
	if err != nil {
		return tokens{}, fmt.Errorf("yandexrest: %w", err)
	}
	var t tokens
	if len(data) > maxTokenFile || json.Unmarshal(data, &t) != nil || t.Origin == "" || t.Access == "" {
		return tokens{}, fmt.Errorf("%s: %w", path, errBadFile)
	}
	return t, nil
}

func private(fi fs.FileInfo, uid int, dir bool) bool {
	if int(fi.Sys().(*syscall.Stat_t).Uid) != uid {
		return false
	}
	perm := fi.Mode().Perm()
	if dir {
		// Without the search bit the open fails with EACCES, which would
		// blame the file for what the directory lacks.
		return fi.IsDir() && perm&0o077 == 0 && perm&0o100 != 0
	}
	return fi.Mode().IsRegular() && perm&^0o600 == 0 && perm&0o400 != 0
}

// The user fixes what the error names: the directory or the file.
func unsafePath(path string) error {
	return fmt.Errorf("yandexrest: %s: %w", path, domain.ErrUnsafePermissions)
}

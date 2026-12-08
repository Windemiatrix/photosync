package yandexrest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Windemiatrix/photosync/internal/domain"
	"github.com/Windemiatrix/photosync/internal/testkit/canary"
)

const goodFile = `{"origin":"https://cloud-api.yandex.net","access_token":"a1","refresh_token":"r1",` +
	`"expires":"2027-12-08T12:10:00Z","device_id":"d1"}`

var goodTokens = tokens{
	Origin:   "https://cloud-api.yandex.net",
	Access:   "a1",
	Refresh:  "r1",
	Expires:  time.Date(2027, 12, 8, 12, 10, 0, 0, time.UTC),
	DeviceID: "d1",
}

func privateDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tokens")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The umask of the test narrows the mode of a new file, so the mode is set
// after writing.
func writeFile(t *testing.T, dir, body string, mode fs.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, "yandex.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func wantGood(t *testing.T, got tokens, err error) {
	t.Helper()
	wantTokens(t, got, err, goodTokens)
}

func wantTokens(t *testing.T, got tokens, err error, want tokens) {
	t.Helper()
	if err != nil {
		t.Fatalf("readTokens() error = %v", err)
	}
	if !got.Expires.Equal(want.Expires) {
		t.Errorf("Expires = %v, want %v", got.Expires, want.Expires)
	}
	got.Expires = want.Expires
	if got != want {
		t.Errorf("readTokens() = %+v, want %+v", got, want)
	}
}

// The user fixes what the error names, so it must name the path at fault.
func wantUnsafe(t *testing.T, err error, path string) {
	t.Helper()
	if !errors.Is(err, domain.ErrUnsafePermissions) {
		t.Errorf("error = %v, want domain.ErrUnsafePermissions", err)
		return
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name %s", err, path)
	}
}

func wantNotExist(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, fs.ErrNotExist) || errors.Is(err, domain.ErrUnsafePermissions) {
		t.Errorf("error = %v, want fs.ErrNotExist only", err)
	}
}

func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Errorf("Lstat(%s) error = %v", path, err)
		return
	}
	if fi.Mode() != want {
		t.Errorf("mode of %s = %v, want %v", path, fi.Mode(), want)
	}
}

func wantNames(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s holds %q, want %q", dir, got, want)
	}
}

func wantContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Errorf("%s holds %q, want %q", path, data, want)
	}
}

func TestReadTokensFileMode(t *testing.T) {
	t.Parallel()
	for _, mode := range []fs.FileMode{0o600, 0o400} {
		t.Run(fmt.Sprintf("%04o", uint32(mode)), func(t *testing.T) {
			t.Parallel()
			got, err := readTokens(writeFile(t, privateDir(t), goodFile, mode))
			wantGood(t, got, err)
		})
	}
	for _, mode := range []fs.FileMode{0o640, 0o604, 0o644, 0o660, 0o666, 0o700, 0o200, 0o000} {
		t.Run(fmt.Sprintf("%04o", uint32(mode)), func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, privateDir(t), goodFile, mode)
			_, err := readTokens(path)
			wantUnsafe(t, err, path)
		})
	}
	t.Run("only the required keys", func(t *testing.T) {
		t.Parallel()
		got, err := readTokens(writeFile(t, privateDir(t), `{"origin":"o","access_token":"a"}`, 0o600))
		if err != nil || got != (tokens{Origin: "o", Access: "a"}) {
			t.Errorf("readTokens() = %+v, %v; want the two keys, nil", got, err)
		}
	})
}

func TestReadTokensNotPlainFile(t *testing.T) {
	t.Parallel()
	t.Run("link to a private file", func(t *testing.T) {
		t.Parallel()
		target := writeFile(t, privateDir(t), goodFile, 0o600)
		path := filepath.Join(privateDir(t), "yandex.json")
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		_, err := readTokens(path)
		wantUnsafe(t, err, path)
	})
	t.Run("directory", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(privateDir(t), "yandex.json")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		_, err := readTokens(path)
		wantUnsafe(t, err, path)
	})
}

func TestReadTokensFIFO(t *testing.T) {
	t.Parallel()
	path := filepath.Join(privateDir(t), "yandex.json")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readTokens(path)
		done <- err
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	select {
	case err := <-done:
		wantUnsafe(t, err, path)
	case <-ctx.Done():
		// A writer lets an open blocked for a writer return, so the goroutine
		// does not outlive the test.
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = w.Close()
		}
		t.Error("readTokens blocked on a FIFO")
	}
}

func TestReadTokensBadFile(t *testing.T) {
	t.Parallel()
	marker := canary.Marker()
	tests := []struct{ name, body string }{
		{"no access_token", `{"origin":"https://cloud-api.yandex.net"}`},
		{"no origin", `{"access_token":"a1"}`},
		{"broken JSON", `{"origin":"o","access_token":"` + marker},
		{"a value that does not parse", `{"origin":"o","access_token":"a1","expires":"` + marker + `"}`},
		{"over 64 KiB", `{"origin":"o","access_token":"a1","pad":"` + strings.Repeat("x", 64<<10) + `"}`},
		{"whole JSON within 64 KiB, the file over it", `{"origin":"o","access_token":"a1"}` + strings.Repeat(" ", 64<<10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := readTokens(writeFile(t, privateDir(t), tt.body, 0o600))
			if !errors.Is(err, errBadFile) {
				t.Fatalf("readTokens() error = %v, want errBadFile", err)
			}
			if leaks := canary.Leaks(marker, map[string][]byte{"error": []byte(err.Error())}); leaks != nil {
				t.Errorf("readTokens() error %q holds the content of the file", err)
			}
		})
	}
}

func TestReadTokensDir(t *testing.T) {
	t.Parallel()
	for _, mode := range []fs.FileMode{0o755, 0o750, 0o600, 0o000} {
		t.Run(fmt.Sprintf("%04o", uint32(mode)), func(t *testing.T) {
			t.Parallel()
			dir := privateDir(t)
			path := writeFile(t, dir, goodFile, 0o600)
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
			// Without the search bit t.TempDir cannot remove the file.
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // G302: a directory needs the search bit
			_, err := readTokens(path)
			wantUnsafe(t, err, dir)
			if err != nil && strings.Contains(err.Error(), path) {
				t.Errorf("readTokens() error %q names the file, want the directory", err)
			}
		})
	}
	t.Run("link to a private directory", func(t *testing.T) {
		t.Parallel()
		target := privateDir(t)
		writeFile(t, target, goodFile, 0o600)
		dir := filepath.Join(t.TempDir(), "tokens")
		if err := os.Symlink(target, dir); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "yandex.json")
		_, err := readTokens(path)
		wantUnsafe(t, err, dir)
		if err != nil && strings.Contains(err.Error(), path) {
			t.Errorf("readTokens() error %q names the file, want the directory", err)
		}
	})
	t.Run("no directory", func(t *testing.T) {
		t.Parallel()
		_, err := readTokens(filepath.Join(t.TempDir(), "tokens", "yandex.json"))
		wantNotExist(t, err)
	})
	t.Run("no file", func(t *testing.T) {
		t.Parallel()
		_, err := readTokens(filepath.Join(privateDir(t), "yandex.json"))
		wantNotExist(t, err)
	})
}

// A test cannot chown a file to another user, so the file stays the user's
// and the uid passed in changes.
func TestPrivateOwner(t *testing.T) {
	t.Parallel()
	dir := privateDir(t)
	file := writeFile(t, dir, goodFile, 0o600)
	uid := os.Getuid()
	for _, tt := range []struct {
		name, path string
		dir        bool
	}{{"file", file, false}, {"directory", dir, true}} {
		fi, err := os.Lstat(tt.path)
		if err != nil {
			t.Fatal(err)
		}
		if !private(fi, uid, tt.dir) {
			t.Errorf("private(%s, own uid) = false, want true", tt.name)
		}
		for _, other := range []int{uid + 1, uid - 1} {
			if private(fi, other, tt.dir) {
				t.Errorf("private(%s, uid %d) = true for the file of uid %d", tt.name, other, uid)
			}
		}
	}
}

// readTokens never reaches private with a file that the user cannot read or
// with a link to a directory: open and the mode of a link refuse them first.
func TestPrivateMode(t *testing.T) {
	t.Parallel()
	dir := privateDir(t)
	tests := []struct {
		name string
		path string
		dir  bool
	}{
		{"file 0200", writeFile(t, privateDir(t), goodFile, 0o200), false},
		{"file 0000", writeFile(t, privateDir(t), goodFile, 0o000), false},
		{"file 0700", writeFile(t, privateDir(t), goodFile, 0o700), false},
		{"file 0700 as a directory", writeFile(t, privateDir(t), goodFile, 0o700), true},
		{"file 0600 as a directory", writeFile(t, privateDir(t), goodFile, 0o600), true},
		{"directory 0700 as a file", dir, false},
	}
	for _, tt := range tests {
		fi, err := os.Lstat(tt.path)
		if err != nil {
			t.Fatal(err)
		}
		if private(fi, os.Getuid(), tt.dir) {
			t.Errorf("private(%s) = true, want false", tt.name)
		}
	}
}

func TestTokenPath(t *testing.T) {
	t.Parallel()
	for _, remote := range []string{"", ".", "..", "../x", "a/b", "/abs", ".x", `a\b`, "a\x00"} {
		if p, err := tokenPath("/d", remote); err == nil {
			t.Errorf("tokenPath(%q) = %q, want an error", remote, p)
		}
	}
	if p, err := tokenPath("/d", "yandex"); err != nil || p != "/d/yandex.json" {
		t.Errorf(`tokenPath("yandex") = %q, %v; want "/d/yandex.json", nil`, p, err)
	}
}

// The umask belongs to the process, so the test is not parallel: parallel
// tests start only after the sequential ones end.
func TestWriteTokensMode(t *testing.T) {
	for _, mask := range []int{0, 0o077} {
		t.Run(fmt.Sprintf("umask %04o", mask), func(t *testing.T) {
			old := syscall.Umask(mask)
			t.Cleanup(func() { syscall.Umask(old) })
			dir := filepath.Join(t.TempDir(), "photosync", "tokens")
			path := filepath.Join(dir, "yandex.json")
			if err := writeTokens(path, goodTokens); err != nil {
				t.Fatalf("writeTokens() error = %v", err)
			}
			wantMode(t, dir, fs.ModeDir|0o700)
			wantMode(t, path, 0o600)
		})
	}
}

func TestWriteTokensCanary(t *testing.T) {
	t.Parallel()
	access, refresh := canary.Marker(), canary.Marker()
	// Decoded rather than assigned, so that the test still builds when a field
	// turns into domain.Secret, whose JSON is "***".
	var want tokens
	body := `{"origin":"https://cloud-api.yandex.net","access_token":"` + access + `","refresh_token":"` + refresh + `"}`
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(privateDir(t), "yandex.json")
	if err := writeTokens(path, want); err != nil {
		t.Fatalf("writeTokens() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, marker := range map[string]string{"access": access, "refresh": refresh} {
		if canary.Leaks(marker, map[string][]byte{"file": data}) == nil {
			t.Errorf("the token file lacks the %s token", name)
		}
	}
	got, err := readTokens(path)
	wantTokens(t, got, err, want)
}

func TestWriteTokensOverwrite(t *testing.T) {
	t.Parallel()
	dir := privateDir(t)
	path := writeFile(t, dir, goodFile, 0o600)
	newer := goodTokens
	newer.Access = "a2"
	if err := writeTokens(path, newer); err != nil {
		t.Fatalf("writeTokens() error = %v", err)
	}
	got, err := readTokens(path)
	wantTokens(t, got, err, newer)
	wantNames(t, dir, "yandex.json")
}

// rename belongs to the package, so the test is not parallel.
func TestWriteTokensRenameFails(t *testing.T) {
	dir := privateDir(t)
	path := writeFile(t, dir, goodFile, 0o600)
	failed := errors.New("rename failed")
	old := rename
	rename = func(string, string) error { return failed }
	t.Cleanup(func() { rename = old })
	newer := goodTokens
	newer.Access = "a2"
	if err := writeTokens(path, newer); !errors.Is(err, failed) {
		t.Errorf("writeTokens() error = %v, want the error of rename", err)
	}
	wantContent(t, path, goodFile)
	wantNames(t, dir, "yandex.json")
}

func TestWriteTokensDir(t *testing.T) {
	t.Parallel()
	for _, mode := range []fs.FileMode{0o755, 0o750} {
		t.Run(fmt.Sprintf("%04o", uint32(mode)), func(t *testing.T) {
			t.Parallel()
			dir := privateDir(t)
			if err := os.Chmod(dir, mode); err != nil {
				t.Fatal(err)
			}
			wantUnsafe(t, writeTokens(filepath.Join(dir, "yandex.json"), goodTokens), dir)
			wantNames(t, dir)
		})
	}
	t.Run("link to a private directory", func(t *testing.T) {
		t.Parallel()
		target := privateDir(t)
		dir := filepath.Join(t.TempDir(), "tokens")
		if err := os.Symlink(target, dir); err != nil {
			t.Fatal(err)
		}
		wantUnsafe(t, writeTokens(filepath.Join(dir, "yandex.json"), goodTokens), dir)
		wantNames(t, target)
	})
}

func TestWriteTokensOverLink(t *testing.T) {
	t.Parallel()
	target := filepath.Join(privateDir(t), "other.json")
	if err := os.WriteFile(target, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(privateDir(t), "yandex.json")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := writeTokens(path, goodTokens); err != nil {
		t.Fatalf("writeTokens() error = %v", err)
	}
	wantMode(t, path, 0o600)
	wantContent(t, target, "other")
}

func TestRemoveTokens(t *testing.T) {
	t.Parallel()
	for _, mode := range []fs.FileMode{0o600, 0o644} {
		t.Run(fmt.Sprintf("%04o", uint32(mode)), func(t *testing.T) {
			t.Parallel()
			path := writeFile(t, privateDir(t), goodFile, mode)
			if err := removeTokens(path); err != nil {
				t.Fatalf("removeTokens() error = %v", err)
			}
			_, err := os.Lstat(path)
			wantNotExist(t, err)
		})
	}
	t.Run("link", func(t *testing.T) {
		t.Parallel()
		target := writeFile(t, privateDir(t), goodFile, 0o600)
		path := filepath.Join(privateDir(t), "yandex.json")
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		if err := removeTokens(path); err != nil {
			t.Fatalf("removeTokens() error = %v", err)
		}
		_, err := os.Lstat(path)
		wantNotExist(t, err)
		wantContent(t, target, goodFile)
	})
	t.Run("no file", func(t *testing.T) {
		t.Parallel()
		wantNotExist(t, removeTokens(filepath.Join(privateDir(t), "yandex.json")))
	})
}

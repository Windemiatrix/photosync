package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Windemiatrix/photosync/internal/config"
)

func TestPath(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, flag, env, want string }{
		{"flag and env", "/a/c.yaml", "/b/c.yaml", "/a/c.yaml"},
		{"only flag", "/a/c.yaml", "", "/a/c.yaml"},
		{"only env", "", "/b/c.yaml", "/b/c.yaml"},
		{"neither", "", "", "/home/u/.config/photosync/config.yaml"},
		{"relative", "rel.yaml", "", "rel.yaml"},
		{"tilde", "~/c.yaml", "", "~/c.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := config.Path(tt.flag, tt.env, "/home/u"); got != tt.want {
				t.Errorf("Path(%q, %q) = %q, want %q", tt.flag, tt.env, got, tt.want)
			}
		})
	}
}

func TestExpandHome(t *testing.T) {
	t.Parallel()
	const home = "/home/u"
	tests := []struct{ in, want string }{
		{"~/x", "/home/u/x"},
		{"~/a/b", "/home/u/a/b"},
		{"~/", "/home/u"},
		{"/abs/x", "/abs/x"},
		{"auto", "auto"},
		{"~", "~"},
		{"~user/x", "~user/x"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			cfg := wantDefaults()
			cfg.Library, cfg.StateDir = tt.in, tt.in
			got := cfg.ExpandHome(home)
			if got.Library != tt.want || got.StateDir != tt.want {
				t.Errorf("ExpandHome() Library = %q, StateDir = %q, want %q", got.Library, got.StateDir, tt.want)
			}
		})
	}
	t.Run("only library", func(t *testing.T) {
		t.Parallel()
		cfg := wantDefaults()
		cfg.Library, cfg.StateDir = "~/L", "/s"
		got := cfg.ExpandHome(home)
		if got.Library != "/home/u/L" || got.StateDir != "/s" {
			t.Errorf("ExpandHome() Library = %q, StateDir = %q", got.Library, got.StateDir)
		}
	})
	t.Run("only state_dir", func(t *testing.T) {
		t.Parallel()
		cfg := wantDefaults()
		cfg.Library, cfg.StateDir = "/L", "~/s"
		got := cfg.ExpandHome(home)
		if got.Library != "/L" || got.StateDir != "/home/u/s" {
			t.Errorf("ExpandHome() Library = %q, StateDir = %q", got.Library, got.StateDir)
		}
	})
	t.Run("other fields and the receiver stay", func(t *testing.T) {
		t.Parallel()
		cfg, before := fullConfig(t), fullConfig(t)
		cfg.Library, cfg.StateDir = "~/L", "~/s"
		before.Library, before.StateDir = "~/L", "~/s"
		want := before
		want.Library, want.StateDir = "/home/u/L", "/home/u/s"
		if got := cfg.ExpandHome(home); !reflect.DeepEqual(got, want) {
			t.Errorf("ExpandHome() = %+v, want %+v", got, want)
		}
		if !reflect.DeepEqual(cfg, before) {
			t.Errorf("receiver = %+v, want %+v", cfg, before)
		}
	})
}

func fileWithMode(t *testing.T, mode fs.FileMode) string {
	t.Helper()
	path := writeFile(t, "lang: en\n")
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkFileWant(t *testing.T, err error, want []config.Error) {
	t.Helper()
	if len(want) == 0 {
		if err != nil {
			t.Errorf("error = %v, want nil", err)
		}
		return
	}
	if got := configErrors(t, config.Config{}, err); !slices.Equal(got, want) {
		t.Errorf("errors = %+v, want %+v", got, want)
	}
}

func TestCheckFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		mode  fs.FileMode
		value string
	}{
		{0o600, ""}, {0o640, ""}, {0o644, ""}, {0o400, ""}, {0o444, ""}, {0o000, ""},
		{0o700, ""}, {0o744, ""}, {0o755, ""}, {0o645, ""},
		{0o664, "0664"}, {0o660, "0660"}, {0o666, "0666"}, {0o646, "0646"},
		{0o620, "0620"}, {0o602, "0602"}, {0o622, "0622"}, {0o777, "0777"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%04o", uint32(tt.mode)), func(t *testing.T) {
			t.Parallel()
			var want []config.Error
			if tt.value != "" {
				want = []config.Error{{Code: "file_mode_wide", Value: tt.value}}
			}
			checkFileWant(t, config.CheckFile(fileWithMode(t, tt.mode)), want)
		})
	}
	for _, tt := range []struct {
		name string
		mode fs.FileMode
		want []config.Error
	}{
		{"symlink to 0600", 0o600, nil},
		{"symlink to 0666", 0o666, []config.Error{{Code: "file_mode_wide", Value: "0666"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			link := filepath.Join(t.TempDir(), "link.yaml")
			if err := os.Symlink(fileWithMode(t, tt.mode), link); err != nil {
				t.Fatal(err)
			}
			checkFileWant(t, config.CheckFile(link), tt.want)
		})
	}
	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		err := config.CheckFile(filepath.Join(t.TempDir(), "config.yaml"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("CheckFile() error = %v, want fs.ErrNotExist", err)
		}
		if errors.As(err, new(*config.Error)) {
			t.Errorf("CheckFile() error %v is a *config.Error", err)
		}
	})
}

func TestCheckFileOwner(t *testing.T) {
	t.Parallel()
	wide := config.Error{Code: "file_mode_wide", Value: "0666"}
	foreign := config.Error{Code: "file_owner_foreign"}
	tests := []struct {
		name string
		mode fs.FileMode
		uid  int
		want []config.Error
	}{
		{"own file", 0o600, os.Getuid(), nil},
		{"foreign owner", 0o600, os.Getuid() + 1, []config.Error{foreign}},
		{"foreign owner, smaller uid", 0o600, os.Getuid() - 1, []config.Error{foreign}},
		{"both, owner first", 0o666, os.Getuid() + 1, []config.Error{foreign, wide}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fi, err := os.Stat(fileWithMode(t, tt.mode))
			if err != nil {
				t.Fatal(err)
			}
			checkFileWant(t, config.CheckFileInfo(fi, tt.uid), tt.want)
		})
	}
}

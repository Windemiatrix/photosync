package state

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// The layout of clock.RunID, which state does not import.
const runIDLayout = "2006-01-02T150405Z"

// PruneRuns removes from runs/ in dir each directory, with all it holds, whose
// name is a run ID of a run started before before. Any other entry stays: one
// with another name, a file, a symbolic link. Nothing outside runs/ is
// touched. A missing runs/ is not an error; the first failed removal stops
// PruneRuns and is returned.
func PruneRuns(dir string, before time.Time) (err error) {
	root, err := os.OpenRoot(filepath.Join(dir, "runs"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("state: runs: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("state: runs: %w", err)
	}
	for _, e := range entries {
		started, ok := runStart(e.Name())
		if !ok || !e.IsDir() || !started.Before(before) {
			continue
		}
		// Root keeps the removal inside runs/ even if the entry is swapped for a
		// symbolic link after ReadDir.
		if err := root.RemoveAll(e.Name()); err != nil {
			return fmt.Errorf("state: runs: %w", err)
		}
	}
	return nil
}

// A run ID is the layout, then nothing or "-" and a number from 1 written
// without a sign or leading zeros, as clock.RunID writes it.
func runStart(name string) (time.Time, bool) {
	if len(name) < len(runIDLayout) {
		return time.Time{}, false
	}
	t, err := time.Parse(runIDLayout, name[:len(runIDLayout)])
	if err != nil {
		return time.Time{}, false
	}
	suffix := name[len(runIDLayout):]
	if suffix == "" {
		return t, true
	}
	n, err := strconv.Atoi(suffix[1:])
	if suffix[0] != '-' || err != nil || n < 1 || strconv.Itoa(n) != suffix[1:] {
		return time.Time{}, false
	}
	return t, true
}

package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Serialize Load and the publication phase of Compile within this process.
// LoadFS leaves locking to its caller and never holds this mutex.
var publicationMu sync.RWMutex

func publishKit(stage, dir string, names []string) error {
	publicationMu.Lock()
	defer publicationMu.Unlock()

	existing := make(map[string]bool, len(names))
	for _, name := range names {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case !info.Mode().IsRegular():
			return fmt.Errorf("kit: publication destination %q is not a regular file", path)
		default:
			existing[name] = true
		}
	}

	backup, err := os.MkdirTemp(dir, ".kit-backup-")
	if err != nil {
		return err
	}
	var moved, installed []string
	fail := func(publishErr error) error {
		var rollbackErr error
		for _, name := range installed {
			if !existing[name] {
				rollbackErr = errors.Join(rollbackErr, os.Remove(filepath.Join(dir, name)))
			}
		}
		for _, name := range moved {
			rollbackErr = errors.Join(rollbackErr, os.Rename(filepath.Join(backup, name), filepath.Join(dir, name)))
		}
		if rollbackErr != nil {
			return errors.Join(publishErr, fmt.Errorf("kit: rollback failed, backup at %s: %w", backup, rollbackErr))
		}
		return errors.Join(publishErr, os.Remove(backup))
	}
	for _, name := range names {
		target := filepath.Join(dir, name)
		if existing[name] {
			if err := os.Rename(target, filepath.Join(backup, name)); err != nil {
				return fail(err)
			}
			moved = append(moved, name)
		}
		if err := os.Rename(filepath.Join(stage, name), target); err != nil {
			return fail(err)
		}
		installed = append(installed, name)
	}
	// Publication has succeeded. Cleanup cannot change this outcome.
	_ = os.RemoveAll(backup)
	return nil
}

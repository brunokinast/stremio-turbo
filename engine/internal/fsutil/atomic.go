// Package fsutil holds the file helpers every persisted file shares.
package fsutil

import (
	"os"
	"path/filepath"
)

// WriteFileAtomic replaces path with what write puts in a temporary file
// beside it (write gets that file's name), so a reader never sees a half
// written file. The temporary file is removed when anything fails.
func WriteFileAtomic(path string, write func(tmp string) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := write(tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// WriteFile atomically replaces path with data.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	return WriteFileAtomic(path, func(tmp string) error { return os.WriteFile(tmp, data, perm) })
}

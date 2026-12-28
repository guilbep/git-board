// Package inside writes the files of a folder that someone else may have
// filled, as a repository: a link in it never leads the write out of it.
package inside

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Write writes a file of dir, and the folders that it needs. name is its path
// from dir.
func Write(dir, name string, data []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return leads(dir, name, err)
	}
	return leads(dir, name, root.WriteFile(name, data, 0o644))
}

// Check says why a write to a file of dir would end out of it, nil when it
// would not. The file need not be there.
func Check(dir, name string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Stat(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return leads(dir, name, err)
	}
	return nil
}

func leads(dir, name string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s is not written, as it may lead out of %s: %w", name, dir, err)
}

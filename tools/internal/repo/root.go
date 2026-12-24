// Package repo locates the repository root so tools work regardless of the
// directory they are invoked from.
package repo

import (
	"errors"
	"os"
	"path/filepath"
)

// Root walks up from the working directory to the repository root: the folder
// with a go.work beside the core module. The tools have a go.work of their own,
// so the file alone does not mark it.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		_, work := os.Stat(filepath.Join(dir, "go.work"))
		_, core := os.Stat(filepath.Join(dir, "core", "go.mod"))
		if work == nil && core == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root (go.work) not found")
		}
		dir = parent
	}
}

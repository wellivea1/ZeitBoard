//go:build server

package shell

import (
	"os"
	"path/filepath"
)

// A browser cannot say where a file lies. A build made for one opens the file
// named in ZEITBOARD_DEV_FILE, and saves into the folder named in
// ZEITBOARD_DEV_SAVE.
func init() {
	standInChoice = func() []string {
		if path := os.Getenv("ZEITBOARD_DEV_FILE"); path != "" {
			return []string{path}
		}
		return nil
	}
	standInPlace = func(name string) string {
		if folder := os.Getenv("ZEITBOARD_DEV_SAVE"); folder != "" {
			return filepath.Join(folder, name)
		}
		return ""
	}
}

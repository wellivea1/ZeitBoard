//go:build server

package shell

import "os"

// A browser cannot say where a file lies, so a build made for one opens the
// file named in ZEITBOARD_DEV_FILE.
func init() {
	standInChoice = func() []string {
		if path := os.Getenv("ZEITBOARD_DEV_FILE"); path != "" {
			return []string{path}
		}
		return nil
	}
}

// Package trysetup installs, updates and removes what people download, for real.
// Its tests change the computer they run on, so they do nothing unless
// ZEITBOARD_TRY_SETUP says that it is one to throw away: the runners of the
// automatic checks, or a Windows Sandbox.
package trysetup

import (
	"os"
	"testing"
)

// folder is where the files to try are, or the test ends here.
func folder(t *testing.T) string {
	t.Helper()
	path := os.Getenv("ZEITBOARD_TRY_SETUP")
	if path == "" {
		t.Skip("only on a computer that is thrown away: set ZEITBOARD_TRY_SETUP to the folder with the setup files")
	}
	return path
}

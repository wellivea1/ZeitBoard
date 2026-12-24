// Package sandbox decides whether the web view keeps its pages in a sandbox.
//
// On Linux two programs of the system make it, bubblewrap and xdg-dbus-proxy.
// Where one is missing, or the system lets no unknown program make a sandbox, as
// Ubuntu does not since 23.10, the web view does not go without: it ends the whole
// program before a window appears. The window shows ZeitBoard's own pages and
// loads nothing from anywhere, so there it goes without (ADR-0094).
package sandbox

import (
	"context"
	"os"
	"os/exec"
	"time"

	"non24.app/desktop/platform/program"
)

const (
	// The places the web view itself was built with.
	bubblewrap = "/usr/bin/bwrap"
	messages   = "/usr/bin/xdg-dbus-proxy"

	patience = 5 * time.Second
)

// Prepare has the web view go without a sandbox where it cannot have one. It has
// to run before the first window.
func Prepare() {
	if !possible(bubblewrap, messages) {
		_ = os.Setenv(program.NoSandboxEnv, "1")
	}
}

// possible makes a small sandbox, in the way the web view does.
func possible(bubblewrap, messages string) bool {
	if info, err := os.Stat(messages); err != nil || info.Mode()&0o111 == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	trial := exec.CommandContext(ctx, bubblewrap, //nolint:gosec // The system's own.
		"--die-with-parent", "--unshare-user", "--unshare-pid", "--unshare-uts",
		"--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev", "/bin/true")
	trial.Env, trial.Dir = program.Environment(), "/"
	return trial.Run() == nil
}

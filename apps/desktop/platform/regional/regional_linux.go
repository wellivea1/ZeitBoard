package regional

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"non24.app/desktop/platform/program"
)

const answerPatience = 2 * time.Second

// GNOME has a choice of its own for the clock. Elsewhere the language set for
// times decides, which is what the clock in the panel follows.
func platformTwentyFourHour() bool {
	if strings.Contains(os.Getenv("XDG_CURRENT_DESKTOP"), "GNOME") {
		if chosen := ask("gsettings", "get", "org.gnome.desktop.interface", "clock-format"); chosen != "" {
			return strings.Contains(chosen, "24h")
		}
	}
	return twentyFourHourTimes(ask("locale", "t_fmt"))
}

func ask(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), answerPatience)
	defer cancel()
	command := exec.CommandContext(ctx, name, args...) //nolint:gosec // Two of the system's own programs.
	command.Env = program.Environment()
	said, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(said))
}

package autostart

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"non24.app/desktop/platform/menu"
)

// A desktop on Linux starts what lies in a folder of its own at sign-in, each a
// file that names a command: the XDG autostart specification.
type entryController struct {
	path    string
	program string
}

func newPlatformController(executable string) Controller {
	folder, err := os.UserConfigDir()
	if err != nil {
		return unsupportedController{}
	}
	return entryController{path: filepath.Join(folder, "autostart", menu.ApplicationID+".desktop"), program: executable}
}

func (c entryController) Read() (Registration, error) {
	result := Registration{Available: true}
	file, err := os.Open(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer file.Close()
	result.Registered = true
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		key, value, _ := strings.Cut(lines.Text(), "=")
		switch value = strings.TrimSpace(value); strings.TrimSpace(key) {
		case "Exec":
			for _, hidden := range []bool{false, true} {
				if value == c.command(hidden) {
					result.MatchesCurrent, result.StartHidden = true, hidden
				}
			}
		case "Hidden", "X-GNOME-Autostart-enabled":
			// Turned off by the person, in their desktop's own settings.
			if (key == "Hidden") == (value == "true") {
				return Registration{Available: true}, lines.Err()
			}
		}
	}
	return result, lines.Err()
}

func (c entryController) command(hidden bool) string {
	if hidden {
		return menu.Command(c.program, "--background")
	}
	return menu.Command(c.program)
}

func (c entryController) Set(enabled, hidden bool) error {
	if !enabled {
		if err := os.Remove(c.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if !filepath.IsAbs(c.program) || strings.ContainsAny(c.program, "\r\n\x00") {
		return errors.New("starting at sign-in needs an absolute path")
	}
	return menu.Write(c.path, []menu.Group{{Name: "Desktop Entry", Lines: [][2]string{
		{"Type", "Application"}, {"Name", "ZeitBoard"}, {"Exec", c.command(hidden)},
		{"Icon", menu.ApplicationID}, {"X-GNOME-Autostart-enabled", "true"},
	}}})
}

type unsupportedController struct{}

func (unsupportedController) Read() (Registration, error) { return Registration{}, nil }
func (unsupportedController) Set(bool, bool) error        { return ErrUnsupported }

// Package datafolder says where ZeitBoard keeps its records on this computer.
package datafolder

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Env names another folder, for working on ZeitBoard beside one's own.
const Env = "ZEITBOARD_DATA_DIR"

// Dir is the folder.
func Dir() (string, error) {
	if configured := strings.TrimSpace(os.Getenv(Env)); configured != "" {
		if !filepath.IsAbs(configured) {
			return "", errors.New(Env + " must be an absolute path")
		}
		return filepath.Clean(configured), nil
	}
	if runtime.GOOS == "linux" {
		return onLinux(os.Getenv("XDG_DATA_HOME"), os.UserHomeDir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ZeitBoard"), nil
}

// Beside is a folder of that name where Linux keeps such records.
func Beside(name string) (string, error) {
	folder, err := onLinux(os.Getenv("XDG_DATA_HOME"), os.UserHomeDir)
	return filepath.Join(filepath.Dir(folder), name), err
}

// onLinux is where that system keeps what programs record, apart from their
// settings, with the lower-case name its folders have.
func onLinux(configured string, home func() (string, error)) (string, error) {
	if !filepath.IsAbs(configured) { // Then it does not count, says the specification.
		base, err := home()
		if err != nil {
			return "", err
		}
		configured = filepath.Join(base, ".local", "share")
	}
	return filepath.Join(configured, "zeitboard"), nil
}

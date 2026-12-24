package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// The licences of what others made and ZeitBoard holds. The build gathers them
// (tools/cmd/zb/notices.go), and what people download brings the text along.

const (
	noticesFile  = "Third-party notices.txt"
	packagesFile = "System packages.txt" // of Linux, inside the AppImage
)

// licencesFolder is beside the program on Windows, and where Linux keeps such.
var licencesFolder = func() string {
	running, err := os.Executable()
	if err != nil {
		return ""
	}
	folder := filepath.Dir(running)
	if shared := filepath.Join(folder, "..", "share", "doc", "zeitboard"); hasLicences(shared) {
		return shared
	}
	return folder
}

func hasLicences(folder string) bool {
	info, err := os.Stat(filepath.Join(folder, noticesFile))
	return err == nil && info.Mode().IsRegular()
}

// GetLicences gives that text to the window.
func (a *App) GetLicences() (string, error) {
	folder := licencesFolder()
	text, err := os.ReadFile(filepath.Join(folder, noticesFile))
	if err != nil {
		return "", errors.New("The licences could not be read. Install ZeitBoard again.")
	}
	if packages, err := os.ReadFile(filepath.Join(folder, packagesFile)); err == nil {
		text = append(append(text, '\n'), packages...)
	}
	return strings.ReplaceAll(string(text), "\r\n", "\n"), nil
}

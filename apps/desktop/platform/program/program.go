// Package program says which file ZeitBoard is started with, and what the
// programs it starts itself may inherit.
//
// On Linux ZeitBoard is one file, an AppImage. While it runs, the program and its
// libraries are unpacked to a folder that is gone afterwards, and the environment
// points at them.
package program

import (
	"os"
	"path"
	"strings"
)

// Path is the file to start ZeitBoard with again: the AppImage, where it runs
// from one, and otherwise the program itself.
func Path() (string, error) {
	running, err := os.Executable()
	if err != nil {
		return "", err
	}
	return startedWith(running, os.Getenv("APPIMAGE"), os.Getenv("APPDIR")), nil
}

// FromAppImage says whether ZeitBoard runs from an AppImage.
func FromAppImage() bool {
	running, err := os.Executable()
	return err == nil && startedWith(running, os.Getenv("APPIMAGE"), os.Getenv("APPDIR")) != running
}

// startedWith believes the two variables only when the running program lies in
// that very folder. A program inherits them from another AppImage that starts it.
func startedWith(running, image, unpacked string) string {
	if image != "" && unpacked != "" && strings.HasPrefix(running, path.Clean(unpacked)+"/") {
		return image
	}
	return running
}

// WorkingDir is where to start another program: where this one was started. In an
// AppImage ZeitBoard itself runs from inside the unpacked file, which another
// program there would keep from being put away.
func WorkingDir() string {
	if FromAppImage() {
		if started := os.Getenv("OWD"); started != "" && !strings.HasPrefix(started, path.Clean(os.Getenv("APPDIR"))) {
			return started
		}
		home, _ := os.UserHomeDir()
		return home
	}
	dir, _ := os.Getwd()
	return dir
}

// FromHome has ZeitBoard stand in the owner's home folder until the function it
// gives is called. A file dialog lists the folder its program stands in, which in
// an AppImage is a folder of the unpacked file.
func FromHome() (back func()) {
	stood, err := os.Getwd()
	home, homeErr := os.UserHomeDir()
	if !FromAppImage() || err != nil || homeErr != nil || os.Chdir(home) != nil {
		return func() {}
	}
	return func() { _ = os.Chdir(stood) }
}

// NoSandboxEnv has the web view on Linux go without its sandbox. ZeitBoard sets
// it for itself alone.
const NoSandboxEnv = "WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS"

// Environment is what to start another program with: the computer's own, without
// what was set for ZeitBoard alone. A browser that took an AppImage's libraries
// for its own would not start.
func Environment() []string {
	unpacked := ""
	if FromAppImage() {
		unpacked = path.Clean(os.Getenv("APPDIR"))
	}
	return without(os.Environ(), unpacked)
}

func without(environment []string, unpacked string) []string {
	var kept []string
	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		if name == NoSandboxEnv {
			continue
		}
		if unpacked == "" {
			kept = append(kept, entry)
			continue
		}
		switch name {
		case "APPIMAGE", "APPDIR", "ARGV0", "OWD":
			continue
		}
		if !strings.Contains(value, unpacked) {
			kept = append(kept, entry)
			continue
		}
		var parts []string
		for _, part := range strings.Split(value, ":") {
			if part != "" && part != unpacked && !strings.HasPrefix(part, unpacked+"/") {
				parts = append(parts, part)
			}
		}
		if len(parts) > 0 {
			kept = append(kept, name+"="+strings.Join(parts, ":"))
		}
	}
	return kept
}

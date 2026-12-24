package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"non24.app/tools/internal/winres"
)

func (t *tool) build(names []string) error {
	builders := map[string]func() error{
		"desktop":  func() error { return t.buildDesktop(true) },
		"server":   t.buildServer,
		"android":  func() error { return t.gradle("assembleDebug") },
		"setup":    t.buildSetup,
		"later":    t.buildLaterSetup,
		"appimage": t.buildAppImage,
		"notices":  t.buildNotices,
	}
	if len(names) == 0 {
		return errors.New("say what to build: desktop, server, android, setup, appimage or notices")
	}
	for _, name := range names {
		builder, known := builders[name]
		if !known {
			return fmt.Errorf("there is no build called %q", name)
		}
		if err := builder(); err != nil {
			return err
		}
	}
	return nil
}

// smaller leaves the symbol table and the paths of this computer out of what
// ships.
var smaller = []string{"-trimpath", "-buildvcs=false", "-ldflags"}

// buildDesktop makes the program people run: the window's files first, because
// the program carries them, then the program and its bridge for other
// assistants, in apps/desktop/build/bin.
func (t *tool) buildDesktop(window bool) error {
	version, err := t.version()
	if err != nil {
		return err
	}
	if window {
		if err := t.in(".").run("npm", "run", "build", "--workspace", "@zeitboard/desktop-frontend"); err != nil {
			return err
		}
	}
	desktop, bin := t.in("apps/desktop"), filepath.Join("build", "bin")
	program, bridge, flags := "ZeitBoard", "zeitboard-local-mcp", "-s -w"
	if target() == "windows" {
		program, bridge, flags = program+".exe", bridge+".exe", flags+" -H windowsgui"
		resources, err := winres.Write(desktop.folder, targetArch(), winres.Program{
			Name: "ZeitBoard", File: program, Description: "ZeitBoard", Version: version,
			Icon:     filepath.Join(desktop.folder, "build", "windows", "icon.ico"),
			Manifest: filepath.Join(desktop.folder, "build", "windows", "app.manifest"),
		})
		if err != nil {
			return err
		}
		defer os.Remove(resources)
	}
	args := append(append([]string{"build"}, smaller...), flags, "-tags", "production", "-o", filepath.Join(bin, program), ".")
	if err := desktop.run("go", args...); err != nil {
		return err
	}
	args = append(append([]string{"build"}, smaller...), "-s -w", "-o", filepath.Join(bin, bridge), "./cmd/zeitboard-local-mcp")
	return desktop.run("go", args...)
}

// buildServer makes the server for a computer that only serves, and its
// connector for other assistants, in apps/server/bin.
func (t *tool) buildServer() error {
	version, err := t.version()
	if err != nil {
		return err
	}
	server := t.in("apps/server", "CGO_ENABLED=0")
	for _, name := range []string{"zeitboardd", "zeitboard-mcp"} {
		file := name
		if target() == "windows" {
			file += ".exe"
		}
		if file == "zeitboardd.exe" {
			// Windows shows its name when it asks for an administrator.
			look := filepath.Join(t.root, "apps", "desktop", "build", "windows")
			resources, err := winres.Write(filepath.Join(server.folder, "cmd", name), targetArch(), winres.Program{
				Name: "ZeitBoard", File: file, Description: "ZeitBoard's server", Version: version,
				Icon: filepath.Join(look, "icon.ico"), Manifest: filepath.Join(look, "app.manifest"),
			})
			if err != nil {
				return err
			}
			defer os.Remove(resources)
		}
		args := append(append([]string{"build"}, smaller...), "-s -w", "-o", filepath.Join("bin", file), "./cmd/"+name)
		if err := server.run("go", args...); err != nil {
			return err
		}
	}
	return nil
}

// target is the system being built for, which GOOS may name.
func target() string { return orElse(os.Getenv("GOOS"), runtime.GOOS) }

func targetArch() string { return orElse(os.Getenv("GOARCH"), runtime.GOARCH) }

func orElse(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

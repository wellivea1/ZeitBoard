package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// dev runs one part from its source. The desktop always gets a data folder of
// its own under .cache, never the one a person's real ZeitBoard uses.
func (t *tool) dev(args []string) error {
	if len(args) == 0 {
		return errors.New("say which part to run: desktop, server or android")
	}
	switch args[0] {
	case "desktop":
		return t.devDesktop(slices.Contains(args, "--browser"))
	case "server":
		return t.in("apps/server").run("go", "run", "./cmd/zeitboardd")
	case "android":
		return t.gradle("installDebug")
	}
	return fmt.Errorf("%q cannot be run on its own", args[0])
}

func (t *tool) devDesktop(browser bool) error {
	profile := filepath.Join(t.root, ".cache", "dev-profile")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}
	window := t.in("apps/desktop/frontend").command("npm", "run", "dev", "--", "--host", "127.0.0.1")
	window.Stdout, window.Stderr = os.Stdout, os.Stderr
	if err := window.Start(); err != nil {
		return err
	}
	defer func() { _ = window.Process.Kill(); _ = window.Wait() }()
	time.Sleep(2 * time.Second) // Vite answers within a second; the page retries by itself after that.
	args := []string{"run"}
	if browser {
		args = append(args, "-tags", "server")
		fmt.Println("The real app, for a browser: http://127.0.0.1:34115")
	}
	return t.in("apps/desktop",
		"FRONTEND_DEVSERVER_URL=http://127.0.0.1:5173",
		"ZEITBOARD_DATA_DIR="+profile,
		"ZEITBOARD_LOCAL_MCP_DESCRIPTOR="+filepath.Join(profile, "local-agent.json"),
	).run("go", append(args, ".")...)
}

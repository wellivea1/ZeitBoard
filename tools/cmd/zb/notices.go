package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"non24.app/tools/internal/notices"
)

// noticesName is what the list of others' licences is called where people get
// ZeitBoard.
const noticesName = "Third-party notices.txt"

// out is where everything that is given to people is put.
func (t *tool) out(name string) string { return filepath.Join(t.root, "dist", name) }

// buildNotices writes the licences of everything that is built into the
// programs, from the very sources they are built from.
func (t *tool) buildNotices() error {
	const lines = `{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{end}}{{end}}`
	var works []notices.Work
	for _, built := range []struct{ folder, packages string }{
		{"apps/desktop", ". ./cmd/zeitboard-local-mcp"},
		{"apps/server", "./cmd/zeitboardd ./cmd/zeitboard-mcp"},
	} {
		listed, err := t.in(built.folder).command("go", append([]string{"list", "-deps", "-tags", "production", "-f", lines}, strings.Fields(built.packages)...)...).Output()
		if err != nil {
			return fmt.Errorf("list the modules of %s: %w", built.folder, err)
		}
		found, err := notices.Modules(string(listed))
		if err != nil {
			return err
		}
		works = append(works, found...)
	}
	root, err := t.in("tools").output("go", "env", "GOROOT")
	if err != nil {
		return err
	}
	language, err := notices.From("Go", strings.TrimPrefix(runtime.Version(), "go"), root)
	if err != nil {
		return err
	}
	window, err := t.windowWorks()
	if err != nil {
		return err
	}
	works = append(append(works, language), window...)
	path := t.out(noticesName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	text := notices.Text(works)
	if target() == "windows" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("Made %s, with %d works\n", filepath.Join("dist", noticesName), len(works))
	return nil
}

// windowWorks are the packages the window is built from, with those they need
// themselves, and its two typefaces.
func (t *tool) windowWorks() ([]notices.Work, error) {
	var works []notices.Work
	seen := map[string]bool{}
	var add func(name string) error
	read := func(path string) (map[string]string, string, error) {
		var kept struct {
			Version      string            `json:"version"`
			Dependencies map[string]string `json:"dependencies"`
		}
		data, err := os.ReadFile(filepath.Join(path, "package.json"))
		if err == nil {
			err = json.Unmarshal(data, &kept)
		}
		return kept.Dependencies, kept.Version, err
	}
	add = func(name string) error {
		if seen[name] {
			return nil
		}
		seen[name] = true
		folder := filepath.Join(t.root, "node_modules", filepath.FromSlash(name))
		needs, version, err := read(folder)
		if err != nil {
			return err
		}
		work, err := notices.From(name, version, folder)
		if err != nil {
			return err
		}
		works = append(works, work)
		for need := range needs {
			if err := add(need); err != nil {
				return err
			}
		}
		return nil
	}
	needs, _, err := read(filepath.Join(t.root, "apps", "desktop", "frontend"))
	if err != nil {
		return nil, err
	}
	for name := range needs {
		if err := add(name); err != nil {
			return nil, err
		}
	}
	for name, file := range map[string]string{"Newsreader, a typeface": "OFL-Newsreader.txt", "Public Sans, a typeface": "OFL-PublicSans.txt"} {
		text, err := os.ReadFile(filepath.Join(t.root, "apps", "desktop", "frontend", "src", "assets", "fonts", file))
		if err != nil {
			return nil, err
		}
		works = append(works, notices.Work{Name: name, Licence: strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n"))})
	}
	return works, nil
}

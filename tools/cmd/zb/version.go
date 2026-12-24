package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var versionPattern = regexp.MustCompile(`const Number = "(\d+\.\d+\.\d+)"`)

func (t *tool) versionFile() string {
	return filepath.Join(t.root, "core", "version", "version.go")
}

// version is the one number everything that ships carries.
func (t *tool) version() (string, error) {
	source, err := os.ReadFile(t.versionFile())
	if err != nil {
		return "", err
	}
	match := versionPattern.FindSubmatch(source)
	if match == nil {
		return "", errors.New("core/version/version.go names no version")
	}
	return string(match[1]), nil
}

// changeVersion writes another number where it is kept, and in the packages of
// the web parts, which have to carry one of their own.
func (t *tool) changeVersion(args []string) error {
	if len(args) != 1 || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(args[0]) {
		return errors.New(`give the version as "zb version 0.2.0"`)
	}
	source, err := os.ReadFile(t.versionFile())
	if err != nil {
		return err
	}
	changed := versionPattern.ReplaceAll(source, []byte(fmt.Sprintf(`const Number = "%s"`, args[0])))
	if err := os.WriteFile(t.versionFile(), changed, 0o644); err != nil {
		return err
	}
	return t.in(".").run("npm", "version", args[0], "--workspaces", "--include-workspace-root", "--no-git-tag-version", "--allow-same-version")
}

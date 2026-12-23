package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// setup looks at the tools this computer has and fetches what the lockfiles
// name. It installs no tool itself: it says what is missing and where it is.
func (t *tool) setup() error {
	missing := 0
	say := func(name, found, needed string, ok bool) {
		mark := "ok     "
		if !ok {
			mark, missing = "MISSING", missing+1
		}
		fmt.Printf("  %s  %-10s %-14s %s\n", mark, name, found, needed)
	}
	here := t.in(".")
	fmt.Println("Tools")
	say("Go", strings.TrimPrefix(runtime.Version(), "go"), "1.26; it fetches the exact version go.work names", strings.HasPrefix(runtime.Version(), "go1.26"))
	node, _ := here.output("node", "--version")
	say("Node.js", node, "24, from https://nodejs.org", strings.HasPrefix(node, "v24."))
	java, _ := t.in(".", t.androidEnvironment()...).output("java", "-version")
	version := javaVersion(java)
	if version == 0 && len(t.androidEnvironment()) > 0 {
		version = 21 // Android Studio's own, found by its folder.
	}
	say("Java", strconv.Itoa(version), "17 to 21, only for the phone app; Android Studio brings one", version >= 17 && version <= 21)
	if runtime.GOOS == "linux" {
		_, err := here.output("pkg-config", "--exists", "gtk4", "webkitgtk-6.0")
		say("GTK", "", "libgtk-4-dev and libwebkitgtk-6.0-dev, only for the desktop", err == nil)
	}
	if missing > 0 {
		fmt.Println("What is missing is needed only for the parts that name it.")
	}
	steps := []func() error{func() error { return here.run("npm", "ci") }}
	for _, module := range []string{"core", "apps/server", "apps/desktop", "tools"} {
		steps = append(steps, func() error { return t.in(module).run("go", "mod", "download") })
	}
	if err := each(steps...); err != nil {
		return err
	}
	fmt.Println("Ready. Next: go -C tools run ./cmd/zb check")
	return nil
}

var javaPattern = regexp.MustCompile(`version "(\d+)`)

func javaVersion(output string) int {
	match := javaPattern.FindStringSubmatch(output)
	if match == nil {
		return 0
	}
	version, _ := strconv.Atoi(match[1])
	return version
}

var versionPattern = regexp.MustCompile(`const Number = "(\d+\.\d+\.\d+)"`)

// version is the one number everything that ships carries.
func (t *tool) version() (string, error) {
	source, err := os.ReadFile(filepath.Join(t.root, "core", "version", "version.go"))
	if err != nil {
		return "", err
	}
	match := versionPattern.FindSubmatch(source)
	if match == nil {
		return "", errors.New("core/version/version.go names no version")
	}
	return string(match[1]), nil
}

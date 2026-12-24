// Command zb is ZeitBoard's one developer command, the same on Windows and
// Linux. From the repository:
//
//	go -C tools run ./cmd/zb check
//
// It needs Go, Node.js and, for the phone app, a JDK. "zb setup" says which of
// them is missing.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"non24.app/tools/internal/repo"
)

const usage = `ZeitBoard's developer command.

  go -C tools run ./cmd/zb COMMAND [PART...]

  setup               check the tools you have, and fetch what the lockfiles name
  check  [PART...]    format, lint, types, vet and every test
  test   [PART...]    the tests alone
  build  WHAT...      desktop, server, android, setup, appimage or notices
  dev    PART         run a part while you work on it: desktop, server or android
                      (desktop --browser serves the real app at 127.0.0.1:34115)
  fixtures            write the synthetic fixtures again
  version  NUMBER     give everything that ships another version

  Parts: contracts, core, server, desktop, web, android. Without one, all of them.
`

type tool struct {
	root   string
	failed []string
}

func main() {
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	root, err := repo.Root()
	if err != nil {
		fail(err)
	}
	t := &tool{root: root}
	command, rest := flag.Arg(0), flag.Args()[1:]
	switch command {
	case "setup":
		err = t.setup()
	case "check", "test":
		err = t.verify(command == "check", rest)
	case "build":
		err = t.build(rest)
	case "dev":
		err = t.dev(rest)
	case "version":
		err = t.changeVersion(rest)
	case "fixtures":
		err = t.in("tools").run("go", "run", "./cmd/genfixtures")
	case "help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("there is no %q; run zb without anything to see what there is", command)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "zb:", err)
	os.Exit(1)
}

// place is a folder of the repository to run something in.
type place struct {
	folder string
	env    []string
}

func (t *tool) in(folder string, env ...string) place {
	return place{folder: filepath.Join(t.root, filepath.FromSlash(folder)), env: env}
}

func (p place) command(name string, args ...string) *exec.Cmd {
	// npm and Gradle are scripts on Windows, which only the shell can start.
	if path, err := exec.LookPath(name); err == nil {
		name = path
	}
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = p.folder, append(os.Environ(), p.env...)
	return cmd
}

func (p place) run(name string, args ...string) error {
	fmt.Println("·", strings.Join(append([]string{name}, args...), " "))
	cmd := p.command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func (p place) output(name string, args ...string) (string, error) {
	out, err := p.command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

var parts = []string{"contracts", "core", "server", "desktop", "web", "android"}

func chosen(names []string) ([]string, error) {
	if len(names) == 0 || slices.Contains(names, "all") {
		return parts, nil
	}
	for _, name := range names {
		if !slices.Contains(parts, name) {
			return nil, fmt.Errorf("there is no part %q; the parts are %s", name, strings.Join(parts, ", "))
		}
	}
	return names, nil
}

// each runs every step, so that one failure does not hide the next, and then
// says which failed.
func each(steps ...func() error) error {
	var failures []error
	for _, step := range steps {
		if err := step(); err != nil {
			fmt.Fprintln(os.Stderr, "zb:", err)
			failures = append(failures, err)
		}
	}
	if len(failures) == 0 {
		return nil
	}
	return errors.Join(failures...)
}

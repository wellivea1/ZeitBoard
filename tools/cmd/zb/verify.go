package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// verify checks the parts named. A part's own tests always run; "check" adds
// formatting, vet, lint and types.
func (t *tool) verify(everything bool, names []string) error {
	list, err := chosen(names)
	if err != nil {
		return err
	}
	steps := map[string]func(bool) error{
		"contracts": t.verifyContracts, "core": t.goModule("core"), "server": t.goModule("apps/server"),
		"desktop": t.goModule("apps/desktop"), "web": t.verifyWeb, "android": t.verifyAndroid,
	}
	run := make([]func() error, 0, len(list))
	for _, name := range list {
		run = append(run, func() error { return steps[name](everything) })
	}
	return each(run...)
}

func (t *tool) verifyContracts(everything bool) error {
	tools := t.in("tools")
	steps := []func() error{
		func() error { return tools.run("go", "run", "./cmd/genfixtures", "-check") },
		func() error { return tools.run("go", "run", "./cmd/validatecontracts") },
		func() error { return tools.run("go", "test", "-count=1", "./...") },
	}
	if everything {
		steps = append(steps, func() error { return t.formatted("tools") }, func() error { return tools.run("go", "vet", "./...") })
	}
	return each(steps...)
}

func (t *tool) goModule(folder string) func(bool) error {
	return func(everything bool) error {
		module := t.in(folder)
		steps := []func() error{func() error { return module.run("go", "test", "./...") }}
		if everything {
			steps = append(steps, func() error { return t.formatted(folder) }, func() error { return module.run("go", "vet", "./...") })
		}
		return each(steps...)
	}
}

// formatted says which Go files gofmt would change. Folders that start with a
// dot or an underscore are nobody's source, as Go's own tools have it.
func (t *tool) formatted(folder string) error {
	var files []string
	base := filepath.Join(t.root, filepath.FromSlash(folder))
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != base && (strings.HasPrefix(entry.Name(), ".") || strings.HasPrefix(entry.Name(), "_") || entry.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	const batch = 200 // Windows limits how long a command line may be.
	var changed []string
	for start := 0; start < len(files); start += batch {
		out, err := t.in(".").output("gofmt", append([]string{"-l"}, files[start:min(start+batch, len(files))]...)...)
		if err != nil {
			return errors.New("gofmt: " + out)
		}
		if out != "" {
			changed = append(changed, out)
		}
	}
	if len(changed) > 0 {
		return errors.New("run gofmt -w on:\n" + strings.Join(changed, "\n"))
	}
	return nil
}

func (t *tool) verifyWeb(everything bool) error {
	if everything {
		return t.in(".").run("npm", "run", "check:web")
	}
	return t.in(".").run("npm", "run", "test")
}

func (t *tool) verifyAndroid(everything bool) error {
	if everything {
		return t.gradle("testDebugUnitTest", "lintDebug", "assembleDebug")
	}
	return t.gradle("testDebugUnitTest")
}

// gradle runs the project's own wrapper, which fetches the Gradle it names.
func (t *tool) gradle(tasks ...string) error {
	wrapper := "./gradlew"
	if runtime.GOOS == "windows" {
		wrapper = "gradlew.bat"
	}
	wrapper = filepath.Join(t.root, "apps", "android", wrapper)
	return t.in("apps/android", t.androidEnvironment()...).run(wrapper, append([]string{"--no-daemon"}, tasks...)...)
}

// androidEnvironment points at the SDK and the JDK that Android Studio brings,
// when nothing else is set.
func (t *tool) androidEnvironment() []string {
	var env []string
	if os.Getenv("ANDROID_HOME") == "" {
		for _, sdk := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Android", "Sdk"), filepath.Join(os.Getenv("HOME"), "Android", "Sdk")} {
			if info, err := os.Stat(sdk); err == nil && info.IsDir() {
				env = append(env, "ANDROID_HOME="+sdk)
				break
			}
		}
	}
	if _, err := exec.LookPath("java"); err != nil && os.Getenv("JAVA_HOME") == "" {
		for _, jdk := range []string{`C:\Program Files\Android\Android Studio\jbr`, "/opt/android-studio/jbr"} {
			if info, err := os.Stat(jdk); err == nil && info.IsDir() {
				env = append(env, "JAVA_HOME="+jdk)
				break
			}
		}
	}
	return env
}

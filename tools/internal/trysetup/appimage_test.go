//go:build linux

package trysetup

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	appImage     = "ZeitBoard-x86_64.AppImage"
	menuEntry    = ".local/share/applications/io.github.wellivea1.ZeitBoard.desktop"
	deskPatience = 60 * time.Second
)

// desk is somebody's account with a screen: a home folder of the test's own, so
// everything started there can be told apart, and everything left behind seen.
type desk struct {
	t    *testing.T
	home string
}

func newDesk(t *testing.T) desk {
	download := filepath.Join(folder(t), appImage)
	if _, err := os.Stat(download); err != nil {
		t.Skipf("there is no %s to try", appImage)
	}
	if os.Getenv("DISPLAY") == "" {
		t.Fatal("this needs a screen, such as Xvfb with a window manager, and a message bus")
	}
	d := desk{t: t, home: t.TempDir()}
	d.download()
	t.Cleanup(func() {
		for _, id := range d.running() {
			if process, err := os.FindProcess(id); err == nil {
				_ = process.Kill()
			}
		}
		d.until("ending everything", func() bool { return len(d.running()) == 0 })
	})
	return d
}

func (d desk) path(name string) string { return filepath.Join(d.home, name) }

func (d desk) there(name string) bool {
	_, err := os.Stat(d.path(name))
	return err == nil
}

// download puts the file where a browser would.
func (d desk) download() {
	d.t.Helper()
	data, err := os.ReadFile(filepath.Join(folder(d.t), appImage))
	if err == nil {
		err = os.MkdirAll(d.path("Downloads"), 0o755)
	}
	if err == nil {
		err = os.WriteFile(d.path("Downloads/"+appImage), data, 0o755)
	}
	if err != nil {
		d.t.Fatal(err)
	}
}

func (d desk) command(program string, args ...string) *exec.Cmd {
	if !filepath.IsAbs(program) {
		program = d.path(program)
	}
	command := exec.Command(program, args...)
	command.Dir = d.home
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); name != "HOME" && (!strings.HasPrefix(name, "XDG_") || name == "XDG_RUNTIME_DIR") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "HOME="+d.home, "GDK_BACKEND=x11")
	return command
}

// open starts a program that goes on.
func (d desk) open(program string, args ...string) {
	d.t.Helper()
	command := d.command(program, args...)
	said, err := os.CreateTemp(d.t.TempDir(), "said")
	if err != nil {
		d.t.Fatal(err)
	}
	command.Stdout, command.Stderr = said, said
	if err := command.Start(); err != nil {
		d.t.Fatal(err)
	}
	go func() { _ = command.Wait() }()
	d.t.Cleanup(func() {
		if d.t.Failed() {
			words, _ := os.ReadFile(said.Name())
			d.t.Logf("%s said:\n%s", filepath.Base(program), words)
		}
		_ = said.Close()
	})
}

// run starts a program, waits, and gives its exit code.
func (d desk) run(program string, args ...string) int {
	d.t.Helper()
	command := d.command(program, args...)
	said, err := command.CombinedOutput()
	var ended *exec.ExitError
	if err != nil && !errors.As(err, &ended) {
		d.t.Fatalf("%s: %v", filepath.Base(program), err)
	}
	d.t.Logf("%s %s ended with %d %s", filepath.Base(program), strings.Join(args, " "), command.ProcessState.ExitCode(), said)
	return command.ProcessState.ExitCode()
}

func (d desk) until(what string, holds func() bool) {
	d.t.Helper()
	for deadline := time.Now().Add(deskPatience); !holds(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			for _, id := range d.running() {
				args, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(id), "cmdline"))
				d.t.Logf("still running: %d %s", id, strings.ReplaceAll(string(args), "\x00", " "))
			}
			d.t.Fatalf("%s did not happen", what)
		}
	}
}

// running are the processes of this home, the web view's included.
func (d desk) running() []int {
	folders, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		d.t.Fatal(err)
	}
	var found []int
	for _, folder := range folders {
		environment, _ := os.ReadFile(filepath.Join(folder, "environ"))
		if strings.Contains("\x00"+string(environment), "\x00HOME="+d.home+"\x00") {
			id, _ := strconv.Atoi(filepath.Base(folder))
			found = append(found, id)
		}
	}
	return found
}

// window is the visible window of ZeitBoard that has this width, or "".
func (d desk) window(width string) string {
	said, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^ZeitBoard$").Output()
	for _, id := range strings.Fields(string(said)) {
		size, _ := exec.Command("xdotool", "getwindowgeometry", "--shell", id).Output()
		if strings.Contains(string(size), "\nWIDTH="+width+"\n") {
			return id
		}
	}
	return ""
}

const (
	asks  = "620"  // the small window that offers to add ZeitBoard
	opens = "1180" // ZeitBoard itself
)

// choose clicks on a place of the small window, until something came of it. A
// page that did not draw takes no click.
func (d desk) choose(x, y string, came func() bool) {
	d.t.Helper()
	d.until("the small window", func() bool { return d.window(asks) != "" })
	d.until("a click", func() bool {
		if window := d.window(asks); window != "" {
			_ = exec.Command("xdotool", "mousemove", "--window", window, x, y, "click", "1").Run()
			time.Sleep(time.Second)
		}
		return came()
	})
}

// status asks ZeitBoard how it is, the way an assistant's program does.
func (d desk) status() string {
	command := d.command(".local/bin/ZeitBoard.AppImage", "--assistant")
	command.Stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"try","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_status","arguments":{}}}
`)
	said, _ := command.Output()
	return string(said)
}

func (d desk) quit(program string) {
	d.t.Helper()
	if code := d.run(program, "--quit"); code != 3 {
		d.t.Fatalf("telling the one that runs to end gave %d", code)
	}
	d.until("ending", func() bool { return len(d.running()) == 0 })
}

func TestTheAppImageAddsItselfAndIsRemoved(t *testing.T) {
	d := newDesk(t)
	const added = ".local/bin/ZeitBoard.AppImage"
	d.open("Downloads/" + appImage)
	d.choose("560", "365", func() bool { return d.there(added) })
	d.until("opening from there", func() bool { return d.window(opens) != "" })
	if d.there("Downloads/" + appImage) {
		t.Error("the download is still there")
	}
	entry, err := os.ReadFile(d.path(menuEntry))
	if err != nil || !regexp.MustCompile(`(?m)^Exec=.*/\.local/bin/ZeitBoard\.AppImage$`).Match(entry) {
		t.Errorf("in the menu: %v\n%s", err, entry)
	}
	d.until("answering an assistant", func() bool { return strings.Contains(d.status(), `\"running\":true`) })
	d.quit(added)

	// Started at sign-in it waits without a window, and opening it again shows it.
	// A launcher can have SIGTERM blocked. Even then the AppImage mount
	// must go away when its window and web view have finished.
	d.open("/usr/bin/env", "--block-signal=TERM", d.path(added), "--background")
	d.until("waiting in the background", func() bool { return strings.Contains(d.status(), `\"running\":true`) })
	time.Sleep(3 * time.Second)
	if d.window(opens) != "" {
		t.Error("in the background it shows its window")
	}
	d.open(added)
	d.until("showing itself", func() bool { return d.window(opens) != "" })

	// The same file once more takes the place of the one that runs.
	before, err := os.Stat(d.path(added))
	if err != nil {
		t.Fatal(err)
	}
	d.download()
	d.open("Downloads/" + appImage)
	d.choose("560", "365", func() bool {
		now, err := os.Stat(d.path(added))
		return err == nil && !os.SameFile(before, now)
	})
	d.until("opening again", func() bool { return d.window(asks) == "" && d.window(opens) != "" })
	d.quit(added)
	if again := d.run(added, "--quit"); again != 0 {
		t.Errorf("with none that runs, ending it gave %d", again)
	}

	// Removing keeps the records unless told otherwise.
	const records = ".local/share/zeitboard/zeitboard-desktop.db"
	if code := d.run(added, "--forget"); code != 0 || d.there(added) || d.there(menuEntry) || !d.there(records) {
		t.Fatalf("removing gave %d. The file is there: %v, the entry: %v, the records: %v", code, d.there(added), d.there(menuEntry), d.there(records))
	}
	d.download()
	if code := d.run("Downloads/"+appImage, "--forget", "--delete-records"); code != 0 {
		t.Fatalf("deleting the records gave %d", code)
	}
	err = filepath.WalkDir(d.home, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && strings.Contains(strings.ToLower(filepath.Base(path)), "zeitboard") && filepath.Base(path) != appImage {
			t.Errorf("%s was left behind", strings.TrimPrefix(path, d.home))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheAppImageCanBeOpenedAsItIs(t *testing.T) {
	d := newDesk(t)
	d.open("Downloads/" + appImage)
	d.choose("125", "365", func() bool { return d.window(asks) == "" })
	d.until("opening", func() bool { return d.window(opens) != "" })
	if !d.there("Downloads/"+appImage) || d.there(".local/bin") || d.there(menuEntry) {
		t.Fatal("it was added all the same")
	}
	d.quit("Downloads/" + appImage)
}

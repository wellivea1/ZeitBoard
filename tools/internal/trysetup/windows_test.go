//go:build windows

package trysetup

import (
	"crypto/tls"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	uninstalls   = `Software\Microsoft\Windows\CurrentVersion\Uninstall\`
	appKey       = uninstalls + `{6A1B0E6B-6F0E-4E0B-9C55-2D7E1D4C9A31}_is1`
	serverKey    = uninstalls + `{0F6C7C39-7B0B-4B0F-8F63-5A5E0B8D1F72}_is1`
	firewallKey  = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`
	laterVersion = "99.0.0"
	patience     = 90 * time.Second
)

type computer struct {
	t                   *testing.T
	setup, later        string
	app, records, start string
}

// run starts a program, waits, and gives its exit code.
func (c computer) run(program string, args ...string) int {
	c.t.Helper()
	command := exec.Command(program, args...)
	said, err := command.CombinedOutput()
	var ended *exec.ExitError
	if err != nil && !errors.As(err, &ended) {
		c.t.Fatalf("%s: %v", filepath.Base(program), err)
	}
	c.t.Logf("%s %s ended with %d %s", filepath.Base(program), strings.Join(args, " "), command.ProcessState.ExitCode(), said)
	return command.ProcessState.ExitCode()
}

// asAdministrator starts a program the way ZeitBoard does itself for the
// firewall's question. On a runner there is nobody to answer one, nor is it asked.
func (c computer) asAdministrator(program string, args ...string) {
	c.t.Helper()
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(program)
	arguments, _ := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err := windows.ShellExecute(0, verb, file, arguments, nil, windows.SW_HIDE); err != nil {
		c.t.Fatal(err)
	}
}

// quietly runs a setup file without its window, which is all a runner has.
func (c computer) quietly(setup string, args ...string) {
	c.t.Helper()
	log := filepath.Join(c.t.TempDir(), "setup.log")
	if code := c.run(setup, append([]string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/LOG=" + log}, args...)...); code != 0 {
		said, _ := os.ReadFile(log)
		c.t.Fatalf("setup ended with %d:\n%s", code, said)
	}
}

func (c computer) until(what string, holds func() bool) {
	c.t.Helper()
	for deadline := time.Now().Add(patience); !holds(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			c.t.Fatalf("%s did not happen", what)
		}
	}
}

func there(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func value(root registry.Key, path, name string) string {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer key.Close()
	text, _, _ := key.GetStringValue(name)
	return text
}

// letIn counts the firewall's rules for a program.
func letIn(t *testing.T, program string) int {
	t.Helper()
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, firewallKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, name := range names {
		if rule, _, err := key.GetStringValue(name); err == nil && strings.Contains(strings.ToLower(rule), strings.ToLower("|App="+program+"|")) {
			count++
		}
	}
	return count
}

func (c computer) processes(name string) string {
	said, err := exec.Command("tasklist", "/fo", "csv", "/nh", "/fi", "imagename eq "+name).Output()
	if err != nil {
		c.t.Fatal(err)
	}
	if fields := strings.Split(string(said), `","`); len(fields) > 1 {
		return fields[1]
	}
	return ""
}

func newComputer(t *testing.T) computer {
	files := folder(t)
	c := computer{
		t: t, setup: filepath.Join(files, "ZeitBoard-Setup.exe"), later: filepath.Join(files, "later", "ZeitBoard-Setup.exe"),
		app: filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "ZeitBoard"), records: filepath.Join(os.Getenv("APPDATA"), "ZeitBoard"),
		start: filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "ZeitBoard.lnk"),
	}
	if there(c.app) || there(c.records) {
		t.Fatal("this computer has a ZeitBoard already: it is not one to throw away")
	}
	return c
}

func (c computer) program() string { return filepath.Join(c.app, "ZeitBoard.exe") }

func (c computer) remove(args ...string) {
	c.t.Helper()
	if code := c.run(filepath.Join(c.app, "uninstall", "unins000.exe"), append([]string{"/VERYSILENT", "/SUPPRESSMSGBOXES"}, args...)...); code != 0 {
		c.t.Fatalf("removing ended with %d", code)
	}
	// Its last step is another process, which deletes the first one's file.
	c.until("removing", func() bool { return !there(c.app) && value(registry.CURRENT_USER, appKey, "DisplayVersion") == "" })
	if there(c.start) || c.processes("ZeitBoard.exe") != "" {
		c.t.Fatal("removing left something running or in the Start menu")
	}
}

func TestZeitBoardIsInstalledUpdatedAndRemoved(t *testing.T) {
	c := newComputer(t)
	c.quietly(c.setup)
	version := value(registry.CURRENT_USER, appKey, "DisplayVersion")
	if version == "" || version == laterVersion || !there(c.program()) || !there(c.start) {
		t.Fatalf("installed as %q", version)
	}
	for _, name := range []string{"zeitboard-local-mcp.exe", "Licence.txt", "Third-party notices.txt"} {
		if !there(filepath.Join(c.app, name)) {
			t.Errorf("%s is missing", name)
		}
	}
	// It opens, and makes the records.
	if err := exec.Command(c.program()).Start(); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(c.records, "zeitboard-desktop.db")
	c.until("opening", func() bool { return there(database) && there(filepath.Join(c.records, "local-agent.json")) })
	time.Sleep(3 * time.Second)
	before := c.processes("ZeitBoard.exe")
	if before == "" {
		t.Fatal("it opened and ended again")
	}

	// A newer file closes it, replaces it and opens it again.
	c.quietly(c.later)
	if got := value(registry.CURRENT_USER, appKey, "DisplayVersion"); got != laterVersion {
		t.Fatalf("after the update it is %q", got)
	}
	c.until("opening again", func() bool { after := c.processes("ZeitBoard.exe"); return after != "" && after != before })
	// An older one changes nothing.
	if code := c.run(c.setup, "/VERYSILENT", "/SUPPRESSMSGBOXES"); code == 0 {
		t.Fatal("an older setup file went in over a newer one")
	}
	if got := value(registry.CURRENT_USER, appKey, "DisplayVersion"); got != laterVersion {
		t.Fatalf("after an older file it is %q", got)
	}

	// Removing gives back what Windows was told, and keeps the records.
	c.asAdministrator(c.program(), "--let-devices-in")
	c.until("letting devices in", func() bool { return letIn(t, c.program()) == 2 })
	c.remove()
	if !there(database) || letIn(t, c.program()) != 0 {
		t.Fatalf("after removing, the records are there: %v, and the firewall has %d rules", there(database), letIn(t, c.program()))
	}

	// Only the app, with the records of before. This time they go as well.
	c.quietly(c.setup, "/RUNS=app")
	if chosen, err := os.ReadFile(filepath.Join(c.app, "installed.json")); err != nil || strings.TrimSpace(string(chosen)) != `{"runs":"app"}` {
		t.Fatalf("it is set up to run %q, %v", chosen, err)
	}
	c.remove("/RECORDS=delete")
	c.until("deleting the records", func() bool { return !there(c.records) })
}

func TestTheServerIsInstalledUpdatedAndRemoved(t *testing.T) {
	c := newComputer(t)
	folder := filepath.Join(os.Getenv("ProgramW6432"), "ZeitBoard Server")
	program, kept := filepath.Join(folder, "zeitboardd.exe"), filepath.Join(os.Getenv("ProgramData"), "ZeitBoard")
	answers := func() bool {
		conn, err := tls.Dial("tcp", "127.0.0.1:47115", &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // Whether it answers.
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}
	remove := func(args ...string) {
		t.Helper()
		if code := c.run(filepath.Join(folder, "uninstall", "unins000.exe"), append([]string{"/VERYSILENT", "/SUPPRESSMSGBOXES"}, args...)...); code != 0 {
			t.Fatalf("removing ended with %d", code)
		}
		c.until("removing", func() bool { return !there(folder) })
		if answers() || letIn(t, program) != 0 || value(registry.LOCAL_MACHINE, serverKey, "DisplayVersion") != "" {
			t.Fatal("removing left something behind")
		}
	}

	c.quietly(c.setup, "/RUNS=server")
	if there(c.app) {
		t.Fatal("the app was installed too")
	}
	if !answers() || letIn(t, program) != 2 {
		t.Fatalf("it answers: %v, with %d rules in the firewall", answers(), letIn(t, program))
	}
	// An administrator beside it gets a code, without the service's own key.
	shown := filepath.Join(t.TempDir(), "shown")
	if err := os.Mkdir(shown, 0o700); err != nil {
		t.Fatal(err)
	}
	c.asAdministrator(program, "pair", "-into", shown)
	words := filepath.Join(shown, "code.txt")
	c.until("showing a code", func() bool { return there(words) || there(filepath.Join(shown, "problem.txt")) })
	if said, err := os.ReadFile(words); err != nil || len(strings.Split(string(said), "\r\n")[0]) != len("0000 0000 0000 0000") {
		problem, _ := os.ReadFile(filepath.Join(shown, "problem.txt"))
		t.Fatalf("the code is %q, %v: %s", said, err, problem)
	}
	// It ends by itself with the folder, or the program could not be replaced.
	c.until("taking the code away", func() bool { return os.RemoveAll(shown) == nil })

	c.quietly(c.later, "/RUNS=server")
	if got := value(registry.LOCAL_MACHINE, serverKey, "DisplayVersion"); got != laterVersion || !answers() {
		t.Fatalf("after the update it is %q, and answers: %v", got, answers())
	}
	remove()
	if !there(kept) {
		t.Fatal("what it keeps went with it")
	}
	c.quietly(c.setup, "/RUNS=server")
	remove("/RECORDS=delete")
	if there(kept) {
		t.Fatal("what it kept is still there")
	}
}

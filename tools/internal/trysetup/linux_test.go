//go:build linux

package trysetup

import (
	"bufio"
	"crypto/tls"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	installed = "/usr/local/bin/zeitboardd"
	unit      = "/etc/systemd/system/zeitboardd.service"
	kept      = "/var/lib/zeitboard"
)

// asRoot runs a command with sudo, which a runner allows without a password.
func asRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	said, err := exec.Command("sudo", args...).CombinedOutput()
	t.Logf("%s: %v %s", strings.Join(args, " "), err, said)
	return string(said), err
}

func must(t *testing.T, args ...string) string {
	t.Helper()
	said, err := asRoot(t, args...)
	if err != nil {
		t.FailNow()
	}
	return said
}

// accounts are those the server's program runs as.
func accounts(t *testing.T) []string {
	t.Helper()
	said, err := exec.Command("ps", "-o", "user:20=", "-C", "zeitboardd").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(said))
}

// identity is the certificate the server shows, or "" when it does not answer.
func identity() string {
	conn, err := tls.Dial("tcp", "127.0.0.1:47115", &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // Which one it shows.
	if err != nil {
		return ""
	}
	defer conn.Close()
	return string(conn.ConnectionState().PeerCertificates[0].Raw)
}

func there(path string) bool {
	return exec.Command("sudo", "test", "-e", path).Run() == nil
}

func TestTheServerIsSetUpUpdatedAndRemoved(t *testing.T) {
	program := filepath.Join(folder(t), "zeitboardd")
	if _, err := os.Stat(program); err != nil {
		t.Skip("there is no zeitboardd to try")
	}
	if there(kept) || there(unit) {
		t.Fatal("this computer has a ZeitBoard server already: it is not one to throw away")
	}
	if said, err := exec.Command(program, "setup").CombinedOutput(); err == nil || !strings.Contains(string(said), "Put sudo in front") {
		t.Fatalf("without rights: %v %s", err, said)
	}
	must(t, program, "setup")
	first := identity()
	if first == "" {
		t.Fatal("it does not answer")
	}
	if running := accounts(t); !slices.Equal(running, []string{"zeitboard"}) {
		t.Fatalf("it runs as %q", running)
	}

	// Showing a code works beside the running server, as the server's own account.
	pairing := exec.Command("sudo", installed, "pair")
	shown, err := pairing.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := pairing.Start(); err != nil {
		t.Fatal(err)
	}
	stuck := time.AfterFunc(30*time.Second, func() { _, _ = asRoot(t, "pkill", "-INT", "-f", installed+" pair") })
	code := regexp.MustCompile(`^\s+[0-9A-Z]{4}( [0-9A-Z]{4}){3}$`)
	found, lines := false, bufio.NewScanner(shown)
	for !found && lines.Scan() {
		found = code.MatchString(lines.Text())
	}
	if !found {
		t.Fatal("no code was shown")
	}
	if running := accounts(t); !slices.Equal(running, []string{"zeitboard", "zeitboard"}) {
		t.Errorf("with a code shown, it runs as %q", running)
	}
	stuck.Stop()
	must(t, "pkill", "-INT", "-f", installed+" pair")
	for lines.Scan() { // Until it has ended.
	}
	_ = pairing.Wait()

	// Set up again it is updated, and stays the server its devices know.
	must(t, program, "setup")
	if identity() != first {
		t.Fatal("after an update it is another server")
	}
	must(t, installed, "remove")
	if identity() != "" || there(unit) || there(installed) {
		t.Fatal("removing left it running")
	}
	if !there(kept + "/config.json") {
		t.Fatal("what it keeps went with it")
	}
	must(t, program, "setup")
	if identity() != first {
		t.Fatal("set up again over what it kept, it is another server")
	}
	must(t, installed, "remove", "--delete-records")
	if _, err := user.Lookup("zeitboard"); err == nil || there(kept) {
		t.Fatalf("deleting left something: %v", err)
	}
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Fatalf("the folder: %v", err)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/version"
	"non24.app/server/internal/daemon"
)

// serving runs a server on one port of this computer, and gives its
// configuration.
func serving(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	if err := os.WriteFile(filepath.Join(dir, "key"), []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	data, err := json.Marshal(map[string]string{"listenAddress": address, "dataDir": "data", "dataKeyFile": "key"})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.json")
	if err := os.WriteFile(config, data, 0o600); err != nil {
		t.Fatal(err)
	}
	stop, done := make(chan struct{}), make(chan error, 1)
	go func() { done <- daemon.Serve(config, stop) }()
	t.Cleanup(func() {
		close(stop)
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if conn, err := net.Dial("tcp4", address); err == nil {
			_ = conn.Close()
			return config
		}
		if time.Now().After(deadline) {
			t.Fatal("the server does not answer")
		}
	}
}

type screen struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (s *screen) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.Write(data)
}

// shows waits for a pattern, and gives the last match of it.
func (s *screen) shows(t *testing.T, pattern string) string {
	t.Helper()
	looking := regexp.MustCompile(pattern)
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		s.mu.Lock()
		found := looking.FindAllString(s.text.String(), -1)
		s.mu.Unlock()
		if len(found) > 0 {
			return found[len(found)-1]
		}
	}
	t.Fatalf("the screen never shows %s", pattern)
	return ""
}

const grouped = `[0-9A-Z]{4}(?: [0-9A-Z]{4}){3}`

func join(t *testing.T, config, code, label string) {
	t.Helper()
	data, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	var kept struct {
		ListenAddress string `json:"listenAddress"`
	}
	if err := json.Unmarshal(data, &kept); err != nil {
		t.Fatal(err)
	}
	host, port, err := pairing.ParseAddress(kept.ListenAddress)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := pairing.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pairing.Join(t.Context(), pairing.Link{Code: parsed, Port: port, Hosts: []string{host}}, pairing.Device{Label: label, Kind: pairing.KindPhone}); err != nil {
		t.Fatal(err)
	}
}

func TestATerminalShowsACodeUntilADeviceComes(t *testing.T) {
	config := serving(t)
	shown, done := &screen{}, make(chan error, 1)
	in, press := io.Pipe()
	go func() { done <- pairHere(t.Context(), config, in, shown) }()
	first := shown.shows(t, grouped)
	join(t, config, first, "Pixel 10")
	shown.shows(t, `Pixel 10 is connected\.`)
	if _, err := press.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); shown.shows(t, grouped) == first; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("Enter gives no other code")
		}
	}
	join(t, config, shown.shows(t, grouped), "Tablet")
	shown.shows(t, `Tablet is connected\.`)
	_ = press.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// pairHere is "zeitboardd pair" with a keyboard and a screen of its own.
func pairHere(ctx context.Context, config string, in io.Reader, out io.Writer) error {
	waiting, err := daemon.OpenPairing(ctx, config)
	if err != nil {
		return err
	}
	return showInTerminal(ctx, config, waiting, in, out)
}

func TestTheSetupFileFindsTheCodeInAFolder(t *testing.T) {
	config := serving(t)
	folder := filepath.Join(t.TempDir(), "shown")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- start(t.Context(), []string{"pair", "-config", config, "-into", folder}, io.Discard) }()
	lines := func(from string) []string {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			data, err := os.ReadFile(filepath.Join(folder, wordsFile))
			if found := strings.Split(string(data), "\r\n"); err == nil && len(found) == 4 && found[0] != from {
				return found
			}
		}
		t.Fatal("no words come")
		return nil
	}
	first := lines("")
	if !regexp.MustCompile("^"+grouped+"$").MatchString(first[0]) || !strings.HasSuffix(first[1], ", 127.0.0.1") || first[2] != "" {
		t.Fatalf("the words are %q", first)
	}
	if image, err := os.ReadFile(filepath.Join(folder, imageFile)); err != nil || !bytes.HasPrefix(image, []byte("BM")) {
		t.Fatalf("the image: %v", err)
	}
	join(t, config, first[0], "Pixel 10")
	if second := lines(first[0]); second[2] != "Pixel 10" {
		t.Fatalf("after a device came, the words are %q", second)
	}
	// It ends by itself once nobody reads it any more.
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("it goes on without its folder")
	}
}

// The page that shows the code has no terminal to read an error in either.
func TestTheSetupFileHearsWhyThereIsNoCode(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	config := filepath.Join(dir, "config.json")
	for path, content := range map[string]string{filepath.Join(dir, "key"): key, config: `{"dataDir":"data","dataKeyFile":"key"}`} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := start(t.Context(), []string{"pair", "-config", config, "-into", folder}, io.Discard); err == nil {
		t.Fatal("a server that never ran gives a code")
	}
	if said, err := os.ReadFile(filepath.Join(folder, problemFile)); err != nil || !strings.Contains(string(said), "The server has not run yet.") {
		t.Fatalf("it says %q, %v", said, err)
	}
}

func TestTheCommandsSayWhatIsWrong(t *testing.T) {
	var out bytes.Buffer
	if err := start(t.Context(), []string{"version"}, &out); err != nil || strings.TrimSpace(out.String()) != version.Number {
		t.Fatalf("version says %q, %v", out.String(), err)
	}
	if err := start(t.Context(), []string{"help"}, &out); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("help: %v", err)
	}
	if err := start(t.Context(), []string{"enrol"}, &out); err == nil || !strings.Contains(err.Error(), `There is no "enrol"`) {
		t.Fatalf("a command there is not: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "none.json")
	if err := start(t.Context(), []string{"-config", missing, "-check-config"}, &out); err == nil {
		t.Fatal("a configuration that is not there is right")
	}
	report := filepath.Join(t.TempDir(), "report.txt")
	if err := reported(report, errors.New("It did not start.")); err == nil {
		t.Fatal("a failure was swallowed")
	}
	if said, err := os.ReadFile(report); err != nil || string(said) != "It did not start." {
		t.Fatalf("the report says %q, %v", said, err)
	}
}

package daemon

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
	"non24.app/server/internal/config"
	"non24.app/server/internal/store"
)

// writeConfigAt is a configuration that answers on one port of this computer.
func writeConfigAt(t *testing.T, change map[string]any) string {
	t.Helper()
	path := writeDaemonTestConfig(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	for name, value := range change {
		settings[name] = value
	}
	if data, err = json.Marshal(settings); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// The first device of a standing server joins with a code made beside it, in
// another process than the one that answers.
func TestAStandingServerLetsItsFirstDeviceInByCode(t *testing.T) {
	path := writeConfigAt(t, map[string]any{"listenAddress": net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t)))})
	stop, ready, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() { done <- serve(path, stop, ready) }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	}
	waiting, err := OpenPairing(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(waiting.Link.Hosts) != 1 || waiting.Link.Hosts[0] != "127.0.0.1" || time.Until(waiting.ExpiresAt) < 9*time.Minute {
		t.Fatalf("the code leads to %+v until %v", waiting.Link, waiting.ExpiresAt)
	}
	joined, err := pairing.Join(t.Context(), waiting.Link, pairing.Device{Label: "HOME-PC", Kind: pairing.KindComputer})
	if err != nil {
		t.Fatal(err)
	}
	if name, err := waiting.Device(t.Context()); err != nil || name != "HOME-PC" {
		t.Fatalf("the server says %q joined, %v", name, err)
	}
	if err := waiting.Close(); err != nil {
		t.Fatal(err)
	}
	// Once more, and nobody comes: the code ends with the page that showed it.
	again, err := OpenPairing(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	link := again.Link
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := pairing.Join(t.Context(), link, pairing.Device{Label: "Late", Kind: pairing.KindPhone}); err == nil {
		t.Fatal("a code that was taken back still works")
	}
	if joined.ServerID == "" || joined.Certificate == "" {
		t.Fatalf("joined as %+v", joined)
	}
	close(stop)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestANewDeviceIsSentWhereTheServerCanBeReached(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), DatabaseName), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	named := func(names ...string) []byte {
		template := x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: names, NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		return der
	}
	for name, each := range map[string]struct {
		cfg         config.Config
		certificate []byte
		port        int
		hosts       string
	}{
		"behind a proxy":        {config.Config{ListenAddress: "127.0.0.1:8765", PublicAddress: "zeitboard.example.com:443"}, named(), 443, "zeitboard.example.com"},
		"with a public name":    {config.Config{ListenAddress: ":47115"}, named("*.example.com", "zeitboard.example.com", "shelf.local", "shelf"), 47115, "zeitboard.example.com"},
		"on one address":        {config.Config{ListenAddress: "192.168.1.40:47115"}, named(), 47115, "192.168.1.40"},
		"on every address":      {config.Config{ListenAddress: ":47115"}, named(), 47115, strings.Join(pairing.Addresses(), " ")},
		"on every address, too": {config.Config{ListenAddress: "0.0.0.0:47200"}, named(), 47200, strings.Join(pairing.Addresses(), " ")},
	} {
		host, err := newStanding(t.Context(), each.cfg, st, each.certificate)
		if err != nil {
			t.Fatal(err)
		}
		port, hosts, err := host.Expect(context.Background())
		if err != nil || port != each.port || strings.Join(hosts, " ") != each.hosts {
			t.Errorf("%s: devices are sent to %v port %d, %v", name, hosts, port, err)
		}
	}
	first, err := Self(t.Context(), st)
	if err != nil || first.ID == "" || first.Name == "" || first.Version == "" {
		t.Fatalf("the server calls itself %+v, %v", first, err)
	}
	if again, err := Self(t.Context(), st); err != nil || again != first {
		t.Fatalf("and then %+v, %v", again, err)
	}
}

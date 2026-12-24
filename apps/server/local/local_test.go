package local

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/platform/privatefile"
	"non24.app/core/tlstrust"
)

func start(t *testing.T, dir string) *Server {
	t.Helper()
	server, err := Start(t.Context(), Options{Dir: dir, Contained: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close(context.Background()) })
	return server
}

func call(t *testing.T, to pairing.Connection, method, path, body string, answer any) int {
	t.Helper()
	config, err := tlstrust.Config(to.Certificate)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: config, DisableKeepAlives: true}, Timeout: 10 * time.Second}
	request, err := http.NewRequestWithContext(t.Context(), method, to.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+to.Token)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if answer != nil {
		if err := json.NewDecoder(response.Body).Decode(answer); err != nil {
			t.Fatal(err)
		}
	}
	return response.StatusCode
}

// Nothing is typed: ZeitBoard joins its own server, and is offered the ChatGPT
// sign-in there, which stays off until someone signs in.
func TestZeitBoardJoinsItsOwnServer(t *testing.T) {
	server := start(t, filepath.Join(t.TempDir(), "server"))
	own, err := server.Connect(t.Context(), "HOME-PC")
	if err != nil {
		t.Fatal(err)
	}
	if own.ServerName != "HOME-PC" || own.ServerID == "" || !strings.HasPrefix(own.URL, "https://127.0.0.1:") {
		t.Fatalf("joined as %+v", own)
	}
	var offered struct {
		ChatGPT struct {
			Offered   bool `json:"offered"`
			Connected bool `json:"connected"`
		} `json:"chatgpt"`
	}
	if status := call(t, own, http.MethodGet, "/v1/assistant/chatgpt", "", &offered); status != http.StatusOK || !offered.ChatGPT.Offered || offered.ChatGPT.Connected {
		t.Fatalf("the ChatGPT sign-in stands at %d %+v", status, offered)
	}
	if reach := server.Reach(); reach.Open || reach.Answered {
		t.Fatalf("with no other device it answers the network: %+v", reach)
	}
	// Joining again ends the first connection: its token is lost, not shared.
	again, err := server.Connect(t.Context(), "HOME-PC")
	if err != nil {
		t.Fatal(err)
	}
	if status := call(t, own, http.MethodGet, "/v1/status", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("the earlier connection still works: %d", status)
	}
	if status := call(t, again, http.MethodGet, "/v1/status", "", nil); status != http.StatusOK {
		t.Fatalf("the new connection gives %d", status)
	}
}

func TestItKeepsItsKeysItsPortAndItsDevices(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "server")
	first := start(t, dir)
	own, err := first.Connect(t.Context(), "HOME-PC")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	second := start(t, dir)
	if second.URL() != own.URL || second.Self().ID != own.ServerID {
		t.Fatalf("it came back at %s as %+v", second.URL(), second.Self())
	}
	if status := call(t, own, http.MethodGet, "/v1/status", "", nil); status != http.StatusOK {
		t.Fatalf("after a restart ZeitBoard gets %d", status)
	}
	for _, name := range []string{"data-key.txt", "server.json", "zeitboardd.db", filepath.Join("tls", "key.pem")} {
		if access, err := privatefile.Describe(filepath.Join(dir, name)); err != nil || !access.OwnerOnly {
			t.Errorf("%s is open to others: %+v, %v", name, access, err)
		}
	}
	if err := second.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Records whose key is gone are not given a new one, which would hide them.
	if err := os.Remove(filepath.Join(dir, "data-key.txt")); err != nil {
		t.Fatal(err)
	}
	if server, err := Start(t.Context(), Options{Dir: dir, Contained: true}); err == nil {
		_ = server.Close(t.Context())
		t.Fatal("it started over records it cannot read")
	}
}

// Where a port is taken by something else, the next one is used and kept.
func TestAPortThatIsTakenIsLeftAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "server")
	first := start(t, dir)
	own, err := first.Connect(t.Context(), "HOME-PC")
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	other, err := net.Listen("tcp4", strings.TrimPrefix(own.URL, "https://"))
	if err != nil {
		t.Skip("the port went to another program")
	}
	defer other.Close()
	if second := start(t, dir); second.URL() == own.URL {
		t.Fatal("two programs answer on one port")
	}
}

// It opens for a code, goes on for the device that used it, and closes when
// that device is removed.
func TestItAnswersTheNetworkOnlyForDevices(t *testing.T) {
	server := start(t, filepath.Join(t.TempDir(), "server"))
	own, err := server.Connect(t.Context(), "HOME-PC")
	if err != nil {
		t.Fatal(err)
	}
	open := func() bool { server.mu.Lock(); defer server.mu.Unlock(); return server.open }
	var made struct {
		PairingID string `json:"pairingId"`
		Code      string `json:"code"`
	}
	if status := call(t, own, http.MethodPost, "/v1/pairings", `{"homeZoneId":"America/New_York"}`, &made); status != http.StatusCreated || !open() {
		t.Fatalf("a code gave %d, and the server is open: %v", status, open())
	}
	own.URL = server.URL() // Opening took another port here, where any will do.
	if status := call(t, own, http.MethodDelete, "/v1/pairings/"+made.PairingID, "", nil); status != http.StatusNoContent || open() {
		t.Fatalf("closing the page gave %d, and the server is open: %v", status, open())
	}
	own.URL = server.URL()
	call(t, own, http.MethodPost, "/v1/pairings", `{"homeZoneId":"America/New_York"}`, &made)
	own.URL = server.URL()
	port, err := netip.ParseAddrPort(strings.TrimPrefix(own.URL, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	code, err := pairing.Parse(made.Code)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := pairing.Join(t.Context(), pairing.Link{Code: code, Port: int(port.Port()), Hosts: []string{"127.0.0.1"}}, pairing.Device{Label: "Pixel 10", Kind: pairing.KindPhone})
	if err != nil {
		t.Fatal(err)
	}
	if phone.HomeZoneID != "America/New_York" || phone.ServerName != "HOME-PC" {
		t.Fatalf("the phone was told %+v", phone)
	}
	// This phone runs on the same computer, as an emulator does, so it needs no
	// network.
	if open() {
		t.Fatal("the network is answered for a device on this computer")
	}
}

func TestANetworkIsAnsweredOnceADeviceWasConnectedThere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "server")
	server := start(t, dir)
	home := network{prefix: netip.MustParsePrefix("192.168.1.24/24"), name: "home"}
	cafe := network{prefix: netip.MustParsePrefix("10.20.0.7/16"), name: "cafe"}
	cable := network{prefix: netip.MustParsePrefix("172.30.1.1/24")}
	phone, stranger, beside, far := netip.MustParseAddr("192.168.1.30"), netip.MustParseAddr("10.20.3.4"), netip.MustParseAddr("172.30.1.2"), netip.MustParseAddr("203.0.113.9")
	on := func(networks ...network) {
		server.mu.Lock()
		defer server.mu.Unlock()
		server.networks = networks
	}
	expect := func(until time.Time) { server.mu.Lock(); defer server.mu.Unlock(); server.expected = until }
	on(home, cable)
	if server.mayAnswer(phone) || server.mayAnswer(beside) || !server.mayAnswer(netip.MustParseAddr("127.0.0.1")) {
		t.Fatal("a network is answered before any device was connected there")
	}
	expect(time.Now().Add(time.Minute))
	if !server.mayAnswer(phone) || !server.mayAnswer(beside) || server.mayAnswer(far) {
		t.Fatal("while a code is shown, exactly the networks this computer is on are answered")
	}
	server.Joined(phone)
	server.Joined(beside)
	expect(time.Time{})
	if !server.mayAnswer(phone) || !server.mayAnswer(beside) {
		t.Fatal("a device is not answered where it was connected")
	}
	on(cafe)
	if server.mayAnswer(stranger) || server.mayAnswer(phone) {
		t.Fatal("a café is answered")
	}
	if err := server.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	server = start(t, dir)
	on(home, cable, cafe)
	if !server.mayAnswer(phone) || server.mayAnswer(stranger) {
		t.Fatal("after a restart the wrong network is answered")
	}
	if server.mayAnswer(beside) {
		t.Fatal("a network nothing can tell from another is answered for good")
	}
}

func TestTheRouterIsReadWithoutKeepingItsNumber(t *testing.T) {
	server := start(t, filepath.Join(t.TempDir(), "server"))
	server.lookAround()
	server.mu.Lock()
	first := append([]network(nil), server.networks...)
	server.mu.Unlock()
	for _, router := range routers() {
		for _, network := range first {
			if network.name != "" && strings.Contains(network.name, router) {
				t.Fatal("a router's own number is kept")
			}
		}
	}
	if len(first) == 0 {
		t.Skip("this computer is on no network")
	}
	server.lookAround()
	server.mu.Lock()
	defer server.mu.Unlock()
	for i, network := range server.networks {
		if network.name != first[i].name {
			t.Fatalf("the same network has two names")
		}
	}
}

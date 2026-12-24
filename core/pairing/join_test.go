package pairing

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"non24.app/core/tlstrust"
)

func testServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, Place) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	number, _ := strconv.Atoi(port)
	return server, Place{Host: "127.0.0.1", Port: number}
}

func answering(t *testing.T, status int, asked *[]JoinRequest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request JoinRequest
		if r.Method != http.MethodPost || r.URL.Path != "/v1/devices" || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Errorf("asked %s %s", r.Method, r.URL.Path)
		}
		*asked = append(*asked, request)
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(JoinResponse{SchemaVersion: "v1", DeviceID: "device_1", Token: "synthetic-token",
			Server: ServerSelf{ID: "00112233aabbccdd", Name: "SHELF", Version: "0.1.0"}, HomeZoneID: "America/New_York"})
	}
}

func TestJoiningGivesATokenAndTheOneCertificate(t *testing.T) {
	var asked []JoinRequest
	server, place := testServer(t, answering(t, http.StatusCreated, &asked))
	code, _ := New(server.Certificate().Raw)
	got, err := Join(context.Background(), Link{Code: code, Port: place.Port, Hosts: []string{"127.0.0.1"}}, Device{Label: "Laptop", Kind: KindComputer})
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "synthetic-token" || got.ServerName != "SHELF" || got.HomeZoneID != "America/New_York" ||
		got.URL != "https://127.0.0.1:"+strconv.Itoa(place.Port) || got.Certificate != tlstrust.Encode(server.Certificate().Raw) {
		t.Fatalf("joined as %+v", got)
	}
	if len(asked) != 1 || asked[0] != (JoinRequest{Code: string(code), Label: "Laptop", Kind: "computer"}) {
		t.Fatalf("the server was asked %+v", asked)
	}
}

// A machine in between has another certificate, and must learn nothing of the
// code: not even that there is one.
func TestAnotherServerIsNeverSentTheCode(t *testing.T) {
	var asked []JoinRequest
	_, place := testServer(t, answering(t, http.StatusCreated, &asked))
	code, _ := New([]byte("the certificate of the real one"))
	if _, err := locate(context.Background(), code, []Place{place}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another server was accepted: %v", err)
	}
	if len(asked) != 0 {
		t.Fatalf("another server was asked %+v", asked)
	}
}

func TestTheRightServerIsFoundAmongOthers(t *testing.T) {
	var asked, others []JoinRequest
	server, right := testServer(t, answering(t, http.StatusCreated, &asked))
	_, wrong := testServer(t, answering(t, http.StatusCreated, &others))
	code, _ := New(server.Certificate().Raw)
	silent := Place{Host: "127.0.0.1", Port: 1}
	found, err := locate(context.Background(), code, []Place{wrong, silent, right})
	if err != nil || found.place != right {
		t.Fatalf("found %+v, %v", found.place, err)
	}
}

func TestARefusalSaysWhatToDo(t *testing.T) {
	for status, want := range map[int]error{http.StatusForbidden: ErrCodeSpent, http.StatusTooManyRequests: ErrTooMany, http.StatusNotFound: ErrOldServer} {
		var asked []JoinRequest
		server, place := testServer(t, answering(t, status, &asked))
		code, _ := New(server.Certificate().Raw)
		if _, err := Join(context.Background(), Link{Code: code, Port: place.Port, Hosts: []string{"127.0.0.1"}}, Device{}); !errors.Is(err, want) {
			t.Errorf("%d said %v, want %v", status, err, want)
		}
	}
}

func TestAServerAnswersThoseItMayAndSaysNothingAboutThePerson(t *testing.T) {
	listen := func() *net.UDPConn {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}
	id, err := NewServerID()
	if err != nil {
		t.Fatal(err)
	}
	server, stopped := listen(), make(chan struct{})
	var allowed atomic.Bool
	allowed.Store(true)
	go func() { Answer(server, id, 47116, func(netip.Addr) bool { return allowed.Load() }); close(stopped) }()
	target := []netip.AddrPort{server.LocalAddr().(*net.UDPAddr).AddrPort()}
	places, err := find(context.Background(), listen(), target, 600*time.Millisecond)
	if err != nil || len(places) != 1 || places[0] != (Place{Host: "127.0.0.1", Port: 47116, ID: id}) {
		t.Fatalf("found %+v, %v", places, err)
	}
	// Anything that is not the question gets no answer.
	stranger := listen()
	if _, err := stranger.WriteToUDPAddrPort([]byte("hello, who are you?"), target[0]); err != nil {
		t.Fatal(err)
	}
	_ = stranger.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, _, err := stranger.ReadFromUDPAddrPort(make([]byte, 64)); err == nil {
		t.Fatalf("a stranger got %d bytes", n)
	}
	allowed.Store(false)
	if places, _ := find(context.Background(), listen(), target, 300*time.Millisecond); len(places) != 0 {
		t.Fatalf("an asker it may not answer got %+v", places)
	}
	server.Close()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("it went on answering after it was closed")
	}
}

func TestEveryNetworkIsAskedAtItsBroadcastAddress(t *testing.T) {
	targets := everyone()
	if len(targets) < 3 || targets[0].String() != "255.255.255.255:47115" {
		t.Fatalf("asking %v", targets)
	}
	for _, target := range targets {
		if !target.Addr().Is4() || target.Port() < DefaultPort || target.Port() > LastPort {
			t.Fatalf("asking %v", target)
		}
	}
}

func TestTheAddressesAreThoseOfThisComputer(t *testing.T) {
	for _, address := range Addresses() {
		if ip, err := netip.ParseAddr(address); err != nil || !ip.Is4() || ip.IsLoopback() || !validHost(address) {
			t.Errorf("another device is sent to %q", address)
		}
	}
	for _, network := range Networks() {
		if network.Interface == 0 || !network.Prefix.IsValid() {
			t.Errorf("on %+v", network)
		}
	}
}

// A server behind a public name renews its certificate, so it is known by that
// name. An address, or a name of the home network, is never vouched for.
func TestOnlyAPublicNameIsVouchedFor(t *testing.T) {
	server, _ := testServer(t, nil)
	for _, host := range []string{"192.168.1.24", "shelf.local", "shelf", "127.0.0.1", "zeitboard.example.com"} {
		if vouchedFor(host, []*x509.Certificate{server.Certificate()}) {
			t.Errorf("a certificate of its own making was vouched for as %s", host)
		}
	}
}

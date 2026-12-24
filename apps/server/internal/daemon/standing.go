package daemon

import (
	"context"
	"crypto/x509"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/version"
	"non24.app/server/internal/api"
	"non24.app/server/internal/config"
	"non24.app/server/internal/store"
)

// standing is a server on its own, which is always there for its devices.
type standing struct {
	self        pairing.ServerSelf
	certificate []byte
	port        int
	hosts       func() []string
}

var _ api.Host = (*standing)(nil)

const serverIDSetting = "server_id"

// Self is who the server says it is: a random name kept with its records, and
// the computer's own name for people.
func Self(ctx context.Context, st *store.Store) (pairing.ServerSelf, error) {
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "ZeitBoard server"
	}
	self := pairing.ServerSelf{Name: name, Version: version.Number}
	kept, found, err := st.SealedSetting(ctx, serverIDSetting)
	if err != nil {
		return self, err
	}
	if found {
		self.ID = string(kept)
		return self, nil
	}
	made, err := pairing.NewServerID()
	if err != nil {
		return self, err
	}
	self.ID = string(made)
	return self, st.PutSealedSetting(ctx, serverIDSetting, []byte(made), time.Now(), "", "")
}

func newStanding(ctx context.Context, cfg config.Config, st *store.Store, certificate []byte) (*standing, error) {
	self, err := Self(ctx, st)
	if err != nil {
		return nil, err
	}
	host := &standing{self: self, certificate: certificate, port: pairing.DefaultPort}
	listen, port, err := net.SplitHostPort(cfg.ListenAddress)
	if err != nil {
		return nil, err
	}
	if host.port, err = strconv.Atoi(port); err != nil {
		return nil, err
	}
	names := publicNames(certificate)
	switch address, _ := netip.ParseAddr(listen); {
	case cfg.PublicAddress != "":
		var public string
		if public, host.port, err = pairing.ParseAddress(cfg.PublicAddress); err != nil {
			return nil, err
		}
		host.hosts = func() []string { return []string{public} }
	case len(names) > 0:
		host.hosts = func() []string { return names }
	case listen == "" || address.IsUnspecified():
		host.hosts = pairing.Addresses
	default:
		host.hosts = func() []string { return []string{listen} }
	}
	return host, nil
}

// publicNames are the names a certificate from elsewhere was made for. A
// device that uses one of them goes on trusting the server when the
// certificate is renewed.
func publicNames(certificate []byte) []string {
	leaf, err := x509.ParseCertificate(certificate)
	if err != nil {
		return nil
	}
	var names []string
	for _, name := range leaf.DNSNames {
		if strings.Contains(name, ".") && !strings.HasPrefix(name, "*") && !strings.HasSuffix(name, ".local") {
			names = append(names, name)
		}
	}
	return names
}

func (s *standing) Self() pairing.ServerSelf { return s.self }
func (s *standing) Certificate() []byte      { return s.certificate }
func (s *standing) Expect(context.Context) (int, []string, error) {
	return s.port, s.hosts(), nil
}
func (s *standing) Joined(netip.Addr) {}
func (s *standing) Changed()          {}

// answerSearches tells devices on the same network where the server is, so that
// a code can be typed without an address, and gives a function that stops it.
// A server nobody else can reach stays quiet.
func (s *standing) answerSearches(listening net.Addr) func() {
	address := listening.(*net.TCPAddr)
	if address.IP.IsLoopback() {
		return func() {}
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: address.IP.To4(), Port: address.Port})
	if err != nil {
		log.Printf("devices on this network cannot find the server by themselves: %v", err)
		return func() {}
	}
	go pairing.Answer(conn, pairing.ServerID(s.self.ID), address.Port, func(from netip.Addr) bool {
		return from.IsPrivate() || from.IsLinkLocalUnicast() || from.IsLoopback()
	})
	return func() { _ = conn.Close() }
}

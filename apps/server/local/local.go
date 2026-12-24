// Package local is the server inside ZeitBoard (ADR-0089): the same server as
// zeitboardd, started by the desktop when something first needs one, with a
// folder, keys and a certificate that it makes itself.
//
// It answers this computer only until another device is connected or a code is
// being shown for one. Then it answers the network too, but only a network on
// which a device was connected before, so that a computer taken to a café says
// nothing there.
package local

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/platform/privatefile"
	"non24.app/core/tlstrust"
	"non24.app/server/internal/api"
	"non24.app/server/internal/config"
	"non24.app/server/internal/daemon"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/store"
)

// ErrPortsTaken is every port that devices look on being in use.
var ErrPortsTaken = fmt.Errorf("another program uses the ports ZeitBoard answers on, %d to %d", pairing.DefaultPort, pairing.LastPort)

// networksEvery is how often the networks this computer is on are looked at
// again while it answers one.
const networksEvery = 30 * time.Second

// Options are where the server keeps its things, and how it is tested.
type Options struct {
	Dir string
	// Contained never answers more than this computer, on whatever port is
	// free: for tests, which would otherwise have the firewall ask about them.
	Contained bool
}

// kept is what the server remembers beside its records.
type kept struct {
	Port     int      `json:"port,omitempty"`
	Device   string   `json:"device,omitempty"`   // the ZeitBoard it is part of
	Networks []string `json:"networks,omitempty"` // where a device was connected, see network.name
}

// Server is the running server.
type Server struct {
	options     Options
	key         []byte
	core        *daemon.Server
	self        pairing.ServerSelf
	certificate []byte

	settling sync.Mutex // one look at the devices at a time, so that the last one counts

	mu       sync.Mutex
	kept     kept
	listener net.Listener
	searches *net.UDPConn
	open     bool // to the network, not only to this computer
	expected time.Time
	recheck  *time.Timer
	networks []network
	allowed  map[netip.Prefix]bool // networks without a name, answered until ZeitBoard ends
	closed   bool
}

var _ api.Host = (*Server)(nil)

// Start opens the server's folder, making what is missing, and answers.
func Start(ctx context.Context, options Options) (*Server, error) {
	if err := os.MkdirAll(options.Dir, 0o700); err != nil {
		return nil, err
	}
	if err := privatefile.RestrictDir(options.Dir); err != nil {
		return nil, err
	}
	key, err := dataKey(options.Dir)
	if err != nil {
		return nil, err
	}
	s := &Server{options: options, key: key, allowed: map[netip.Prefix]bool{}}
	if data, err := os.ReadFile(s.keptPath()); err == nil {
		_ = json.Unmarshal(data, &s.kept) // Unreadable, it starts again: nothing in it is lost for good.
	}
	s.core, err = daemon.Open(config.Config{DataDir: options.Dir, DataKey: key, Assistant: config.AssistantConfig{Provider: string(provider.ChatGPT)}},
		func(st *store.Store, certificate []byte) (api.Host, error) {
			s.certificate = certificate
			s.self, err = daemon.Self(ctx, st)
			return s, err
		})
	if err != nil {
		return nil, err
	}
	// Like the app's own records: with rights of their own, beside the folder's.
	// A server on its own keeps to the folder's, which let an administrator in
	// for a new device's code.
	records := filepath.Join(options.Dir, daemon.DatabaseName)
	if err := privatefile.RestrictExisting(records, records+"-wal", records+"-shm"); err != nil {
		return nil, errors.Join(err, s.Close(ctx))
	}
	if err := s.settle(ctx); err != nil {
		return nil, errors.Join(err, s.Close(ctx))
	}
	return s, nil
}

// dataKey reads the key the records are kept under, or makes it for a new
// folder. Records without their key are never given another.
func dataKey(dir string) ([]byte, error) {
	path := filepath.Join(dir, "data-key.txt")
	data, err := os.ReadFile(path)
	if err == nil {
		return config.DecodeDataKey(string(data))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dir, daemon.DatabaseName)); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("the key to the server's records is missing")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, writePrivate(path, []byte(base64.StdEncoding.EncodeToString(key)))
}

// writePrivate replaces a file whole, so that a power cut leaves the old one or
// the new one.
func writePrivate(path string, data []byte) error {
	next := path + ".new"
	if err := os.WriteFile(next, data, 0o600); err != nil {
		return err
	}
	if err := privatefile.Restrict(next); err != nil {
		return err
	}
	return os.Rename(next, path)
}

func (s *Server) keptPath() string { return filepath.Join(s.options.Dir, "server.json") }

func (s *Server) keepLocked() error {
	data, err := json.Marshal(s.kept)
	if err != nil {
		return err
	}
	return writePrivate(s.keptPath(), data)
}

// Close stops answering and closes the records.
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.stopListeningLocked()
	if s.recheck != nil {
		s.recheck.Stop()
	}
	s.mu.Unlock()
	return s.core.Close(ctx)
}

// URL is where this computer itself reaches the server.
func (s *Server) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return "https://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(s.kept.Port))
}

// Connect lets in the ZeitBoard this server is part of. Asked again, it ends
// the earlier connection, whose token is lost.
func (s *Server) Connect(ctx context.Context, label string) (pairing.Connection, error) {
	s.mu.Lock()
	previous := s.kept.Device
	s.mu.Unlock()
	now := time.Now()
	id, token, err := api.AddHere(ctx, s.core.Store, label, now)
	if err != nil {
		return pairing.Connection{}, err
	}
	if previous != "" {
		if err := s.core.Store.RevokeDevice(ctx, previous, now); err != nil && !errors.Is(err, store.ErrDeviceNotFound) {
			return pairing.Connection{}, err
		}
	}
	s.mu.Lock()
	s.kept.Device = id
	err = s.keepLocked()
	s.mu.Unlock()
	if err != nil {
		return pairing.Connection{}, err
	}
	self := s.Self()
	return pairing.Connection{URL: s.URL(), Certificate: tlstrust.Encode(s.certificate), ServerID: self.ID, ServerName: self.Name, DeviceID: id, Token: token}, nil
}

// Self names the server as this computer is named in the list of devices.
func (s *Server) Self() pairing.ServerSelf {
	s.mu.Lock()
	self, id := s.self, s.kept.Device
	s.mu.Unlock()
	if label, err := s.core.Store.DeviceLabel(context.Background(), id); err == nil {
		self.Name = label
	}
	return self
}

func (s *Server) Certificate() []byte { return s.certificate }

// Expect opens the server to the network this computer is on, because a code
// for a new device is being shown.
func (s *Server) Expect(ctx context.Context) (int, []string, error) {
	if err := s.settle(ctx); err != nil {
		return 0, nil, err
	}
	s.lookAround()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kept.Port, pairing.Addresses(), nil
}

// Joined remembers the network a device joined from.
func (s *Server) Joined(from netip.Addr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if network, found := s.networkOfLocked(from); found {
		s.rememberLocked(network)
	}
}

// Changed follows the devices: the last one elsewhere being removed ends the
// answering, and so does a code running out that nobody used.
func (s *Server) Changed() { _ = s.settle(context.Background()) }

// Reach is how others can reach the server, for the page that shows devices.
type Reach struct {
	Open     bool // it answers more than this computer
	Networks int  // how many networks this computer is on
	Answered bool // it answers on one of them
}

func (s *Server) Reach() Reach {
	s.lookAround()
	s.mu.Lock()
	defer s.mu.Unlock()
	reach := Reach{Open: s.open, Networks: len(s.networks)}
	for _, network := range s.networks {
		reach.Answered = reach.Answered || s.open && s.answersLocked(network)
	}
	return reach
}

// AnswerHere answers on the networks this computer is on, now and whenever it
// is on them again.
func (s *Server) AnswerHere() error {
	s.lookAround()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, network := range s.networks {
		s.rememberLocked(network)
	}
	return s.keepLocked()
}

func (s *Server) rememberLocked(network network) {
	if s.answersForGoodLocked(network) {
		return
	}
	if network.name == "" {
		s.allowed[network.prefix.Masked()] = true
		return
	}
	s.kept.Networks = append(s.kept.Networks, network.name)
	_ = s.keepLocked() // Lost, it is asked about again.
}

func (s *Server) answersForGoodLocked(network network) bool {
	if network.name == "" {
		return s.allowed[network.prefix.Masked()]
	}
	for _, known := range s.kept.Networks {
		if known == network.name {
			return true
		}
	}
	return false
}

func (s *Server) answersLocked(network network) bool {
	return time.Now().Before(s.expected) || s.answersForGoodLocked(network)
}

func (s *Server) networkOfLocked(from netip.Addr) (network, bool) {
	for _, network := range s.networks {
		if network.prefix.Contains(from) {
			return network, true
		}
	}
	return network{}, false
}

// mayAnswer decides about one device by the network it asks from.
func (s *Server) mayAnswer(from netip.Addr) bool {
	from = from.Unmap()
	if from.IsLoopback() {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	network, found := s.networkOfLocked(from)
	return found && s.answersLocked(network)
}

// network is one this computer is on, with a name to know it by again.
type network struct {
	prefix netip.Prefix
	name   string // empty when it has no router to know it by
}

// lookAround sees which networks this computer is on. A network is known by its
// router, whose number is kept only in a form that says nothing without the
// key.
func (s *Server) lookAround() {
	routers := routers()
	var networks []network
	for _, each := range pairing.Networks() {
		seen := network{prefix: each.Prefix}
		if router := routers[each.Interface]; router != "" {
			mac := hmac.New(sha256.New, s.key)
			mac.Write([]byte("zeitboard-network\x00" + router))
			seen.name = hex.EncodeToString(mac.Sum(nil)[:8])
		}
		networks = append(networks, seen)
	}
	s.mu.Lock()
	s.networks = networks
	s.mu.Unlock()
}

// settle opens the server to the network or closes it again, as its devices and
// open codes ask for.
func (s *Server) settle(ctx context.Context) error {
	s.settling.Lock()
	defer s.settling.Unlock()
	now := time.Now()
	elsewhere, until, err := s.core.Store.Awaits(ctx, now)
	if err != nil {
		return err
	}
	open := elsewhere || until.After(now)
	if open {
		s.lookAround()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.expected = until
	if err := s.listenLocked(open); err != nil {
		return err
	}
	if s.recheck != nil {
		s.recheck.Stop()
		s.recheck = nil
	}
	if open {
		wait := networksEvery
		if until.After(now) {
			wait = min(wait, until.Sub(now)+time.Second)
		}
		s.recheck = time.AfterFunc(wait, s.Changed)
	}
	return nil
}

func (s *Server) stopListeningLocked() {
	if s.listener != nil {
		_ = s.listener.Close()
	}
	if s.searches != nil {
		_ = s.searches.Close()
	}
	s.listener, s.searches = nil, nil
}

func (s *Server) listenLocked(open bool) error {
	if s.listener != nil && s.open == open {
		return nil
	}
	s.stopListeningLocked()
	host := "127.0.0.1"
	if open && !s.options.Contained {
		host = "0.0.0.0"
	}
	var err error
	for _, port := range s.portsLocked() {
		if s.listener, err = net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(port))); err == nil {
			break
		}
	}
	if err != nil {
		return ErrPortsTaken
	}
	s.open = open
	port := s.listener.Addr().(*net.TCPAddr).Port
	if s.kept.Port != port {
		s.kept.Port = port
		if err := s.keepLocked(); err != nil {
			return err
		}
	}
	go func(listener net.Listener) { _ = s.core.Serve(guarded{listener, s.mayAnswer}) }(s.listener)
	if open && !s.options.Contained {
		// Without this, devices still find the server by the address they know.
		if s.searches, err = net.ListenUDP("udp4", &net.UDPAddr{Port: port}); err != nil {
			s.searches = nil
			return nil
		}
		go pairing.Answer(s.searches, pairing.ServerID(s.self.ID), port, s.mayAnswer)
	}
	return nil
}

// portsLocked is where to listen, the port kept from last time first: devices
// know that one.
func (s *Server) portsLocked() []int {
	var ports []int
	if s.kept.Port != 0 {
		ports = append(ports, s.kept.Port)
	}
	if s.options.Contained {
		return append(ports, 0)
	}
	for port := pairing.DefaultPort; port <= pairing.LastPort; port++ {
		if port != s.kept.Port {
			ports = append(ports, port)
		}
	}
	return ports
}

// guarded drops connections from networks that get no answer, before anything
// is said.
type guarded struct {
	net.Listener
	mayAnswer func(netip.Addr) bool
}

func (g guarded) Accept() (net.Conn, error) {
	for {
		conn, err := g.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if from, err := netip.ParseAddrPort(conn.RemoteAddr().String()); err == nil && g.mayAnswer(from.Addr()) {
			return conn, nil
		}
		_ = conn.Close()
	}
}

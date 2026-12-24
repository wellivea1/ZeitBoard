package pairing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"time"
)

// A device that knows only a code, or whose server got a new address from the
// router, asks everyone on its network. A server answers with its port and a
// random name it gave itself, and nothing about the person.

const (
	question  = "ZEITBOARD?1"
	answer    = "ZEITBOARD!1"
	nonceSize = 8
	idSize    = 8

	questionLength = len(question) + nonceSize
	answerLength   = len(answer) + nonceSize + 2 + idSize
)

// ServerID is the random name a server gives itself, in hexadecimal.
type ServerID string

// NewServerID makes one.
func NewServerID() (ServerID, error) {
	raw := make([]byte, idSize)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return ServerID(hex.EncodeToString(raw)), nil
}

// Place is a server that answered, not yet known to be the right one.
type Place struct {
	Host string
	Port int
	ID   ServerID
}

// Find asks the networks this computer is on, and gives every server that
// answers before the context ends or a second and a half has passed.
func Find(ctx context.Context) ([]Place, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return find(ctx, conn, everyone(), 1500*time.Millisecond)
}

func find(ctx context.Context, conn *net.UDPConn, targets []netip.AddrPort, wait time.Duration) ([]Place, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetReadDeadline(time.Now()) })
	defer stop()
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	message := append([]byte(question), nonce...)
	go func() { // Wi-Fi drops a broadcast easily, so it is asked three times.
		for range 3 {
			for _, target := range targets {
				_, _ = conn.WriteToUDPAddrPort(message, target)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait / 4):
			}
		}
	}()
	var places []Place
	seen := map[ServerID]bool{}
	buffer := make([]byte, 64)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buffer)
		if err != nil {
			if ctx.Err() != nil {
				return places, nil // Time is up, which is the usual end.
			}
			continue // Windows reports an unreachable target as a failed read.
		}
		got := buffer[:n]
		if n != answerLength || !bytes.HasPrefix(got, []byte(answer)) || !bytes.Equal(got[len(answer):len(answer)+nonceSize], nonce) {
			continue
		}
		rest := got[len(answer)+nonceSize:]
		place := Place{Host: from.Addr().Unmap().String(), Port: int(binary.BigEndian.Uint16(rest)), ID: ServerID(hex.EncodeToString(rest[2:]))}
		if place.Port != 0 && !seen[place.ID] {
			seen[place.ID] = true
			places = append(places, place)
		}
	}
}

// Network is one that this computer is on.
type Network struct {
	Interface int          // the number the system gives the way onto it
	Prefix    netip.Prefix // this computer's address there, and how long the shared part is
}

// Networks lists them, without those that have only this computer in them.
func Networks() []Network {
	var networks []Network
	interfaces, _ := net.Interfaces()
	for _, each := range interfaces {
		if each.Flags&net.FlagUp == 0 || each.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		own, _ := each.Addrs()
		for _, address := range own {
			if prefix, err := netip.ParsePrefix(address.String()); err == nil && prefix.Addr().Is4() && prefix.Bits() < 31 && !prefix.Addr().IsLinkLocalUnicast() {
				networks = append(networks, Network{Interface: each.Index, Prefix: prefix})
			}
		}
	}
	return networks
}

// Addresses is where another device on one of those networks finds this
// computer, the likeliest first.
func Addresses() []string {
	// Asking the system how it would reach the internet names the address that
	// everyone else in the house shares a network with. Nothing is sent.
	usual := ""
	if conn, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		usual = conn.LocalAddr().(*net.UDPAddr).IP.String()
		conn.Close()
	}
	var addresses []string
	for _, network := range Networks() {
		if address := network.Prefix.Addr().String(); address == usual {
			addresses = append([]string{address}, addresses...)
		} else {
			addresses = append(addresses, address)
		}
	}
	return addresses[:min(len(addresses), maxHosts)]
}

// everyone is the broadcast address of each network this computer is on.
func everyone() []netip.AddrPort {
	addresses := []netip.Addr{netip.AddrFrom4([4]byte{255, 255, 255, 255})}
	for _, network := range Networks() {
		last := network.Prefix.Addr().As4()
		binary.BigEndian.PutUint32(last[:], binary.BigEndian.Uint32(last[:])|(1<<(32-network.Prefix.Bits())-1))
		addresses = append(addresses, netip.AddrFrom4(last))
	}
	targets := make([]netip.AddrPort, 0, len(addresses)*(LastPort-DefaultPort+1))
	for _, address := range addresses {
		for port := DefaultPort; port <= LastPort; port++ {
			targets = append(targets, netip.AddrPortFrom(address, uint16(port)))
		}
	}
	return targets
}

// Answer tells devices that ask on conn where the server is, until conn is
// closed. mayKnow says whether to answer an asker at all.
func Answer(conn *net.UDPConn, id ServerID, port int, mayKnow func(netip.Addr) bool) {
	name, err := hex.DecodeString(string(id))
	if err != nil || len(name) != idSize {
		return
	}
	// A question costs its sender about as much as the answer costs here, and
	// no more than fifty are answered in a second.
	const most = 50
	window, answered := time.Now(), 0
	buffer := make([]byte, 64)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buffer)
		if err != nil {
			if isClosed(err) {
				return
			}
			continue
		}
		if n != questionLength || !bytes.HasPrefix(buffer[:n], []byte(question)) || !mayKnow(from.Addr().Unmap()) {
			continue
		}
		if now := time.Now(); now.Sub(window) >= time.Second {
			window, answered = now, 0
		}
		if answered++; answered > most {
			continue
		}
		reply := append([]byte(answer), buffer[len(question):n]...)
		reply = binary.BigEndian.AppendUint16(reply, uint16(port))
		_, _ = conn.WriteToUDPAddrPort(append(reply, name...), from)
	}
}

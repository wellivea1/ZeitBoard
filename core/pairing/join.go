package pairing

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"non24.app/core/tlstrust"
)

func isClosed(err error) bool { return errors.Is(err, net.ErrClosed) }

// Kinds of device, as a server lists them.
const (
	KindComputer  = "computer"
	KindPhone     = "phone"
	KindConnector = "connector"
)

// Device is what joins.
type Device struct {
	Label string
	Kind  string
}

// Connection is what joining gives: where the server is, how to know it again,
// and a token for this device alone.
type Connection struct {
	URL         string `json:"url"`
	Certificate string `json:"certificate,omitempty"` // PEM; empty when the system vouches for the server's name
	ServerID    string `json:"serverId"`
	ServerName  string `json:"serverName"`
	DeviceID    string `json:"deviceId"`
	Token       string `json:"token"`
	HomeZoneID  string `json:"homeZoneId,omitempty"`
}

// JoinRequest and JoinResponse are what a new device and the server say to each
// other at POST /v1/devices.
type JoinRequest struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type JoinResponse struct {
	SchemaVersion string     `json:"schema_version"`
	DeviceID      string     `json:"deviceId"`
	Token         string     `json:"token"`
	Server        ServerSelf `json:"server"`
	HomeZoneID    string     `json:"homeZoneId,omitempty"`
}

// ServerSelf is what a server says about itself to a device it knows.
type ServerSelf struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// What joining can end with, as sentences for the person.
var (
	ErrNotFound  = errors.New("No ZeitBoard server with that code was found on this network. Check that both are on the same network, and that the code is the one shown now.")
	ErrCodeSpent = errors.New("That code no longer works. Each works once, for ten minutes. Use the one shown now.")
	ErrTooMany   = errors.New("That was too many wrong codes. Wait ten minutes, then try the one shown then.")
	ErrOldServer = errors.New("That server runs another version of ZeitBoard. Update both, then try again.")
)

const (
	dialTimeout    = 5 * time.Second
	requestTimeout = 20 * time.Second
	maxAnswerBytes = 64 * 1024
)

// Join finds the server a code was made for, checks that it is the one, and
// joins it. When the link names no place, or none of them answers, it looks on
// this computer and on its networks.
func Join(ctx context.Context, link Link, device Device) (Connection, error) {
	var places []Place
	for _, host := range link.Hosts {
		places = append(places, Place{Host: host, Port: link.Port})
	}
	server, err := locate(ctx, link.Code, places)
	if err != nil {
		if server, err = locate(ctx, link.Code, around(ctx)); err != nil {
			return Connection{}, err
		}
	}
	return server.join(ctx, link.Code, device)
}

// around is every server on the networks this computer is on, and the ports of
// this computer itself, which needs no network.
func around(ctx context.Context) []Place {
	places, _ := Find(ctx)
	for port := DefaultPort; port <= LastPort; port++ {
		places = append(places, Place{Host: "127.0.0.1", Port: port})
	}
	return places
}

// Refind gives the address where a server this device joined is now, after its
// router gave it another. A server known by a public name needs no such thing.
func (c Connection) Refind(ctx context.Context) (string, error) {
	kept, err := tlstrust.Leaf(c.Certificate)
	if err != nil {
		return "", ErrNotFound
	}
	places, err := Find(ctx)
	if err != nil {
		return "", ErrNotFound
	}
	for _, place := range places {
		if string(place.ID) != c.ServerID {
			continue
		}
		if chain := place.certificates(ctx); len(chain) > 0 && chain[0].Equal(kept) {
			return "https://" + place.address(), nil
		}
	}
	return "", ErrNotFound
}

// located is a server that is the right one: the code was made for its
// certificate, or it has a public name that the system vouches for, as one
// behind a proxy with a certificate of its own does.
type located struct {
	place       Place
	certificate *x509.Certificate
	vouched     bool
}

// locate asks every place at once, and takes the first that is the right one.
// Nothing of the code is sent.
func locate(ctx context.Context, code Code, places []Place) (located, error) {
	if len(places) == 0 {
		return located{}, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	results := make(chan *located, len(places))
	for _, place := range places {
		go func() { results <- place.look(ctx, code) }()
	}
	for range places {
		if server := <-results; server != nil {
			return *server, nil
		}
	}
	return located{}, ErrNotFound
}

func (p Place) address() string { return net.JoinHostPort(p.Host, strconv.Itoa(p.Port)) }

// certificates is what a server shows, whoever it is. Nothing is sent to it.
func (p Place) certificates(ctx context.Context) []*x509.Certificate {
	dialer := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.Host,
		InsecureSkipVerify: true, //nolint:gosec // The caller decides whether this is the one, and nothing is sent until then.
	}}
	conn, err := dialer.DialContext(ctx, "tcp", p.address())
	if err != nil {
		return nil
	}
	defer conn.Close()
	return conn.(*tls.Conn).ConnectionState().PeerCertificates
}

func (p Place) look(ctx context.Context, code Code) *located {
	chain := p.certificates(ctx)
	if len(chain) == 0 {
		return nil
	}
	server := &located{place: p, certificate: chain[0], vouched: vouchedFor(p.Host, chain)}
	if !server.vouched && !code.MadeFor(chain[0].Raw) {
		return nil
	}
	return server
}

// vouchedFor says whether the system trusts a certificate for a public name.
// A certificate for an address or a name of the home network is never public.
func vouchedFor(host string, chain []*x509.Certificate) bool {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") {
		return false
	}
	between := x509.NewCertPool()
	for _, certificate := range chain[1:] {
		between.AddCert(certificate)
	}
	_, err := chain[0].Verify(x509.VerifyOptions{DNSName: host, Intermediates: between})
	return err == nil
}

func (l located) join(ctx context.Context, code Code, device Device) (Connection, error) {
	kept := tlstrust.Encode(l.certificate.Raw)
	config, err := tlstrust.Config(kept) // The very one that was just looked at.
	if err != nil {
		return Connection{}, err
	}
	client := &http.Client{Timeout: requestTimeout, Transport: &http.Transport{TLSClientConfig: config, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	body, err := json.Marshal(JoinRequest{Code: string(code), Label: device.Label, Kind: device.Kind})
	if err != nil {
		return Connection{}, err
	}
	address := "https://" + l.place.address()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+"/v1/devices", bytes.NewReader(body))
	if err != nil {
		return Connection{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return Connection{}, ErrNotFound
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusCreated, http.StatusOK:
	case http.StatusForbidden:
		return Connection{}, ErrCodeSpent
	case http.StatusTooManyRequests:
		return Connection{}, ErrTooMany
	default:
		return Connection{}, ErrOldServer
	}
	var joined JoinResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswerBytes)).Decode(&joined); err != nil ||
		joined.SchemaVersion != "v1" || joined.DeviceID == "" || joined.Token == "" {
		return Connection{}, ErrOldServer
	}
	if l.vouched {
		kept = "" // Known by its name from here on, so that it can renew its certificate.
	}
	return Connection{URL: address, Certificate: kept, ServerID: joined.Server.ID, ServerName: joined.Server.Name,
		DeviceID: joined.DeviceID, Token: joined.Token, HomeZoneID: joined.HomeZoneID}, nil
}

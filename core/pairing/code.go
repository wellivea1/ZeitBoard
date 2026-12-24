// Package pairing connects a device to the owner's server with a code used once
// (ADR-0090). A device that is already in asks the server for a code; the new
// device types it, or scans it as a QR Code, and gets a token of its own.
//
// Nobody compares fingerprints. Half of the code is a secret, and the other half
// says which certificate it was made for, in a way only someone who knows the
// secret can work out. The new device checks the certificate it was shown before
// it sends anything, so a machine in between learns nothing.
package pairing

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	// Lifetime is how long a code works. A page that shows one renews it before
	// then, so nobody has to hurry.
	Lifetime = 10 * time.Minute

	// DefaultPort is where a server answers, unless something else on that
	// computer has it. Then it takes one of the next, up to LastPort. Whoever
	// looks for a server asks on all of them.
	DefaultPort = 47115
	LastPort    = 47117

	secretBytes = 5 // 40 bits: ten minutes, one use and a few tries make guessing hopeless.
	checkBytes  = 5 // 40 bits, which nobody can work out ahead without the secret.
	codeLength  = (secretBytes + checkBytes) * 8 / 5

	linkPrefix = "ZEITBOARD:1/"
	maxHosts   = 4
)

// Crockford's alphabet has no I, L, O or U, so nothing in a code can be taken
// for something else.
var alphabet = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

var (
	// ErrNotACode is what was typed or scanned when it cannot be a code.
	ErrNotACode = errors.New("That is not a ZeitBoard code. It has sixteen letters and digits.")
	// ErrOtherServer is a server the code was not made for.
	ErrOtherServer = errors.New("the code was made for another server")
)

// Code is sixteen characters, written without spaces.
type Code string

// New makes a code for the server that shows this certificate, in DER.
func New(certificate []byte) (Code, error) {
	secret := make([]byte, secretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return from(secret, certificate), nil
}

func from(secret, certificate []byte) Code {
	return Code(alphabet.EncodeToString(append(append([]byte(nil), secret...), check(secret, certificate)...)))
}

// check ties a secret to one certificate.
func check(secret, certificate []byte) []byte {
	digest := sha256.Sum256(certificate)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("zeitboard-pairing-1\x00"))
	mac.Write(digest[:])
	return mac.Sum(nil)[:checkBytes]
}

// Parse reads a code as a person types it: in any case, with spaces or dashes,
// and with the letters the alphabet leaves out read as what they look like.
func Parse(typed string) (Code, error) {
	var clean strings.Builder
	for _, r := range strings.ToUpper(typed) {
		switch r {
		case ' ', '-', '\t', '\n', '\r', '\u00a0':
		case 'O':
			clean.WriteByte('0')
		case 'I', 'L':
			clean.WriteByte('1')
		default:
			clean.WriteRune(r)
		}
	}
	code := clean.String()
	if len(code) != codeLength {
		return "", ErrNotACode
	}
	if _, err := alphabet.DecodeString(code); err != nil {
		return "", ErrNotACode
	}
	return Code(code), nil
}

// MadeFor says whether the code was made for the server showing this
// certificate, in DER. Ask before sending it anything.
func (c Code) MadeFor(certificate []byte) bool {
	raw, err := alphabet.DecodeString(string(c))
	if err != nil || len(raw) != secretBytes+checkBytes {
		return false
	}
	return subtle.ConstantTimeCompare(raw[secretBytes:], check(raw[:secretBytes], certificate)) == 1
}

// Digest is what a server keeps of a code: enough to know it again, not to
// show it.
func (c Code) Digest() []byte {
	sum := sha256.Sum256([]byte("zeitboard-pairing-code\x00" + string(c)))
	return sum[:]
}

// Grouped is the code as it is shown, in fours.
func (c Code) Grouped() string {
	var groups []string
	for text := string(c); len(text) > 0; {
		size := min(4, len(text))
		groups, text = append(groups, text[:size]), text[size:]
	}
	return strings.Join(groups, " ")
}

// Link is what the QR Code holds: the code, and where the server is. Every
// character is one that a QR Code packs tightly.
type Link struct {
	Code  Code
	Port  int
	Hosts []string // addresses first, then names
}

func (l Link) String() string {
	parts := []string{string(l.Code), strconv.Itoa(l.Port)}
	for i, host := range l.Hosts {
		if i == maxHosts {
			break
		}
		parts = append(parts, strings.ToUpper(host))
	}
	return linkPrefix + strings.Join(parts, "/")
}

// ParseLink reads what a QR Code held. A code alone is a link without a place.
func ParseLink(scanned string) (Link, error) {
	scanned = strings.ToUpper(strings.TrimSpace(scanned))
	rest, found := strings.CutPrefix(scanned, linkPrefix)
	if !found {
		code, err := Parse(scanned)
		return Link{Code: code}, err
	}
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || len(parts) > 2+maxHosts {
		return Link{}, ErrNotACode
	}
	code, err := Parse(parts[0])
	if err != nil {
		return Link{}, err
	}
	port, err := strconv.Atoi(parts[1])
	if err != nil || port < 1 || port > 65535 {
		return Link{}, ErrNotACode
	}
	link := Link{Code: code, Port: port}
	for _, host := range parts[2:] {
		if !validHost(host) {
			return Link{}, ErrNotACode
		}
		link.Hosts = append(link.Hosts, strings.ToLower(host))
	}
	return link, nil
}

// validHost takes an IPv4 address or a name of plain labels, and nothing that
// could turn into another kind of address.
func validHost(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	if address, err := netip.ParseAddr(host); err == nil {
		return address.Is4()
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// ParseAddress reads where a server is, as a person types it: a name or an
// address, with a port or without, and with or without "https://".
func ParseAddress(typed string) (host string, port int, err error) {
	invalid := errors.New("Enter your server's address, such as zeitboard.example.com or 192.168.1.40.")
	typed = strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(typed)), "https://"), "/")
	host, port = typed, DefaultPort
	if name, number, splitErr := net.SplitHostPort(typed); splitErr == nil {
		if port, err = strconv.Atoi(number); err != nil || port < 1 || port > 65535 {
			return "", 0, invalid
		}
		host = name
	}
	if !validHost(host) {
		return "", 0, invalid
	}
	return host, port, nil
}

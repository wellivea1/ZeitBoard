// Package tlstrust is how a ZeitBoard client knows the owner's own server again
// (ADR-0090). A server makes its own certificate, and joining it by a code says
// which one it is. From then on that one certificate is trusted, at whatever
// address, and nothing else is. A server that the system already trusts, such as
// one behind a name with a public certificate, is checked by its name as usual,
// so its renewals keep working.
package tlstrust

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
)

// maxPEMBytes bounds a kept certificate, which is one to two kilobytes.
const maxPEMBytes = 16 * 1024

// ErrOtherCertificate is a server that is not the one this device joined.
var ErrOtherCertificate = errors.New("the server shows another certificate than the one this device joined")

// Leaf reads the one certificate a client keeps.
func Leaf(certificatePEM string) (*x509.Certificate, error) {
	if len(certificatePEM) > maxPEMBytes {
		return nil, errors.New("the kept certificate is too large to be one")
	}
	block, rest := pem.Decode([]byte(certificatePEM))
	if block == nil || block.Type != "CERTIFICATE" || strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("the kept certificate cannot be read")
	}
	return x509.ParseCertificate(block.Bytes)
}

// Encode is how a client keeps a certificate, given in DER.
func Encode(certificate []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}))
}

// Config is a client's TLS configuration: one exact certificate when it keeps
// one, and the system's roots with the server's name when it keeps none.
func Config(certificatePEM string) (*tls.Config, error) {
	if strings.TrimSpace(certificatePEM) == "" {
		return &tls.Config{MinVersion: tls.VersionTLS12}, nil
	}
	kept, err := Leaf(certificatePEM)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The usual check asks who vouches for a name. Nobody vouches for this
		// certificate, and its address changes; the check below asks whether it
		// is the very one, which is stricter, and runs on every connection.
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection compares the whole certificate.
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 || !bytes.Equal(state.PeerCertificates[0].Raw, kept.Raw) {
				return ErrOtherCertificate
			}
			return nil
		},
	}, nil
}

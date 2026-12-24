package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"non24.app/core/platform/privatefile"
)

// ownCertificateYears is how long a certificate the server makes says it is
// good for. The devices that join know that very certificate again (ADR-0090),
// so nothing is gained by renewing it: every device would have to join anew.
const ownCertificateYears = 100

// OwnCertificatePath is where a server without a certificate from elsewhere
// keeps the one it made.
func (c Config) OwnCertificatePath() string {
	return filepath.Join(c.DataDir, "tls", "certificate.pem")
}

func (c Config) ownKeyPath() string { return filepath.Join(c.DataDir, "tls", "key.pem") }

// TLSConfig is what connections are shown: the certificate the configuration
// names, or the server's own, which is made the first time.
func (c Config) TLSConfig() (*tls.Config, error) {
	certificate, err := c.certificate()
	if err != nil {
		return nil, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}, nil
}

func (c Config) certificate() (tls.Certificate, error) {
	if c.TLSCertPath != "" {
		named, err := tls.LoadX509KeyPair(c.TLSCertPath, c.TLSKeyPath)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("load TLS certificate: %w", err)
		}
		return named, nil
	}
	// Every device knows this one certificate again, so it is replaced only
	// where there is none, or none that works: never because it could not be
	// read just now, or by this account.
	key, keyErr := os.ReadFile(c.ownKeyPath())
	certificate, err := os.ReadFile(c.OwnCertificatePath())
	for _, err := range []error{keyErr, err} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return tls.Certificate{}, fmt.Errorf("read TLS certificate: %w", err)
		}
	}
	if kept, err := tls.X509KeyPair(certificate, key); err == nil {
		return kept, nil
	}
	certificate, key, err = makeCertificate(time.Now())
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("make TLS certificate: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(c.ownKeyPath()), 0o700); err != nil {
		return tls.Certificate{}, fmt.Errorf("keep TLS certificate: %w", err)
	}
	if err := os.WriteFile(c.ownKeyPath(), key, 0o600); err != nil {
		return tls.Certificate{}, fmt.Errorf("keep TLS certificate: %w", err)
	}
	if err := privatefile.Restrict(c.ownKeyPath()); err != nil {
		return tls.Certificate{}, fmt.Errorf("restrict TLS certificate: %w", err)
	}
	if err := os.WriteFile(c.OwnCertificatePath(), certificate, 0o644); err != nil { //nolint:gosec // It is what every connection is shown.
		return tls.Certificate{}, fmt.Errorf("keep TLS certificate: %w", err)
	}
	return tls.X509KeyPair(certificate, key)
}

// Certificate is the one connections are shown, without its key, for an account
// that may not read that. It makes none.
func (c Config) Certificate() ([]byte, error) {
	path := c.TLSCertPath
	if path == "" {
		path = c.OwnCertificatePath()
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) && c.TLSCertPath == "" {
		return nil, errors.New("The server has not run yet. Start it, then try again.")
	}
	if err != nil {
		return nil, fmt.Errorf("read TLS certificate: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%s holds no certificate", path)
	}
	return block.Bytes, nil
}

// makeCertificate makes one that names no computer and no address, because a
// device compares the whole of it and never asks what it is for.
func makeCertificate(now time.Time) (certificatePEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	template := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "ZeitBoard server"},
		NotBefore:    now.AddDate(0, 0, -1),
		NotAfter:     now.AddDate(ownCertificateYears, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	certificate, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), nil
}

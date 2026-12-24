package tlstrust

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newServer serves over a certificate of its own. Every httptest server shares
// one built-in certificate, which would let any of them pass for another. This
// one names no address and has run out, as a home server's may.
func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "synthetic server"},
		NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: time.Now().Add(-time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

func get(t *testing.T, server *httptest.Server, kept string) error {
	t.Helper()
	config, err := Config(kept)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: config}, Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	response, err := client.Get(server.URL)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

func TestOneCertificateIsTrustedAndNoOther(t *testing.T) {
	mine, other := newServer(t), newServer(t)
	kept := Encode(mine.Certificate().Raw)
	for range 3 { // Later connections resume the first, and are checked too.
		if err := get(t, mine, kept); err != nil {
			t.Fatalf("the server this device joined was turned away: %v", err)
		}
	}
	if err := get(t, other, kept); !errors.Is(err, ErrOtherCertificate) {
		t.Fatalf("another server passed for it: %v", err)
	}
	if err := get(t, mine, ""); err == nil {
		t.Fatal("a certificate nobody vouches for was trusted with none kept")
	}
}

func TestOnlyACertificateIsKept(t *testing.T) {
	kept := Encode(newServer(t).Certificate().Raw)
	if leaf, err := Leaf(kept); err != nil || leaf.Subject.CommonName != "synthetic server" {
		t.Fatalf("a kept certificate did not read back: %v", err)
	}
	for name, bad := range map[string]string{
		"nothing readable": "synthetic", "two of them": kept + kept, "a key": strings.ReplaceAll(kept, "CERTIFICATE", "PRIVATE KEY"),
		"far too large": kept + strings.Repeat("\n", maxPEMBytes), "something after it": kept + "synthetic",
	} {
		if _, err := Config(bad); err == nil {
			t.Errorf("%s was taken for a certificate", name)
		}
	}
	if config, err := Config("  \n"); err != nil || config.InsecureSkipVerify {
		t.Fatal("with none kept, the system's roots are to be asked")
	}
}

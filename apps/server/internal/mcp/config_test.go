package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"non24.app/core/pairing"
	"non24.app/core/platform/privatefile"
	"non24.app/core/tlstrust"
)

// joinable is a server that lets one device in, whatever its code.
func joinable(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/devices" {
			var asked pairing.JoinRequest
			if err := json.NewDecoder(r.Body).Decode(&asked); err != nil || asked.Kind != pairing.KindConnector || !strings.HasPrefix(asked.Label, "Assistant connector") {
				t.Errorf("joined as %+v, %v", asked, err)
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(pairing.JoinResponse{SchemaVersion: "v1", DeviceID: "device_1", Token: "synthetic-token", Server: pairing.ServerSelf{ID: "00112233aabbccdd", Name: "SHELF"}})
			return
		}
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"schema_version":"v1"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestTheConnectorJoinsWithACodeAndKeepsItToItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kept", "connection.json")
	t.Setenv(EnvConnectionFile, path)
	if cfg := LoadConfig(); cfg.Configured || !strings.Contains(cfg.UnavailableReason, "connect CODE") {
		t.Fatalf("before joining it says %+v", cfg)
	}
	server := joinable(t)
	code, err := pairing.New(server.Certificate().Raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Connect(t.Context(), code.Grouped(), server.Listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	cfg := LoadConfig()
	if !cfg.Configured || cfg.Connection.ServerName != "SHELF" || cfg.StartupMessage() != "ZeitBoard connector: connected to SHELF" {
		t.Fatalf("after joining it says %+v", cfg)
	}
	if err := cfg.BackendClient().Available(t.Context()); err != nil {
		t.Fatalf("the kept connection does not work: %v", err)
	}
	if access, err := privatefile.Describe(path); err != nil || !access.OwnerOnly {
		t.Fatalf("the connection is open to others: %+v, %v", access, err)
	}
}

func TestAConnectionThatIsNotOneGivesNoTools(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connection.json")
	t.Setenv(EnvConnectionFile, path)
	for name, content := range map[string]string{
		"damaged": "{", "empty": "{}", "without a token": `{"url":"https://192.168.1.24:47115"}`,
		"plain http":              `{"url":"http://192.168.1.24:47115","token":"synthetic"}`,
		"a key for a certificate": `{"url":"https://192.168.1.24:47115","token":"synthetic","certificate":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if cfg := LoadConfig(); cfg.Configured || cfg.UnavailableReason == "" {
			t.Errorf("%s gave %+v", name, cfg)
		}
	}
}

// A router gives the server another address now and then. The connector looks
// once, and asks the server it finds, not the old address again.
func TestTheConnectorFollowsAServerThatMoved(t *testing.T) {
	server := joinable(t)
	config, err := tlstrust.Config(tlstrust.Encode(server.Certificate().Raw))
	if err != nil {
		t.Fatal(err)
	}
	looked := 0
	client := &BackendClient{BaseURL: "https://127.0.0.1:1", Token: "synthetic-token", Client: &http.Client{Transport: &http.Transport{TLSClientConfig: config}},
		Refind: func(context.Context) (string, error) { looked++; return server.URL, nil }}
	for range 2 {
		if err := client.Available(t.Context()); err != nil {
			t.Fatalf("the moved server was not followed: %v", err)
		}
	}
	client.BaseURL = "https://127.0.0.1:1"
	client.Refind = func(context.Context) (string, error) { return "", errors.New("synthetic: nothing found") }
	if err := client.Available(t.Context()); err == nil || looked != 1 {
		t.Fatalf("looked %d times, and a server that is gone gave %v", looked, err)
	}
}

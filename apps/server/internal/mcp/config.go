package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/platform/privatefile"
	"non24.app/core/tlstrust"
)

const (
	// EnvConnectionFile names another file for the connection than the usual
	// one, for a second connector on the same account.
	EnvConnectionFile    = "ZEITBOARD_MCP_CONNECTION_FILE"
	EnvTotalCallBudget   = "ZEITBOARD_MCP_TOTAL_CALL_BUDGET"
	EnvProposeCallBudget = "ZEITBOARD_MCP_PROPOSE_CALL_BUDGET"
	EnvRequestTimeoutMS  = "ZEITBOARD_MCP_REQUEST_TIMEOUT_MS"

	defaultTotalCallBudget   = 20
	defaultProposeCallBudget = 5
	defaultRequestTimeout    = 10 * time.Second
)

// Config is what the connector was given: a connection it made with a code
// (ADR-0090), and how much one session may ask.
type Config struct {
	Connection        pairing.Connection
	TotalCallBudget   int
	ProposeCallBudget int
	RequestTimeout    time.Duration
	Configured        bool
	UnavailableReason string
}

// ConnectionPath is where the connection is kept, readable by the owner only.
func ConnectionPath() (string, error) {
	if path := strings.TrimSpace(os.Getenv(EnvConnectionFile)); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zeitboard-mcp", "connection.json"), nil
}

// Connect joins the server a code was made for, and keeps the connection. The
// address is only needed for a server that is not on this network.
func Connect(ctx context.Context, code, address string) (pairing.Connection, error) {
	link, err := pairing.ParseLink(code)
	if err != nil {
		return pairing.Connection{}, err
	}
	if address != "" {
		host, port, err := pairing.ParseAddress(address)
		if err != nil {
			return pairing.Connection{}, err
		}
		link.Hosts, link.Port = []string{host}, port
	}
	path, err := ConnectionPath()
	if err != nil {
		return pairing.Connection{}, err
	}
	// Whether the connection can be kept is found out before the code is spent.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return pairing.Connection{}, err
	}
	if err := keep(path, pairing.Connection{}); err != nil {
		return pairing.Connection{}, err
	}
	label := "Assistant connector"
	if name, err := os.Hostname(); err == nil && name != "" {
		label += " on " + name
	}
	made, err := pairing.Join(ctx, link, pairing.Device{Label: label, Kind: pairing.KindConnector})
	if err != nil {
		return pairing.Connection{}, err
	}
	return made, keep(path, made)
}

func keep(path string, connection pairing.Connection) error {
	data, err := json.Marshal(connection)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return privatefile.Restrict(path)
}

// LoadConfig reads the kept connection and the limits from the environment.
func LoadConfig() Config {
	cfg := Config{
		TotalCallBudget:   positiveEnv(EnvTotalCallBudget, defaultTotalCallBudget),
		ProposeCallBudget: positiveEnv(EnvProposeCallBudget, defaultProposeCallBudget),
		RequestTimeout:    time.Duration(positiveEnv(EnvRequestTimeoutMS, int(defaultRequestTimeout/time.Millisecond))) * time.Millisecond,
	}
	if err := cfg.loadConnection(); err != nil {
		cfg.UnavailableReason = err.Error()
		return cfg
	}
	cfg.Configured = true
	return cfg
}

func (c *Config) loadConnection() error {
	path, err := ConnectionPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("not connected yet: run zeitboard-mcp connect CODE")
	}
	if err != nil {
		return errors.New("the connection file could not be read")
	}
	if err := json.Unmarshal(data, &c.Connection); err != nil || c.Connection.URL == "" || c.Connection.Token == "" {
		return errors.New("the connection is not complete: run zeitboard-mcp connect CODE")
	}
	if !strings.HasPrefix(c.Connection.URL, "https://") {
		return errors.New("the connection does not lead to a ZeitBoard server")
	}
	_, err = tlstrust.Config(c.Connection.Certificate)
	return err
}

// BackendClient speaks to the server the connector joined, and looks for it
// again on this network when it is no longer where it was.
func (c Config) BackendClient() *BackendClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if tlsConfig, err := tlstrust.Config(c.Connection.Certificate); err == nil {
		transport.TLSClientConfig = tlsConfig // loadConnection refused any other.
	}
	return &BackendClient{BaseURL: c.Connection.URL, Token: c.Connection.Token, Client: &http.Client{Timeout: c.RequestTimeout, Transport: transport}, Refind: c.Connection.Refind}
}

func positiveEnv(name string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func (c Config) StartupMessage() string {
	if c.Configured {
		return fmt.Sprintf("ZeitBoard connector: connected to %s", c.Connection.ServerName)
	}
	return "ZeitBoard connector: no tools, because it is " + c.UnavailableReason
}

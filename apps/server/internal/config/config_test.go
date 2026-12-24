package config

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/platform/privatefile"
)

func TestLoadResolvesFilePathsRelativeToConfig(t *testing.T) {
	clearConfigEnvironment(t)
	dir := t.TempDir()
	secretsDir := filepath.Join(dir, "secrets")
	if err := os.MkdirAll(secretsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dataKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	writeConfigTestFile(t, filepath.Join(secretsDir, "data-key.txt"), dataKey)
	writeConfigTestFile(t, filepath.Join(secretsDir, "provider.txt"), "provider-secret")

	configPath := filepath.Join(dir, "config.json")
	writeConfigTestFile(t, configPath, `{
  "listenAddress": "127.0.0.1:8765",
  "tlsCertPath": "tls/server.crt",
  "tlsKeyPath": "tls/server.key",
  "dataDir": "state",
  "dataKeyFile": "secrets/data-key.txt",
  "assistant": {
    "provider": "disabled",
    "model": "",
    "apiKeyFile": "secrets/provider.txt",
    "endpoint": ""
  }
}`)

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		"TLSCertPath":          cfg.TLSCertPath,
		"TLSKeyPath":           cfg.TLSKeyPath,
		"DataDir":              cfg.DataDir,
		"DataKeyFile":          cfg.DataKeyFile,
		"Assistant.APIKeyFile": cfg.Assistant.APIKeyFile,
	}
	wants := map[string]string{
		"TLSCertPath":          filepath.Join(dir, "tls", "server.crt"),
		"TLSKeyPath":           filepath.Join(dir, "tls", "server.key"),
		"DataDir":              filepath.Join(dir, "state"),
		"DataKeyFile":          filepath.Join(dir, "secrets", "data-key.txt"),
		"Assistant.APIKeyFile": filepath.Join(dir, "secrets", "provider.txt"),
	}
	for name, got := range checks {
		if got != wants[name] {
			t.Errorf("%s = %q, want %q", name, got, wants[name])
		}
	}
}

func TestLoadRejectsTrailingJSONValue(t *testing.T) {
	clearConfigEnvironment(t)
	path := filepath.Join(t.TempDir(), "config.json")
	writeConfigTestFile(t, path, "{}\n{}")
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "exactly one JSON value") {
		t.Fatalf("Load error = %v, want exactly-one-value rejection", err)
	}
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		EnvConfig, EnvListenAddress, EnvTLSCert, EnvTLSKey, EnvDataDir,
		EnvDataKey, EnvDataKeyFile, EnvPublicAddress, EnvLLMProvider, EnvLLMModel,
		EnvLLMAPIKey, EnvLLMAPIKeyFile, EnvLLMEndpoint,
	} {
		t.Setenv(name, "")
	}
}

func writeConfigTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The devices that joined know the server's own certificate again, so it stays
// the same however often the server starts, and a damaged one is replaced.
func TestTheServersOwnCertificateIsKept(t *testing.T) {
	cfg := Config{DataDir: t.TempDir()}
	leaf := func() *x509.Certificate {
		t.Helper()
		config, err := cfg.TLSConfig()
		if err != nil {
			t.Fatal(err)
		}
		return config.Certificates[0].Leaf
	}
	first := leaf()
	if first.NotAfter.Before(time.Now().AddDate(99, 0, 0)) || len(first.DNSNames)+len(first.IPAddresses) != 0 {
		t.Fatalf("the certificate ends %v and names %v %v", first.NotAfter, first.DNSNames, first.IPAddresses)
	}
	if !leaf().Equal(first) {
		t.Fatal("starting again made another certificate")
	}
	for _, path := range []string{cfg.OwnCertificatePath(), cfg.ownKeyPath()} {
		if access, err := privatefile.Describe(path); err != nil || !access.OwnerOnly {
			t.Fatalf("%s is open to others: %+v, %v", filepath.Base(path), access, err)
		}
	}
	if err := os.WriteFile(cfg.OwnCertificatePath(), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if replaced := leaf(); replaced.Equal(first) || !leaf().Equal(replaced) {
		t.Fatal("a damaged certificate was not replaced for good")
	}
}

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
	if access, err := privatefile.Describe(cfg.ownKeyPath()); err != nil || !access.OwnerOnly {
		t.Fatalf("its key is open to others: %+v, %v", access, err)
	}
	if shown, err := cfg.Certificate(); err != nil || !bytes.Equal(shown, first.Raw) {
		t.Fatalf("another certificate is given out: %v", err)
	}
	if err := os.WriteFile(cfg.OwnCertificatePath(), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if replaced := leaf(); replaced.Equal(first) || !leaf().Equal(replaced) {
		t.Fatal("a damaged certificate was not replaced for good")
	}
}

// An administrator who runs a command beside the service cannot read its key.
// That must not cut every device off.
func TestACertificateThatCannotBeReadIsNotReplaced(t *testing.T) {
	cfg := Config{DataDir: t.TempDir()}
	if _, err := cfg.Certificate(); err == nil || !strings.Contains(err.Error(), "has not run yet") {
		t.Fatalf("before the first start: %v", err)
	}
	if _, err := cfg.TLSConfig(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(cfg.OwnCertificatePath())
	if err != nil {
		t.Fatal(err)
	}
	// A folder in the key's place is there, and cannot be read as a file.
	if err := os.Remove(cfg.ownKeyPath()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cfg.ownKeyPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.TLSConfig(); err == nil {
		t.Fatal("it went on without its key")
	}
	if after, err := os.ReadFile(cfg.OwnCertificatePath()); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the certificate was replaced: %v", err)
	}
	if shown, err := cfg.Certificate(); err != nil || len(shown) == 0 {
		t.Fatalf("its public part is not given out: %v", err)
	}
}

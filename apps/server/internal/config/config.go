package config

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"non24.app/core/pairing"
)

// defaultListenAddress is every address of the computer: a server on its own
// is there for other devices.
var defaultListenAddress = ":" + strconv.Itoa(pairing.DefaultPort)

const (
	EnvConfig               = "ZEITBOARD_CONFIG"
	EnvListenAddress        = "ZEITBOARD_LISTEN_ADDR"
	EnvTLSCert              = "ZEITBOARD_TLS_CERT"
	EnvTLSKey               = "ZEITBOARD_TLS_KEY"
	EnvDataDir              = "ZEITBOARD_DATA_DIR"
	EnvDataKey              = "ZEITBOARD_DATA_KEY"
	EnvDataKeyFile          = "ZEITBOARD_DATA_KEY_FILE"
	EnvPublicAddress        = "ZEITBOARD_PUBLIC_ADDRESS"
	EnvLLMProvider          = "ZEITBOARD_LLM_PROVIDER"
	EnvLLMModel             = "ZEITBOARD_LLM_MODEL"
	EnvLLMAPIKey            = "ZEITBOARD_LLM_API_KEY"
	EnvLLMAPIKeyFile        = "ZEITBOARD_LLM_API_KEY_FILE"
	EnvLLMEndpoint          = "ZEITBOARD_LLM_ENDPOINT"
	EnvPortalEnabled        = "ZEITBOARD_PORTAL_ENABLED"
	EnvPortalOrigin         = "ZEITBOARD_PORTAL_ORIGIN"
	EnvPortalTrustedProxies = "ZEITBOARD_PORTAL_TRUSTED_PROXIES"
)

type Config struct {
	ListenAddress string `json:"listenAddress"`
	// PublicAddress is where devices reach a server that is behind a proxy or
	// has a public name. Without one, a new device is told the computer's own
	// addresses.
	PublicAddress string `json:"publicAddress"`
	// TLSCertPath and TLSKeyPath name a certificate from elsewhere. Without
	// them the server makes its own.
	TLSCertPath string          `json:"tlsCertPath"`
	TLSKeyPath  string          `json:"tlsKeyPath"`
	DataDir     string          `json:"dataDir"`
	DataKeyFile string          `json:"dataKeyFile"`
	DataKey     []byte          `json:"-"`
	Assistant   AssistantConfig `json:"assistant"`
	Portal      PortalConfig    `json:"portal"`
}

// PortalConfig gates the public availability portal. Enabled defaults to false
// and must stay that way until the exposure gate in docs/portal-design.md
// section 12 passes: when it is false the daemon never constructs a portal
// handler, so no /p/ route exists to be probed.
type PortalConfig struct {
	Enabled bool `json:"enabled"`

	// PublicOrigin is the exact scheme://host[:port] visitors reach. It is
	// required when the portal is enabled because mutating requests are
	// accepted only with an exactly matching Origin header.
	PublicOrigin string `json:"publicOrigin"`

	// TrustedProxies are the addresses or CIDR ranges of the reverse proxies
	// in front of the portal. A request from one of them is counted by the
	// visitor address it reports in X-Forwarded-For; from anywhere else that
	// header is ignored. Empty, the default, trusts no header at all.
	TrustedProxies []string `json:"trustedProxies"`
}

type AssistantConfig struct {
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	APIKeyFile string `json:"apiKeyFile"`
	Endpoint   string `json:"endpoint"`
	APIKey     string `json:"-"`
}

func Load(path string) (Config, error) {
	if path == "" {
		path = os.Getenv(EnvConfig)
	}
	cfg := Config{
		ListenAddress: defaultListenAddress,
		DataDir:       "data",
	}
	if path != "" {
		absolutePath, err := filepath.Abs(path)
		if err != nil {
			return Config{}, fmt.Errorf("resolve config path: %w", err)
		}
		path = absolutePath
		if err := loadFile(path, &cfg); err != nil {
			return Config{}, err
		}
		resolveConfigFilePaths(&cfg, filepath.Dir(path))
	}

	overrideString(&cfg.ListenAddress, EnvListenAddress)
	overrideString(&cfg.PublicAddress, EnvPublicAddress)
	overrideString(&cfg.TLSCertPath, EnvTLSCert)
	overrideString(&cfg.TLSKeyPath, EnvTLSKey)
	overrideString(&cfg.DataDir, EnvDataDir)
	overrideString(&cfg.DataKeyFile, EnvDataKeyFile)
	overrideString(&cfg.Assistant.Provider, EnvLLMProvider)
	overrideString(&cfg.Assistant.Model, EnvLLMModel)
	overrideString(&cfg.Assistant.APIKeyFile, EnvLLMAPIKeyFile)
	overrideString(&cfg.Assistant.Endpoint, EnvLLMEndpoint)
	overrideString(&cfg.Portal.PublicOrigin, EnvPortalOrigin)
	if value := strings.TrimSpace(os.Getenv(EnvPortalTrustedProxies)); value != "" {
		cfg.Portal.TrustedProxies = strings.Split(value, ",")
	}
	if err := overrideBool(&cfg.Portal.Enabled, EnvPortalEnabled); err != nil {
		return Config{}, err
	}

	dataKey, err := loadDataKey(cfg.DataKeyFile)
	if err != nil {
		return Config{}, err
	}
	cfg.DataKey = dataKey

	apiKey, err := loadOptionalSecret(EnvLLMAPIKey, cfg.Assistant.APIKeyFile)
	if err != nil {
		return Config{}, err
	}
	cfg.Assistant.APIKey = apiKey
	if cfg.Assistant.Provider == "" {
		cfg.Assistant.Provider = "disabled"
	}

	if cfg.ListenAddress == "" {
		cfg.ListenAddress = defaultListenAddress
	}
	if cfg.DataDir == "" {
		return Config{}, errors.New("data directory is required")
	}
	if (cfg.TLSCertPath == "") != (cfg.TLSKeyPath == "") {
		return Config{}, errors.New("TLS cert and key paths must be provided together")
	}
	if cfg.PublicAddress != "" {
		if _, _, err := pairing.ParseAddress(cfg.PublicAddress); err != nil {
			return Config{}, errors.New("publicAddress must be a name or address, with a port or without")
		}
	}
	if err := validatePortal(&cfg.Portal); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validatePortal refuses a half-configured public surface. An enabled portal
// without an exact origin could not enforce its CSRF check, so it must fail to
// start rather than serve with the check disabled.
func validatePortal(portal *PortalConfig) error {
	portal.PublicOrigin = strings.TrimSuffix(strings.TrimSpace(portal.PublicOrigin), "/")
	for _, proxy := range portal.TrustedProxies {
		proxy = strings.TrimSpace(proxy)
		if proxy == "" {
			continue
		}
		if _, err := netip.ParsePrefix(proxy); err == nil {
			continue
		}
		if _, err := netip.ParseAddr(proxy); err != nil {
			return fmt.Errorf("portal trustedProxies entry %q is neither an address nor a CIDR range", proxy)
		}
	}
	if !portal.Enabled {
		return nil
	}
	if portal.PublicOrigin == "" {
		return errors.New("portal publicOrigin is required when the portal is enabled")
	}
	parsed, err := url.Parse(portal.PublicOrigin)
	if err != nil || parsed.Host == "" {
		return errors.New("portal publicOrigin must be an absolute scheme://host origin")
	}
	if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return errors.New("portal publicOrigin must contain only a scheme and host")
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		// Plain HTTP is tolerated only for loopback development, because the
		// session cookie carries the __Host- prefix and Secure attribute,
		// which browsers accept over http only for trustworthy origins.
		if !isLocalHostname(parsed.Hostname()) {
			return errors.New("portal publicOrigin must use https outside loopback")
		}
	default:
		return errors.New("portal publicOrigin must use http or https")
	}
	return nil
}

func isLocalHostname(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

func overrideBool(target *bool, envName string) error {
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		return nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fmt.Errorf("%s must be a boolean", envName)
	}
	*target = value
	return nil
}

func loadFile(path string, cfg *Config) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open config file: %w", err)
	}
	defer file.Close()

	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		return fmt.Errorf("decode config file: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("decode config file: expected exactly one JSON value")
		}
		return fmt.Errorf("decode config file trailing data: %w", err)
	}
	return nil
}

func resolveConfigFilePaths(cfg *Config, baseDir string) {
	cfg.TLSCertPath = resolveConfigFilePath(baseDir, cfg.TLSCertPath)
	cfg.TLSKeyPath = resolveConfigFilePath(baseDir, cfg.TLSKeyPath)
	cfg.DataDir = resolveConfigFilePath(baseDir, cfg.DataDir)
	cfg.DataKeyFile = resolveConfigFilePath(baseDir, cfg.DataKeyFile)
	cfg.Assistant.APIKeyFile = resolveConfigFilePath(baseDir, cfg.Assistant.APIKeyFile)
}

func resolveConfigFilePath(baseDir, value string) string {
	if value == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(baseDir, value)
}

func overrideString(target *string, envName string) {
	if value := os.Getenv(envName); value != "" {
		*target = value
	}
}

func loadDataKey(path string) ([]byte, error) {
	value := strings.TrimSpace(os.Getenv(EnvDataKey))
	if value == "" {
		if path == "" {
			return nil, errors.New("data key is required from ZEITBOARD_DATA_KEY or dataKeyFile")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read data key file: %w", err)
		}
		value = strings.TrimSpace(string(data))
	}
	key, err := DecodeDataKey(value)
	if err != nil {
		return nil, err
	}
	return key, nil
}

func DecodeDataKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("data key is empty")
	}
	for _, decoder := range []struct {
		name string
		fn   func(string) ([]byte, error)
	}{
		{"base64", base64.StdEncoding.DecodeString},
		{"raw base64", base64.RawStdEncoding.DecodeString},
		{"url base64", base64.URLEncoding.DecodeString},
		{"raw url base64", base64.RawURLEncoding.DecodeString},
	} {
		if decoded, err := decoder.fn(value); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	if decoded, err := hex.DecodeString(value); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if len([]byte(value)) == 32 {
		return []byte(value), nil
	}
	return nil, errors.New("data key must decode to exactly 32 bytes")
}

func loadOptionalSecret(envName, path string) (string, error) {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return value, nil
	}
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read assistant API key file: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

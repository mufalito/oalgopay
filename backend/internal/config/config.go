package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const PlaceholderPrefix = "CHANGE_ME"

var ErrConfigInvalid = errors.New("config missing or invalid")

// Config matches the existing Python config.json schema 1:1 while adding
// optional Go-specific overrides (e.g. FrontendDir, DatabasePath).
type Config struct {
	Host          string `json:"host"`
	Port          int    `json:"port"`
	APIBase       string `json:"api_base"`
	DataDirCore   string `json:"datadir"`
	AdminPassword string `json:"admin_password"`
	APIToken      string `json:"api_token"`
	PayoutAPIKey  string `json:"payout_api_key"`
	PublicBaseURL string `json:"public_base_url"`
	DataDir           string `json:"data_dir"`
	DatabaseURL       string `json:"database_url,omitempty"`
	FrontendDir       string `json:"frontend_dir,omitempty"`
	TrustProxyHeaders bool   `json:"trust_proxy_headers,omitempty"`

	// Runtime-only fields (not persisted to config.json).
	ConfigPath         string `json:"-"`
	SetupMode          bool   `json:"-"`
	EffectiveBind      string `json:"-"`
	WalletPasswordFile string `json:"-"`
	Version            string `json:"-"`
}

// DefaultConfig returns sane defaults for first-run setup mode.
func DefaultConfig(configPath string) *Config {
	apiBase := envOr("OALGOPAY_API_BASE", "http://127.0.0.1:18512")
	datadir := os.Getenv("OALGOPAY_DATADIR")
	if datadir == "" {
		datadir = DetectDatadir()
	}
	dataDir := envOr("OALGOPAY_DATA_DIR", "data")
	return &Config{
		Host:               "0.0.0.0",
		Port:               8096,
		APIBase:            strings.TrimRight(apiBase, "/"),
		DataDirCore:        datadir,
		AdminPassword:      PlaceholderPrefix + "_admin_password",
		APIToken:           PlaceholderPrefix + "_merchant_api_token",
		PayoutAPIKey:       "",
		PublicBaseURL:      "",
		DataDir:            dataDir,
		FrontendDir:        detectFrontendDir(),
		ConfigPath:         configPath,
		SetupMode:          true,
		WalletPasswordFile: os.Getenv("OALGOPAY_WALLET_PASSWORD_FILE"),
		Version:            envOr("OALGOPAY_VERSION", "1.0.0"),
	}
}

// Load reads and validates config.json. If the file is missing or still has
// CHANGE_ME placeholders, it returns DefaultConfig with SetupMode=true and
// wraps ErrConfigInvalid so the caller can decide how to bind.
func Load(path string) (*Config, error) {
	if path == "" {
		path = "config.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return DefaultConfig(path), fmt.Errorf("%w: %v", ErrConfigInvalid, err)
	}

	cfg := DefaultConfig(path)
	cfg.SetupMode = false
	if err := json.Unmarshal(raw, cfg); err != nil {
		return DefaultConfig(path), fmt.Errorf("%w: invalid json: %v", ErrConfigInvalid, err)
	}

	// Environment overrides for container deployments.
	if v := os.Getenv("OALGOPAY_API_BASE"); v != "" {
		cfg.APIBase = v
	}
	if v := os.Getenv("OALGOPAY_DATADIR"); v != "" {
		cfg.DataDirCore = v
	}
	if v := os.Getenv("OALGOPAY_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("OALGOPAY_FRONTEND_DIR"); v != "" {
		cfg.FrontendDir = v
	}
	if v := os.Getenv("OALGOPAY_TRUST_PROXY_HEADERS"); v == "1" || strings.EqualFold(v, "true") {
		cfg.TrustProxyHeaders = true
	}
	if cfg.FrontendDir == "" {
		cfg.FrontendDir = detectFrontendDir()
	}

	cfg.APIBase = strings.TrimRight(cfg.APIBase, "/")
	cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
	if cfg.Host == "" {
		cfg.Host = "0.0.0.0"
	}
	if cfg.Port == 0 {
		cfg.Port = 8096
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	cfg.ConfigPath = path
	cfg.WalletPasswordFile = os.Getenv("OALGOPAY_WALLET_PASSWORD_FILE")
	cfg.Version = envOr("OALGOPAY_VERSION", "1.0.0")

	if !cfg.IsConfigured() {
		cfg.SetupMode = true
		return cfg, fmt.Errorf("%w: placeholder secrets present", ErrConfigInvalid)
	}
	return cfg, nil
}

// IsConfigured reports true when real (non-placeholder) secrets are set.
func (c *Config) IsConfigured() bool {
	if c.AdminPassword == "" || strings.HasPrefix(c.AdminPassword, PlaceholderPrefix) {
		return false
	}
	if c.APIToken == "" || strings.HasPrefix(c.APIToken, PlaceholderPrefix) {
		return false
	}
	return true
}

// DatabasePath resolves the SQLite file path using the same precedence as
// the Python version: OALGOPAY_DATABASE_PATH / OALGOPAY_DATABASE_URL >
// config.database_url > <data_dir>/gateway.db.
func (c *Config) DatabasePath() string {
	if p := os.Getenv("OALGOPAY_DATABASE_PATH"); p != "" {
		return p
	}
	if u := os.Getenv("OALGOPAY_DATABASE_URL"); u != "" {
		return stripSQLitePrefix(u)
	}
	if c.DatabaseURL != "" {
		return stripSQLitePrefix(c.DatabaseURL)
	}
	return filepath.Join(c.DataDir, "gateway.db")
}

func stripSQLitePrefix(u string) string {
	u = strings.TrimPrefix(u, "sqlite:///")
	u = strings.TrimPrefix(u, "sqlite://")
	if u == "" {
		return "data/gateway.db"
	}
	return u
}

// Save persists config.json with 0600 permissions atomically.
func (c *Config) Save() error {
	path := c.ConfigPath
	if path == "" {
		path = "config.json"
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// EnsureDataDir creates data/ (0700) and data/session_secret (0600) if missing
// and returns the session secret bytes.
func (c *Config) EnsureDataDir() ([]byte, error) {
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data_dir: %w", err)
	}
	_ = os.Chmod(c.DataDir, 0o700)

	secretPath := filepath.Join(c.DataDir, "session_secret")
	raw, err := os.ReadFile(secretPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read session_secret: %w", err)
		}
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, fmt.Errorf("generate session_secret: %w", err)
		}
		hexStr := hex.EncodeToString(buf)
		if err := os.WriteFile(secretPath, []byte(hexStr), 0o600); err != nil {
			return nil, fmt.Errorf("write session_secret: %w", err)
		}
		return []byte(hexStr), nil
	}
	_ = os.Chmod(secretPath, 0o600)
	return []byte(strings.TrimSpace(string(raw))), nil
}

// DetectDatadir prefers the contained core datadir, then the GUI datadir.
func DetectDatadir() string {
	contained := filepath.Join("data", "blocknet")
	if fileExists(filepath.Join(contained, "api.cookie")) || fileExists(filepath.Join(contained, "settings.json")) {
		return contained
	}
	if home, err := os.UserHomeDir(); err == nil {
		gui := filepath.Join(home, ".local", "share", "com.blocknet.wallet", "data")
		if info, err := os.Stat(gui); err == nil && info.IsDir() {
			return gui
		}
	}
	return contained
}

func detectFrontendDir() string {
	if v := os.Getenv("OALGOPAY_FRONTEND_DIR"); v != "" {
		return v
	}
	for _, candidate := range []string{"frontend", "../frontend", "/app/frontend"} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

package config

import (
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// Config represents the application configuration
type Config struct {
	Server     ServerConfig     `toml:"server"`
	Proxy      ProxyConfig      `toml:"proxy"`
	Monitoring MonitoringConfig `toml:"monitoring"`
	Tools      ToolsConfig      `toml:"tools"`
	Secrets    SecretsConfig    `toml:"secrets"`
}

// ProxyConfig holds proxy server settings
type ProxyConfig struct {
	Enabled   bool     `toml:"enabled"`
	Address   string   `toml:"address"`
	Intercept bool     `toml:"intercept"`
	Hosts     []string `toml:"hosts"`
}

// ServerConfig holds server settings
type ServerConfig struct {
	Address string `toml:"address"`
}

// MonitoringConfig holds monitoring settings
type MonitoringConfig struct {
	Level       string `toml:"level"` // "full", "metadata", "off"
	MaskSecrets bool   `toml:"mask_secrets"`
}

// ToolsConfig holds tool configurations
type ToolsConfig struct {
	Claude ToolConfig `toml:"claude"`
	Gemini ToolConfig `toml:"gemini"`
	Codex  ToolConfig `toml:"codex"`
}

// ToolConfig holds configuration for a specific tool
type ToolConfig struct {
	Path     string   `toml:"path"`
	Env      []string `toml:"env"`
	AuthType string   `toml:"auth_type"` // "api_key", "oauth", "auto"
}

// SecretsConfig holds secrets provider configuration
type SecretsConfig struct {
	Provider    string            `toml:"provider"` // "env", "vault", "1password"
	Vault       VaultConfig       `toml:"vault"`
	OnePassword OnePasswordConfig `toml:"onepassword"`
	EnvPrefix   string            `toml:"env_prefix"`
}

// VaultConfig holds HashiCorp Vault settings
type VaultConfig struct {
	Address string `toml:"address"`
	Path    string `toml:"path"`
	Token   string `toml:"token"`
	Mount   string `toml:"mount"`
}

// OnePasswordConfig holds 1Password settings
type OnePasswordConfig struct {
	Vault   string `toml:"vault"`
	Account string `toml:"account"`
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Address: "127.0.0.1:18080",
		},
		Proxy: ProxyConfig{
			Enabled:   false,
			Address:   "127.0.0.1:18081",
			Intercept: true,
			Hosts: []string{
				"api.anthropic.com",
				"api.openai.com",
				"generativelanguage.googleapis.com",
			},
		},
		Monitoring: MonitoringConfig{
			Level:       "full",
			MaskSecrets: true,
		},
		Tools: ToolsConfig{
			Claude: ToolConfig{
				Path:     "claude",
				Env:      []string{"ANTHROPIC_API_KEY"},
				AuthType: "auto", // Supports both API key and OAuth
			},
			Gemini: ToolConfig{
				Path:     "gemini",
				Env:      []string{"GOOGLE_API_KEY"},
				AuthType: "api_key",
			},
			Codex: ToolConfig{
				Path:     "codex",
				Env:      []string{"OPENAI_API_KEY"},
				AuthType: "api_key",
			},
		},
		Secrets: SecretsConfig{
			Provider: "env",
		},
	}
}

// Load loads configuration from a file
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil // Return defaults if file doesn't exist
		}
		return nil, err
	}

	if err := toml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// LoadDefault loads configuration from the default location
func LoadDefault() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DefaultConfig(), nil
	}

	configPath := filepath.Join(home, ".conductor", "config.toml")
	return Load(configPath)
}

// Save saves configuration to a file
func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := toml.Marshal(c)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// GetToolConfig returns the configuration for a specific tool
func (c *Config) GetToolConfig(tool string) *ToolConfig {
	switch tool {
	case "claude":
		return &c.Tools.Claude
	case "gemini":
		return &c.Tools.Gemini
	case "codex":
		return &c.Tools.Codex
	default:
		return nil
	}
}

// DetectClaudeAuth detects Claude's authentication method
func DetectClaudeAuth() string {
	// Check for API key first
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		return "api_key"
	}

	// Check for OAuth tokens in Claude's config directory
	home, err := os.UserHomeDir()
	if err != nil {
		return "unknown"
	}

	// Claude stores OAuth tokens in ~/.claude/
	claudeDir := filepath.Join(home, ".claude")

	// Check for common OAuth token files
	tokenFiles := []string{
		filepath.Join(claudeDir, "credentials.json"),
		filepath.Join(claudeDir, "oauth_token.json"),
		filepath.Join(claudeDir, ".credentials"),
	}

	for _, f := range tokenFiles {
		if _, err := os.Stat(f); err == nil {
			return "oauth"
		}
	}

	// Check XDG config location
	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		xdgConfig = filepath.Join(home, ".config")
	}
	claudeXDG := filepath.Join(xdgConfig, "claude")

	xdgTokenFiles := []string{
		filepath.Join(claudeXDG, "credentials.json"),
		filepath.Join(claudeXDG, "oauth_token.json"),
	}

	for _, f := range xdgTokenFiles {
		if _, err := os.Stat(f); err == nil {
			return "oauth"
		}
	}

	return "unknown"
}

// IsOAuthEnabled returns true if the tool uses OAuth
func (t *ToolConfig) IsOAuthEnabled() bool {
	return t.AuthType == "oauth" || (t.AuthType == "auto" && DetectClaudeAuth() == "oauth")
}

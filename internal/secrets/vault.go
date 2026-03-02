package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// VaultProvider reads secrets from HashiCorp Vault
type VaultProvider struct {
	// Vault server address
	address string

	// Authentication token
	token string

	// Mount path for secrets engine (default: "secret")
	mount string

	// Base path for secrets
	basePath string

	// HTTP client
	client *http.Client

	// Cache for availability check
	mu        sync.RWMutex
	available *bool
}

// VaultConfig holds configuration for Vault provider
type VaultConfig struct {
	Address  string
	Token    string
	Mount    string
	BasePath string
}

// NewVaultProvider creates a new Vault provider
func NewVaultProvider(cfg VaultConfig) *VaultProvider {
	address := cfg.Address
	if address == "" {
		address = os.Getenv("VAULT_ADDR")
	}
	if address == "" {
		address = "http://127.0.0.1:8200"
	}

	token := cfg.Token
	if token == "" {
		token = os.Getenv("VAULT_TOKEN")
	}

	mount := cfg.Mount
	if mount == "" {
		mount = "secret"
	}

	return &VaultProvider{
		address:  strings.TrimSuffix(address, "/"),
		token:    token,
		mount:    mount,
		basePath: cfg.BasePath,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Name returns the provider name
func (p *VaultProvider) Name() string {
	return "vault"
}

// Get retrieves a secret from Vault
// Key format: "path/to/secret:field" or "path/to/secret" (returns first field)
func (p *VaultProvider) Get(ctx context.Context, key string) (string, error) {
	// Parse key for field selector
	path := key
	field := ""
	if idx := strings.LastIndex(key, ":"); idx != -1 {
		path = key[:idx]
		field = key[idx+1:]
	}

	// Build full path
	fullPath := path
	if p.basePath != "" {
		fullPath = strings.TrimSuffix(p.basePath, "/") + "/" + path
	}

	// Build URL (KV v2 uses /data/ prefix)
	url := fmt.Sprintf("%s/v1/%s/data/%s", p.address, p.mount, fullPath)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Vault-Token", p.token)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("vault request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vault error: %s: %s", resp.Status, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Parse response
	var result struct {
		Data struct {
			Data map[string]interface{} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}

	data := result.Data.Data
	if len(data) == 0 {
		return "", nil
	}

	// If field specified, get that field
	if field != "" {
		if v, ok := data[field]; ok {
			return fmt.Sprintf("%v", v), nil
		}
		return "", fmt.Errorf("field not found: %s", field)
	}

	// Otherwise return first field (usually "value" for simple secrets)
	for _, preferredKey := range []string{"value", "password", "secret", "key"} {
		if v, ok := data[preferredKey]; ok {
			return fmt.Sprintf("%v", v), nil
		}
	}

	// Return first field
	for _, v := range data {
		return fmt.Sprintf("%v", v), nil
	}

	return "", nil
}

// GetMultiple retrieves multiple secrets
func (p *VaultProvider) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	result := make(map[string]string)
	for _, key := range keys {
		value, err := p.Get(ctx, key)
		if err == nil && value != "" {
			result[key] = value
		}
	}
	return result, nil
}

// List lists secrets at the given path
func (p *VaultProvider) List(ctx context.Context) ([]string, error) {
	path := p.basePath
	if path == "" {
		path = ""
	}

	url := fmt.Sprintf("%s/v1/%s/metadata/%s", p.address, p.mount, path)

	req, err := http.NewRequestWithContext(ctx, "LIST", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Vault-Token", p.token)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vault list error: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Data struct {
			Keys []string `json:"keys"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return result.Data.Keys, nil
}

// Available checks if Vault is available and authenticated
func (p *VaultProvider) Available() bool {
	p.mu.RLock()
	if p.available != nil {
		result := *p.available
		p.mu.RUnlock()
		return result
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	// Check if we have address and token
	if p.address == "" || p.token == "" {
		available := false
		p.available = &available
		return false
	}

	// Try to check auth
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/v1/auth/token/lookup-self", p.address)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		available := false
		p.available = &available
		return false
	}
	req.Header.Set("X-Vault-Token", p.token)

	resp, err := p.client.Do(req)
	if err != nil {
		available := false
		p.available = &available
		return false
	}
	defer resp.Body.Close()

	available := resp.StatusCode == http.StatusOK
	p.available = &available
	return available
}

// SetToken updates the token (useful for token refresh)
func (p *VaultProvider) SetToken(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.token = token
	p.available = nil // Reset availability cache
}
